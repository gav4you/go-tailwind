package go4wind

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/classcheck"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// This file says why a stylesheet has no classes. Mostly the build runs in another
// folder than the one where the patterns for its pages start.

// usesOwn reports whether one of the files has a class that is in the stylesheet all
// the same. It is one of the project's own then, or with Tailwind 3 a component of a
// plugin's.
func (b *Builder) usesOwn(css string, files []string) bool {
	classes := styled(css)
	if len(classes) == 0 {
		return false
	}
	var pages content = foundNames{scanner.NewContent()}
	if b.version == 3 {
		pages = tailwind.NewContent(b.cfg)
	}
	for _, file := range files {
		if !filekind.IsStylesheet(file) { // the input CSS is scanned as well
			text, _ := os.ReadFile(file)
			pages.Set(file, string(text))
		}
	}
	return slices.ContainsFunc(pages.Candidates(), func(name string) bool { return classes[name] })
}

// whyNone returns why a stylesheet that has a place for classes gets none from the
// files that were scanned, and what to do about it. misses is set when these are
// not the files that somebody meant.
func (b *Builder) whyNone(files []string) (why string, misses bool) {
	if b.version == 3 && !b.all {
		return b.noMatch(files)
	}
	isAuto := true
	if b.version == 4 {
		c := b.compiled()
		root := c.Root()
		isAuto = root == nil || len(b.o.Frontend) > 0
		var empty []string
		sources := slices.DeleteFunc(c.Sources(), func(s tailwind4.Source) bool { return s.Negated })
		for _, s := range sources {
			moved, _ := b.inGo.sources([]tailwind4.Source{s})
			if found, err := scanner.Files(moved); err == nil && len(found) == 0 {
				empty = append(empty, fmt.Sprintf("@source %q", s.Pattern))
			}
		}
		switch {
		case len(empty) > 0:
			return "no file matches " + enumerate(empty), true
		case !isAuto && root.None && len(sources) == 0:
			return "there is no @source next to source(none)", true
		case !isAuto && !root.None:
			return fmt.Sprintf("no file in source(%q) has one", root.Pattern), false
		case !isAuto:
			return "no file that @source names has one", false
		}
	}

	why = "no file in " + b.o.Dir + " has one"
	if page := b.ignoredPage(); page != "" {
		why = "git ignores the pages, such as " + page + ", and Tailwind leaves these files out. "
		if b.version == 3 {
			return why + "The option -content can name them, or Content in Go", true
		}
		name := path.Dir(page)
		if name == filepath.ToSlash(b.o.inputDir()) {
			name = page
		}
		if name = inFolder(b.o.inputDir(), name); !strings.HasPrefix(name, "../") {
			name = "./" + name
		}
		return why + fmt.Sprintf("This line in the input CSS adds them: @source %q;", name), true
	}
	if top := topFolder(b.o.Dir); top != b.o.Dir && b.pageFrom(top) != "" {
		return why + ". Tailwind looks in the folder where the build runs, so " + b.runIn(top), true
	}
	return why, false
}

// noMatch is whyNone for the content patterns of Tailwind 3.
func (b *Builder) noMatch(files []string) (why string, misses bool) {
	patterns := "the content patterns"
	if b.o.Content == nil && b.cfgPath != "" {
		patterns += " in " + b.cfgPath
	}
	switch {
	case len(b.cfg.Content) == 0:
		return "there are no content patterns", true
	case len(files) == 0:
	case len(files) == 1:
		return files[0] + ", the only file that matches " + patterns + ", has none", false
	default:
		return fmt.Sprintf("the %d files that match %s have none", len(files), patterns), false
	}
	why = patterns + " match no file"
	if dir := b.folderFor(b.cfg.Content); dir != "" {
		return why + ". They start in the folder where the build runs, so " + b.runIn(dir), true
	}
	if fixes := fixes(b.o.patterns(b.cfg.Content)); len(fixes) > 0 {
		return why + fixes[0].String(), true
	}
	var quoted []string
	for _, p := range b.cfg.Content {
		if !isNegated(p) {
			quoted = append(quoted, `"`+p+`"`)
		}
	}
	why += ": " + enumerate(quoted)
	for _, dir := range []string{b.o.Dir, topFolder(b.o.Dir)} {
		if page := b.pageFrom(dir); page != "" {
			return why + ". The pages are somewhere else, such as " + page, true
		}
	}
	return why, true
}

// runIn says how to run a build in the folder dir.
func (b *Builder) runIn(dir string) string {
	var args []string
	if b.cfgPath != "" && b.at == "" {
		args = append(args, "-c "+inFolder(dir, b.cfgPath))
	}
	if b.o.Input != "" {
		args = append(args, "-i "+inFolder(dir, b.o.Input))
	}
	how := "run it in " + dir
	if len(args) > 0 {
		how += " with " + strings.Join(args, " ")
	}
	return how + ". In Go, set Dir to that folder"
}

// inFolder returns a path as it is in the folder dir, with slashes.
func inFolder(dir, file string) string {
	if rel, err := filepath.Rel(dir, filepath.FromSlash(file)); err == nil {
		file = rel
	}
	return filepath.ToSlash(file)
}

// folderFor returns the folder of the project from which most of the content
// patterns find files, or "". It looks in those with the config and the input CSS
// and in the ones above, the nearest first.
func (b *Builder) folderFor(content []string) (best string) {
	folders := append(above(b.o.inputDir()), above(b.o.Dir)...)
	if b.cfgPath != "" {
		folders = append(above(filepath.Dir(b.cfgPath)), folders...)
	}
	leftOut := slices.DeleteFunc(slices.Clone(content), func(p string) bool { return !isNegated(p) })
	top, most, tried := topFolder(b.o.Dir), 0, map[string]bool{}
	for _, dir := range folders {
		if tried[dir] || !within(top, dir) {
			continue
		}
		tried[dir] = true
		n := 0
		for _, p := range content {
			if files, err := tailwind.GlobFiles(dir, append([]string{p}, leftOut...)); err == nil && len(files) > 0 {
				n++
			}
		}
		if n > most {
			best, most = dir, n
		}
	}
	return best
}

// topFolder returns the folder of the project that dir is in, going by go.mod and
// .git, or dir itself.
func topFolder(dir string) string {
	home, _ := os.UserHomeDir()
	for _, up := range above(dir) {
		if up == home { // it can have a .git for the settings
			break
		}
		for _, name := range []string{"go.mod", ".git"} {
			if _, err := os.Stat(filepath.Join(up, name)); err == nil {
				return up
			}
		}
	}
	return dir
}

// above returns a folder and those that it is in, the nearest first.
func above(dir string) []string {
	dirs := []string{dir}
	for up := filepath.Dir(dir); up != dir; up = filepath.Dir(up) {
		dirs, dir = append(dirs, up), up
	}
	return dirs
}

// ignoredPage returns a page that git ignores, or "".
func (b *Builder) ignoredPage() string {
	seen := map[string]bool{}
	for _, file := range notIgnored(b.o.Dir) {
		seen[file] = true
	}
	var others []string
	b.o.walk(func(file string, _ bool) {
		if name := filepath.ToSlash(file); !seen[name] {
			others = append(others, name)
		}
	})
	return b.firstPage(b.o.Dir, others)
}

// pageFrom returns a page that is in the folder dir and that git does not ignore,
// or "".
func (b *Builder) pageFrom(dir string) string { return b.firstPage(dir, notIgnored(dir)) }

// notIgnored returns the files in a folder that git does not ignore.
func notIgnored(dir string) []string {
	files, _ := scanner.Files([]tailwind4.Source{{Base: dir, Pattern: "**/*"}})
	for i, file := range files {
		files[i] = filepath.ToSlash(file)
	}
	return files
}

// firstPage returns the first of the files in the folder dir that is a page of the
// app with classes of Tailwind's, or "".
func (b *Builder) firstPage(dir string, files []string) string {
	c := &checker{}
	none := func(string) bool { return false }
	if b.version == 3 {
		c.Checker = classcheck.Tailwind3(b.cfg, b.shared().Context(), none)
	} else {
		c.Checker = classcheck.Tailwind4(b.compiled(), none)
	}
	dir = realSlashPath(dir)
	for _, file := range files {
		rel, ok := strings.CutPrefix(file, strings.TrimSuffix(dir, "/")+"/")
		if !ok || !filekind.IsCode(rel) || filekind.IsTest(rel) || spareRe.MatchString(rel) || mailRe.MatchString(rel) {
			continue
		}
		if _, ok := c.page(file); ok {
			return file
		}
	}
	return ""
}
