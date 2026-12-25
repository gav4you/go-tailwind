package go4wind

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/gav4you/go4wind/internal/lightningcss"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file is for the warnings about CSS of a project that is not in the stylesheet,
// because it is not valid.

const lateImport = "browsers pass over this @import, because other rules come before it. Move it to the top of the input CSS"

// lineAndColumn is the end of a place, unless that is only a file.
var lineAndColumn = regexp.MustCompile(`:\d+:\d+$`)

// leftOut returns the warnings about CSS of the project that the minifier leaves out.
// places has a "file:line:column" or a file for each part, or "" for what is not from the
// project's CSS.
func leftOut(skipped []lightningcss.Skipped, places []string) (warnings []string) {
	type warning struct {
		text string
		more int // parts from the same place, or with the same message for the file
	}
	var all []*warning
	known := map[string]*warning{}
	for i, place := range places {
		if place == "" { // any text can have what looks like a class, such as `bg-[var(...)]`
			continue
		}
		s, why := skipped[i], "it is not valid CSS"
		if strings.HasPrefix(s.Text, "@") {
			why = "it is not valid there"
		} else if s.IsRule {
			why = "this selector is not valid"
		}
		message := "left out `" + oneLine(s.Text) + "`, because " + why
		if s.IsLateImport {
			message = lateImport
		}
		if len(s.Lost) > 0 {
			message += ", and with it the declarations before it: " + enumerate(s.Lost)
		}
		file := lineAndColumn.ReplaceAllString(place, "")
		w := known[file+message]
		if w == nil && file != place {
			w = known[place]
		}
		if w != nil {
			w.more++
		} else {
			w = &warning{text: place + ": " + message}
			all = append(all, w)
		}
		known[place], known[file+message] = w, w
	}
	for _, w := range all {
		if w.more > 0 {
			w.text += fmt.Sprintf(" (and %d more like it in this file)", w.more)
		}
		warnings = append(warnings, w.text)
	}
	return warnings
}

// starts returns where in the stylesheet these parts start.
func starts(skipped []lightningcss.Skipped) []int {
	at := make([]int, len(skipped))
	for i, s := range skipped {
		at[i] = s.Pos
	}
	return at
}

// oneLine returns a piece of CSS for a message.
func oneLine(css string) string {
	css = strings.Join(strings.Fields(css), " ")
	if len(css) > 200 {
		css = strings.ToValidUTF8(css[:200], "") + "…"
	}
	return css
}

// sheet is a stylesheet of a project, for Tailwind 4.
type sheet struct {
	path string // as in tailwind4.Stylesheet, or Options.Input
	css  string
	last struct{ pos, line, column int } // what place returned last
}

// place returns the "file:line:column" of a byte.
func (s *sheet) place(pos int) string {
	// Most come one after the other, so that each part is read once
	last := &s.last
	if last.line == 0 || pos < last.pos {
		last.pos, last.line, last.column = 0, 1, 1
	}
	for _, r := range s.css[last.pos:pos] {
		switch r {
		case '\n':
			last.line, last.column = last.line+1, 1
		case '\ufeff': // a byte order mark
		default:
			last.column += utf16.RuneLen(r)
		}
	}
	last.pos = pos
	return fmt.Sprintf("%s:%d:%d", absolute(s.path), last.line, last.column)
}

// absolute returns the path in the way that messages about Tailwind 3 have it.
func absolute(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// unclosed returns a warning for each `(` that takes the rest of its file along.
func (b *Builder) unclosed(c *tailwind4.Compiler) (warnings []string) {
	for _, u := range c.Unclosed() {
		for _, s := range b.sheets {
			if u.Path == s.path || u.Path == "" {
				message := s.place(u.Pos) + ": Missing closing ), so this rule and all that comes after it in the file are not in the stylesheet"
				if !slices.Contains(warnings, message) { // a file can be imported twice
					warnings = append(warnings, message)
				}
				break
			}
		}
	}
	return warnings
}

// places4 returns where in the project's CSS the parts of css come from that the minifier
// skips, for leftOut. The compiler for Tailwind 4 doesn't know that, so places4 looks for
// the same text. That is not there for what `@apply` brings, or for a selector that is put
// together from nested rules. Then the place is only the input CSS.
func (b *Builder) places4(e *tailwind4Engine, css string, skipped []lightningcss.Skipped) []string {
	places := make([]string, len(skipped))
	if len(b.sheets) == 0 {
		return places // the input is `@import "tailwindcss"`
	}
	o := newOrigins(b.sheets, e.prefix, css, skipped)
	var unknown []int
	known := map[string]int{}
	for i, from := range o.found {
		if from == nil {
			unknown = append(unknown, i)
			continue
		}
		places[i] = from.place()
		known[whatIsLost(skipped[i])]++
	}
	if len(unknown) == 0 {
		return places
	}
	// It is from a class name, unless the stylesheet has it without any
	without := e.withoutClasses(b.o.Minify)
	for _, i := range unknown {
		if lost := whatIsLost(skipped[i]); known[lost] < without[lost] {
			known[lost]++
			places[i] = absolute(b.o.Input)
		} else if from := o.utility(i); from != nil {
			places[i] = from.place()
		}
	}
	return places
}

// whatIsLost is a key for what the minifier skips.
func whatIsLost(s lightningcss.Skipped) string { return fmt.Sprintf("%q %q", s.Text, s.Lost) }

// withoutClasses counts what the minifier skips in the stylesheet without any class name.
func (e *tailwind4Engine) withoutClasses(minify bool) map[string]int {
	if e.plain == nil {
		e.plain = map[string]int{}
		c, err := e.compile()
		if err != nil {
			return e.plain
		}
		css, err := c.Build(nil)
		if err != nil {
			return e.plain
		}
		_, skipped, _ := lightningcss.Optimize(css, minify)
		for _, s := range skipped {
			e.plain[whatIsLost(s)]++
		}
	}
	return e.plain
}

// squeezed is CSS without white space and comments, which Tailwind writes in another way.
type squeezed struct {
	text   string
	at     []int // where each byte of text was
	starts []int // where in text a declaration or a rule can start
}

func squeeze(css string) *squeezed {
	s, text := &squeezed{starts: []int{0}}, make([]byte, 0, len(css))
	add := func(from, to int) {
		text = append(text, css[from:to]...)
		for ; from < to; from++ {
			s.at = append(s.at, from)
		}
	}
	depth := 0 // of parentheses
	for i := 0; i < len(css); i++ {
		switch c := css[i]; c {
		case ' ', '\t', '\n', '\r', '\f':
		case '\\':
			end := min(i+2, len(css))
			add(i, end)
			i = end - 1
		case '"', '\'':
			end := i + 1
			for ; end < len(css) && css[end] != c && css[end] != '\n'; end++ {
				if css[end] == '\\' {
					end++
				}
			}
			end = min(end+1, len(css))
			add(i, end)
			i = end - 1
		case '/':
			if !strings.HasPrefix(css[i:], "/*") {
				add(i, i+1)
			} else if end := strings.Index(css[i+2:], "*/"); end >= 0 {
				i += 2 + end + 1
			} else {
				i = len(css)
			}
		default:
			add(i, i+1)
			switch c {
			case '(':
				depth++
			case ')':
				depth = max(depth-1, 0)
			case '{', '}', ';':
				if depth == 0 {
					s.starts = append(s.starts, len(text))
				}
			}
		}
	}
	s.text = string(text)
	return s
}

// part returns the text from one of the starts to the next one.
func (s *squeezed) part(start int) string {
	end := len(s.text)
	if i, _ := slices.BinarySearch(s.starts, start+1); i < len(s.starts) {
		end = s.starts[i] - 1
	}
	return s.text[start:max(start, end)]
}

// origin is a place where CSS can come from.
type origin struct {
	sheet *sheet
	css   *squeezed
	start int // in css.text
}

func (o *origin) place() string { return o.sheet.place(o.css.at[o.start]) }

// origins are the parts of the project's stylesheets, and the CSS that Tailwind made of
// them.
type origins struct {
	parts  map[string][]*origin // by their text
	out    *squeezed
	starts []int     // where in out.text the skipped parts are
	found  []*origin // where they are from, or nil
}

// newOrigins finds the parts of css that are skipped in the stylesheets, by their text.
// prefix is the one of the class names, which the variables of the theme have too, but not
// in the stylesheet.
func newOrigins(sheets []*sheet, prefix, css string, skipped []lightningcss.Skipped) *origins {
	o := &origins{map[string][]*origin{}, squeeze(css), make([]int, len(skipped)), make([]*origin, len(skipped))}
	for _, s := range sheets {
		css := squeeze(s.css)
		for _, start := range css.starts {
			if part := css.part(start); part != "" {
				o.parts[part] = append(o.parts[part], &origin{s, css, start})
			}
		}
	}
	same := map[string][]int{} // the skipped parts with this text
	for i, s := range skipped {
		o.starts[i], _ = slices.BinarySearch(o.out.at, s.Pos)
		part := o.out.part(o.starts[i])
		if name, ok := strings.CutPrefix(part, "--"+prefix+"-"); ok && o.parts[part] == nil {
			part = "--" + name
		}
		same[part] = append(same[part], i)
	}
	for part, list := range same {
		// The right one has the same CSS around it
		type pair struct {
			skipped int
			from    *origin
			alike   int
		}
		var pairs []pair
		for n, i := range list {
			// In a long list only those at about the same place of it
			const near = 10
			from := o.parts[part]
			from = from[min(max(0, n-near), len(from)):min(n+near, len(from))]
			for _, f := range from {
				pairs = append(pairs, pair{i, f, alike(f.css.text, f.start, o.out.text, o.starts[i])})
			}
		}
		slices.SortStableFunc(pairs, func(a, b pair) int { return b.alike - a.alike })
		used := map[*origin]bool{}
		for _, p := range pairs {
			if o.found[p.skipped] == nil && !used[p.from] {
				o.found[p.skipped], used[p.from] = p.from, true
			}
		}
	}
	return o
}

// utility returns the `@utility` of the project that a skipped part is from, if the class
// name around it has one.
func (o *origins) utility(skipped int) *origin {
	i, _ := slices.BinarySearch(o.out.starts, o.starts[skipped])
	for closed := 0; i > 0; i-- {
		switch o.out.text[min(o.out.starts[i], len(o.out.text))-1] {
		case '}':
			closed++
		case '{':
			if closed > 0 {
				closed--
				break
			}
			if class := firstClass(o.out.part(o.out.starts[i-1])); class != "" {
				name := class[strings.LastIndexByte(class, ':')+1:] // without its variants
				if list := o.parts["@utility"+strings.Trim(name, "!")]; list != nil {
					return list[0]
				}
				return nil
			}
		}
	}
	return nil
}

// firstClass returns the class name that a selector starts with, or "".
func firstClass(selector string) string {
	if !strings.HasPrefix(selector, ".") {
		return ""
	}
	var name []byte
	for i := 1; i < len(selector); i++ {
		c := selector[i]
		if c == '\\' && i+1 < len(selector) {
			i++
			c = selector[i]
		} else if strings.IndexByte(":.,[]()>+~*#", c) >= 0 {
			break
		}
		name = append(name, c)
	}
	return string(name)
}

// alike counts the bytes that are the same around two places, up to 200 on each side.
func alike(a string, i int, b string, j int) (n int) {
	const most = 200
	for k := 0; k < most && i+k < len(a) && j+k < len(b) && a[i+k] == b[j+k]; k++ {
		n++
	}
	for k := 1; k <= most && k <= i && k <= j && a[i-k] == b[j-k]; k++ {
		n++
	}
	return n
}
