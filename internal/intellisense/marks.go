package intellisense

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/culori"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file has what an editor puts into a text by itself: a color next to a name, a line
// under the name of a file, and a remark above a list.

// Mark is a color in a document.
type Mark struct {
	Start, End int
	Color      culori.Color
}

// Marks returns the colors that the class names and the values of the theme in a document
// stand for.
func (s *System) Marks(d *Document) (marks []Mark) {
	seen := map[int]bool{}
	add := func(start, end int, c culori.Color) {
		if !seen[start] && !(c.HasAlpha && c.Alpha == 0) {
			seen[start] = true
			marks = append(marks, Mark{start, end, c})
		}
	}
	known := map[string]ClassColor{}
	for _, l := range d.Lists() {
		for _, w := range l.Words {
			color, ok := known[w.Text]
			if !ok {
				color, _ = s.Color(w.Text)
				known[w.Text] = color
			}
			if color.Keyword == "" && color.Color.Space != "" {
				add(w.Start, w.End, color.Color)
			}
		}
	}
	for _, r := range d.References() {
		if c, ok := s.themeColor(r); ok {
			add(r.Start, r.End, c)
		}
	}
	return marks
}

// Link is the name of a file in a document.
type Link struct {
	Start, End int
	File       string
}

var (
	fileRe = lazyregexp.New(`@(import|config|plugin|reference|source)(?:\s+not)?\s*("[^"]+"|'[^']+')`)
	// sourceOptionRe matches source("…") after an import.
	sourceOptionRe = lazyregexp.New(`@(?:import|reference|tailwind)\s[^;{]*?\bsource\(\s*("[^"]+"|'[^']+')`)
)

// Links returns the files and folders that the stylesheets in a document in a folder name.
// find returns the file of a package that a rule such as "plugin" names, or "". Those that an
// @import names are left to the server for CSS that editors have, but for what find knows.
func (s *System) Links(d *Document, folder string, find func(rule, name string) string) (links []Link) {
	for _, sheet := range d.Sheets() {
		add := func(start, end int, rule string) {
			name := sheet.Text[start+1 : end-1]
			if strings.ContainsAny(name, `*{}\`) || strings.Contains(name, "://") {
				return
			}
			file := ""
			if !strings.HasPrefix(name, ".") {
				file = find(rule, name)
			}
			switch {
			case file != "":
			case rule == "import":
				return
			case filepath.IsAbs(filepath.FromSlash(name)):
				file = filepath.FromSlash(name)
			case (rule == "plugin" || rule == "reference") && !strings.HasPrefix(name, "."):
				return
			default:
				file = filepath.Join(folder, filepath.FromSlash(name))
			}
			links = append(links, Link{start, end, file})
		}
		for _, m := range fileRe.FindAllStringSubmatchIndex(sheet.Text, -1) {
			rule := sheet.Text[m[2]:m[3]]
			if s.Version == 3 && rule != "config" {
				continue
			}
			add(m[4], m[5], rule)
		}
		if s.Version == 4 {
			for _, m := range sourceOptionRe.FindAllStringSubmatchIndex(sheet.Text, -1) {
				add(m[2], m[3], "source")
			}
		}
	}
	return links
}

// Remark is a line above a place in a document.
type Remark struct {
	Start, End int
	Text       string
}

var inlineRe = lazyregexp.New(`@source\s*inline\(\s*("[^"]+"|'[^']+')`)

// Remarks returns those above the lists of class names in a stylesheet for Tailwind 4 that
// are always in the CSS.
func (s *System) Remarks(d *Document) (remarks []Remark) {
	if s.Version != 4 {
		return nil
	}
	for _, sheet := range d.Sheets() {
		for _, m := range inlineRe.FindAllStringSubmatchIndex(sheet.Text, -1) {
			names := expanded(sheet.Text[m[2]+1 : m[3]-1])
			if len(names) < 2 {
				continue
			}
			remarks = append(remarks, Remark{m[2], m[3], "Stands for " + number(len(names)) + " classes"})
			size := 0
			for _, name := range names {
				size += roughSize(name)
			}
			if size >= 1e6 {
				remarks = append(remarks, Remark{m[2], m[3], "At least " + strconv.Itoa(size/1e6) + " MB of CSS, if all of them exist"})
			}
		}
	}
	return remarks
}

// roughSize is about how much CSS a class has at least: a rule, one more around it for each
// variant, and a declaration.
func roughSize(name string) int {
	size := len(name) + 8
	for i, variant := range strings.Split(name, ":") {
		size += (i+1)*4 + 9 + len(variant)
	}
	return size * 2
}

// number writes a number with a comma between the thousands.
func number(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
