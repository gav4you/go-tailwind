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
	page       string // the file
	tag, text  string // text is the whole start tag
	start, end int    // of the start tag
	inside     int    // where what is in it ends
	classes    []classfind.Word
	around     *box // the element that it is in, or nil
	isUnsure   bool // it isn't known how it is laid out
	isBound    bool // nor whether it has other classes than these
	isOpen     bool // nor where it ends
}

var (
	// boxRe matches what says where an element is: tags, the components of templ, with
	// what is in them behind it, and where a new template starts.
	boxRe  = lazyregexp.New(`<(/?)([a-zA-Z.:][\w.:-]*)|(@[a-zA-Z_][\w.]*)|(?m:^templ [^\n]*\{)|\{\{-?\s*define\b`)
	wordRe = lazyregexp.New(`[\w)\]]$`)
	// asChildRe matches how a component for React or Vue is told to give its classes to
	// the element in it: <Button asChild><a>
	asChildRe = lazyregexp.New(`\s(?:asChild|as-child|:?as=(?:\{(?:React\.)?Fragment\}|"template"))`)
)

// boxes returns the elements of a file, and its text without the comments. It is asked for
// the same file several times in a row.
func (c *checker) boxes(file, src string) (plain string, all []*box) {
	if c.boxed.file != file || c.boxed.all == nil {
		c.boxed.file, c.boxed.plain = file, classfind.WithoutComments(src)
		c.boxed.all = boxes(file, c.boxed.plain)
	}
	return c.boxed.plain, c.boxed.all
}

// boxes returns the elements of a page.
func boxes(page, src string) (all []*box) {
	ext := filepath.Ext(page)
	var open []*box
	add := func(b *box) {
		b.page = page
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
	for _, m := range boxRe.FindAllStringSubmatchIndex(src, -1) {
		if m[0] < at {
			continue
		}
		for len(open) > 0 && open[len(open)-1].tag == "" && open[len(open)-1].inside <= m[0] {
			open = open[:len(open)-1]
		}
		switch {
		case m[6] >= 0: // @card.Card(props) { ... }
			if ext != ".templ" {
				continue
			}
			if at = m[1]; at < len(src) && src[at] == '(' {
				at = closing(src, at, true) + 1
			}
			if rest := strings.TrimLeft(src[min(at, len(src)):], " \t"); strings.HasPrefix(rest, "{") {
				at = len(src) - len(rest)
				b := &box{start: m[0], end: at + 1, inside: closing(src, at, false), isUnsure: true}
				add(b)
				open = append(open, b)
			}
		case m[4] < 0:
			leave(0, m[0])
		case m[2] < m[3]:
			tag := src[m[4]:m[5]]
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
			open[i].inside = m[0]
			leave(i+1, m[0])
			open = open[:i]
		default:
			tag := src[m[4]:m[5]]
			_, isKnown := displayOf[tag]
			text := tagFrom(src, m[0])
			if at = m[0] + len(text) + 1; at > len(src) || src[at-1] != '>' || !isKnown && wordRe.MatchString(src[max(0, m[0]-1):m[0]]) {
				at = m[1] // a comparison, or a type as in useState<string>
				continue
			}
			b := &box{page: page, tag: tag, text: src[m[0]:at], start: m[0], end: at, inside: at}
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
		len(attr) == 1 && isPartly(tag[:attr[0][0]]) && !wholeRe.MatchString(b.page) // of two attributes a browser takes the first
	_, isKnown := displayOf[b.tag]
	b.isUnsure = !isKnown || b.isBound || isPartly(tag) || strings.HasPrefix(b.tag, "t") && widthIs.MatchString(tag)
	if style := styleIsRe.FindStringSubmatch(tag); style != nil && (!strings.Contains(style[1], ":") || wideRe.MatchString(style[1])) {
		b.isUnsure = true
	}
	if b.isBound || len(attr) == 0 {
		return
	}
	start, end := max(attr[0][2], attr[0][4]), max(attr[0][3], attr[0][5])
	for _, name := range strings.Fields(tag[start:end]) {
		start += strings.Index(tag[start:end], name)
		b.classes = append(b.classes, classfind.Word{Text: name, Pos: b.start + start})
		start += len(name)
	}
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
