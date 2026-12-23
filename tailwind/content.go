package tailwind

import (
	"slices"
	"strings"
)

// Content holds the class candidates of a set of content files, line by
// line, so that an edited file costs only its new lines. The candidates are
// always the set ExtractFiles collects from the same files.
type Content struct {
	ex    *Extractor
	files map[string][]*contentLine // the distinct lines of each file
	lines map[lineKey]*contentLine
	cands map[string]*contentCand
}

// lineKey is a line and the extractor for it (Extractor.extractor).
type lineKey struct{ extractor, text string }

type contentLine struct {
	key   lineKey
	found []string // the candidates, until the line is first used
	cands []*contentCand
	files int // how many files hold the line
}

type contentCand struct {
	name  string
	lines int // how many lines hold the candidate
}

// NewContent returns an empty Content for a config: its separator, its prefix
// and its functions for content.
func NewContent(cfg *Config) *Content {
	return &Content{
		ex:    NewExtractor(cfg),
		files: map[string][]*contentLine{},
		lines: map[lineKey]*contentLine{},
		cands: map[string]*contentCand{},
	}
}

// Set records the text of a file, in place of what it held before. An error
// comes from the config's functions for content, and changes nothing.
func (c *Content) Set(file, text string) (err error) {
	defer catchBuildError(&err)
	var lines []*contentLine
	own := map[string]bool{}
	ext := extension(file)
	extract, key := c.ex.extractor(ext)
	for _, s := range strings.Split(c.ex.transform(ext, text), "\n") {
		s = jsTrim(s)
		if own[s] {
			continue
		}
		own[s] = true
		l := c.lines[lineKey{key, s}]
		if l == nil {
			// The copy lets go of the rest of the file's text.
			l = &contentLine{key: lineKey{key, strings.Clone(s)}, found: extract(s)}
		}
		lines = append(lines, l)
	}
	for _, l := range lines {
		c.use(l)
	}
	c.Remove(file)
	c.files[file] = lines
	return nil
}

// Remove forgets a file.
func (c *Content) Remove(file string) {
	for _, l := range c.files[file] {
		c.drop(l)
	}
	delete(c.files, file)
}

func (c *Content) use(l *contentLine) {
	l.files++
	if l.files > 1 {
		return
	}
	c.lines[l.key] = l
	slices.Sort(l.found)
	for _, name := range slices.Compact(l.found) {
		if name == "!*" {
			continue
		}
		cd := c.cands[name]
		if cd == nil {
			cd = &contentCand{name: name}
			c.cands[name] = cd
		}
		cd.lines++
		l.cands = append(l.cands, cd)
	}
	l.found = nil
}

func (c *Content) drop(l *contentLine) {
	l.files--
	if l.files > 0 {
		return
	}
	delete(c.lines, l.key)
	for _, cd := range l.cands {
		cd.lines--
		if cd.lines == 0 {
			delete(c.cands, cd.name)
		}
	}
}

// Candidates returns the candidates of all files, in no particular order.
func (c *Content) Candidates() []string {
	out := make([]string, 0, len(c.cands))
	for name := range c.cands {
		out = append(out, name)
	}
	return out
}
