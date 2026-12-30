package go4wind

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
)

// TestEmptyInput: an empty stylesheet stays empty, with a warning.
func TestEmptyInput(t *testing.T) {
	p := newProject(t, map[string]string{"page.html": "p-1"})
	for _, tt := range []struct {
		version int
		css     string
		isEmpty bool
	}{
		{3, "", true}, {3, "\n \n", true}, {3, "a { top: 0 }", false}, {3, "@tailwind utilities;", false},
		{4, "", true}, {4, "\n \n", true}, {4, "a { top: 0 }", false}, {4, "@import 'tailwindcss';", false},
	} {
		p.write("app.css", tt.css)
		res, err := Build(Options{Dir: p.dir, Input: p.path("app.css"), Version: tt.version})
		if err != nil {
			t.Fatal(err)
		}
		warned := slices.ContainsFunc(res.Warnings, func(w string) bool { return strings.Contains(w, "app.css is empty, so the stylesheet is too.") })
		if warned != tt.isEmpty || tt.isEmpty != (strings.TrimSpace(res.CSS) == "") {
			t.Errorf("Tailwind %d, %q: warnings %q, CSS %q", tt.version, tt.css, res.Warnings, res.CSS)
		}
	}
}

// TestNoClasses: a build that finds no classes says why, and so does Check. Where
// they say what to do, the stylesheet has classes once that is done.
func TestNoClasses(t *testing.T) {
	t.Parallel()
	const (
		page   = `<p class="flex p-4 mt-2 w-[32rem]"></p>`
		for3   = "@tailwind components; @tailwind utilities; @layer components { .btn { color: red } }"
		for4   = "@import 'tailwindcss'; .btn { color: red }"
		starts = "They start in the folder where the build runs, so run it in "
		looks  = " has one. Tailwind looks in the folder where the build runs, so run it in "
		inGo   = ". In Go, set Dir to that folder"
		ignore = "git ignores the pages, such as "
	)
	content := func(list string) string { return "module.exports = { content: [" + list + "] }" }
	run := regexp.MustCompile(`run it in (\S+?)(?: with(?: -c (\S+))?(?: -i (\S+))?)?\. In Go`)
	add := regexp.MustCompile(`adds them: (@source .*)$`)
	for name, tt := range map[string]struct {
		files map[string]string
		o     Options // with paths from the project's folder
		why   string  // "" for no warning
		check string  // "" for the same, or "none"
		other string  // another warning
	}{
		// Tailwind 3
		"the config's folder": {
			files: map[string]string{"go.mod": "module a", "web/tailwind.config.js": content(`'./web/views/*.html'`), "web/input.css": for3, "web/views/a.html": page},
			o:     Options{Dir: "web", Input: "web/input.css"},
			why:   "the content patterns in DIR/web/tailwind.config.js match no file. " + starts + "DIR with -c web/tailwind.config.js -i web/input.css" + inGo,
		},
		"no go.mod": {
			files: map[string]string{"web/tailwind.config.js": content(`'./web/views/*.html'`), "web/input.css": for3, "web/views/a.html": page},
			o:     Options{Dir: "web", Input: "web/input.css"},
			why:   `the content patterns in DIR/web/tailwind.config.js match no file: "./web/views/*.html". The pages are somewhere else, such as DIR/web/views/a.html`,
		},
		"a folder below": {
			files: map[string]string{".git/HEAD": "", "tailwind.config.js": content(`'./views/*.html'`), "app/web/css/input.css": for3, "app/web/views/a.html": page},
			o:     Options{Input: "app/web/css/input.css"},
			why:   "the content patterns in DIR/tailwind.config.js match no file. " + starts + "DIR/app/web with -c ../../tailwind.config.js -i css/input.css" + inGo,
		},
		"a config that the stylesheet names": {
			files: map[string]string{"go.mod": "module a", "web/a.config.js": content(`'./web/*.html'`), "web/input.css": "@config './a.config.js'; " + for3, "web/a.html": page},
			o:     Options{Dir: "web", Input: "web/input.css"},
			why:   "the content patterns in DIR/web/a.config.js match no file. " + starts + "DIR with -i web/input.css" + inGo,
		},
		"no input": {
			files: map[string]string{"go.mod": "module a", "web/tailwind.config.js": content(`'./web/*.html'`), "web/a.html": page},
			o:     Options{Dir: "web"},
			why:   "the content patterns in DIR/web/tailwind.config.js match no file. " + starts + "DIR with -c web/tailwind.config.js" + inGo,
		},
		"patterns in the options": {
			files: map[string]string{"go.mod": "module a", "web/a.html": page},
			o:     Options{Dir: "web", Content: []string{"./web/*.html"}},
			why:   "the content patterns match no file. " + starts + "DIR" + inGo,
		},
		"patterns in the options and in the config": {
			files: map[string]string{"go.mod": "module a", "web/tailwind.config.js": content(`'./web/*.html'`), "web/a.html": page},
			o:     Options{Dir: "web", Content: []string{"./web/*.htm"}},
			why:   `the content patterns match no file: "./web/*.htm". The pages are somewhere else, such as DIR/web/a.html`,
		},
		"a config as a Go value": {
			files: map[string]string{"go.mod": "module a", "web/a.html": page},
			o:     Options{Dir: "web", Config: tailwind.NewObj("content", []any{"./web/*.html"})},
			why:   "the content patterns match no file. " + starts + "DIR" + inGo,
		},
		"a config in another folder": {
			files: map[string]string{"go.mod": "module a", "a/tailwind.config.js": content(`'./views/*.html'`), "b/input.css": for3, "a/views/a.html": page, "b/views/a.html": page},
			o:     Options{ConfigPath: "a/tailwind.config.js", Input: "b/input.css"},
			why:   "the content patterns in DIR/a/tailwind.config.js match no file. " + starts + "DIR/a with -c tailwind.config.js -i ../b/input.css" + inGo,
		},
		"an input in another folder": {
			files: map[string]string{"go.mod": "module a", "a/b/a.txt": "", "c/d/input.css": for3, "a/views/a.html": page, "c/views/a.html": page},
			o:     Options{Dir: "a/b", Content: []string{"./views/*.html"}, Input: "c/d/input.css"},
			why:   "the content patterns match no file. " + starts + "DIR/c with -i d/input.css" + inGo,
		},
		"a folder above that has neither": {
			files: map[string]string{"go.mod": "module a", "a/b/a.txt": "", "c/d/input.css": for3, "a/views/a.html": page},
			o:     Options{Dir: "a/b", Content: []string{"./views/*.html"}, Input: "c/d/input.css"},
			why:   "the content patterns match no file. " + starts + "DIR/a with -i ../c/d/input.css" + inGo,
		},
		"a config of another project": {
			files: map[string]string{"app/go.mod": "module a", "app/web/a.txt": "", "b/tailwind.config.js": content(`'./views/*.html'`), "b/views/a.html": page},
			o:     Options{Dir: "app/web", ConfigPath: "b/tailwind.config.js"},
			why:   `the content patterns in DIR/b/tailwind.config.js match no file: "./views/*.html"`,
		},
		"most patterns": {
			files: map[string]string{"go.mod": "module a", "a/b/tailwind.config.js": content(`'./x/*.html', './y/*.html'`), "a/x/a.html": page, "x/a.html": page, "y/a.html": page},
			o:     Options{Dir: "a/b"},
			why:   "the content patterns in DIR/a/b/tailwind.config.js match no file. " + starts + "DIR with -c a/b/tailwind.config.js" + inGo,
		},
		"the nearest": {
			files: map[string]string{"go.mod": "module a", "a/b/tailwind.config.js": content(`'./x/*.html', './y/*.html'`), "a/x/a.html": page, "x/a.html": page},
			o:     Options{Dir: "a/b"},
			why:   "the content patterns in DIR/a/b/tailwind.config.js match no file. " + starts + "DIR/a with -c b/tailwind.config.js" + inGo,
		},
		"a pattern that leaves files out": {
			files: map[string]string{"go.mod": "module a", "a/b/tailwind.config.js": content(`'./x/*.html', '!./x/a.html'`), "a/x/a.html": page, "x/a.html": page, "x/b.html": page},
			o:     Options{Dir: "a/b"},
			why:   "the content patterns in DIR/a/b/tailwind.config.js match no file. " + starts + "DIR with -c a/b/tailwind.config.js" + inGo,
		},
		"a slip": {
			files: map[string]string{"tailwind.config.js": content(`'./views/*.{html, templ}'`), "views/a.templ": page},
			why:   `the content patterns in DIR/tailwind.config.js match no file; write "./views/*.{html,templ}" in place of "./views/*.{html, templ}"`,
		},
		"a slip with one name": {
			files: map[string]string{"input.css": for3, "views/a.templ": page},
			o:     Options{Version: 3, Input: "input.css", Content: []string{"./views/*.{templ}"}},
			why:   `the content patterns match no file; write "./views/*.templ" in place of "./views/*.{templ}"`,
		},
		"pages somewhere else": {
			files: map[string]string{"tailwind.config.js": content(`'./templates/*.html', '!./dist/**', './*.html'`), "views/a.templ": page},
			why:   `the content patterns in DIR/tailwind.config.js match no file: "./templates/*.html" and "./*.html". The pages are somewhere else, such as DIR/views/a.templ`,
		},
		"pages near and far": {
			files: map[string]string{"go.mod": "module a", "web/tailwind.config.js": content(`'./none/*.html'`), "a.html": page, "web/views/b.html": page},
			o:     Options{Dir: "web"},
			why:   `the content patterns in DIR/web/tailwind.config.js match no file: "./none/*.html". The pages are somewhere else, such as DIR/web/views/b.html`,
		},
		"pages in another folder of the project": {
			files: map[string]string{"go.mod": "module a", "assets/tailwind.config.js": content(`'./src/*.html'`), "views/a.templ": page},
			o:     Options{Dir: "assets"},
			why:   `the content patterns in DIR/assets/tailwind.config.js match no file: "./src/*.html". The pages are somewhere else, such as DIR/views/a.templ`,
		},
		"no pages": {
			files: map[string]string{"tailwind.config.js": content(`'./views/*.html'`), "a_test.go": `const page = "` + page + `"`, "examples/a.html": page, "views/mail.templ": page, "README.md": page,
				"bootstrap.html": `<p class="card p-4 row mt-2 col gap-1 body"></p>`},
			why: `the content patterns in DIR/tailwind.config.js match no file: "./views/*.html"`,
		},
		"one file without classes": {
			files: map[string]string{"tailwind.config.js": content(`'./*.html'`), "a.html": "<p>"},
			why:   "DIR/a.html, the only file that matches the content patterns in DIR/tailwind.config.js, has none",
			check: "none",
		},
		"files without classes": {
			files: map[string]string{"tailwind.config.js": content(`'./*.html'`), "a.html": "<p>", "b.html": "<b>"},
			why:   "the 2 files that match the content patterns in DIR/tailwind.config.js have none",
			check: "none",
		},
		"files with other classes": {
			files: map[string]string{"tailwind.config.js": content(`'./*.html'`), "a.html": "<p>", "b.html": `<p class="nothing">`},
			why:   "the 2 files that match the content patterns in DIR/tailwind.config.js have none",
			check: "none",
		},
		"only a class of the project's own": {
			files: map[string]string{"tailwind.config.js": content(`'./*.html'`), "input.css": for3, "a.html": `<p class="btn">`},
			o:     Options{Input: "input.css"},
			check: "none",
		},
		"an own class with a capital letter": { // Tailwind 4 would not find it
			files: map[string]string{"tailwind.config.js": content(`'./*.html'`), "input.css": strings.Replace(for3, "btn", "Btn", 1), "a.html": `<p class="Btn">`},
			o:     Options{Input: "input.css"},
			check: "none",
		},
		"an own class that only the stylesheet has": {
			files: map[string]string{"tailwind.config.js": content(`'./*.{html,css}'`), "input.css": for3, "a.html": "<p>"},
			o:     Options{Input: "input.css"},
			why:   "the 2 files that match the content patterns in DIR/tailwind.config.js have none",
			check: "none",
		},
		"only a class of a plugin's": {
			files: map[string]string{"tailwind.config.js": "module.exports = { content: ['./*.html'], plugins: [require('daisyui')] }", "a.html": `<p class="btn">`},
			check: "none",
		},
		"no patterns": {
			files: map[string]string{"tailwind.config.js": content(""), "a.html": page},
			check: "there are no content patterns",
			other: noContent,
		},
		"only text in the config": {
			files: map[string]string{"tailwind.config.js": content("{ raw: 'nothing' }"), "a.html": page},
			check: "there are no content patterns",
		},
		"no place for classes": {
			files: map[string]string{"tailwind.config.js": content(`'./none/*.html'`), "input.css": "@tailwind base;", "none.html": "<p>"},
			o:     Options{Input: "input.css"},
			check: `the content patterns in DIR/tailwind.config.js match no file: "./none/*.html"`,
		},
		"no config, and git ignores the pages": {
			files: map[string]string{".git/HEAD": "", ".gitignore": "views/", "views/a.html": page},
			o:     Options{Version: 3},
			why:   ignore + "DIR/views/a.html, and Tailwind leaves these files out. The option -content can name them, or Content in Go",
		},

		// Tailwind 4
		"the stylesheet's folder": {
			files: map[string]string{"go.mod": "module a", "web/css/input.css": for4, "views/a.templ": page},
			o:     Options{Dir: "web", Input: "web/css/input.css"},
			why:   "no file in DIR/web" + looks + "DIR with -i web/css/input.css" + inGo,
		},
		"a repository": {
			files: map[string]string{".git/HEAD": "", "web/input.css": for4, "views/a.templ": page},
			o:     Options{Dir: "web", Input: "web/input.css"},
			why:   "no file in DIR/web" + looks + "DIR with -i web/input.css" + inGo,
		},
		"no input for Tailwind 4": {
			files: map[string]string{"go.mod": "module a", "web/a.txt": "", "views/a.templ": page},
			o:     Options{Dir: "web", Version: 4},
			why:   "no file in DIR/web" + looks + "DIR" + inGo,
		},
		"neither a module nor a repository": {
			files: map[string]string{"web/input.css": for4, "views/a.templ": page},
			o:     Options{Dir: "web", Input: "web/input.css"},
			why:   "no file in DIR/web has one",
		},
		"the project has no pages": {
			files: map[string]string{"go.mod": "module a", "web/input.css": for4, "docs/a.html": page, "a.css": page},
			o:     Options{Dir: "web", Input: "web/input.css"},
			why:   "no file in DIR/web has one",
		},
		"the stylesheet leaves the pages out": {
			files: map[string]string{"go.mod": "module a", "input.css": for4 + "@source not './views';", "views/a.html": page},
			o:     Options{Input: "input.css"},
			why:   "no file in DIR has one",
		},
		"git ignores a folder": {
			files: map[string]string{".git/HEAD": "", ".gitignore": "/app/views/", "css/input.css": for4, "app/views/a.html": page},
			o:     Options{Input: "css/input.css"},
			why:   ignore + `DIR/app/views/a.html, and Tailwind leaves these files out. This line in the input CSS adds them: @source "../app/views";`,
		},
		"git ignores the ending": {
			files: map[string]string{".git/HEAD": "", ".gitignore": "*.html", "input.css": for4, "a.html": page},
			o:     Options{Input: "input.css"},
			why:   ignore + `DIR/a.html, and Tailwind leaves these files out. This line in the input CSS adds them: @source "./a.html";`,
		},
		"@source names nothing": {
			files: map[string]string{"go.mod": "module a", "input.css": for4 + "@source './none'; @source not './views'; @source './*.none';", "views/a.html": page},
			o:     Options{Input: "input.css"},
			why:   `no file matches @source "./none" and @source "./*.none"`,
		},
		"one @source names nothing": {
			files: map[string]string{"go.mod": "module a", "input.css": "@import 'tailwindcss' source(none); @source './none'; @source './web';", "web/a.html": "<p>"},
			o:     Options{Input: "input.css"},
			why:   `no file matches @source "./none"`,
		},
		"@source names files without classes": {
			files: map[string]string{"go.mod": "module a", "input.css": "@import 'tailwindcss' source(none); @source './web';", "web/a.html": "<p>", "views/a.html": page},
			o:     Options{Input: "input.css"},
			why:   "no file that @source names has one",
			check: "none",
		},
		"source() has files without classes": {
			files: map[string]string{"go.mod": "module a", "input.css": "@import 'tailwindcss' source('./web');", "web/a.html": "<p>", "views/a.html": page},
			o:     Options{Input: "input.css"},
			why:   `no file in source("./web") has one`,
			check: "none",
		},
		"source(none)": { // on purpose, but then there is nothing to check
			files: map[string]string{"go.mod": "module a", "input.css": "@import 'tailwindcss' source(none);", "views/a.html": page},
			o:     Options{Input: "input.css"},
			check: "there is no @source next to source(none)",
		},
		"a front end": {
			files: map[string]string{"go.mod": "module a", "web/package.json": "{}", "web/input.css": "@import 'tailwindcss' source(none);", "web/a.html": "<p>"},
			o:     Options{Input: "web/input.css", Frontend: []string{"web"}},
			why:   "no file in DIR has one",
			check: "none",
		},
		"only the project's own": {
			files: map[string]string{"go.mod": "module a", "web/input.css": for4, "web/a.html": `<p class="btn">`, "views/a.html": page},
			o:     Options{Dir: "web", Input: "web/input.css"},
			check: "none",
		},
		"an own class that no page has": {
			files: map[string]string{"input.css": for4, "a.html": `<p class="btn-none">`},
			o:     Options{Input: "input.css"},
			why:   "no file in DIR has one",
			check: "none",
		},
		"only the theme": {
			files: map[string]string{"input.css": "@import 'tailwindcss/theme'; a { color: red }", "a.html": page},
			o:     Options{Input: "input.css"},
			check: "none",
		},
		"@source inline": {
			files: map[string]string{"input.css": for4 + "@source inline('flex');", "a.html": "<p>"},
			o:     Options{Input: "input.css"},
			check: "none",
		},
		"the options have the classes": {
			files: map[string]string{"input.css": for4, "a.html": page},
			o:     Options{Input: "input.css", Candidates: []string{"nothing"}},
			check: "none",
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProject(t, tt.files)
			o := tt.o
			o.Dir = p.path(o.Dir)
			for _, file := range []*string{&o.Input, &o.ConfigPath} {
				if *file != "" {
					*file = p.path(*file)
				}
			}
			for i, name := range o.Frontend {
				o.Frontend[i] = p.path(name)
			}
			inTest := func(text string) string {
				return strings.ReplaceAll(filepath.ToSlash(text), filepath.ToSlash(p.dir), "DIR")
			}
			why := func(o Options) string {
				t.Helper()
				res, err := Build(o)
				if err != nil {
					t.Fatal(err)
				}
				why := ""
				for _, w := range res.Warnings {
					if text, ok := strings.CutPrefix(w, "the stylesheet has no classes, because "); ok {
						why = inTest(text)
					} else if w != tt.other {
						t.Errorf("it warns %q", w)
					}
				}
				return why
			}
			got := why(o)
			if got != tt.why {
				t.Errorf("the build says\n%q, want\n%q", got, tt.why)
			}
			want := tt.check
			switch want {
			case "":
				want = tt.why
			case "none":
				want = ""
			}
			if want != "" {
				want = "go4wind: no classes to check, because " + want
			}
			said := ""
			if _, err := Check(o, CheckOptions{}); err != nil {
				said = inTest(err.Error())
			}
			if said != want {
				t.Errorf("Check says\n%q, want\n%q", said, want)
			}

			// What it says to do
			if m := run.FindStringSubmatch(got); m != nil {
				o.Dir = filepath.Join(p.dir, strings.TrimPrefix(m[1], "DIR"))
				if m[2] != "" {
					o.ConfigPath = filepath.Join(o.Dir, m[2])
				}
				if m[3] != "" {
					o.Input = filepath.Join(o.Dir, m[3])
				} else if o.Input != "" {
					t.Errorf("it does not name %s", o.Input)
				}
			} else if m := add.FindStringSubmatch(got); m != nil {
				css := maps.Clone(tt.files)[tt.o.Input]
				p.write(tt.o.Input, css+"\n"+m[1])
			} else {
				return
			}
			if got := why(o); got != "" {
				t.Errorf("it still says %q", got)
			}
			if res, err := Check(o, CheckOptions{}); err != nil || res.Classes == 0 {
				t.Errorf("Check then finds %d classes, %v", res.Classes, err)
			}
		})
	}
}

// TestNoClassesFolders: the home folder is no project, even if it has a .git for the
// settings in it, and links lead to one.
func TestNoClassesFolders(t *testing.T) {
	p := newProject(t, map[string]string{
		"home/.git/HEAD": "", "home/app/web/input.css": "@import 'tailwindcss';", "home/app/a.html": `<p class="flex p-4 mt-2 gap-1"></p>`,
		"home/mod/go.mod": "module a", "home/mod/web/input.css": "@import 'tailwindcss';", "home/mod/a.html": `<p class="flex p-4 mt-2 gap-1"></p>`,
	})
	t.Setenv("HOME", p.path("home"))
	t.Setenv("USERPROFILE", p.path("home"))
	check := func(dir, folder string) {
		t.Helper()
		res, err := Build(Options{Dir: p.path(dir), Input: p.path(dir + "/input.css")})
		want := "the stylesheet has no classes, because no file in " + p.path(dir) + " has one"
		if folder != "" {
			want += ". Tailwind looks in the folder where the build runs, so run it in " + p.path(folder) + " with -i web/input.css. In Go, set Dir to that folder"
		}
		if err != nil || len(res.Warnings) != 1 || res.Warnings[0] != want {
			t.Errorf("%v, %q, want %q", err, res.Warnings, want)
		}
	}
	check("home/app/web", "")
	check("home/mod/web", "home/mod")
	if err := os.Symlink(p.path("home/mod"), p.path("link")); err != nil {
		t.Skip(err)
	}
	check("link/web", "link")
	p.write("home/mod/web/input.css", "@import 'tailwindcss'; @source not './views';")
	p.write("home/mod/web/views/b.html", `<p class="flex p-4 mt-2 gap-1"></p>`) // git does not ignore it
	check("link/web", "link")
}

// TestNoClassesGone: a file that is gone doesn't count, also before Watch searches again.
func TestNoClassesGone(t *testing.T) {
	p := newProject(t, map[string]string{
		"tailwind.config.js": "module.exports = { content: ['./*.html'] }", "input.css": "@tailwind utilities;", "a.html": "?", "b.html": "?",
	})
	w := calmWatch{watcher: watcher{b: NewBuilder(Options{Dir: p.dir, Input: p.path("input.css")})}}
	patterns := " the content patterns in " + p.path("tailwind.config.js")
	for i, why := range []string{
		"the 2 files that match" + patterns + " have none",
		filepath.ToSlash(p.path("a.html")) + ", the only file that matches" + patterns + ", has none",
	} {
		if i > 0 {
			os.Remove(p.path("b.html"))
			p.write("input.css", "@tailwind utilities;\n")
		}
		if e, want := w.untilCalm(), "the stylesheet has no classes, because "+why; e.Err != nil || len(e.Warnings) != 1 || e.Warnings[0] != want {
			t.Errorf("%v, %q, want %q", e.Err, e.Warnings, want)
		}
	}
}

// TestNoClassesAgain: a Builder says what is right for the files as they are now.
func TestNoClassesAgain(t *testing.T) {
	p := newProject(t, map[string]string{
		"go.mod": "module a", "a.html": `<p class="flex p-4 mt-2 gap-1"></p>`,
		"web/tailwind.config.js": "module.exports = { content: ['./*.html'] }", "web/input.css": "@tailwind utilities;",
	})
	b := NewBuilder(Options{Dir: p.path("web"), Input: p.path("web/input.css")})
	why := func() string {
		t.Helper()
		res, err := b.Build()
		if err != nil {
			t.Fatal(err)
		}
		_, why, _ := strings.Cut(strings.Join(res.Warnings, "\n"), "the stylesheet has no classes, because ")
		return why
	}
	check := func(args string) {
		t.Helper()
		if got, want := why(), "run it in "+p.dir+" with "+args+". In Go,"; !strings.Contains(got, want) {
			t.Errorf("%q, want %q", got, want)
		}
		p.write("web/b.html", "flex")
		if got := why(); got != "" {
			t.Errorf("with a class: %q", got)
		}
		os.Remove(p.path("web/b.html"))
	}
	check("-c web/tailwind.config.js -i web/input.css")
	p.write("web/input.css", "@import 'tailwindcss';")
	check("-i web/input.css")
	p.write("web/input.css", "@tailwind utilities;")
	check("-c web/tailwind.config.js -i web/input.css")
	p.write("web/tailwind.config.js", "module.exports = { content: ['./*.html'], safelist: ['flex'] }")
	if got := why(); got != "" {
		t.Errorf("with a class in the config: %q", got)
	}
}
