package tailwind

import (
	"hash/maphash"
	"slices"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/nameset"
)

// Content holds the class candidates of a set of content files, line by
// line, so that an edited file costs only its new lines. The candidates are
// always the set ExtractFiles collects from the same files.
type Content struct {
	ex    *Extractor
	mu    sync.Mutex
	files map[string][]*contentLine // the distinct lines of each file
	seed  maphash.Seed
	lines [64]contentLines
	names *nameset.Set
}

// contentLines are some of the lines, so that goroutines seldom wait for each
// other.
type contentLines struct {
	mu   sync.Mutex
	held map[lineKey]*contentLine
}

// lineKey is a line and the extractor for it (Extractor.extractor).
type lineKey struct{ extractor, text string }

type contentLine struct {
	key   lineKey
	files int      // how many files hold the line
	names []string // its candidates
}

// NewContent returns an empty Content for a config: its separator, its prefix
// and its functions for content.
func NewContent(cfg *Config) *Content {
	c := &Content{ex: NewExtractor(cfg), files: map[string][]*contentLine{}, seed: maphash.MakeSeed(), names: nameset.New()}
	for i := range c.lines {
		c.lines[i].held = map[lineKey]*contentLine{}
	}
	return c
}

// Set records the text of a file, in place of what it held before. An error
// comes from the config's functions for content, and changes nothing.
//
// Several goroutines can call Set at once, for different files, unless the
// config has functions for content.
func (c *Content) Set(file, text string) (err error) {
	defer catchBuildError(&err)
	var lines []*contentLine
	defer func() {
		// They are in the place of the last lines now. After a panic they are not.
		for _, l := range lines {
			c.release(l)
		}
	}()
	own := map[string]bool{}
	ext := extension(file)
	extract, key := c.ex.extractor(ext)
	for _, s := range strings.Split(c.ex.transform(ext, text), "\n") {
		s = jsTrim(s)
		if own[s] {
			continue
		}
		own[s] = true
		l, isNew := c.hold(lineKey{key, s})
		lines = append(lines, l)
		if isNew {
			l.names = eachOnce(extract(l.key.text))
			c.names.Add(l.names)
		}
	}
	c.mu.Lock()
	c.files[file], lines = lines, c.files[file]
	c.mu.Unlock()
	return nil
}

// Remove forgets a file.
func (c *Content) Remove(file string) {
	c.mu.Lock()
	lines := c.files[file]
	delete(c.files, file)
	c.mu.Unlock()
	for _, l := range lines {
		c.release(l)
	}
}

func (c *Content) part(key lineKey) *contentLines {
	return &c.lines[maphash.String(c.seed, key.text)%uint64(len(c.lines))]
}

// hold returns the line for one more file, and whether it is a new one, whose
// candidates the caller has to find.
func (c *Content) hold(key lineKey) (l *contentLine, isNew bool) {
	p := c.part(key)
	p.mu.Lock()
	defer p.mu.Unlock()
	if l = p.held[key]; l == nil {
		// The copy lets go of the rest of the file's text.
		l, isNew = &contentLine{key: lineKey{key.extractor, strings.Clone(key.text)}}, true
		p.held[l.key] = l
	}
	l.files++
	return l, isNew
}

func (c *Content) release(l *contentLine) {
	p := c.part(l.key)
	p.mu.Lock()
	l.files--
	gone := l.files == 0
	if gone {
		delete(p.held, l.key)
	}
	p.mu.Unlock()
	if gone {
		c.names.Remove(l.names)
	}
}

// Candidates returns the candidates of all files.
func (c *Content) Candidates() []string { return c.names.Names() }

// eachOnce returns the candidates that an extractor found, each once.
func eachOnce(found []string) []string {
	slices.Sort(found)
	return slices.DeleteFunc(slices.Compact(found), func(name string) bool { return name == "!*" })
}
