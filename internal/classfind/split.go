package classfind

import (
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// pieceKind is what a part of a string of classes is.
type pieceKind int

const (
	word    pieceKind = iota // text without spaces
	space                    // spaces between words
	filled                   // a value filled in at run time: {{ .Color }}, ${color}, %s
	opening                  // the start of a condition or loop: {{ if .On }}
	middle                   // {{ else }}
	closing                  // {{ end }}
	nothing                  // {{/* a comment */}}, {{ $on := .On }}, the ' + ' of a string in two parts
)

type piece struct {
	kind       pieceKind
	start, end int
	block      *block // for opening, middle and closing
	value      Value  // for filled, when its code is not in the piece
}

// block is a condition or loop: the indexes of its pieces.
type block struct {
	open, close int
	middles     []int
}

// glued returns the pieces of src[start:end] with an unknown one in front when
// the string is joined to something before it, and one behind when it is after.
func (f *finder) glued(start, end int, before, after bool) []piece {
	var ps []piece
	if before {
		ps = append(ps, piece{kind: filled, start: start, end: start})
	}
	ps = f.pieces(ps, start, end)
	if after {
		ps = append(ps, piece{kind: filled, start: end, end: end})
	}
	return ps
}

// hasQuoted reports whether there is a quoted text among the pieces. They are an
// expression then: success ? 'bg-green-500' : 'bg-red-500'.
func (f *finder) hasQuoted(ps []piece) bool {
	quote := byte(0)
	for _, p := range ps {
		if p.kind != word {
			continue
		}
		text := strings.TrimLeft(f.src[p.start:p.end], "([{!")
		if quote == 0 && text != "" && (text[0] == '\'' || text[0] == '"') {
			quote, text = text[0], text[1:]
		}
		if text = strings.TrimRight(text, ")]},:;"); quote != 0 && strings.HasSuffix(text, string(quote)) {
			return true
		}
	}
	return false
}

// words returns the pieces that are whole words. Expressions among them can add
// lists of their own.
func (f *finder) words(ps []piece, kind Kind) []Word {
	matchBlocks(ps)
	var words []Word
	depth, outside := 0, f.when
	defer func() { f.when = outside }()
	for i, p := range ps {
		switch {
		case p.kind == opening:
			depth++
		case p.kind == closing && depth > 0:
			depth--
		}
		if p.kind != word && p.kind != filled || !apart(ps, i-1, -1, 0) || !apart(ps, i+1, 1, 0) {
			continue
		}
		if f.when = outside; depth > 0 {
			f.when = max(outside, Sometimes)
		}
		if p.kind == word {
			words = append(words, Word{f.src[p.start:p.end], p.start, f.when})
			continue
		}
		// ${open ? "block" : "hidden"} has classes of its own, and so has ' + (open ? 'block' : 'hidden') + '
		if code := f.between(p); code.End > 0 {
			inner := *f
			inner.src = f.src[:code.End]
			inner.expression(code.Start, kind, []frame{{inherit: true}})
			continue
		}
		for _, open := range [...]string{"${", "#{", "{"} {
			if text := f.src[p.start:p.end]; strings.HasPrefix(text, open) && !strings.HasPrefix(text, "{{") && !strings.HasPrefix(text, "{%") {
				f.expression(p.start+len(open), kind, []frame{{inherit: true}})
				break
			}
		}
	}
	return words
}

// AreTogether reports whether two words of a list are in the same string, from what is between
// them: src[start:end] is only space, and what is filled in at run time. The two of
// clsx("flex", isOpen && "p-4") are not.
func AreTogether(src string, start, end int) bool {
	left := maxExpression
	f := &finder{src: src, left: &left}
	for _, p := range f.pieces(nil, start, end) {
		text := strings.TrimPrefix(src[p.start:p.end], `\`)
		if p.kind == word && strings.ContainsAny(text, "\"'`") || text != "" && isQuote(text[0]) {
			return false
		}
	}
	return true
}

// pieces adds the pieces of src[start:end] to ps.
func (f *finder) pieces(ps []piece, start, end int) []piece {
	first := len(ps)
	add := func(k pieceKind, from, to int) {
		if n := len(ps); n > first && ps[n-1].kind == k && (k == word || k == space) {
			ps[n-1].end = to
			return
		}
		ps = append(ps, piece{kind: k, start: from, end: to})
	}
	brackets := 0
	for i := start; i < end; {
		c := f.src[i]
		if k, next := f.filledIn(i, brackets == 0); next > 0 && next <= end {
			add(k, i, next)
			i = next
			continue
		}
		switch {
		case isSpace(c):
			add(space, i, i+1)
			brackets = 0
		case c == '\\' && brackets == 0 && i+1 < end && (f.src[i+1] == 'n' || f.src[i+1] == 't' || f.src[i+1] == 'r'):
			add(space, i, i+2)
			i++
		default:
			if c == '[' {
				brackets++
			} else if c == ']' && brackets > 0 {
				brackets--
			}
			add(word, i, i+1)
		}
		i++
	}
	return ps
}

// between returns the code of a piece that ends the string around it, and goes on with it
// after the code: color of ' + color + '. The result is empty for any other piece.
func (f *finder) between(p piece) Value {
	text := f.src[p.start:p.end]
	if !concatRe.MatchString(text) && !(f.dots && dotsRe.MatchString(text)) {
		return Value{}
	}
	return f.trimmed(p.start+strings.IndexAny(text, "+.")+1, p.start+strings.LastIndexAny(text, "+."))
}

func matchBlocks(ps []piece) {
	var open []*block
	for i := range ps {
		switch ps[i].kind {
		case opening:
			open = append(open, &block{open: i, close: len(ps)})
			ps[i].block = open[len(open)-1]
		case middle, closing:
			if len(open) == 0 {
				continue
			}
			b := open[len(open)-1]
			ps[i].block = b
			if ps[i].kind == middle {
				b.middles = append(b.middles, i)
			} else {
				b.close = i
				open = open[:len(open)-1]
			}
		}
	}
}

// apart reports whether, going from piece i in direction dir (1 or -1), a
// space or the end of the string always comes before any other text. In
// btn-{{ if .Primary }}primary{{ else }}plain{{ end }} no word is apart.
func apart(ps []piece, i, dir, depth int) bool {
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
		return apart(ps, i+dir, dir, depth)
	}
	b := p.block
	if b == nil {
		return true
	}
	if depth > 8 {
		return false
	}
	// The block's pieces in this direction: where it is entered and left.
	enter, leave := b.open, b.close
	if dir < 0 {
		enter, leave = leave, enter
	}
	if i != enter {
		return apart(ps, leave+dir, dir, depth+1) // a branch ends here
	}
	// Any branch can come next or, without an else, none of them.
	if !apart(ps, enter+dir, dir, depth+1) {
		return false
	}
	for _, m := range b.middles {
		if !apart(ps, m+dir, dir, depth+1) {
			return false
		}
	}
	return len(b.middles) > 0 || apart(ps, leave+dir, dir, depth+1)
}

var (
	joinRe   = lazyregexp.New("^\\\\?[\"'`]\\s*\\+\\s*\\\\?[\"'`]")
	concatRe = lazyregexp.New("^\\\\?[\"'`]\\s*\\+[^;\n]*?\\+\\s*\\\\?[\"'`]")
	dotRe    = lazyregexp.New("^\\\\?[\"'`]\\s*[+.]\\s*\\\\?[\"'`]") // these two in PHP
	dotsRe   = lazyregexp.New("^\\\\?[\"'`]\\s*[+.][^;\n]*?[+.]\\s*\\\\?[\"'`]")
	verbRe   = lazyregexp.New(`^%(?:\[\d+\]|\.?\d+)?[sdvqxft]`)
	actionRe = lazyregexp.New(`^[-~=\s#]*(/?\s*[\w$]*)`)
	assignRe = lazyregexp.New(`^-?\s*\$\w+(?:\s*,\s*\$\w+)?\s*:?=[^=]`)
)

// filledIn returns what is at p if it is filled in at run time, and where it
// ends: 0 when it is plain text. braces says whether {...} is an expression,
// as in Svelte, which it is not inside a [...] of Tailwind's.
func (f *finder) filledIn(p int, braces bool) (pieceKind, int) {
	src := f.src[p:]
	switch src[0] {
	case '{', '<':
		for _, d := range [...][2]string{{"{{", "}}"}, {"{%", "%}"}, {"<%", "%>"}, {"<?", "?>"}} {
			text, ok := strings.CutPrefix(src, d[0])
			if !ok {
				continue
			}
			n := strings.Index(text[:min(len(text), maxFilledIn)], d[1])
			if n < 0 {
				return 0, 0
			}
			return action(text[:n]), p + len(d[0]) + n + len(d[1])
		}
		if src[0] == '{' && braces {
			return filled, max(f.closing(p), 0)
		}
	case '$', '#':
		if strings.HasPrefix(src[1:], "{") {
			return filled, max(f.closing(p+1), 0)
		}
	case '%':
		if m := verbRe.FindString(src); m != "" {
			return filled, p + len(m)
		}
	case '"', '\'', '`', '\\':
		// '<p class="flex ' + 'p-2">' and '<p class="' + classes + '">'
		join, concat := joinRe, concatRe
		if f.dots {
			join, concat = dotRe, dotsRe
		}
		if m := join.FindString(src[:min(len(src), maxFilledIn)]); m != "" {
			return nothing, p + len(m)
		}
		if m := concat.FindString(src[:min(len(src), maxFilledIn)]); m != "" {
			return filled, p + len(m)
		}
	}
	return 0, 0
}

// action tells what a template action does by its first word, for Go
// templates, Handlebars, Jinja and ERB.
func action(text string) pieceKind {
	text = strings.TrimSpace(text)
	if text == "" || strings.HasPrefix(strings.TrimLeft(text, "- "), "/*") || strings.HasPrefix(text, "!") || assignRe.MatchString(text) {
		return nothing
	}
	switch strings.ReplaceAll(actionRe.FindStringSubmatch(text)[1], " ", "") {
	case "if", "unless", "range", "with", "for", "foreach", "each", "block", "while":
		return opening
	case "else", "elif", "elsif", "elseif", "when":
		return middle
	case "end", "endif", "endunless", "endfor", "endforeach", "endeach", "endblock", "endwhile", "/if", "/unless", "/each", "/with":
		return closing
	case "break", "continue":
		return nothing
	}
	return filled
}
