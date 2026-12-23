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
	lines map[string]*contentLine
	cands map[string]*contentCand
}

type contentLine struct {
	text  string
	found []string // the candidates, until the line is first used
	cands []*contentCand
	files int // how many files hold the line
}

type contentCand struct {
	name  string
	lines int // how many lines hold the candidate
}

// NewContent returns an empty Content for a config's separator and prefix.
func NewContent(cfg *Config) *Content {
	return &Content{
		ex:    NewExtractor(cfg),
		files: map[string][]*contentLine{},
		lines: map[string]*contentLine{},
		cands: map[string]*contentCand{},
	}
}

// Set records the text of a file, in place of what it held before.
func (c *Content) Set(file, text string) {
	var lines []*contentLine
	own := map[string]bool{}
	for _, s := range strings.Split(transformContent(fileExt(file), text), "\n") {
		s = jsTrim(s)
		if own[s] {
			continue
		}
		own[s] = true
		l := c.lines[s]
		if l == nil {
			// The copy lets go of the rest of the file's text.
			l = &contentLine{text: strings.Clone(s), found: c.ex.ExtractLine(s)}
		}
		lines = append(lines, l)
	}
	for _, l := range lines {
		c.use(l)
	}
	c.Remove(file)
	c.files[file] = lines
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
	c.lines[l.text] = l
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
	delete(c.lines, l.text)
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
