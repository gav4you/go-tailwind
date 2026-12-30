package cascade

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// This file reads selectors, and finds out which elements they are for.

// weight is how specific a selector is: how many names of ids are in it, how many classes and
// the like, and how many tags.
type weight [3]int

func (w weight) add(o weight) weight { return weight{w[0] + o[0], w[1] + o[1], w[2] + o[2]} }

// selector is one of a list, such as "ul > li.on". It has two parts.
type selector struct {
	parts  []part
	weight weight
}

// part is what a selector says about one element.
type part struct {
	by  byte // how it is placed to the one before: ' ', '>', '+' or '~'
	all []simple
}

type simple struct {
	kind     kind
	name     string // of the tag, the class, the id, the attribute or the state
	op       byte   // how the attribute compares with the value, or 0
	value    string
	isFolded bool        // capital letters don't matter for that
	lists    []*selector // those in the brackets
}

type kind int8

const (
	aTag   kind = iota // li
	aClass             // .on
	anID               // #menu
	anAttr             // [open]
	aState             // :hover
	anyOf              // :is(…) and :where(…), or & in a rule that is in another one
	noneOf             // :not(…)
)

// isForPart has the names of what is no element of the page, but with a single colon.
var isForPart = map[string]bool{"before": true, "after": true, "first-line": true, "first-letter": true}

// selectorReader reads a list of selectors.
type selectorReader struct {
	text  string
	pos   int
	outer []*selector // what & stands for, or nil
}

// parseSelectors reads a list of selectors. outer has those of the rule around it. ok is false
// if it can't be read. Those for something else than an element, as ::before, are left out.
func parseSelectors(text string, outer []*selector) (all []*selector, ok bool) {
	r := &selectorReader{text: text, outer: outer}
	all, ok = r.list(outer != nil)
	return all, ok && r.pos == len(text)
}

func (r *selectorReader) peek() byte {
	if r.pos < len(r.text) {
		return r.text[r.pos]
	}
	return 0
}

func (r *selectorReader) space() (is bool) {
	for r.pos < len(r.text) && isSpace(r.text[r.pos]) {
		r.pos, is = r.pos+1, true
	}
	return is
}

// list reads selectors up to the end or to the bracket that closes them. isNested is set for
// those in another rule, which are for something in the elements of that.
func (r *selectorReader) list(isNested bool) (all []*selector, ok bool) {
	for {
		s, isElement, ok := r.selector(isNested)
		if !ok {
			return nil, false
		}
		if isElement {
			all = append(all, s)
		}
		if r.peek() != ',' {
			return all, true
		}
		r.pos++
	}
}

func (r *selectorReader) selector(isNested bool) (s *selector, isElement, ok bool) {
	s, isElement = &selector{}, true
	by, hasOuter := byte(' '), false
	r.space()
	for {
		if c := r.peek(); c != 0 && strings.IndexByte(">+~", c) >= 0 {
			by = c
			r.pos++
			r.space()
		}
		p, weight, isOuter, isIt, ok := r.part()
		if !ok {
			return nil, false, false
		}
		if len(s.parts) == 0 && by != ' ' && !isNested { // only one in another rule can begin with that
			return nil, false, false
		}
		p.by = by
		s.parts, s.weight = append(s.parts, p), s.weight.add(weight)
		hasOuter, isElement = hasOuter || isOuter, isElement && isIt
		by = ' '
		hasSpace := r.space()
		switch c := r.peek(); {
		case c == 0 || c == ',' || c == ')':
			if isNested && !hasOuter {
				outer := part{by: ' ', all: []simple{{kind: anyOf, lists: r.outer}}}
				s.parts, s.weight = append([]part{outer}, s.parts...), s.weight.add(heaviest(r.outer))
			}
			return s, isElement, true
		case !hasSpace && strings.IndexByte(">+~", c) < 0:
			return nil, false, false
		}
	}
}

// part reads what is about one element. isOuter is set if it has the one of the rule around it,
// and isElement isn't if it is about a part of an element.
func (r *selectorReader) part() (p part, w weight, isOuter, isElement, ok bool) {
	isElement = true
	start := r.pos
	for {
		c := r.peek()
		switch {
		case c == '*' && r.pos == start:
			r.pos++
			if r.peek() == '|' {
				r.pos++
				start = r.pos
			}
			continue
		case c == '&':
			r.pos++
			p.all, w = append(p.all, simple{kind: anyOf, lists: r.outer}), w.add(heaviest(r.outer))
			if r.outer == nil { // it is the root then
				p.all[len(p.all)-1] = simple{kind: aState, name: "root"}
			}
			isOuter = true
			continue
		case c == '.' || c == '#':
			r.pos++
			name := r.name()
			if name == "" {
				return p, w, false, false, false
			}
			if c == '.' {
				p.all, w[1] = append(p.all, simple{kind: aClass, name: name}), w[1]+1
			} else {
				p.all, w[0] = append(p.all, simple{kind: anID, name: name}), w[0]+1
			}
			continue
		case c == '[':
			one, ok := r.attr()
			if !ok {
				return p, w, false, false, false
			}
			p.all, w[1] = append(p.all, one), w[1]+1
			continue
		case c == ':':
			r.pos++
			isDouble := r.peek() == ':'
			if isDouble {
				r.pos++
			}
			name := strings.ToLower(r.name())
			if name == "" {
				return p, w, false, false, false
			}
			inside, hasInside, ok := r.brackets()
			switch {
			case !ok:
				return p, w, false, false, false
			case isDouble || isForPart[name]:
				isElement = false
				w[2]++
				continue
			}
			one, more, ok := r.state(name, inside, hasInside)
			if !ok {
				return p, w, false, false, false
			}
			p.all, w = append(p.all, one), w.add(more)
			isOuter = isOuter || strings.Contains(inside, "&")
			continue
		}
		if r.pos == start || start > 0 && r.pos == start && r.text[start-1] == '|' {
			if name := r.name(); name != "" {
				p.all, w[2] = append(p.all, simple{kind: aTag, name: strings.ToLower(name)}), w[2]+1
				continue
			}
			if start > 0 && r.text[start-1] == '|' {
				return p, w, isOuter, isElement, true // *|*
			}
			return p, w, false, false, false
		}
		return p, w, isOuter, isElement, true
	}
}

// name reads one, without its escapes.
func (r *selectorReader) name() string {
	var out strings.Builder
	for r.pos < len(r.text) {
		switch c := r.text[r.pos]; {
		case c == '\\' && r.pos+1 < len(r.text):
			var letter string
			letter, r.pos = escaped(r.text, r.pos+1)
			out.WriteString(letter)
		case c >= 0x80 || c == '-' || c == '_' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z':
			out.WriteByte(c)
			r.pos++
		default:
			return out.String()
		}
	}
	return out.String()
}

// escaped returns the letter that is written behind a backslash, and where that ends.
func escaped(text string, pos int) (letter string, end int) {
	for end = pos; end < len(text) && end < pos+6 && strings.IndexByte("0123456789abcdefABCDEF", text[end]) >= 0; {
		end++
	}
	if end == pos {
		_, n := utf8.DecodeRuneInString(text[pos:])
		return text[pos : pos+n], pos + n
	}
	code, _ := strconv.ParseInt(text[pos:end], 16, 32)
	if end < len(text) && isSpace(text[end]) {
		end++
	}
	return string(rune(code)), end
}

func isSpace(c byte) bool { return strings.IndexByte(" \t\r\n\f", c) >= 0 }

// brackets returns what is in the round ones that start here.
func (r *selectorReader) brackets() (inside string, is, ok bool) {
	if r.peek() != '(' {
		return "", false, true
	}
	end := closing(r.text, r.pos)
	if end == len(r.text) {
		return "", true, false
	}
	inside = r.text[r.pos+1 : end]
	r.pos = end + 1
	return inside, true, true
}

func (r *selectorReader) attr() (one simple, ok bool) {
	end := closing(r.text, r.pos)
	if end == len(r.text) {
		return one, false
	}
	in := &selectorReader{text: r.text[r.pos+1 : end]}
	r.pos = end + 1
	in.space()
	if strings.HasPrefix(in.text[in.pos:], "*|") {
		in.pos += 2
	}
	one = simple{kind: anAttr, name: strings.ToLower(in.name())}
	in.space()
	switch c := in.peek(); {
	case one.name == "":
		return one, false
	case c == 0:
		return one, true
	case c == '=':
		one.op = c
		in.pos++
	case strings.IndexByte("~|^$*", c) >= 0 && strings.HasPrefix(in.text[in.pos+1:], "="):
		one.op = c
		in.pos += 2
	default:
		return one, false
	}
	in.space()
	if c := in.peek(); c == '"' || c == '\'' {
		n := in.pos + 1
		for n < len(in.text) && in.text[n] != c {
			if in.text[n] == '\\' {
				n++
			}
			n++
		}
		if n >= len(in.text) {
			return one, false
		}
		one.value = unescape(in.text[in.pos+1 : n])
		in.pos = n + 1
	} else if one.value = in.name(); one.value == "" {
		return one, false
	}
	in.space()
	switch strings.ToLower(in.text[in.pos:]) {
	case "":
	case "i":
		one.isFolded = true
	case "s":
	default:
		return one, false
	}
	one.isFolded = one.isFolded || isFoldedAttr[one.name]
	return one, true
}

// isFoldedAttr has the attributes of HTML whose values mean the same in capital letters.
var isFoldedAttr = map[string]bool{"type": true, "dir": true, "lang": true, "method": true, "checked": true, "disabled": true, "readonly": true, "rel": true, "media": true}

func unescape(text string) string {
	if !strings.Contains(text, `\`) {
		return text
	}
	var out strings.Builder
	for i := 0; i < len(text); {
		if text[i] == '\\' && i+1 < len(text) {
			var letter string
			letter, i = escaped(text, i+1)
			out.WriteString(letter)
			continue
		}
		out.WriteByte(text[i])
		i++
	}
	return out.String()
}

// state reads what is behind a single colon.
func (r *selectorReader) state(name, inside string, hasInside bool) (one simple, w weight, ok bool) {
	switch name {
	case "is", "where", "not", "matches", "-webkit-any", "-moz-any":
		if !hasInside {
			return one, w, false
		}
		in := &selectorReader{text: inside, outer: r.outer}
		one = simple{kind: anyOf}
		if name == "not" {
			one.kind = noneOf
		}
		if one.lists, ok = in.list(false); !ok || in.pos < len(inside) {
			if name == "not" {
				return one, w, false
			}
			one.lists = nil // a browser leaves out what it can't read here
		}
		if name != "where" {
			w = heaviest(one.lists)
		}
		return one, w, true
	case "has":
		one = simple{kind: aState, name: name, value: inside}
		if all, ok := (&selectorReader{text: inside, outer: r.outer}).list(true); ok {
			w = heaviest(all)
		}
		return one, w, hasInside
	}
	w[1] = 1
	return simple{kind: aState, name: name, value: inside}, w, true
}

// heaviest returns the weight of a list: that of the most specific one in it.
func heaviest(all []*selector) (w weight) {
	for _, s := range all {
		if slices.Compare(s.weight[:], w[:]) > 0 {
			w = s.weight
		}
	}
	return w
}

// closing returns where the bracket at pos is closed, or the length of the text.
func closing(text string, pos int) int {
	depth := 0
	for i := pos; i < len(text); i++ {
		switch c := text[i]; c {
		case '\\':
			i++
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth--; depth == 0 {
				return i
			}
		case '"', '\'':
			for i++; i < len(text) && text[i] != c; i++ {
				if text[i] == '\\' {
					i++
				}
			}
		}
	}
	return len(text)
}

// keys returns what an element needs for a part, one of these: ".card", "#menu", "[open", "li",
// or "*" for one that is known by nothing of that.
func (p part) keys() []string {
	best, all := 0, []string{"*"}
	better := func(rank int, keys ...string) {
		if rank > best {
			best, all = rank, keys
		}
	}
	for _, one := range p.all {
		switch one.kind {
		case anID:
			better(5, "#"+one.name)
		case aClass:
			better(4, "."+one.name)
		case anAttr:
			if one.name != "class" {
				better(3, "["+one.name)
			}
		case aTag:
			better(2, one.name)
		case aState:
			if one.name == "root" {
				better(2, "html")
			}
		case anyOf:
			var keys []string
			for _, s := range one.lists {
				keys = append(keys, s.parts[len(s.parts)-1].keys()...)
			}
			if !slices.Contains(keys, "*") {
				slices.Sort(keys)
				better(1, slices.Compact(keys)...)
			}
		}
	}
	return all
}

// ---- which elements a selector is for ----

// maxTries is how often to try to fit a part of a selector to an element. One such as
// "div div div div" can fit in very many ways.
const maxTries = 1 << 10

type matcher struct{ tries int }

func (m *matcher) isFor(s *selector, e *Element) Is { return m.upTo(s, len(s.parts)-1, e) }

// upTo is isFor for the parts of a selector up to i.
func (m *matcher) upTo(s *selector, i int, e *Element) Is {
	if m.tries++; m.tries > maxTries {
		return Maybe
	}
	is := m.fits(s.parts[i], e)
	if is == No || i == 0 {
		return is
	}
	best := No
	switch s.parts[i].by {
	case '>':
		if e.Around != nil {
			best = m.upTo(s, i-1, e.Around)
		}
	case ' ':
		for up := e.Around; up != nil && best < Yes; up = up.Around {
			best = max(best, m.upTo(s, i-1, up))
		}
	case '+', '~':
		// The one before it can depend on a condition, and then another one is before it.
		for o := e.Before; o != nil && best == No; o = o.Before {
			best = min(Maybe, m.upTo(s, i-1, o))
		}
	}
	return min(is, best)
}

// fits reports whether an element can be the one that a part of a selector is about.
func (m *matcher) fits(p part, e *Element) Is {
	is := Yes
	for _, one := range p.all {
		if is = min(is, m.simple(one, e)); is == No {
			return No
		}
	}
	return is
}

func (m *matcher) simple(one simple, e *Element) Is {
	switch one.kind {
	case aTag:
		return e.isTag(one.name)
	case aClass:
		return e.class(one.name)
	case anID:
		return e.compare(simple{name: "id", op: '=', value: one.name})
	case anAttr:
		return e.compare(one)
	case anyOf, noneOf:
		best := No
		for _, s := range one.lists {
			if best = max(best, m.isFor(s, e)); best == Yes {
				break
			}
		}
		if one.kind == noneOf {
			return best.not()
		}
		return best
	}
	return e.state(one.name, one.value)
}

// compare reports whether an attribute is as a selector wants it.
func (e *Element) compare(one simple) Is {
	if one.name == "class" {
		return e.compareClass(one)
	}
	a := e.attr(one.name)
	if one.op == 0 || a.Is == No {
		return a.Is
	}
	if a.IsOpen {
		return Maybe
	}
	return min(a.Is, isIf(one.isLike(a.Value)))
}

// isLike reports whether a value is as the selector wants it.
func (one simple) isLike(value string) bool {
	want := one.value
	if one.isFolded {
		value, want = strings.ToLower(value), strings.ToLower(want)
	}
	switch one.op {
	case '=':
		return value == want
	case '~':
		return want != "" && slices.Contains(strings.Fields(value), want)
	case '|':
		return value == want || strings.HasPrefix(value, want+"-")
	case '^':
		return want != "" && strings.HasPrefix(value, want)
	case '$':
		return want != "" && strings.HasSuffix(value, want)
	}
	return want != "" && strings.Contains(value, want)
}

func (e *Element) compareClass(one simple) Is {
	switch {
	case one.op == 0:
		return max(isIf(len(e.Classes) > 0), min(Maybe, isIf(e.IsOpen || len(e.Perhaps) > 0)))
	case one.op == '~' && !one.isFolded:
		return e.class(one.value)
	case e.IsOpen || len(e.Perhaps) > 0:
		return Maybe
	}
	return isIf(one.isLike(strings.Join(e.Classes, " ")))
}

// isOff has the states that an element is not in before somebody does something.
var isOff = map[string]bool{
	"hover": true, "focus": true, "focus-visible": true, "focus-within": true, "active": true, "visited": true,
	"target": true, "target-within": true, "user-invalid": true, "user-valid": true, "popover-open": true, "modal": true,
	"fullscreen": true, "-webkit-full-screen": true, "autofill": true, "-webkit-autofill": true, "picture-in-picture": true,
	"playing": true, "seeking": true, "buffering": true, "stalled": true, "volume-locked": true,
	"host": true, "host-context": true, "current": true, "past": true, "future": true,
	"-moz-focusring": true, "-moz-ui-invalid": true, "-moz-ui-valid": true, "active-view-transition": true,
}

// offIn has what is in :has(…) for something that is so only once somebody does something.
var offIn = []string{":checked", ":hover", ":focus", ":active", ":popover-open", ":modal", "[open", ":open", ":target", ":user-invalid", ":autofill"}

func (e *Element) state(name, value string) Is {
	if isOff[name] {
		return No
	}
	isField := func() Is { return e.isTag("button", "input", "select", "textarea", "optgroup", "option", "fieldset") }
	isDisabled := func() Is {
		is := e.has("disabled")
		for up := e.Around; up != nil && is < Yes; up = up.Around {
			if up.Tag == "fieldset" {
				is = max(is, min(Maybe, up.has("disabled"))) // not in its legend
			}
		}
		return is
	}
	switch name {
	case "root", "scope":
		if e.Around != nil {
			return No
		}
		return e.isTag("html")
	case "link", "any-link":
		return min(e.isTag("a", "area"), e.has("href"))
	case "checked":
		return max(min(e.isTag("input"), e.has("checked")), min(e.isTag("option"), e.has("selected")))
	case "disabled":
		return min(isField(), isDisabled())
	case "enabled":
		return min(isField(), isDisabled().not())
	case "required":
		return min(e.isTag("input", "select", "textarea"), e.has("required"))
	case "optional":
		if e.Tag == "button" {
			return Maybe // it is in Chrome, and the standard says no
		}
		return min(e.isTag("input", "select", "textarea"), e.has("required").not())
	case "open":
		return min(e.isTag("details", "dialog", "select"), e.has("open"))
	case "defined":
		if e.Tag != "" && !strings.Contains(e.Tag, "-") {
			return Yes
		}
	case "dir":
		for up := e; up != nil; up = up.Around {
			switch a := up.attr("dir"); {
			case a.Is == Yes && !a.IsOpen && a.Value != "auto":
				return isIf(strings.EqualFold(a.Value, strings.TrimSpace(value)))
			case a.Is != No:
				return Maybe
			}
		}
		return isIf(strings.EqualFold(strings.TrimSpace(value), "ltr"))
	case "has":
		if slices.ContainsFunc(offIn, func(off string) bool { return strings.Contains(value, off) }) {
			return No
		}
	}
	return Maybe
}
