package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const banner = "/*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */\n"

// TestTailwind4 runs the command with a stylesheet for Tailwind 4. What it makes
// of larger ones is tested in package go4wind.
func TestTailwind4(t *testing.T) {
	folder := t.TempDir()
	for name, content := range map[string]string{
		"css/app.css":        `@import "tailwindcss/utilities"; @theme { --color-brand: red; }`,
		"web/index.html":     "text-brand",
		"other.html":         "flex",
		"names.txt":          "grid\r\n\nnope",
		"tailwind.config.js": "module.exports = { theme: nope() }", // Tailwind 4 leaves it aside
	} {
		path := filepath.Join(folder, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	const theme = ":root, :host {\n  --color-brand: red;\n}\n"
	const chosen = "go4wind: Tailwind 4, because css/app.css has @theme\n"
	const unused = "go4wind: warning: tailwind.config.js is not used, because Tailwind 4 needs @config in the input CSS for that\n"
	for _, test := range []struct{ args, stdout, stderr string }{
		{"-i ../css/app.css -cwd web", banner + ".text-brand {\n  color: var(--color-brand);\n}\n" + theme, chosen + "go4wind: 2 files, 1 candidates\n"},
		{"-i ../css/app.css -cwd web -m", banner + ".text-brand{color:var(--color-brand)}:root,:host{--color-brand:red}", chosen},
		{"-i ../css/app.css -cwd web --minify --optimize", banner + ".text-brand{color:var(--color-brand)}:root,:host{--color-brand:red}", chosen},
		{"-i ../css/app.css -cwd web -optimize", banner + ".text-brand {\n  color: var(--color-brand);\n}\n\n:root, :host {\n  --color-brand: red;\n}\n", chosen},
		{"-i css/app.css -candidates names.txt", banner + ".grid {\n  display: grid;\n}\n", chosen + unused},
		{"-i css/app.css -tailwind 3", "", "go4wind: Tailwind 3\ngo4wind: tailwind.config.js:1:"},
		{"-o out.css", "", "go4wind: Tailwind 3, because there is tailwind.config.js\ngo4wind: tailwind.config.js:1:"},
		{"-i ../css/app.css -cwd web -content *.templ -no-autoprefixer", banner + ".text-brand {\n  color: var(--color-brand);\n}\n" + theme, chosen +
			"go4wind: warning: the content globs are not used, because Tailwind 4 needs @source in the input CSS for files that it does not find by itself\n" +
			"go4wind: warning: there is no autoprefixer to leave out, because only Tailwind 3 has one\n"},
		{"-i ../css/app.css -cwd web -c ../tailwind.config.js -silent", banner + ".text-brand {\n  color: var(--color-brand);\n}\n" + theme, ""},
		{"-i css/app.css -tailwind 5", "", "go4wind: Version must be 3 or 4, not 5\n"},
		{"-i css/missing.css", "", "go4wind: open css/missing.css: "},
	} {
		var stdout, stderr strings.Builder
		cmd := command(context.Background(), folder, strings.Fields(test.args)...)
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		if failed := err != nil; failed != (test.stdout == "") {
			t.Errorf("%s: %v", test.args, err)
		}
		if stdout.String() != test.stdout || !strings.HasPrefix(strings.ReplaceAll(stderr.String(), `\`, "/"), test.stderr) {
			t.Errorf("%s\ngot:  %s%s\nwant: %s%s", test.args, &stdout, &stderr, test.stdout, test.stderr)
		}
	}

	// Without a stylesheet, and into a file
	if out, err := command(context.Background(), folder, "-tailwind", "4", "-o", "out.css").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	css, err := os.ReadFile(filepath.Join(folder, "out.css"))
	if err != nil || !strings.Contains(string(css), "\n  .flex {\n") {
		t.Errorf("%v\n%s", err, css)
	}
}

// TestWatchTailwind4 watches a project in which app.css, which the command
// writes, is one of the files that Tailwind 4 scans.
func TestWatchTailwind4(t *testing.T) {
	w := newWatched(t)
	w.save("input.css", "@import 'tailwindcss/utilities'; @theme { --color-a: red; --color-b: blue; }")
	w.save("a.templ", "text-a")

	w.start("-i", "input.css")
	css := func(name, color string) string {
		return banner + ".text-" + name + " {\n  color: var(--color-" + name + ");\n}\n:root, :host {\n  --color-" + name + ": " + color + ";\n}\n"
	}
	w.want("go4wind: Tailwind 4, because input.css has @theme", "")
	w.want("go4wind: 2 files, 1 candidates: wrote app.css in TIME", css("a", "red"))
	w.save("a.templ", "text-a text")
	w.want("go4wind: a.templ: app.css is up to date (TIME)", css("a", "red"))
	// The variable goes with the class, although app.css still has it at first
	w.save("a.templ", "text-b")
	w.want("go4wind: a.templ: wrote app.css in TIME", "")
	w.want("go4wind: 3 files, 2 candidates: wrote app.css in TIME", css("b", "blue"))
	w.save("a.templ", "text-b text")
	w.want("go4wind: a.templ: app.css is up to date (TIME)", css("b", "blue"))

	// Another version is news, another reason for the same one is not
	w.save("input.css", "@import 'tailwindcss/theme' theme(reference); @import 'tailwindcss/utilities';")
	w.want("go4wind: input.css: wrote app.css in TIME", banner)
	w.save("input.css", "@tailwind base; @layer base { a { color: red } }")
	w.want("go4wind: Tailwind 3, because input.css has @tailwind base", "")
	w.want("go4wind: warning: The `content` option in your Tailwind CSS configuration is missing or empty. Configure your content sources or your generated CSS will be missing styles.", "")
	w.want("go4wind: input.css: wrote app.css in TIME", "")
	w.stop()
}
