package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReport checks that the issue of the nightly run gets what is not on the
// list of known differences, and only that.
func TestReport(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		name = filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("bench/node_modules/tailwindcss/package.json", `{"version": "4.3.5"}`)
	write("bench/jobs.json", `[{"Name": "same"}, {"Name": "known"}, {"Name": "new"}, {"Name": "stops"}, {"Name": "neither"}]`)
	for _, minified := range []string{"", ".min"} {
		for _, tool := range []string{"tailwind", "go4wind", "go4windjs"} {
			var results strings.Builder
			for _, name := range []string{"same", "known", "new", "stops", "neither"} {
				css := ".a{color:red}"
				if tool == "go4wind" && (name == "known" || name == "new" && minified != "") {
					css = ".a{color:blue}"
				}
				if name == "neither" || name == "stops" && tool == "go4wind" {
					results.WriteString(`{"Name": "` + name + `", "Error": "exit status 1", "Log": "go4wind: no such plugin: x"}` + "\n")
					continue
				}
				results.WriteString(`{"Name": "` + name + `"}` + "\n")
				write("bench/out/"+tool+minified+"/"+name, css)
			}
			write("bench/out/"+tool+minified+".jsonl", results.String())
		}
	}
	write("known.txt", "# why\ngo4wind differs known\n\ngo4windjs differs same\n")

	bench, known, folder := filepath.Join(dir, "bench"), filepath.Join(dir, "known.txt"), filepath.Join(dir, "results")
	if err := report([]string{bench}, []string{"go4wind", "go4windjs"}, known, folder, 5); err == nil {
		t.Error("no error, although Tailwind built only 4 stylesheets")
	}
	if err := report([]string{bench}, []string{"go4wind", "go4windjs"}, known, folder, 4); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(folder, "result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var entries []entry
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Compared != 8 || len(entries[0].Differences) != 1 || len(entries[1].Differences) != 0 {
		t.Fatalf("result.json: %s", data)
	}
	want := `stops: not built, go4wind: no such plugin: x
new, minified: 0 missing, 0 extra, 1 changed, 0 elsewhere, of 1 rules
stops, minified: not built, go4wind: no such plugin: x`
	if found := entries[0].Differences[0]; found.Different != 3 || found.Output != want {
		t.Errorf("%d different:\n%s\nwant:\n%s", found.Different, found.Output, want)
	}

	jobs, err := readJobs(bench, "")
	if err != nil {
		t.Fatal(err)
	}
	if again := unlike(bench, jobs, "tailwind.min", "go4wind.min"); len(again) != 3 || again[0].Name != "known" || again[1].Name != "new" || again[2].Name != "stops" {
		t.Errorf("tailwind.min and go4wind.min are unlike for %v", again)
	}

	// A config can leave a link where the stylesheet should be
	link := filepath.Join(bench, "out", "go4wind", "new")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(known, link); err != nil {
		t.Fatal(err)
	}
	if err := report([]string{bench}, []string{"go4wind", "go4windjs"}, known, folder, 4); err == nil {
		t.Error("no error for a link that leads out of the folder")
	}
	details, err := os.ReadFile(filepath.Join(folder, "differences.txt"))
	if err != nil || !strings.Contains(string(details), "color:blue") {
		t.Errorf("differences.txt has no rules: %v\n%s", err, details)
	}
}
