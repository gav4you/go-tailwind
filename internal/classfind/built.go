package classfind

import (
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Built is a class name that is put together at run time, out of more than one
// part: bg-{{ .Color }}-500, or "bg-" + color + "-500".
type Built struct {
	// Names are what it can be: more than one when it has a condition in it, as
	// bg-{{ if .Bad }}red{{ else }}{{ .Color }}{{ end }}-500 does.
	Names []Name
	Pos   int // its offset in the source
}

// Name is a class name of which parts can be known only at run time.
type Name struct {
	Text   string  // with Unknown in place of each value
	Values []Value // these values
}

// Unknown stands for a part of a name that is filled in at run time.
const Unknown = "\x00"

// Value is where the code of a value is in the source, without what is around
// it: color of ${color}, .Color of {{ .Color }}. End is 0 when it is not known.
type Value struct{ Start, End int }

func (n Name) with(text string) Name { return Name{n.Text + text, n.Values} }

func (n Name) withValue(v Value) Name {
	if strings.HasSuffix(n.Text, Unknown) { // two values in a row are one that no code gives
		values := slices.Clone(n.Values)
		values[len(values)-1] = Value{}
		return Name{n.Text, values}
	}
	return Name{n.Text + Unknown, append(slices.Clip(n.Values), v)}
}

// chain returns the names that are built from the string at p and what is
// joined to it by +. joined says that something is joined to its front.
func (f *finder) chain(p int, joined bool) []Built {
	if f.joined[p] {
		return nil
	}
	first := p
	var ps []piece
	if joined {
		ps = append(ps, piece{kind: filled, start: p, end: p})
	}
	for {
		next := 0
		if _, start := f.openQuote(p); start > 0 {
			end, after := f.literal(p)
			if after < 0 {
				return nil
			}
			f.joined[p] = true
			ps, next = f.pieces(ps, start, end), after
		} else {
			if next = f.operand(p); next <= p {
				return nil
			}
			if n := len(ps); n > 0 && ps[n-1].kind != space || f.operator(next) == "+" && f.gluedAfter(next) {
				f.mark(p, next) // the strings in it are parts of a name
			}
			ps = append(ps, piece{kind: filled, start: p, end: next, value: Value{p, next}})
		}
		op := f.operator(next)
		if isComparison(op) {
			return nil
		}
		if op != "+" && strings.HasSuffix(strings.TrimRight(f.src[:first], " \t\r\n"), "Sprintf(") {
			return f.formatted(ps, f.arguments(next))
		} else if op != "+" {
			return f.built(ps)
		}
		p = f.skipSpace(f.skipSpace(next) + 1)
	}
}

// operand returns where the operand at p ends: color, colors["red"], pick(a, b).
func (f *finder) operand(p int) int {
	for p < len(f.src) {
		switch c := f.src[p]; {
		case isNameByte(c) || c == '.':
			p++
		case c == '(' || c == '[':
			if p = f.closing(p); p < 0 {
				return -1
			}
		case strings.HasPrefix(f.src[p:], "?."):
			p += 2
		default:
			return p
		}
	}
	return p
}

// arguments returns the arguments after the comma at p, up to the end of the
// brackets.
func (f *finder) arguments(p int) []Value {
	var out []Value
	for p = f.skipSpace(p); p < len(f.src) && f.src[p] == ','; {
		start := f.skipSpace(p + 1)
		if p = f.argument(start); p < 0 {
			break
		}
		if v := f.trimmed(start, p); v.End > 0 { // there can be a comma after the last one
			out = append(out, v)
		}
	}
	return out
}

// argument returns where the argument or element at p ends, before a comma or a
// closing bracket: -1 when it does not.
func (f *finder) argument(p int) int {
	for p < len(f.src) && *f.left > 0 {
		*f.left--
		if _, start := f.openQuote(p); start > 0 {
			if _, p = f.literal(p); p < 0 {
				return -1
			}
			continue
		}
		switch f.src[p] {
		case ',', ')', ']', '}':
			return p
		case '(', '[', '{':
			if p = f.closing(p); p < 0 {
				return -1
			}
		default:
			p++
		}
	}
	return -1
}

// trimmed returns src[start:end] without the spaces around it.
func (f *finder) trimmed(start, end int) Value {
	for end > start && isSpace(f.src[end-1]) {
		end--
	}
	if start = f.skipSpace(start); start >= end {
		return Value{}
	}
	return Value{start, end}
}

var plainVerbRe = lazyregexp.New(`^%(?:\[(\d+)\])?[sdv]$`)

// formatted is built for a format string, whose verbs, such as %s, stand for
// its arguments.
func (f *finder) formatted(ps []piece, args []Value) []Built {
	n := 0
	for i, p := range ps {
		verb := f.src[p.start:p.end]
		if p.kind != filled || !strings.HasPrefix(verb, "%") {
			continue
		}
		m := plainVerbRe.FindStringSubmatch(verb)
		if m != nil && m[1] != "" {
			n, _ = strconv.Atoi(m[1])
			n--
		}
		if m != nil && n >= 0 && n < len(args) {
			ps[i].value = args[n]
		}
		n++
	}
	list := f.built(ps)
	for _, b := range list {
		for i, name := range b.Names {
			b.Names[i].Text = strings.ReplaceAll(name.Text, "%%", "%")
		}
	}
	return list
}

const maxNames = 32 // that one Built can be

// built returns the names that are made of more than one of the pieces.
func (f *finder) built(ps []piece) []Built {
	if f.binary {
		return nil
	}
	matchBlocks(ps)
	var out []Built
	for i, p := range ps {
		if p.kind != word && p.kind != filled || !reaches(ps, i-1, -1, 0) {
			continue
		}
		w := walker{f: f, ps: ps, left: maxNames * 8}
		if w.walk(i, Name{}, 0); w.left < 0 || len(w.names) == 0 || len(w.names) > maxNames {
			continue
		}
		out = append(out, Built{w.names, p.start})
	}
	return out
}

// walker follows the pieces from the start of a name to the spaces that end it,
// through each branch of a condition.
type walker struct {
	f     *finder
	ps    []piece
	names []Name // those made of more than one piece
	left  int
}

func (w *walker) walk(i int, name Name, parts int) {
	if w.left--; w.left < 0 {
		return
	}
	if i < len(w.ps) {
		switch p := w.ps[i]; p.kind {
		case word:
			w.walk(i+1, name.with(w.f.src[p.start:p.end]), parts+1)
			return
		case filled:
			w.walk(i+1, name.withValue(w.f.valueOf(p)), parts+1)
			return
		case nothing:
			w.walk(i+1, name, parts)
			return
		case opening:
			w.walk(i+1, name, parts)
			for _, m := range p.block.middles {
				w.walk(m+1, name, parts)
			}
			if len(p.block.middles) == 0 {
				w.walk(p.block.close+1, name, parts)
			}
			return
		case middle, closing: // the end of a branch
			if p.block == nil {
				w.left = -1
				return
			}
			w.walk(p.block.close+1, name, parts)
			return
		}
	}
	same := func(n Name) bool { return n.Text == name.Text && slices.Equal(n.Values, name.Values) }
	if parts > 1 && strings.Trim(name.Text, Unknown) != "" && !slices.ContainsFunc(w.names, same) {
		w.names = append(w.names, name)
	}
}

// reaches reports whether, going from piece i in direction dir (1 or -1), a
// space or the end of the string can come before any other text.
func reaches(ps []piece, i, dir, depth int) bool {
	if i < 0 || i >= len(ps) {
		return true
	}
	p := ps[i]
	switch p.kind {
	case space:
		return true
	case word, filled:
		return false
	case nothing:
		return reaches(ps, i+dir, dir, depth)
	}
	b := p.block
	if b == nil || depth > 8 {
		return false
	}
	enter, leave := b.open, b.close
	if dir < 0 {
		enter, leave = leave, enter
	}
	if i != enter {
		return reaches(ps, leave+dir, dir, depth+1) // a branch ends here
	}
	if reaches(ps, enter+dir, dir, depth+1) {
		return true
	}
	for _, m := range b.middles {
		if reaches(ps, m+dir, dir, depth+1) {
			return true
		}
	}
	return len(b.middles) == 0 && reaches(ps, leave+dir, dir, depth+1)
}

// quickRe matches what quicktemplate has in front of a value: {%s color %}.
var quickRe = lazyregexp.New(`^(?:[dfjquvs]|[jqsuv]z|z)?=?\s+`)

// valueOf returns the code of a value.
func (f *finder) valueOf(p piece) Value {
	if p.value.End > 0 {
		return p.value
	}
	start, end := p.start, p.end
	text := f.src[start:end]
	if concatRe.MatchString(text) { // " + color + "
		return f.trimmed(start+strings.IndexByte(text, '+')+1, start+strings.LastIndexByte(text, '+'))
	}
	for _, d := range [...][2]string{{"${", "}"}, {"#{", "}"}, {"{{", "}}"}, {"{%", "%}"}, {"<%=", "%>"}, {"<?=", "?>"}, {"{", "}"}} {
		if !strings.HasPrefix(text, d[0]) || !strings.HasSuffix(text, d[1]) || len(text) < len(d[0])+len(d[1]) {
			continue
		}
		start, end = start+len(d[0]), end-len(d[1])
		if d[0] == "{%" {
			start += len(quickRe.FindString(f.src[start:end]))
		} else if text = f.src[start:end]; d[0] == "{{" {
			start += len(text) - len(strings.TrimPrefix(text, "- "))
			end -= len(text) - len(strings.TrimSuffix(text, " -"))
		}
		return f.trimmed(start, end)
	}
	return Value{}
}
