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
	// changed. Those of Tailwind itself have names such as
	// "tailwindcss/theme.css".
	Files []File
	// Mappings are the places, as source maps have them.
	Mappings string
}

// SourceMap returns the source map of the CSS that Build returned last. Rules
// for class names come from the `@tailwind utilities` in Tailwind's own
// stylesheet, or from the `@utility` that makes them. The map is empty when
// [Options.From] was not set.
//
// Port of source-maps/source-map.ts.
func (c *Compiler) SourceMap() *SourceMap {
	// Build gives a stylesheet with nothing of Tailwind in it as it is
	css, tree := c.input, c.ast
	place := func(n *node) *Place { return n.src }
	if c.features != 0 {
		p := printer{places: map[*node][2]int{}}
		p.print(c.tree)
		css, tree = p.String(), c.tree
		printed := newCSSText(css, &File{})
		place = func(n *node) *Place {
			at, ok := p.places[n]
			if !ok {
				return nil
			}
			return printed.place(at[0], at[1])
		}
	}

	type mapping struct {
		line, column         int // in the CSS
		file                 string
		fromLine, fromColumn int // in the file
	}
	var mappings []mapping
	cssText := newText(css)
	texts := map[*File]*text{}
	files := map[string]File{}
	walk(&tree, func(n *node, _ *visit[*node]) nodeAction {
		to := place(n)
		if n.src == nil || to == nil {
			return nodeAction{}
		}
		file := n.src.File
		from := texts[file]
		if from == nil {
			from = newText(file.Text)
			texts[file], files[file.Path] = from, *file
		}
		add := func(offset, at int) {
			line, column := cssText.find(at)
			fromLine, fromColumn := from.find(offset)
			mappings = append(mappings, mapping{line, column, file.Path, fromLine, fromColumn})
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

	slices.SortStableFunc(mappings, func(a, b mapping) int {
		return cmp.Or(cmp.Compare(a.line, b.line), cmp.Compare(a.column, b.column),
			cmp.Compare(a.fromLine, b.fromLine), cmp.Compare(a.fromColumn, b.fromColumn))
	})

	// Each number is the difference from the one before
	m := &SourceMap{}
	var b strings.Builder
	var last mapping
	lastFile := 0
	for i, at := range mappings {
		if at.line > last.line {
			b.WriteString(strings.Repeat(";", at.line-last.line))
			last.column = 0
		} else if i > 0 {
			if at == last {
				continue
			}
			b.WriteByte(',')
		}
		file := slices.IndexFunc(m.Files, func(f File) bool { return f.Path == at.file })
		if file < 0 {
			file = len(m.Files)
			m.Files = append(m.Files, files[at.file])
		}
		writeVLQ(&b, at.column-last.column)
		writeVLQ(&b, file-lastFile)
		writeVLQ(&b, at.fromLine-last.fromLine)
		writeVLQ(&b, at.fromColumn-last.fromColumn)
		last, lastFile = at, file
	}
	m.Mappings = b.String()
	return m
}

// PlacesAt returns where parts of the CSS that Build returned last come from, for the
// bytes where they start. The place is nil for the rules of class names, for Tailwind's
// own stylesheets, and when [Options.From] was not set.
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
