package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/themeswitch"
)

func TestThemeSwitch(t *testing.T) {
	const (
		page  = `<html><body class="bg-white dark:bg-black"><button data-set-theme="light,dark">x</button></body></html>`
		wrote = "go4wind: wrote static/theme.js. It has to be in the <head> of your pages, without defer, and <button data-set-theme=\"light,dark\"> changes the theme. For more, see go4wind docs themes#a-switch-for-the-theme\n"
		same  = "go4wind: static/theme.js is up to date\n"
		wrong = "go4wind: static/theme.js:97:32: \"dark\" doesn't switch the classes with dark:, because these go by the setting of the system; "
		add   = "add \"@custom-variant dark (&:where(.dark, .dark *));\" to in.css\n"
	)
	run := func(dir string, status int, stdout, stderr string, args ...string) {
		t.Helper()
		if s, out, err := answers(t, dir, nil, append([]string{"theme", "-switch"}, args...)...); s != status || out != stdout || filepath.ToSlash(err) != stderr {
			t.Errorf("%q: status %d, %q, %s, want %d, %q, %s", args, s, out, err, status, stdout, stderr)
		}
	}
	dir := projects(t, "in.css", `@import "tailwindcss";`, "page.html", page)
	file := filepath.Join(dir, "static", "theme.js")
	run(dir, 0, themeswitch.Script, "")
	run(dir, 0, "", wrote+wrong+add, "-o", "static/theme.js")
	if b, err := os.ReadFile(file); err != nil || string(b) != themeswitch.Script {
		t.Errorf("the file has %q, %v", b, err)
	}
	run(dir, 0, "", same+wrong+add, "-o", "static/theme.js")
	if err := os.WriteFile(filepath.Join(dir, "in.css"), []byte("@import \"tailwindcss\";\n@custom-variant dark (&:where(.dark, .dark *));"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(dir, 0, "", same, "-o", "static/theme.js")
	run(filepath.Dir(dir), 0, "", same, "-cwd", filepath.Base(dir), "-o", "static/theme.js")

	run(projects(t, "in.css", "@tailwind utilities;", "tailwind.config.js", `module.exports = { content: ["**/*.{html,js}"] }`, "page.html", page), 0, "",
		wrote+wrong+"set darkMode: \"selector\" in tailwind.config.js\n", "-o", "static/theme.js")
	run(t.TempDir(), 0, "", wrote, "-o", "static/theme.js") // no stylesheet

	const usage = "\nRun go4wind theme -h for the options.\n"
	run(dir, 2, "", "go4wind theme: with -switch the option -o takes a file for a script, such as theme.js, not theme.go"+usage, "-o", "theme.go")
	for _, args := range [][]string{{"colors"}, {"-json"}, {"-tailwind", "4"}, {"-file", "page.html"}} {
		run(dir, 2, "", "go4wind theme: -switch is for a script that is the same for all themes, so it goes with no other option than -o and those for the stylesheet"+usage, args...)
	}
}

// TestThemeSwitchAddsNothing: Tailwind reads the script when it looks for classes, and finds none
// but "dark", which Flowbite has rules for, and which the page has.
func TestThemeSwitchAddsNothing(t *testing.T) {
	for name, files := range map[string][]string{
		"Tailwind 4": {"in.css", `@import "tailwindcss"; @import "tw-animate-css"; @import "go4wind/extra.css"; @import "go4wind/typography.css"; @plugin "daisyui"; @plugin "@tailwindcss/forms";`},
		"Tailwind 3": {"in.css", "@tailwind base; @tailwind components; @tailwind utilities;", "tailwind.config.js", `module.exports = { content: ["**/*.js"], safelist: ["dark"], plugins: [` + plugins3() + `] }`},
	} {
		dir := projects(t, files...)
		build := func() go4wind.Result {
			res, err := go4wind.Build(go4wind.Options{Dir: dir, Input: filepath.Join(dir, "in.css")})
			if err != nil {
				t.Fatal(err)
			}
			return res
		}
		before := build()
		if err := os.WriteFile(filepath.Join(dir, "theme.js"), []byte(themeswitch.Script), 0o644); err != nil {
			t.Fatal(err)
		}
		after := build()
		if len(after.Files) != len(before.Files)+1 {
			t.Errorf("%s reads %q", name, after.Files)
		}
		if after.CSS != before.CSS {
			t.Errorf("%s has %d more characters of CSS", name, len(after.CSS)-len(before.CSS))
		}
	}
}

// TestThemeSwitchDocs: the attributes on the page are those that the script knows.
func TestThemeSwitchDocs(t *testing.T) {
	b, err := os.ReadFile("../../docs/themes.md")
	if err != nil {
		t.Fatal(err)
	}
	_, page, ok := strings.Cut(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n## A switch for the theme\n")
	page, _, _ = strings.Cut(page, "\n## ")
	if !ok || !strings.Contains(themeswitch.Script, "docs/themes.md#a-switch-for-the-theme\n") {
		t.Fatal("the page has no part about it")
	}
	for attribute, name := range map[string]string{
		"data-set-theme": "[data-set-theme]", "data-light-theme": "lightTheme", "data-dark-theme": "darkTheme", "data-theme-key": "themeKey",
		"data-theme-choice": "themeChoice", "themechange": "'themechange'", "styles.ThemeSwitch = true": "",
	} {
		if !strings.Contains(page, attribute) || !strings.Contains(themeswitch.Script, name) {
			t.Errorf("%s has to be on the page, and %s in the script", attribute, name)
		}
	}
}
