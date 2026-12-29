package tailwind4

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
)

// SourceMap says which part of some CSS comes from which part of which
// stylesheet, for the developer tools of browsers.
type SourceMap struct {
	// Files are the stylesheets. The map names them by their Path, which can be
	// changed. Those that are built in have names such as "tailwindcss/theme.css".
	Files []File
	// Mappings are the places, as source maps have them.
	Mappings string

	css    *cssText
	text   *text     // the same
	places []mapping // in the order of the CSS
}

// mapping says where the CSS from a place on comes from.
type mapping struct {
	at           int // in the CSS
	file         int // in Files, or -1 if it comes from none
	line, column int // in the file
}

// SourceMap returns the source map of the CSS that Build returned last. Rules
// for class names come from the `@tailwind utilities` in Tailwind's own
// stylesheet, or from the `@utility` that makes them. The map is empty when
// [Options.From] was not set.
//
// Port of source-maps/source-map.ts.
func (c *Compiler) SourceMap() *SourceMap {
	// Build gives a stylesheet with nothing of Tailwind in it as it is
	css, tree := newCSSText(c.input, &File{}), c.ast
	place := func(n *node) *Place { return n.src }
	if c.features != 0 {
		p := printer{places: map[*node][2]int{}}
		p.print(c.tree)
		css, tree = newCSSText(p.String(), &File{}), c.tree
		place = func(n *node) *Place {
			at, ok := p.places[n]
			if !ok {
				return nil
			}
			return css.place(at[0], at[1])
		}
	}

	var files []File
	var places []mapping
	texts := map[*File]*text{}
	walk(&tree, func(n *node, _ *visit[*node]) nodeAction {
		to := place(n)
		if n.src == nil || to == nil {
			return nodeAction{}
		}
		from := texts[n.src.File]
		if from == nil {
			from = newText(n.src.File.Text)
			texts[n.src.File] = from
		}
		file := slices.IndexFunc(files, func(f File) bool { return f.Path == n.src.File.Path })
		if file < 0 {
			file = len(files)
			files = append(files, *n.src.File)
		}
		add := func(offset, at int) {
			line, column := from.find(offset)
			places = append(places, mapping{at, file, line, column})
		}

		// A source map only knows where something starts. When it has several lines
		// in the file, each of them belongs to the start of it in the CSS
		blank := true
		start := n.src.Start
		for i := start; i <= n.src.End; i++ {
			if i == n.src.End || from.code[i] == '\n' {
				if !blank {
					add(start, to.Start)
				}
				blank, start = true, i+1
			} else if !isJSSpace(rune(from.code[i])) {
				blank = false
			}
		}
		add(n.src.End, to.End)
		return nodeAction{}
	}, nil)

	slices.SortStableFunc(places, func(a, b mapping) int {
		return cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(a.line, b.line), cmp.Compare(a.column, b.column))
	})
	return newSourceMap(css, files, slices.Compact(places), false)
}

// Then returns the source map of the CSS that something has made of the CSS of m, such as
// minified CSS. starts has the places that are known in both, in the order of the new CSS:
// the byte where a rule starts in it, and the byte where that rule starts in the CSS of m.
//
// A part of the new CSS between two of these places comes from where the first does.
func (m *SourceMap) Then(css string, starts [][2]int) *SourceMap {
	after := newCSSText(css, &File{})
	places := make([]mapping, len(starts))
	for i, start := range starts {
		places[i] = m.closest(m.css.place(start[1], start[1]).Start)
		places[i].at = after.place(start[0], start[0]).Start
	}
	return newSourceMap(after, m.Files, places, true)
}

// closest finds the mapping for a place of the CSS as lightningcss does: it is the last
// one on the line that is not after the place. But where they all are, or none is, it is
// the first one on the line.
func (m *SourceMap) closest(at int) mapping {
	first := func(places []mapping, at int) int { // the first one from there on
		i, _ := slices.BinarySearchFunc(places, at, func(p mapping, at int) int { return cmp.Compare(p.at, at) })
		return i
	}
	line, _ := m.text.find(at)
	places := m.places[first(m.places, m.text.lines[line]):]
	if line+1 < len(m.text.lines) {
		places = places[:first(places, m.text.lines[line+1])]
	}
	if len(places) == 0 {
		return mapping{file: -1}
	}
	i := first(places, at+1)
	if i == 0 || i == len(places) && places[i-1].at < at {
		return places[0]
	}
	return places[i-1]
}

// newSourceMap returns the source map for these places, which are in the order of the CSS.
// The map has only the files that they are in. If it is short, it has no place that comes
// from the same one as the place before it on its line.
func newSourceMap(css *cssText, files []File, places []mapping, short bool) *SourceMap {
	m := &SourceMap{css: css, text: newText(css.string), places: places}
	numbers := make([]int, len(files)) // of the files in the map, from 1
	none := mapping{file: -1}
	before, beforeLine := none, 0
	var w mappingWriter
	for i := range places {
		p := &places[i]
		if p.file >= 0 {
			if numbers[p.file] == 0 {
				m.Files = append(m.Files, files[p.file])
				numbers[p.file] = len(m.Files)
			}
			p.file = numbers[p.file] - 1
		}
		toLine, toColumn := m.text.find(p.at)
		if toLine > beforeLine {
			before = none
		}
		isRepeated := p.file == before.file && p.line == before.line && p.column == before.column
		before, beforeLine = *p, toLine
		if !short || !isRepeated {
			w.add(toLine, toColumn, *p)
		}
	}
	m.Mappings = w.String()
	return m
}

// mappingWriter writes the mappings of a source map. Each number in them is the difference
// from the one that was written before.
type mappingWriter struct {
	strings.Builder
	line, column int
	last         mapping
}

func (w *mappingWriter) add(line, column int, from mapping) {
	if line > w.line {
		w.WriteString(strings.Repeat(";", line-w.line))
		w.line, w.column = line, 0
	} else if w.Len() > 0 && !strings.HasSuffix(w.String(), ";") {
		w.WriteByte(',')
	}
	writeVLQ(&w.Builder, column-w.column)
	w.column = column
	if from.file >= 0 {
		writeVLQ(&w.Builder, from.file-w.last.file)
		writeVLQ(&w.Builder, from.line-w.last.line)
		writeVLQ(&w.Builder, from.column-w.last.column)
		w.last = from
	}
}

// PlacesAt returns where parts of the CSS that Build returned last come from, for the
// bytes where they start. The place is nil for the rules of class names, for stylesheets
// that are built in, and when [Options.From] was not set.
func (c *Compiler) PlacesAt(starts []int) []*Place {
	places := make([]*Place, len(starts))
	if c.features == 0 { // see SourceMap
		css := newCSSText(c.input, c.file)
		for i, start := range starts {
			places[i] = css.place(start, start)
		}
		return places
	}
	p := printer{places: map[*node][2]int{}}
	p.print(c.tree)
	nodes := map[int]*node{}
	for n, at := range p.places {
		nodes[at[0]] = n
	}
	for i, start := range starts {
		if n := nodes[start]; n != nil && n.src != nil && n.src != c.ds.source && n.src.File.imported == nil {
			places[i] = n.src
		}
	}
	return places
}

// writeVLQ writes a number the way source maps have them: in Base64 digits of 5
// bits, the lowest first. The sixth bit says that there are more, and the lowest
// of all that the number is negative.
func writeVLQ(b *strings.Builder, n int) {
	const digits = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	v := n << 1
	if n < 0 {
		v = -n<<1 | 1
	}
	for ; v > 31; v >>= 5 {
		b.WriteByte(digits[v&31|32])
	}
	b.WriteByte(digits[v])
}

// MappedPlace is a place in a source map: what starts at Line and Column of the CSS comes from FromLine and
// FromColumn of the file with the number File. Lines and columns start at 0.
type MappedPlace struct{ Line, Column, File, FromLine, FromColumn int }

// Places returns the places that a source map knows. File is -1 where the CSS comes from none.
func (m *SourceMap) Places() []MappedPlace {
	places := make([]MappedPlace, len(m.places))
	for i, p := range m.places {
		line, column := m.text.find(p.at)
		places[i] = MappedPlace{line, column, p.file, p.line, p.column}
	}
	return places
}

// NewSourceMap makes a source map from places in the order of the CSS.
func NewSourceMap(files []File, places []MappedPlace) *SourceMap {
	var w mappingWriter
	for _, p := range places {
		w.add(p.Line, p.Column, mapping{file: p.File, line: p.FromLine, column: p.FromColumn})
	}
	return &SourceMap{Files: files, Mappings: w.String()}
}

// String returns the text of a ".map" file.
func (m *SourceMap) String() string {
	data := struct {
		Version  int      `json:"version"`
		Sources  []string `json:"sources"`
		Names    []string `json:"names"`
		Mappings string   `json:"mappings"`
		Contents []string `json:"sourcesContent,omitempty"`
	}{Version: 3, Sources: []string{}, Names: []string{}, Mappings: m.Mappings}
	for _, f := range m.Files {
		data.Sources = append(data.Sources, f.Path)
		data.Contents = append(data.Contents, f.Text)
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(data); err != nil {
		panic(err) // there are only strings and a number in it
	}
	text := strings.TrimSuffix(b.String(), "\n")
	if strings.Contains(text, `\u202`) {
		// Go escapes two kinds of line ends that JSON.stringify leaves as they are
		text = strings.NewReplacer(`\\`, `\\`, `\u2028`, "\u2028", `\u2029`, "\u2029").Replace(text)
	}
	return text
}
