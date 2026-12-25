package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// An entry of result.json, which ../../reference/fuzz/report.mjs reads.
type entry struct {
	Title       string  `json:"title"`
	Compared    int     `json:"compared"`
	Differences []finds `json:"differences"`
}

type finds struct {
	Different int    `json:"different"`
	Repeat    string `json:"repeat"`
	Output    string `json:"output"`
}

// report compares what the tools built with what Tailwind built, as it is and
// minified, and prints the numbers as Markdown. What is not on the list of known
// differences goes into two files in the folder: result.json for the issue of
// the nightly run, and differences.txt with the rules.
func report(dirs, tools []string, knownFile, folder string, least int) error {
	known, err := readKnown(knownFile)
	if err != nil {
		return err
	}
	still := map[string]bool{} // what is known and still differs
	entries := []entry{}
	var details strings.Builder
	built := 0
	fmt.Print("| Tailwind | Program | Stylesheets | The same | Differ | Not built | New |\n| --- | --- | ---: | ---: | ---: | ---: | ---: |\n")
	for _, dir := range dirs {
		version, err := tailwindVersion(dir)
		if err != nil {
			return err
		}
		for _, tool := range tools {
			e := entry{Title: fmt.Sprintf("Public projects, Tailwind %s: %s", version, tool), Differences: []finds{}}
			var found []string
			for _, minified := range []string{"", ".min"} {
				c, err := compare(dir, "tailwind"+minified, tool+minified, "")
				if err != nil {
					return err
				}
				option, how := "", ""
				if minified != "" {
					option, how = " -minify", ", minified"
				}
				before := len(found)
				// add takes a stylesheet up, unless what it does is known
				add := func(what, name, summary, detail string) {
					line := tool + " " + what + " " + name
					if known[line] {
						still[line] = true
						return
					}
					found = append(found, name+how+": "+summary)
					fmt.Fprintf(&details, "%s%s, %s: %s\n%s\n\n", tool, option, name, summary, strings.TrimSpace(detail))
				}
				for _, d := range c.differ {
					add("differs", d.name, d.counts(), d.Report(20))
				}
				for _, reason := range slices.Sorted(maps.Keys(c.failed)) {
					for _, r := range c.failed[reason] {
						add("stops", r.Name, "not built, "+reason, r.Log)
					}
				}
				e.Compared += c.total()
				if tool == tools[0] && minified == "" {
					built += c.total()
				}
				fmt.Printf("| %s | `%s%s` | %d | %d | %d | %d | %d |\n", version, tool, option, c.total(), c.same, len(c.differ), c.notBuilt(), len(found)-before)
			}
			if len(found) > 0 {
				e.Differences = append(e.Differences, finds{
					Different: len(found),
					Repeat:    "research/bench/run.sh /tmp/bench /tmp/results\nless /tmp/results/differences.txt",
					Output:    strings.Join(found[:min(len(found), 20)], "\n"),
				})
			}
			entries = append(entries, e)
		}
	}
	for _, e := range entries {
		for _, d := range e.Differences {
			fmt.Printf("\nNew in %s:\n\n~~~~~~\n%s\n~~~~~~\n", e.Title, d.Output)
		}
	}
	var gone []string
	for _, line := range slices.Sorted(maps.Keys(known)) {
		if tool, _, _ := strings.Cut(line, " "); !still[line] && slices.Contains(tools, tool) {
			gone = append(gone, "`"+line+"`")
		}
	}
	if len(gone) > 0 {
		fmt.Printf("\nThese can be taken off the list of known differences: %s\n", strings.Join(gone, ", "))
	}
	if built < least {
		return fmt.Errorf("Tailwind built %d stylesheets, and there should be at least %d", built, least)
	}

	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(entries, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(folder, "result.json"), append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, "differences.txt"), []byte(details.String()), 0o644)
}

// readKnown reads the list of known differences. Each line has a program, what
// it does and the name of a stylesheet, such as "go4wind stops NAME" when it can't
// build it, or a comment.
func readKnown(file string) (map[string]bool, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			known[line] = true
		}
	}
	return known, nil
}

func tailwindVersion(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "node_modules/tailwindcss/package.json"))
	if err != nil {
		return "", err
	}
	var p struct{ Version string }
	err = json.Unmarshal(data, &p)
	return p.Version, err
}
