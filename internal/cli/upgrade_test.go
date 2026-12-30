package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

func TestUpgradeCommand(t *testing.T) {
	dir := t.TempDir()
	page := `<p class="shadow-sm flex-shrink-0 z-60">a</p>` + "\n"
	for name, text := range map[string]string{
		"input.css":          "@tailwind base;\n@tailwind components;\n@tailwind utilities;\n",
		"tailwind.config.js": "module.exports = { content: ['./*.html'], theme: { extend: { colors: { brand: '#123456' } } } }\n",
		"page.html":          page,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	check := func(status int, stdout, stderr string, args ...string) string {
		t.Helper()
		var out, err bytes.Buffer
		if got := runUpgrade(go4wind.Options{}, args, &out, &err); got != status || !strings.Contains(out.String(), stdout) || !strings.Contains(err.String(), stderr) {
			t.Errorf("%v: status %d\n%s\n%s\nwant %d\n%s\n%s", args, got, out.String(), err.String(), status, stdout, stderr)
		}
		return out.String()
	}
	check(0, "Usage: go4wind upgrade", "", "-h")
	check(2, "", "-force needs -write", "-force")
	check(2, "", `the option -format can't be "xml"`, "-format", "xml")
	check(2, "", "input.css needs an option before it", "input.css")
	check(2, "", "none.css", "-i", "none.css")

	diff := check(1, "\n+@import \"tailwindcss\";\n", "go4wind: 3 files to change; -write changes them\n")
	for _, line := range []string{"--- a/tailwind.config.js\n+++ /dev/null", "+  --color-brand: #123456;", `+<p class="shadow-xs flex-shrink-0 z-60">a</p>`} {
		if !strings.Contains(diff, line) {
			t.Errorf("no %s in\n%s", line, diff)
		}
	}
	check(1, "", "What looks different (1):\n  page.html:1:35: z-60 did nothing in Tailwind 3, and sets z-index: 60 now\n\nCompared 1 list of classes in both versions: the others do the same as before.\n")
	check(1, "shrink-0", "", "-respell", "-i", "input.css", "-c", "tailwind.config.js", "-content", "*.html")
	if diff := check(1, "", "", "-new-look"); strings.Contains(diff, "@custom-variant hover") {
		t.Error("the old look with -new-look")
	}
	if got := check(1, "", "", "-format", "list"); got != "input.css\ntailwind.config.js (removed)\npage.html\n" {
		t.Error(got)
	}
	var res go4wind.UpgradeResult
	if err := json.Unmarshal([]byte(check(1, "", "3 files", "-format", "json")), &res); err != nil || len(res.Files) != 3 || len(res.Looks) != 1 || !res.Looks[0].WasNothing || res.Compared != 1 {
		t.Error(res, err)
	}
	check(2, "", "Commit them first, or use -force.", "-write")
	if got, err := os.ReadFile("page.html"); err != nil || string(got) != page {
		t.Error("the page was changed", err)
	}
	check(0, "", "go4wind: changed 3 files. `git diff` shows what", "-write", "-force")
	if _, err := os.Stat("tailwind.config.js"); err == nil {
		t.Error("the config is still there")
	}
	check(2, "", `the project is for Tailwind 4 already, because input.css has @import "tailwindcss"`)

	// One without pages, but with a script
	for name, text := range map[string]string{"input.css": "@tailwind utilities;\n", "Makefile": "css:\n\ttailwindcss -i input.css --postcss\n"} {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove("page.html"); err != nil {
		t.Fatal(err)
	}
	check(1, "", "To look at (1):\n  Makefile:2:27: Tailwind 4 has no option --postcss")
	check(1, "", "No classes were compared, so look at the pages before you go on.")
}
