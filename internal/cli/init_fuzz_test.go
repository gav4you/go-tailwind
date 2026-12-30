package cli

import (
	"cmp"
	"flag"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

// initFiles are the files that a project can have for FuzzInit, and the texts that they can
// have.
var initFiles = func() (all []initFile) {
	const (
		sheet3   = "@tailwind base;\n@tailwind components;\n@tailwind utilities;\n"
		sheet4   = "@import \"tailwindcss\";\n"
		script3  = `<script src="https://cdn.tailwindcss.com?plugins=forms"></script>`
		script4  = `<script src="https://cdn.jsdelivr.net/npm/@tailwindcss/browser@4"></script>`
		settings = "<script>\n  tailwind.config = { theme: { extend: { spacing: { card: '9px' } } } }\n</script>"
		styles   = "<style type=\"text/tailwindcss\">\n  .card { @apply underline; }\n</style>"
		postCSS  = "module.exports = {\n  plugins: {\n    %s: {},\n  },\n}\n"
		vite     = "import tailwindcss from '%s'\n\nexport default { plugins: [tailwindcss()] }\n"
		forAll   = `{"private": true, "workspaces": ["web", "ui"], "devDependencies": {"tailwindcss": "%s"}}`
		withVite = `{"name": "web", "devDependencies": {"%s": "^%d.1.0", "vite": "^8.0.0"}, "dependencies": {"ui": "*"}}`
	)
	add := func(file, class string, texts ...initText) { all = append(all, initFile{file, class, texts}) }
	sheets := []initText{{sheet3, 3}, {sheet4, 4}, {sheet4 + "@theme { --spacing-card: 9px; }\n", 4}, {".a { color: red }\n", 0}, {"@tailwind utilities;\n", 0}}
	pages := func(class string) []initText {
		page := `<p class="` + class + ` p-card">`
		return []initText{{page, 0}, {script3 + page, 3}, {script3 + settings + styles + page, 3}, {script4 + page, 4}, {script4 + styles + page, 4}}
	}
	configs := []initText{{"module.exports = { content: ['./**/*.{html,templ,go,tsx}'], theme: { extend: { spacing: { card: '9px' } } } }\n", 3}, {"module.exports = { content: [] }\n", 3}, {"module.exports = { content: ['./web/**/*.html', './web/**/*.tsx'] }\n", 3}}
	forPostCSS := []initText{{fmt.Sprintf(postCSS, "tailwindcss"), maybe3}, {fmt.Sprintf(postCSS, "'@tailwindcss/postcss'"), maybe4}, {fmt.Sprintf(postCSS, "'./go4wind.cjs'"), 0}, {"module.exports = { plugins: {} }\n", 0}}

	add("package.json", "", initText{"{}", 0}, initText{`{"devDependencies": {"tailwindcss": "^3.4.1"}}`, 3}, initText{`{"type": "module", "devDependencies": {"@tailwindcss/cli": "^4.1.0", "tailwindcss": "^4.1.0"}}`, 4},
		initText{fmt.Sprintf(forAll, "~3.4.0"), 3}, initText{fmt.Sprintf(forAll, "4"), 4})
	add("tailwind.config.js", "", configs...)
	add("css/app.css", "", sheets...)
	add("a.html", "flex", pages("flex")...)
	add("views/b.templ", "grid", initText{"package views\n\ntempl B() {\n\t<div class=\"grid\"></div>\n}\n", 0})
	add("main.go", "block", initText{"package main\n\nconst page = `<i class=\"block\"></i>`\n", 0})
	add(".gitignore", "", initText{"node_modules\nstatic/\n", 0})
	add("static/logo.svg", "", initText{"<svg/>", 0})
	add("postcss.config.js", "", forPostCSS...)
	add("web/package.json", "", initText{"{}", 0}, initText{fmt.Sprintf(withVite, "tailwindcss", 3), maybe3}, initText{fmt.Sprintf(withVite, "@tailwindcss/vite", 4), 4}, initText{`{"scripts": {"css": "tailwindcss -i src/app.css -o dist/app.css"}}`, 0})
	add("web/tailwind.config.js", "", configs...)
	add("web/vite.config.js", "", initText{fmt.Sprintf(vite, "@tailwindcss/vite"), 4}, initText{fmt.Sprintf(vite, "./go4wind.js"), 4}, initText{"export default {}\n", 0})
	add("web/postcss.config.js", "", forPostCSS...)
	add("web/src/app.css", "", sheets...)
	add("web/src/app.scss", "", initText{sheet3, 0}, initText{sheet4, 0})
	add("web/index.html", "table", pages("table")...)
	add("web/src/app.tsx", "inline-flex", initText{"export default () => <b className=\"inline-flex\"/>\n", 0})
	add("ui/package.json", "", initText{`{"name": "ui"}`, 0})
	add("ui/ui.css", "", sheets...)
	return all
}()

type initFile struct {
	name, class string // that it has in it
	texts       []initText
}

// initText is one of the texts of a file, and the version of Tailwind CSS that the project is
// for because of it, or 0.
type initText struct {
	text    string
	version int
}

const maybe3, maybe4 = -3, -4 // if something reads the file

var (
	printedRe = regexp.MustCompile(`(?m)^    (go4wind .*) -o (\S+)$`)
	changeRe  = regexp.MustCompile(`(?m)^    - (.*)\n    \+ (.*)$|^(?:Then change|And) this in (.*):$`)
)

// FuzzInit: whatever a project has, "go4wind init" changes none of its files, takes it for
// the version of Tailwind that its files are for, has nothing left to do the second time or
// after what it says was done, and prints commands that build a stylesheet for the pages.
func FuzzInit(f *testing.F) {
	projects := 100
	if flag.Lookup("test.fuzz").Value.String() != "" {
		projects = 500 // to begin with
	}
	for i := range projects {
		choices := make([]byte, 2+len(initFiles))
		rand.NewChaCha8([32]byte{byte(i), byte(i >> 8)}).Read(choices)
		f.Add(choices)
	}
	f.Fuzz(func(t *testing.T, choices []byte) {
		next := func(n int) int {
			if len(choices) == 0 {
				return 0
			}
			c := int(choices[0]) % n
			choices = choices[1:]
			return c
		}
		t.Chdir(t.TempDir())
		cwd := []string{".", ".", ".", "web"}[next(4)]
		project, classes, versions := map[string]string{}, map[string]string{}, map[int]bool{}
		isWorkspace, few := false, 2+next(4)
		for _, file := range initFiles {
			n := next(len(file.texts) * few)
			if n >= len(file.texts) {
				continue
			}
			text := file.texts[n]
			project[file.name] = text.text
			if file.class != "" {
				classes[file.name] = file.class
			}
			isWorkspace = isWorkspace || strings.Contains(text.text, `"workspaces"`)
			if cwd == "." || strings.HasPrefix(file.name, cwd+"/") {
				versions[text.version] = true
			} else if isWorkspace {
				versions[-max(text.version, -text.version)] = true
			}
		}
		write(t, project)
		if err := os.MkdirAll(cwd, 0o755); err != nil {
			t.Fatal(err)
		}
		fail := func(format string, args ...any) {
			t.Helper()
			var all strings.Builder
			for _, name := range slices.Sorted(maps.Keys(project)) {
				fmt.Fprintf(&all, "-- %s --\n%s\n", name, project[name])
			}
			t.Errorf("%s\n\nThe project, with -cwd %s:\n%s", fmt.Sprintf(format, args...), cwd, &all)
		}

		status, said, warned := initWith("-cwd", cwd)
		for name, text := range project {
			if now, err := os.ReadFile(name); err != nil || string(now) != text {
				fail("it changed %s", name)
			}
		}
		if strings.Contains(warned, "there are several setups") {
			return
		}
		version := 0
		if _, err := fmt.Sscanf(said, "go4wind: Tailwind %d,", &version); err != nil {
			fail("it doesn't say which version: status %d, %s%s", status, said, warned)
			return
		}
		isRight := versions[version] || versions[-version] || version == 4 && !versions[3]
		if !isRight || version == 4 && versions[3] && !versions[4] && !versions[maybe4] {
			fail("it says Tailwind %d, but the files are for %v:\n%s", version, slices.Collect(maps.Keys(versions)), said)
		}

		// If some files are for 3 and some for 4, nobody knows which are right
		isOne := !(versions[3] || versions[maybe3]) || !(versions[4] || versions[maybe4])
		if isOne && strings.Contains(project["web/vite.config.js"], "tailwindcss()") && strings.Contains(said, "web/postcss.config.js builds ") {
			fail("Vite runs its own plugin before those for PostCSS: %s", said)
		}

		status2, again, _ := initWith("-cwd", cwd)
		// A stylesheet that is new now counts as one of a front end the next time, when the
		// package.json of that is above both
		isTaken := strings.Contains(said, "input.css -o") && strings.Contains(again, "input.css with ")
		if i := strings.Index(said, "\n\n"); !isTaken && i >= 0 && !strings.Contains(again, said[i:]) || status2 != status || strings.Contains(again, ": created ") {
			fail("the second time: status %d, %s\nthe first time: status %d, %s", status2, again, status, said)
		}

		for _, m := range printedRe.FindAllStringSubmatch(said, -1) {
			if strings.Contains(m[1], "-plugin") || strings.Contains(m[1], "-loader") {
				continue
			}
			var css, errs strings.Builder
			if got := runBuild(go4wind.Options{}, append(strings.Fields(m[1])[1:], "-o", "-"), &css, &errs); got != status {
				fail("the command %s ends with status %d, and init with %d:\n%s%s", m[0], got, status, said, &errs)
			}
			if status == 0 {
				for name, class := range classes {
					if isIn(name, m[1]) && !regexp.MustCompile(`(?m)^\s*\.`+class+` \{`).MatchString(css.String()) {
						fail("with the command %s, the stylesheet has no %q of %s:\n%s%s%s", m[0], class, name, said, warned, &errs)
					}
				}
			}
		}

		// Now the front end gets its CSS from go4wind
		config := ""
		for _, m := range changeRe.FindAllStringSubmatch(said, -1) {
			if m[3] != "" {
				config = m[3]
				continue
			}
			text, err := os.ReadFile(config)
			if err != nil || !strings.Contains(string(text), m[1]) {
				fail("%s has no line %s:\n%s", config, m[1], said)
				return
			}
			if err := os.WriteFile(config, []byte(strings.Replace(string(text), m[1], m[2], 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if config != "" {
			_, done, _ := initWith("-cwd", cwd)
			builds := regexp.MustCompile(` builds (?:the stylesheet|\S+) with `).FindString(said)
			isDone := strings.Contains(done, builds) && strings.Contains(done, "so its CSS comes from go4wind already")
			tells := version == 4 || versions[3] // the plugin for PostCSS is for both
			isSame := strings.HasPrefix(done, fmt.Sprintf("go4wind: Tailwind %d,", version))
			if isOne && (!isDone || tells && !isSame) {
				fail("after what it says was done: %s\nbefore: %s", done, said)
			}
		}
	})
}

// isIn reports whether a command has to find the classes of a file.
func isIn(name, command string) bool {
	args := strings.Fields(command)
	folder, input, config, isFor3 := ".", "", "", false
	for i, arg := range args {
		switch arg {
		case "-cwd":
			folder = args[i+1]
		case "-i":
			input = args[i+1]
		case "-c":
			config, isFor3 = args[i+1], true
		}
	}
	if folder != "." {
		var isBelow bool
		if name, isBelow = strings.CutPrefix(name, folder+"/"); !isBelow {
			return false
		}
	}
	css, _ := os.ReadFile(filepath.Join(folder, input))
	isFor3 = isFor3 || strings.Contains(string(css), "@tailwind base") || input == ""
	switch {
	case input != "" && !strings.Contains(string(css), "@tailwind utilities") && !strings.Contains(string(css), "@import \"tailwindcss\""):
		return false
	case !isFor3:
		return true
	}
	text, err := os.ReadFile(filepath.Join(folder, cmp.Or(config, "tailwind.config.js")))
	switch {
	case err != nil, strings.Contains(string(text), "content: []"):
		return false
	case strings.Contains(string(text), "./web/"):
		return strings.HasPrefix(name, "web/")
	}
	return true
}

// write writes the files of a project into the working directory.
func write(t *testing.T, project map[string]string) {
	t.Helper()
	for name, text := range project {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
