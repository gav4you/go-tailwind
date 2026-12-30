// Package scanner finds the class names in the files of a project, for package
// tailwind4. It is a port of the scanner of Tailwind CSS 4.3.5.
//
//	c, err := tailwind4.Compile(css, tailwind4.Options{Base: folder})
//	s, err := scanner.New(scanner.Sources(c, folder))
//	css, err = c.Build(s.Scan())
package scanner

import (
	"cmp"
	"iter"
	"maps"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/workers"
	"github.com/gav4you/go4wind/tailwind4"
)

// Sources returns where to look for the class names of a stylesheet: in all of
// the folder of the project, unless the stylesheet says otherwise with
// `source(…)`, and in the places that its `@source` rules name.
func Sources(c *tailwind4.Compiler, folder string) []tailwind4.Source {
	return SourcesOf(c.Root(), c.Sources(), folder)
}

// SourcesOf is Sources for a stylesheet that is still being compiled, with what
// [tailwind4.Options.BeforeModules] was called with.
func SourcesOf(root *tailwind4.Root, rules []tailwind4.Source, folder string) []tailwind4.Source {
	var sources []tailwind4.Source
	if root == nil {
		sources = append(sources, tailwind4.Source{Base: folder, Pattern: "**/*"})
	} else if !root.None {
		sources = append(sources, tailwind4.Source{Base: root.Base, Pattern: root.Pattern})
	}
	return append(sources, rules...)
}

// Files returns the files that sources name, sorted. It fails when a pattern is
// not valid. Folders that do not exist have no files, and a source without a
// folder starts from the current one.
func Files(sources []tailwind4.Source) ([]string, error) {
	s, err := Find(sources, jsmodule.FromDisk)
	if err != nil {
		return nil, err
	}
	return s.Files, nil
}

// A Search is what sources name in the folders as they are at one time.
type Search struct {
	Files []string // sorted
	walk  *walk
}

// Find is Files with a function that reads the ignore files, such as .gitignore.
// It is called once for each of them, so what it returned is what the files were
// found with, even if one is saved meanwhile. It is called too for those that are
// not there, but would count, in the folders above those that are searched.
func Find(sources []tailwind4.Source, read func(name string) ([]byte, error)) (*Search, error) {
	w, err := newWalk(sources, once(read))
	if err != nil {
		return nil, err
	}
	return &Search{w.find(), w}, nil
}

// RealPath returns the path of one of the files without links.
func (s *Search) RealPath(file string) string { return cmp.Or(s.walk.links[file], file) }

// Folders returns the folders that the search went through, in no order.
func (s *Search) Folders() iter.Seq[string] { return maps.Keys(s.walk.folders) }

// Globs say where new files can come to the others, sorted by folder. They are for
// programs that watch files: not everything that they match is one of them.
func (s *Search) Globs() []Glob { return s.walk.globs() }

// Missing returns the folders and files that sources name and that are not there, sorted. They
// have no Globs, as in the npm package.
func (s *Search) Missing() []string { return s.walk.missing() }

// Extract returns what looks like a class name or a CSS variable in a text,
// sorted. The extension is that of the file the text is from, without a dot. In
// a stylesheet only the CSS variables that var() reads count, and in a compiled
// program nothing does.
func Extract(text []byte, extension string) []string {
	found := map[string]bool{}
	for name := range names(text, extension, usedVariables) {
		found[name] = true
	}
	return slices.Sorted(maps.Keys(found))
}

// A Scanner finds the class names in the files of sources. It must not be used
// by more than one goroutine at a time.
type Scanner struct {
	walk    *walk
	files   map[string]version
	content *Content
	names   map[string]bool // with those that no file has any more
}

// A version tells whether a file has changed.
type version struct {
	time time.Time
	size int64
}

// New returns a Scanner for the files that Files finds for sources. It fails when
// a pattern is not valid.
func New(sources []tailwind4.Source) (*Scanner, error) {
	w, err := newWalk(sources, jsmodule.FromDisk)
	if err != nil {
		return nil, err
	}
	return &Scanner{walk: w, content: NewContent(), names: map[string]bool{}}, nil
}

// Files returns the files that the last Scan found, sorted.
func (s *Scanner) Files() []string { return slices.Sorted(maps.Keys(s.files)) }

// Scan returns what a Content has for the files, sorted. It looks for new files
// each time, but reads the others again only when they have changed. Names that
// are no longer in a file stay, as in the npm package. Files that cannot be read
// are skipped.
func (s *Scanner) Scan() []string {
	paths := s.walk.find()
	versions := make([]version, len(paths))
	workers.Each(len(paths), func(i int) { versions[i] = s.read(paths[i], s.files[paths[i]]) })

	s.files = make(map[string]version, len(paths))
	for i, path := range paths {
		s.files[path] = versions[i]
	}
	for _, name := range s.content.Names() {
		s.names[name] = true
	}
	return slices.Sorted(maps.Keys(s.names))
}

// read reads a file, unless it is still the version that was read before. It
// returns the version of the file.
func (s *Scanner) read(path string, before version) version {
	info, err := os.Stat(path)
	if err != nil {
		return version{}
	}
	now := version{info.ModTime(), info.Size()}
	if now == before {
		return now
	}
	text, err := jsmodule.FromDisk(path)
	if err != nil {
		return version{}
	}
	extension, _ := extensionOf(path)
	s.content.Set(path, text, extension)
	return now
}

// A Candidate is what looks like a class name, and the byte of the text where it starts.
type Candidate struct {
	Name string
	Pos  int
}

// Candidates returns what looks like a class name in a text, each time that it is there, in
// the order of the text. Unlike [Extract] it reads the text as it is, whatever language it is
// in, and it finds names such as `group-[]:flex` too, which only Tailwind 3 knows.
func Candidates(text string) (all []Candidate) {
	// Nothing can be between the brackets of a name in Tailwind 4
	in := strings.ReplaceAll(text, "-[]", "XYZ")
	var spans []span
	var m memo
	pos := 0
	for line := range strings.SplitAfterSeq(in, "\n") {
		spans = candidates(strings.TrimSuffix(line, "\n"), spans[:0], &m)
		for _, s := range spans {
			if name := text[pos+s.start : pos+s.end+1]; utf8.ValidString(name) {
				all = append(all, Candidate{name, pos + s.start})
			}
		}
		pos += len(line)
	}
	slices.SortStableFunc(all, func(a, b Candidate) int { return a.Pos - b.Pos })
	return all
}
