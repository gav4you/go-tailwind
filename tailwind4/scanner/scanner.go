// Package scanner finds the class names in the files of a project, for package
// tailwind4. It is a port of the scanner of Tailwind CSS 4.3.5.
//
//	c, err := tailwind4.Compile(css, tailwind4.Options{Base: folder})
//	s, err := scanner.New(scanner.Sources(c, folder))
//	css, err = c.Build(s.Scan())
package scanner

import (
	"maps"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/tailwind4"
)

// Sources returns where to look for the class names of a stylesheet: in all of
// the folder of the project, unless the stylesheet says otherwise with
// `source(…)`, and in the places that its `@source` rules name.
func Sources(c *tailwind4.Compiler, folder string) []tailwind4.Source {
	var sources []tailwind4.Source
	if root := c.Root(); root == nil {
		sources = append(sources, tailwind4.Source{Base: folder, Pattern: "**/*"})
	} else if !root.None {
		sources = append(sources, tailwind4.Source{Base: root.Base, Pattern: root.Pattern})
	}
	return append(sources, c.Sources()...)
}

// Files returns the files that sources name, sorted. It fails when a pattern is
// not valid. Folders that do not exist have no files, and a source without a
// folder starts from the current one.
func Files(sources []tailwind4.Source) ([]string, error) {
	return FilesUsing(sources, jsmodule.FromDisk)
}

// FilesUsing is Files with a function that reads the ignore files, such as
// .gitignore. It is called once for each of them, so what it returned is what
// the files were found with, even if one is saved meanwhile. It is called too
// for those that are not there, but would count, in the folders above a source.
func FilesUsing(sources []tailwind4.Source, read func(name string) ([]byte, error)) ([]string, error) {
	w, err := newWalk(sources, once(read))
	if err != nil {
		return nil, err
	}
	return w.find(), nil
}

// Extract returns what looks like a class name or a CSS variable in a text,
// sorted. The extension is that of the file the text is from, without a dot. In
// a stylesheet only the CSS variables that var() reads count, and in a compiled
// program nothing does.
func Extract(text []byte, extension string) []string {
	found := names{}
	found.addText(text, extension)
	return slices.Sorted(maps.Keys(found))
}

// A Scanner finds the class names in the files of sources. It must not be used
// by more than one goroutine at a time.
type Scanner struct {
	walk  *walk
	files map[string]version
	names names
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
	return &Scanner{walk: w, names: names{}}, nil
}

// Files returns the files that the last Scan found, sorted.
func (s *Scanner) Files() []string { return slices.Sorted(maps.Keys(s.files)) }

// Scan returns what Extract finds in the files, sorted. It looks for new files
// each time, but reads the others again only when they have changed. Names that
// are no longer in a file stay, as in the npm package. Files that cannot be read
// are skipped.
func (s *Scanner) Scan() []string {
	paths := s.walk.find()
	versions := make([]version, len(paths))
	found := make([]names, min(runtime.GOMAXPROCS(0), len(paths)))

	var next atomic.Int64
	var workers sync.WaitGroup
	for i := range found {
		found[i] = names{}
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				n := int(next.Add(1)) - 1
				if n >= len(paths) {
					return
				}
				versions[n] = found[i].addFile(paths[n], s.files[paths[n]])
			}
		}()
	}
	workers.Wait()

	s.files = make(map[string]version, len(paths))
	for i, path := range paths {
		s.files[path] = versions[i]
	}
	for _, f := range found {
		maps.Copy(s.names, f)
	}
	return slices.Sorted(maps.Keys(s.names))
}

// addFile adds the names in a file, unless it is still the version that was
// read before. It returns the version of the file.
func (n names) addFile(path string, before version) version {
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
	n.addText(text, extension)
	return now
}

func (n names) addText(text []byte, extension string) {
	switch {
	case filekind.IsProgram(text):
	case extension == "css":
		n.addUsedVariables(text)
	default:
		n.addNames(preprocess(text, extension))
	}
}
