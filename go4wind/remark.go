package go4wind

import (
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/workers"
	"github.com/gav4you/go4wind/tailwind4"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// This file finds a file that is no page and that a large part of the stylesheet
// comes from. Tailwind 4 takes the class names in all text files of a project for
// ones that are in use, also those in a plugin, in a bundled script or in
// instructions for an AI assistant.

const (
	leastAdded = 20_000 // what such a file adds to the stylesheet at least, in bytes
	largePart  = 5      // and as a part of it: a fifth
	mostTried  = 5      // how many of the files are looked at by themselves
)

// remarks returns what is worth knowing about the stylesheet of Tailwind 4, and
// no mistake for certain. compile starts a new one.
func (c *checker) remarks(compile func() (*tailwind4.Compiler, error)) []string {
	m := c.missing
	if m.o.Input == "" || !m.isKnown() {
		return nil
	}
	// sizes returns the size of the stylesheet for some names, and with more
	sizes := func(some, more []string) (small, large int) {
		if compiled, err := compile(); err == nil {
			css, _ := compiled.Build(some)
			all, _ := compiled.Build(more)
			small, large = len(css), len(all)
		}
		return small, large
	}
	isLarge := func(part, all int) bool { return part >= leastAdded && part*largePart >= all }

	// Without the pages the others add no less than with them. This takes less
	// time to find out, and in most projects it is little.
	named := m.named()
	isPage := func(file string, text []byte) bool { return named[file] || m.isPage(file, text) }
	others := namesIn(m.scanned, func(file string, text []byte) bool { return !isPage(file, text) })
	if len(others) == 0 {
		return nil
	}
	if theme, all := sizes(nil, together(others)); all-theme < leastAdded {
		return nil
	}
	pages := together(namesIn(m.scanned, isPage))
	base, all := sizes(pages, together(others))
	if !isLarge(all-base, all) {
		return nil
	}

	// Which of them is it? There can be copies.
	inPages, classes := map[string]bool{}, map[*fileNames]int{}
	for _, name := range pages {
		inPages[name] = true
	}
	for _, f := range others {
		for _, name := range f.names {
			if !inPages[name] && c.Has(name) {
				classes[f]++
			}
		}
	}
	slices.SortStableFunc(others, func(a, b *fileNames) int { return classes[b] - classes[a] })
	var files, rules []string
	var rest []*fileNames
	for i, f := range others {
		if i < mostTried {
			if _, with := sizes(pages, f.names); isLarge(with-base, all) {
				files = append(files, display(f.file))
				rules = append(rules, `@source not "`+m.sourcePath(f.file)+`";`)
				continue
			}
		}
		rest = append(rest, f)
	}
	_, without := sizes(pages, together(rest))
	if len(files) == 0 || !isLarge(all-without, all) {
		return nil
	}
	return []string{fmt.Sprintf("%d of the %d KB of CSS are only for class names in %s. If your app does not use them, add this at the end of %s: %s",
		(all-without+500)/1000, (all+500)/1000, strings.Join(files, " and "), display(m.o.Input), strings.Join(rules, " "))}
}

// isPage reports whether the app is likely to use the classes in a file that is
// scanned. It is not for documents, data, tests, plugins, and the scripts that a
// program wrote.
func (m *missing) isPage(file string, text []byte) bool {
	if filekind.IsStylesheet(file) || strings.Contains(file, "/node_modules/") {
		return true
	}
	return !filekind.IsDocument(file) && !m.isTest(file) && !m.inputs[file] && !(filekind.IsScript(path.Ext(file)) && filekind.Skip(file, text))
}

// named returns the files that an @source rule names, and not only a folder or a
// pattern for them.
func (m *missing) named() map[string]bool {
	out := map[string]bool{}
	for _, s := range m.sources {
		if !s.Negated {
			out[realSlashPath(filepath.Join(s.Base, filepath.FromSlash(s.Pattern)))] = true
		}
	}
	return out
}

// fileNames has the names that the scanner finds in a file.
type fileNames struct {
	file  string
	names []string
}

// together returns the names in files, each once.
func together(files []*fileNames) []string {
	all := map[string]bool{}
	for _, f := range files {
		for _, name := range f.names {
			all[name] = true
		}
	}
	return slices.Collect(maps.Keys(all))
}

// namesIn reads files, several at a time, and finds the names in those that use
// says yes to.
func namesIn(files []string, use func(file string, text []byte) bool) []*fileNames {
	found := make([]*fileNames, len(files))
	workers.Each(len(files), func(i int) {
		if text, err := os.ReadFile(files[i]); err == nil && use(files[i], text) {
			guard(func() error {
				found[i] = &fileNames{files[i], scanner.Extract(text, extension(files[i]))}
				return nil
			})
		}
	})
	return slices.DeleteFunc(found, func(f *fileNames) bool { return f == nil })
}

// sourcePath returns how an @source rule in the input CSS names a file.
func (m *missing) sourcePath(file string) string {
	name := file
	if rel, err := filepath.Rel(filepath.FromSlash(realSlashPath(filepath.Dir(m.o.Input))), filepath.FromSlash(file)); err == nil {
		if name = filepath.ToSlash(rel); !strings.HasPrefix(name, "../") {
			name = "./" + name
		}
	}
	return patternRe.ReplaceAllString(name, "*")
}

// patternRe finds what is not itself in a pattern of @source, or in a string.
var patternRe = lazyregexp.New(`[][*?{}\\"]+`)
