package scanner_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// The tests in this file are about what a single scan of a folder does not
// show. Most are tests of Tailwind's own scanner (crates/oxide/tests/scanner.rs).

func Example() {
	folder, err := os.MkdirTemp("", "")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(folder)
	page := `<a class="flex md:hover:text-brand">not-a-class</a>`
	if err := os.WriteFile(filepath.Join(folder, "index.html"), []byte(page), 0o644); err != nil {
		panic(err)
	}

	c, err := tailwind4.Compile(`
		@theme { --color-brand: oklch(60% 0.2 250); --breakpoint-md: 48rem; }
		@tailwind utilities;
	`, tailwind4.Options{Base: folder})
	if err != nil {
		panic(err)
	}
	s, err := scanner.New(scanner.Sources(c, folder))
	if err != nil {
		panic(err)
	}
	names := s.Scan()
	fmt.Println(names)
	css, err := c.Build(names)
	if err != nil {
		panic(err)
	}
	fmt.Print(css)
	// Output:
	// [class flex md:hover:text-brand not-a-class]
	// /*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */
	// :root, :host {
	//   --color-brand: oklch(60% 0.2 250);
	// }
	// .flex {
	//   display: flex;
	// }
	// @media (width >= 48rem) {
	//   @media (hover: hover) {
	//     .md\:hover\:text-brand:hover {
	//       color: var(--color-brand);
	//     }
	//   }
	// }
}

// open returns a Scanner for the `@source` rules of a stylesheet in a folder.
func open(t *testing.T, folder, rules string) *scanner.Scanner {
	t.Helper()
	c, err := tailwind4.Compile(`@import "tailwindcss" source(none);`+rules, tailwind4.Options{Base: folder})
	must(t, err)
	s, err := scanner.New(scanner.Sources(c, folder))
	must(t, err)
	return s
}

func expect(t *testing.T, s *scanner.Scanner, names string) {
	t.Helper()
	if got, want := s.Scan(), strings.Fields(names); !slices.Equal(got, want) {
		t.Errorf("found the wrong names\n%s", difference(got, want))
	}
}

func expectFiles(t *testing.T, s *scanner.Scanner, folder, files string) {
	t.Helper()
	folder, err := filepath.EvalSymlinks(folder)
	must(t, err)
	var got []string
	for _, file := range s.Files() {
		file, err := filepath.Rel(folder, file)
		must(t, err)
		got = append(got, filepath.ToSlash(file))
	}
	if want := strings.Fields(files); !slices.Equal(got, want) {
		t.Errorf("found the wrong files\n%s", difference(got, want))
	}
}

func TestSources(t *testing.T) {
	source := func(base, pattern string, negated bool) tailwind4.Source {
		return tailwind4.Source{Base: base, Pattern: pattern, Negated: negated}
	}
	for css, want := range map[string][]tailwind4.Source{
		`@tailwind utilities;`:                             {source("/project", "**/*", false)},
		`@tailwind utilities; @source not "./a.html";`:     {source("/project", "**/*", false), source("/css", "./a.html", true)},
		`@tailwind utilities source("../src");`:            {source("/css", "../src", false)},
		`@tailwind utilities source(none);`:                nil,
		`@tailwind utilities source(none); @source "../a"`: {source("/css", "../a", false)},
	} {
		c, err := tailwind4.Compile(css, tailwind4.Options{Base: "/css"})
		must(t, err)
		if got := scanner.Sources(c, "/project"); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", css, got, want)
		}
	}
}

func TestLaterScans(t *testing.T) {
	folder := t.TempDir()
	write(t, folder, "a/index.html", "a-1")
	write(t, folder, "b/index.html", "b-1")
	s := open(t, folder, `@source "./a"; @source "./b/**/*.html"; @source not "./b/no.html";`)
	expect(t, s, "a-1 b-1")
	expectFiles(t, s, folder, "a/index.html b/index.html")

	// New files, in new folders too
	write(t, folder, "a/new.html", "a-2")
	write(t, folder, "b/c/d/new.html", "b-2")
	write(t, folder, "b/no.html", "b-3")
	expect(t, s, "a-1 a-2 b-1 b-2")
	expectFiles(t, s, folder, "a/index.html a/new.html b/c/d/new.html b/index.html")

	// A new ignore file, which is not about what a pattern names
	write(t, folder, ".gitignore", "new.html")
	expect(t, s, "a-1 a-2 b-1 b-2")
	expectFiles(t, s, folder, "a/index.html b/c/d/new.html b/index.html")

	// What was found before stays when a file changes or is gone
	write(t, folder, "a/index.html", "a-1-changed")
	must(t, os.RemoveAll(filepath.Join(folder, "b")))
	expect(t, s, "a-1 a-1-changed a-2 b-1 b-2")
	expectFiles(t, s, folder, "a/index.html")

	// A file with the same time and size is not read again
	file := filepath.Join(folder, "a", "index.html")
	info, err := os.Stat(file)
	must(t, err)
	write(t, folder, "a/index.html", "a-1-CHANGED")
	must(t, os.Chtimes(file, time.Time{}, info.ModTime()))
	expect(t, s, "a-1 a-1-changed a-2 b-1 b-2")
}

func TestRelativeFolders(t *testing.T) {
	folder := t.TempDir()
	write(t, folder, "a/a.html", "a")
	write(t, folder, "b/b.html", "b")
	write(t, folder, "c/c.html", "c")
	t.Chdir(folder)
	s, err := scanner.New([]tailwind4.Source{{Base: "a", Pattern: "**/*"}, {Base: "a", Pattern: "../b/*"}, {Pattern: "c"}})
	must(t, err)
	expect(t, s, "a b c")
	expectFiles(t, s, folder, "a/a.html b/b.html c/c.html")
}

// TestRepositories makes a folder a git repository, or one above it. The
// ignore files above the repository do not count then.
func TestRepositories(t *testing.T) {
	folder := t.TempDir()
	for _, name := range []string{"home", "home/project", "home/project/apps", "home/project/apps/web"} {
		file := "ignored-in-" + filepath.Base(name)
		write(t, folder, name+"/.gitignore", file+".html")
		write(t, folder, "home/project/apps/web/"+file+".html", file)
	}
	write(t, folder, "home/project/apps/web/index.html", "index")
	write(t, folder, "home/project/apps/admin/index.html", "admin")
	write(t, folder, "home/project/apps/dashboard/index.html", "dashboard")
	web := filepath.Join(folder, "home", "project", "apps", "web")
	for _, test := range []struct{ repository, names string }{
		{"", "admin dashboard index"},
		{"home", "admin dashboard index"},
		{"home/project", "admin dashboard ignored-in-home index"},
		{"home/project/apps", "admin dashboard ignored-in-home ignored-in-project index"},
		{"home/project/apps/web", "admin dashboard ignored-in-apps ignored-in-home ignored-in-project index"},
	} {
		git := filepath.Join(folder, test.repository, ".git")
		if test.repository != "" {
			must(t, os.Mkdir(git, 0o755))
		}
		expect(t, open(t, web, `@source "."; @source "../admin"; @source "../dashboard/*.html";`), test.names)
		must(t, os.RemoveAll(git))
	}
}

// TestFind: the function that is given reads the ignore files, each of
// them once. It hears of those that could be in the folders above too.
func TestFind(t *testing.T) {
	folder, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	for _, name := range []string{
		".git/info/exclude", ".gitignore", "app/a.html", "app/b.html",
		"app/c/.gitignore", "app/c/c.html", "app/c/d.html", "app/lib/.gitignore", "app/lib/e.html",
	} {
		write(t, folder, name, "")
	}
	rules := map[string]string{
		".git/info/exclude": "a.html", ".ignore": "b.html", "app/c/.gitignore": "c.html",
		".gitignore": "lib/", "app/lib/.gitignore": "e.html", // but all of lib is a source
	}
	var read []string
	app := filepath.Join(folder, "app")
	found, err := scanner.Find([]tailwind4.Source{
		{Base: app, Pattern: "**/*"}, {Base: app, Pattern: "./lib"},
	}, func(name string) ([]byte, error) {
		rest, ok := strings.CutPrefix(filepath.ToSlash(name), filepath.ToSlash(folder)+"/")
		if !ok {
			return nil, os.ErrNotExist
		}
		read = append(read, rest)
		return []byte(rules[rest]), nil
	})
	must(t, err)
	if want := []string{
		filepath.Join(app, "c", "d.html"), filepath.Join(app, "lib", ".gitignore"), filepath.Join(app, "lib", "e.html"),
	}; !slices.Equal(found.Files, want) {
		t.Errorf("found the wrong files\n%s", difference(found.Files, want))
	}
	folders := slices.Sorted(found.Folders())
	if want := []string{app, filepath.Join(app, "c"), filepath.Join(app, "lib")}; !slices.Equal(folders, want) {
		t.Errorf("went through other folders\n%s", difference(folders, want))
	}
	slices.Sort(read)
	if want := []string{
		".git/info/exclude", ".gitignore", ".ignore", "app/.gitignore", "app/c/.gitignore", "app/lib/.gitignore",
	}; !slices.Equal(read, want) {
		t.Errorf("read %q, want %q", read, want)
	}
}

// TestFoldersToSkip: this module in a vendor folder and what the go command keeps
// can be in the folder of a project, and are found only when a source names them.
func TestFoldersToSkip(t *testing.T) {
	folder := t.TempDir()
	t.Setenv("GOMODCACHE", filepath.Join(folder, "go", "pkg", "mod"))
	t.Setenv("GOCACHE", filepath.Join(folder, "go-build"))
	for name, text := range map[string]string{
		"page.html":                       "page",
		"vendor/example.com/ui/button.go": "button",
		"vendor/github.com/gav4you/go4wind/go4wind/go4wind.go":         "own-1",
		"app/vendor/github.com/gav4you/go4wind/go4windjs/go4windjs.go": "own-2",
		"go/pkg/mod/example.com/ui@v1.0.0/card.go":                     "card",
		"go-build/00/00-d": "compiled",
	} {
		write(t, folder, name, text)
	}
	for rules, want := range map[string]string{
		`@source ".";`:         "button page",
		`@source "./**/*.go";`: "button",
		`@source "./vendor";`:  "button",
		`@source "./vendor/github.com/gav4you/go4wind";`:             "own-1",
		`@source "./app/vendor/github.com/gav4you/go4wind/**/*.go";`: "own-2",
		`@source "./go/pkg/mod/example.com/ui@v1.0.0";`:              "card",
		`@source "./go-build/*/*-d";`:                                "compiled",
	} {
		t.Log(rules)
		expect(t, open(t, folder, rules), want)
	}
}

// TestPrograms: compiled programs without an ending in their name don't count.
func TestPrograms(t *testing.T) {
	folder := t.TempDir()
	for name, text := range map[string]string{
		"page.html": "page",
		"run":       "#!/bin/sh\nscript",
		"linux":     "\x7fELF\x02\x01\x01 elf",
		"mac":       "\xcf\xfa\xed\xfe\x07\x00 mach-o",
		"mac-both":  "\xca\xfe\xba\xbe\x00\x00 universal",
	} {
		write(t, folder, name, text)
	}
	expect(t, open(t, folder, `@source ".";`), "page script")
}

// TestDatabases: the files that SQLite keeps beside a database don't count either.
func TestDatabases(t *testing.T) {
	folder := t.TempDir()
	for _, name := range strings.Fields(`app.db app.db-journal app.db-shm app.db-wal data/a.sqlite data/a.sqlite-wal
		data/b.sqlite3 data/b.sqlite3-journal`) {
		write(t, folder, name, "data")
	}
	write(t, folder, "db-journal", "journal")
	write(t, folder, "page.html", "page")
	for _, rules := range []string{`@source ".";`, `@source "./**/*";`} {
		s := open(t, folder, rules)
		expect(t, s, "journal page")
		expectFiles(t, s, folder, "db-journal page.html")
	}
}

func TestLinks(t *testing.T) {
	link := func(target, name string) {
		t.Helper()
		must(t, os.MkdirAll(filepath.Dir(name), 0o755))
		if err := os.Symlink(target, name); err != nil {
			t.Skip(err) // on Windows not everybody may make links
		}
	}

	t.Run("a library of pnpm", func(t *testing.T) {
		folder := t.TempDir()
		write(t, folder, ".gitignore", "node_modules\ndist")
		write(t, folder, "node_modules/.pnpm/@org+ui/dist/index.ts", "ui")
		link("../.pnpm/@org+ui", filepath.Join(folder, "node_modules/@org/ui"))
		for _, source := range []string{"./node_modules", "./node_modules/@org/ui", "./node_modules/@org/ui/dist/*.ts", "./node_modules/@org/*/dist/*.ts"} {
			expect(t, open(t, folder, `@source "`+source+`";`), "ui")
		}
	})

	t.Run("in a circle", func(t *testing.T) {
		folder := t.TempDir()
		write(t, folder, "b/index.html", "b")
		write(t, folder, "z/index.html", "z")
		link(filepath.Join(folder, "b"), filepath.Join(folder, "a"))
		link(filepath.Join(folder, "c"), filepath.Join(folder, "b/c"))
		link(folder, filepath.Join(folder, "b/root"))
		link(filepath.Join(folder, "a"), filepath.Join(folder, "c"))
		s := open(t, folder, `@source ".";`)
		expect(t, s, "b z")
		expectFiles(t, s, folder, "a/index.html b/index.html c/index.html z/index.html")

		// For a source in there, fewer links lead in a circle
		s = open(t, folder, `@source "."; @source "./b"; @source "./z";`)
		expect(t, s, "b z")
		expectFiles(t, s, folder, "a/index.html b/index.html b/root/b/index.html b/root/z/index.html c/index.html z/index.html")
	})

	t.Run("in the folder of another source", func(t *testing.T) {
		// The ignore files above the folder count, and not those above the link
		folder := t.TempDir()
		write(t, folder, ".gitignore", "*.html")
		write(t, folder, "a/.gitignore", "!*.html")
		write(t, folder, "a/b/index.html", "b")
		link("a/b", filepath.Join(folder, "link"))
		s := open(t, folder, `@source "."; @source "./link";`)
		expect(t, s, "b")
		expectFiles(t, s, folder, "a/b/index.html link/index.html")
	})

	t.Run("ignored", func(t *testing.T) {
		folder := t.TempDir()
		write(t, folder, "src/keep.html", "keep")
		write(t, folder, "folder/ignore.html", "ignore-1")
		write(t, folder, "file.html", "ignore-2")
		link("folder", filepath.Join(folder, "linked-folder"))
		link("file.html", filepath.Join(folder, "linked-file.html"))
		src := filepath.Join(folder, "src")
		expect(t, open(t, src, `@source "../**/*"; @source not "../folder"; @source not "../linked-folder";
			@source not "../file.html"; @source not "../linked-file.html";`), "keep")
		expect(t, open(t, src, `@source "../**/*"; @source not "../folder/**/*.html"; @source not "../linked-folder/**/*.html";
			@source not "../*file.html";`), "keep")
		// Tailwind goes by the path of the link too
		expect(t, open(t, src, `@source "../**/*"; @source not "../folder"; @source not "../file.html";`), "ignore-1 ignore-2 keep")
	})

	t.Run("to a device", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("they are not in a folder")
		}
		folder := t.TempDir()
		write(t, folder, "a.html", "a")
		link("/dev/null", filepath.Join(folder, "b.html"))
		s := open(t, folder, `@source ".";`)
		expect(t, s, "a")
		expectFiles(t, s, folder, "a.html")
	})
}

func TestInvalidPatterns(t *testing.T) {
	for pattern, want := range map[string]string{
		"./{a":     "a `{` without a `}`",
		"./a}":     "a `}` without a `{`",
		"./[z-a]":  "the range `z-a`",
		"./src/{a": "a `{` without a `}`",
		`./a\`:     "a `\\` at the end",
	} {
		if filepath.Separator == '\\' && strings.Contains(pattern, `\`) {
			continue // it separates folders on Windows
		}
		_, err := scanner.New([]tailwind4.Source{{Pattern: "**/*"}, {Pattern: pattern, Negated: true}})
		if err == nil || !strings.HasSuffix(err.Error(), want) {
			t.Errorf("%s: error %v, want %s", pattern, err, want)
		}
	}
}

func TestOddFiles(t *testing.T) {
	folder := t.TempDir()
	// Bytes that are not valid UTF-8 are not in a name, and leave templates in
	// other languages and the rest of an ignore file unread
	write(t, folder, "a.html", "flex bg-[\x80] hover:bg-[\x80] bg-[é] grid")
	write(t, folder, "a.css", ".a { b: var(--c\x80); d: var(--e); }")
	write(t, folder, "a.vue", "<template lang=\"pug\">.p-1.p-2</template>\x80")
	write(t, folder, "a.rb", "pug_template <<~PUG\n.p-3.p-4\nPUG\n\x80")
	write(t, folder, "b/.gitignore", "1.html\n\x80\n2.html\n")
	write(t, folder, "b/1.html", "b-1")
	write(t, folder, "b/2.html", "b-2")
	// A folder with the name of a file
	write(t, folder, "b.png/c.html", "inside")
	s := open(t, folder, `@source "."; @source "./missing"; @source "./missing/*.html"; @source "./a.html/b";`)
	expect(t, s, "--e b-2 bg-[é] flex grid inside lang p-2 p-4 pug pug_template")
}
