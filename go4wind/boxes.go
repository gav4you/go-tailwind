package go4wind

import (
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file finds out which elements of a page are in which others.

// box is an element of a page.
type box struct {
	*doc
	tag, text  string // text is the whole start tag
	start, end int    // of the start tag
	inside     int    // where what is in it ends
	classes    []classfind.Word
	perhaps    []classfind.Word // those that it has under a condition, as far as a page says so
	around     *box             // the element that it is in, or nil
	isUnsure   bool             // it isn't known how it is laid out
	isBound    bool             // nor whether it has other classes than these
	isOpen     bool             // nor where it ends
	hash       uint64
}

var (
	wordRe = lazyregexp.New(`[\w)\]]$`)
	// asChildRe matches how a component for React or Vue is told to give its classes to
	// the element in it: <Button asChild><a>
	asChildRe = lazyregexp.New(`\s(?:asChild|as-child|:?as=(?:\{(?:React\.)?Fragment\}|"template"))`)
	defineRe  = lazyregexp.New(`^\{\{-?\s*define\b`)
)

// mark is what says where an element is.
type mark struct {
	kind       markKind
	name       string // of the tag
	start, end int
}

type markKind int

const (
	startTag  markKind = iota + 1
	endTag             // </div>
	component          // @card.Card, one of templ with what is in it behind it
	template           // where a new one starts: templ Card() { or {{define "card"}}
)

// nextMark returns the first mark from pos on. Its kind is 0 when there is none.
func nextMark(src string, pos int) mark {
	for i := pos; i < len(src); i++ {
		switch src[i] {
		case '<':
			kind, start := startTag, i+1
			if strings.HasPrefix(src[start:], "/") {
				kind, start = endTag, start+1
			}
			if end := wordEnd(src, start, ".:-"); end > start && strings.IndexByte("0123456789_-", src[start]) < 0 {
				return mark{kind, src[start:end], i, end}
			}
		case '@':
			if end := wordEnd(src, i+1, "."); end > i+1 && strings.IndexByte("0123456789.", src[i+1]) < 0 {
				return mark{component, "", i, end}
			}
		case '{':
			if strings.HasPrefix(src[i:], "{{") {
				if start := defineRe.FindString(src[i:]); start != "" {
					return mark{template, "", i, i + len(start)}
				}
			}
		case 't':
			if strings.HasPrefix(src[i:], "templ ") && (i == 0 || src[i-1] == '\n') {
				line, _, _ := strings.Cut(src[i:], "\n")
				if n := strings.LastIndexByte(line, '{'); n >= 0 {
					return mark{template, "", i, i + n + 1}
				}
			}
		}
	}
	return mark{}
}

// wordEnd returns where the letters, digits and others end that start at pos.
func wordEnd(src string, pos int, others string) int {
	for pos < len(src) && (isWord(src[pos]) && src[pos] < 0x80 || strings.IndexByte(others, src[pos]) >= 0) {
		pos++
	}
	return pos
}

// boxes returns the elements of a text, and that without the comments. It is asked for the
// same one several times in a row.
func (c *checker) boxes(d *doc) (plain string, all []*box) {
	if c.boxed.doc != d {
		if c.boxed.doc, c.boxed.plain = d, d.src; d.page != nil {
			c.boxed.all = c.elements(d)
		} else {
			c.boxed.plain = classfind.WithoutComments(d.src)
			c.boxed.all = boxes(d, c.boxed.plain)
		}
	}
	return c.boxed.plain, c.boxed.all
}

// boxes returns the elements of a file. src is its text without the comments.
func boxes(d *doc, src string) (all []*box) {
	ext := filepath.Ext(d.file)
	var open []*box
	add := func(b *box) {
		b.doc = d
		if len(open) > 0 {
			b.around = open[len(open)-1]
		}
		all = append(all, b)
	}
	// leave ends the elements from the one at i. Those in it that have no end tag may
	// be two for one, as in {{if .Wide}}<div class="p-8">{{else}}<div>{{end}}.
	leave := func(i, pos int) {
		for _, b := range open[i:] {
			b.isUnsure, b.isOpen, b.inside = true, true, pos
		}
		open = open[:i]
	}
	at := 0
	for m := nextMark(src, 0); m.kind > 0; m = nextMark(src, min(at, len(src))) {
		for len(open) > 0 && open[len(open)-1].tag == "" && open[len(open)-1].inside <= m.start {
			open = open[:len(open)-1]
		}
		at = m.end
		switch tag := m.name; m.kind {
		case component: // @card.Card(props) { ... }
			if ext != ".templ" {
				continue
			}
			if at < len(src) && src[at] == '(' {
				at = closing(src, at, true) + 1
			}
			if rest := strings.TrimLeft(src[min(at, len(src)):], " \t"); strings.HasPrefix(rest, "{") {
				at = len(src) - len(rest)
				b := &box{start: m.start, end: at + 1, inside: closing(src, at, false), isUnsure: true}
				add(b)
				open = append(open, b)
			}
		case template:
			leave(0, m.start)
		case endTag:
			i := len(open) - 1
			for i >= 0 && open[i].tag != tag && open[i].tag != "" {
				i--
			}
			if i < 0 || open[i].tag == "" {
				for _, b := range open[i+1:] {
					b.isUnsure, b.isOpen = true, true // of these one may end here
				}
				continue
			}
			open[i].inside = m.start
			leave(i+1, m.start)
			open = open[:i]
		case startTag:
			_, isKnown := displayOf[tag]
			text := tagFrom(src, m.start)
			if at = m.start + len(text) + 1; at > len(src) || src[at-1] != '>' || !isKnown && wordRe.MatchString(src[max(0, m.start-1):m.start]) {
				at = m.end // a comparison, or a type as in useState<string>
				continue
			}
			b := &box{doc: d, tag: tag, text: src[m.start:at], start: m.start, end: at, inside: at}
			b.read(text)
			add(b)
			b.isUnsure = b.isUnsure || b.around != nil && asChildRe.MatchString(b.around.text)
			switch {
			case strings.HasSuffix(text, "/") || voids[tag]:
			case tag == "script" || tag == "style":
				if n := strings.Index(src[at:], "</"+tag); n >= 0 {
					at += n
				}
				open = append(open, b)
			default:
				open = append(open, b)
			}
		}
	}
	leave(0, len(src))
	return all
}

var voids = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true,
	"link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true,
}

// closing returns where the bracket at pos is closed, or the length of the text. In code a
// string can have one of them in it. A text on a page can have a single apostrophe.
func closing(src string, pos int, isCode bool) int {
	depth := 0
	for i := pos; i < len(src); i++ {
		switch c := src[i]; {
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			if depth--; depth == 0 {
				return i
			}
		case isCode && (c == '"' || c == '\'' || c == '`'):
			if n := strings.IndexByte(src[i+1:], c); n >= 0 {
				i += n + 1
			}
		}
	}
	return len(src)
}

var (
	anyClassRe = lazyregexp.New(`[\s"'}]class(?:Name|List)?\??\s*=`)
	quotesRe   = lazyregexp.New(`"[^"]*"|'[^']*'`)
	// partlyRe matches what can add an attribute, except in the pages of the others.
	partlyRe  = lazyregexp.New(`\{\{|\{%|<[%?]|\sif\s`)
	wholeRe   = lazyregexp.New(`\.(?:[cm]?[jt]sx?|svelte|vue|astro)$`)
	styleIsRe = lazyregexp.New(`[\s"'}](?::|x-bind:|v-bind:|\[)?style\??\]?\s*=\s*("[^"]*"|'[^']*'|\{.*)`)
	// wideRe matches the names of properties that say how wide an element gets.
	wideRe  = lazyregexp.New(`(?i)width|display|flex|grid|overflow|position|inset|left|right|float|columns?\b|contain|white|space|text-?o|table|inline-size|writing|zoom`)
	widthIs = lazyregexp.New(`\swidth\s*=`)
)

// read notes the classes in a start tag, if they are all there, and whether something else
// can say how the element is laid out.
func (b *box) read(tag string) {
	attr := classIsRe.FindAllStringSubmatchIndex(tag, -1)
	isPartly := func(tag string) bool {
		return attrsRe.MatchString(tag) || partlyRe.MatchString(quotesRe.ReplaceAllString(tag, `""`))
	}
	b.isBound = len(attr) > 1 || len(anyClassRe.FindAllStringIndex(tag, 2)) != len(attr) || boundRe.MatchString(tag) ||
		len(attr) == 0 && isPartly(tag) ||
		len(attr) == 1 && isPartly(tag[:attr[0][0]]) && !wholeRe.MatchString(b.file) // of two attributes a browser takes the first
	_, isKnown := displayOf[b.tag]
	b.isUnsure = !isKnown || b.isBound || isPartly(tag) || strings.HasPrefix(b.tag, "t") && widthIs.MatchString(tag)
	b.isUnsure = b.isUnsure || hasWideStyle(tag)
	if b.isBound || len(attr) == 0 {
		return
	}
	start, end := max(attr[0][2], attr[0][4]), max(attr[0][3], attr[0][5])
	for _, name := range strings.FieldsFunc(tag[start:end], isSpaceRune) {
		start += strings.Index(tag[start:end], name)
		b.classes = append(b.classes, classfind.Word{Text: name, Pos: b.start + start})
		start += len(name)
	}
}

// addNames adds those of an element's classes that Tailwind has.
func (c *checker) addNames(names map[string]bool, b *box) {
	for _, words := range [][]classfind.Word{b.classes, b.perhaps} {
		for _, w := range words {
			if c.Has(w.Text) && c.Exists(w.Text) {
				names[w.Text] = true
			}
		}
	}
}

// hasWideStyle reports whether the style attribute of an element can say how wide it gets.
func hasWideStyle(tag string) bool { return hasStyle(tag, wideRe) }

// hasStyle reports whether the style attribute of an element can have one of these properties.
func hasStyle(tag string, props *lazyregexp.Regexp) bool {
	if !strings.Contains(tag, "style") {
		return false
	}
	style := styleIsRe.FindStringSubmatch(tag)
	return style != nil && (!strings.Contains(style[1], ":") || props.MatchString(style[1]))
}

var (
	filledRe     = lazyregexp.New(`[{@]|<%|<[A-Z]|["'` + "`" + `]\s*\+`)
	filledAttrRe = lazyregexp.New(`[\s"'}](?:x-text|x-html|v-text|v-html|data-text|:text-?[cC]ontent|:inner-?HTML|th:text)\s*=`)
	anyTagRe     = lazyregexp.New(`<[^<>]*>`)
)

// isFixed reports whether the text in an element is only what the file says. An empty one
// is for a script.
func (b *box) isFixed(src string) bool {
	text := src[b.end:max(b.end, b.inside)]
	return !filledRe.MatchString(text) && !filledAttrRe.MatchString(src[b.start:b.end]) &&
		strings.TrimSpace(anyTagRe.ReplaceAllString(text, "")) != ""
}

// displayOf says how a browser lays out the elements that have no class for it.
var displayOf = func() map[string]string {
	all := map[string]string{"button": "inline-block", "table": "table", "tr": "table-row", "td": "table-cell", "th": "table-cell", "template": "contents"}
	for _, tag := range strings.Fields("thead tbody tfoot") {
		all[tag] = "table-row-group"
	}
	for _, tag := range strings.Fields("a abbr b bdi bdo cite code data del dfn em i ins kbd label mark output q s samp small span strong sub sup time u var") {
		all[tag] = "inline"
	}
	for _, tag := range strings.Fields("address article aside blockquote body dd details div dl dt fieldset figcaption figure footer form h1 h2 h3 h4 h5 h6 header hgroup html li main menu nav ol p pre search section summary ul") {
		all[tag] = "block"
	}
	return all
}()
