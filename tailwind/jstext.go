package tailwind

// The part of JavaScript's library that is about texts, regular expressions
// (jsregex.go matches them) and numbers. See jslib.go.

import (
	"iter"
	"math"
	"math/bits"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/jsuri"
)

// ---- texts ----

// stringFunction finds what String has.
func stringFunction(name string) func(c *jsCall) any {
	switch name {
	case "fromCharCode":
		return func(c *jsCall) any {
			units := make([]uint16, len(c.args))
			for i, v := range c.args {
				units[i] = uint16(toInt32(c.m.num(c.at, v)))
			}
			return c.m.text(c.at, units)
		}
	case "raw":
		return rawText
	case "fromCodePoint":
		return func(c *jsCall) any {
			var units []uint16
			for _, v := range c.args {
				x := c.m.num(c.at, v)
				if x != math.Trunc(x) || x < 0 || x > unicode.MaxRune {
					c.m.fail(c.at, "String.fromCodePoint() needs the numbers of characters")
				}
				if units = append(units, uint16(x)); x > 0xFFFF {
					r1, r2 := utf16.EncodeRune(rune(x))
					units = append(units[:len(units)-1], uint16(r1), uint16(r2))
				}
			}
			return c.m.text(c.at, units)
		}
	}
	return nil
}

// templateStrings are what a function gets first that stands before a template: a list, which
// is the same one each time.
func (m *jsModule) templateStrings(x *jsread.TemplateStrings) any {
	if l, ok := m.run.templates[x]; ok {
		return l
	}
	l, raw := &jsList{frozen: true}, &jsList{frozen: true}
	for i, text := range x.Strings {
		raw.items = append(raw.items, x.Raw[i])
		if x.Bad[i] {
			l.items = append(l.items, nil)
		} else {
			l.items = append(l.items, text)
		}
	}
	m.run.addProps(l).put("raw", raw, hidden|readOnly|permanent)
	if m.run.templates == nil {
		m.run.templates = map[*jsread.TemplateStrings]*jsList{}
	}
	m.run.templates[x] = l
	return l
}

// rawText is String.raw({ raw }, ...values).
func rawText(c *jsCall) any {
	if isNullish(c.arg(0)) {
		c.m.fail(c.at, "String.raw() needs an object, not %s", jsToString(c.arg(0)))
	}
	raw := c.m.property(c.arg(0), "raw", c.at)
	if isNullish(raw) {
		c.m.fail(c.at, "String.raw() needs an object with the property raw")
	}
	n := c.m.num(c.at, c.m.property(raw, "length", c.at))
	var b strings.Builder
	for i := 0; float64(i)+1 <= n; i++ {
		before := b.Len()
		if i > 0 && i < len(c.args) {
			b.WriteString(c.m.str(c.at, c.args[i]))
		}
		b.WriteString(c.m.str(c.at, c.m.property(raw, strconv.Itoa(i), c.at)))
		c.m.grow(c.at, b.Len(), b.Len()-before)
	}
	return b.String()
}

func stringMethod(name string) func(c *jsCall) any {
	units := func(c *jsCall) jsText { return c.m.units(c.at, c.this.(string)) }
	switch name {
	case "at", "charAt", "charCodeAt", "codePointAt":
		outside := map[string]any{"charAt": "", "charCodeAt": math.NaN()}[name]
		return func(c *jsCall) any {
			s, i := units(c), c.integer(0, 0)
			if name == "at" && i < 0 {
				i += float64(s.len())
			}
			if i < 0 || i >= float64(s.len()) {
				return outside
			}
			at := int(i)
			switch name {
			case "charCodeAt":
				return number(float64(s.unit(at)))
			case "codePointAt":
				if at+1 < s.len() {
					if r := utf16.DecodeRune(rune(s.unit(at)), rune(s.unit(at+1))); r != unicode.ReplacementChar {
						return float64(r)
					}
				}
				return number(float64(s.unit(at)))
			}
			return c.m.cut(c.at, s, at, at+1)
		}
	case "concat":
		return func(c *jsCall) any {
			s := c.this.(string)
			for i := range c.args {
				s += c.str(i)
				c.m.grow(c.at, len(s), len(s))
			}
			return s
		}
	case "endsWith", "includes", "indexOf", "lastIndexOf", "startsWith":
		return func(c *jsCall) any {
			if _, ok := c.arg(0).(*RegExp); ok && !strings.HasSuffix(name, "ndexOf") {
				c.m.fail(c.at, "%s() needs a text, not a regular expression", name)
			}
			s, sub := units(c), c.m.units(c.at, c.str(0))
			at := func(def float64) int { return int(min(max(0, c.integer(1, def)), float64(s.len()))) }
			switch name {
			case "endsWith":
				to := at(float64(s.len()))
				return to >= sub.len() && s.has(sub, to-sub.len())
			case "startsWith":
				from := at(0)
				return s.len()-from >= sub.len() && s.has(sub, from)
			case "lastIndexOf":
				from := s.len()
				if v := c.arg(1); v != nil && !math.IsNaN(c.m.num(c.at, v)) {
					from = at(0)
				}
				return number(float64(c.m.lastIndex(s, sub, min(from, s.len()-sub.len()))))
			}
			i := c.m.index(c.at, s, sub, at(0))
			if name == "includes" {
				return i >= 0
			}
			return number(float64(i))
		}
	case "localeCompare":
		return (*jsCall).localeCompare
	case "match", "matchAll", "search":
		return func(c *jsCall) any {
			re, ok := c.arg(0).(*RegExp)
			switch {
			case ok && name == "matchAll" && !strings.Contains(re.Flags, "g"):
				c.m.fail(c.at, `matchAll() needs a regular expression with the flag "g"`)
			case !ok:
				re = &RegExp{}
				if c.arg(0) != nil {
					re.Source = c.str(0)
				}
				if name == "matchAll" {
					re.Flags = "g"
				}
			}
			s := c.m.search(c.at, re, c.this.(string))
			switch {
			case name == "search":
				if found := s.from(0); found != nil {
					return float64(found[0])
				}
				return -1.0
			case !s.global:
				return s.result(s.next(re))
			}
			if name == "matchAll" {
				var all [][]int
				for found := range s.all(c.m.run.lastIndex[re]) {
					all = append(all, slices.Clone(found))
				}
				i := -1
				return &jsIter{func() (any, bool) {
					if i++; i < len(all) {
						return s.result(all[i]), true
					}
					i = pastEnd
					return nil, false
				}}
			}
			delete(c.m.run.lastIndex, re)
			var all []any
			for found := range s.all(0) {
				all = append(all, s.group(found))
			}
			if all == nil {
				return jsread.Null{}
			}
			return &jsList{items: all}
		}
	case "padEnd", "padStart":
		return func(c *jsCall) any {
			fill := " "
			if c.arg(1) != nil {
				fill = c.str(1)
			}
			missing := c.integer(0, 0) - float64(units(c).len())
			if missing <= 0 || fill == "" {
				return c.this
			}
			c.m.newItems(c.at, missing)
			fill = strings.Repeat(fill, int(missing)/c.m.units(c.at, fill).len()+1)
			pad := c.m.cut(c.at, c.m.units(c.at, fill), 0, int(missing)).(string)
			if name == "padStart" {
				return pad + c.this.(string)
			}
			return c.this.(string) + pad
		}
	case "repeat":
		return func(c *jsCall) any {
			s, n := c.this.(string), c.integer(0, 0)
			if n < 0 || math.IsInf(n, 1) {
				c.m.fail(c.at, "repeat() needs a number that is not negative")
			}
			if s == "" {
				return ""
			}
			length := int(min(n*float64(len(s)), maxJSLength+1))
			c.m.grow(c.at, length, length)
			return strings.Repeat(s, int(n))
		}
	case "replace", "replaceAll":
		return func(c *jsCall) any { return c.replace(name == "replaceAll") }
	case "slice":
		return func(c *jsCall) any {
			s := units(c)
			from, to := c.position(0, s.len(), 0), c.position(1, s.len(), float64(s.len()))
			return c.m.cut(c.at, s, min(from, to), to)
		}
	case "split":
		return (*jsCall).split
	case "substr":
		return func(c *jsCall) any {
			s := units(c)
			from := c.position(0, s.len(), 0)
			n := min(max(0, c.integer(1, math.Inf(1))), float64(s.len()-from))
			return c.m.cut(c.at, s, from, from+int(n))
		}
	case "substring":
		return func(c *jsCall) any {
			s := units(c)
			clamp := func(p float64) int { return int(min(max(0, p), float64(s.len()))) }
			from, to := clamp(c.integer(0, 0)), clamp(c.integer(1, float64(s.len())))
			return c.m.cut(c.at, s, min(from, to), max(from, to))
		}
	case "toLocaleLowerCase", "toLocaleUpperCase":
		return func(c *jsCall) any { return c.inLanguage(name) }
	case "toLowerCase", "toUpperCase":
		return func(c *jsCall) any {
			if name == "toLowerCase" {
				return c.m.lower(c.at, c.this.(string))
			}
			s := c.this.(string)
			if !c.m.plainLetters(c.at, name, s) {
				s = strings.ReplaceAll(s, "ß", "ss")
			}
			return strings.ToUpper(s)
		}
	case "trim":
		return func(c *jsCall) any { return c.trimmed(jsTrim(c.this.(string))) }
	case "trimEnd", "trimRight":
		return func(c *jsCall) any { return c.trimmed(strings.TrimRightFunc(c.this.(string), isSpaceRune)) }
	case "trimLeft", "trimStart":
		return func(c *jsCall) any { return c.trimmed(strings.TrimLeftFunc(c.this.(string), isSpaceRune)) }
	}
	return nil
}

// trimmed is for what is left of a text without the spaces around it.
func (c *jsCall) trimmed(s string) string {
	c.m.looks(len(c.this.(string)) - len(s))
	return s
}

// lower is s.toLowerCase().
func (m *jsModule) lower(at jsread.Stmt, s string) string {
	m.plainLetters(at, "toLowerCase", s)
	return strings.ToLower(s)
}

// plainLetters stops at letters that become two, or another one at the end of a word, and
// where Go and Node can know different versions of Unicode. It reports whether all are ASCII.
func (m *jsModule) plainLetters(at jsread.Stmt, method, s string) (ascii bool) {
	m.grow(at, len(s), 4*len(s))
	if isASCII(s) {
		return true
	}
	m.looks(16 * len(s))
	for _, r := range s {
		if strings.ContainsRune("ŉǰΐΰİΣ", r) || r > 0x0530 && unicode.In(r, unicode.Lu, unicode.Ll, unicode.Lt) {
			m.unsupported(at, "."+method+" of "+strconv.Quote(string(r)))
		}
	}
	return false
}

func isSpaceRune(r rune) bool { return r < 0x10000 && isJSSpace(uint16(r)) }

func (c *jsCall) split() any {
	in, out := c.m.units(c.at, c.this.(string)), &jsList{}
	limit := uint32(math.MaxUint32)
	if v := c.arg(1); v != nil {
		limit = uint32(toInt32(c.m.num(c.at, v)))
	}
	add := func(v any) (more bool) {
		if uint32(len(out.items)) < limit {
			out.items = append(out.items, v)
		}
		return uint32(len(out.items)) < limit
	}
	re, isRE := c.arg(0).(*RegExp)
	switch {
	case c.arg(0) == nil:
		add(c.this)
	case isRE:
		// it looks at every place, also with the flag y
		s := c.m.search(c.at, &RegExp{re.Source, strings.ReplaceAll(re.Flags, "y", "")}, in.s)
		state := s.begin()
		defer s.end(state)
		if in.len() == 0 {
			if !s.re.find(state, 0) {
				add("")
			}
			break
		}
		start := 0
		for i := 0; s.re.find(state, i) && state.caps[0] < in.len(); {
			if i = state.caps[0]; state.end == start {
				i++
				continue
			}
			more := add(c.m.cut(c.at, in, start, i))
			start, i = state.end, state.end
			for g := 2; g < len(state.caps) && more; g += 2 {
				more = add(s.group(state.caps[g:]))
			}
			if !more {
				return out
			}
		}
		add(c.m.cut(c.at, in, start, in.len()))
	default:
		sep := c.m.units(c.at, c.str(0))
		if sep.s == "" {
			for i := range in.len() {
				if !add(c.m.cut(c.at, in, i, i+1)) {
					break
				}
			}
			break
		}
		start := 0
		for i := c.m.index(c.at, in, sep, 0); i >= 0; i = c.m.index(c.at, in, sep, start) {
			if !add(c.m.cut(c.at, in, start, i)) {
				return out
			}
			start = i + sep.len()
		}
		add(c.m.cut(c.at, in, start, in.len()))
	}
	c.m.grow(c.at, len(out.items), 4*itemSize*len(out.items))
	return out
}

func (c *jsCall) replace(all bool) any {
	re, isRE := c.arg(0).(*RegExp)
	sub := ""
	if !isRE {
		sub = c.str(0)
	} else if all && !strings.Contains(re.Flags, "g") {
		c.m.fail(c.at, `replaceAll() needs a regular expression with the flag "g"`)
	}
	with, change := "", isFunction(c.arg(1))
	if !change {
		with = c.m.str(c.at, c.arg(1))
	}
	in := c.m.units(c.at, c.this.(string))
	var search jsSearch
	var quick *jsQuick
	if isRE {
		search = c.m.search(c.at, re, in.s)
		if quick = search.re.quick; search.global {
			delete(c.m.run.lastIndex, re)
			all = true
		}
	} else if sub != "" {
		quick = &jsQuick{text: sub}
	}
	if quick != nil && !change && in.units == nil && !strings.Contains(with, "$") {
		if text, ok := quick.replace(c.m, c.at, in.s, with, all); ok {
			return text
		}
		return c.this
	}
	return c.replaceEach(in, search, sub, with, change, all)
}

// replaceEach replaces what search finds, or sub if it has no expression, by with, or by what
// a function makes of it.
func (c *jsCall) replaceEach(in jsText, search jsSearch, sub, with string, change, all bool) any {
	out := jsPieces{of: in}
	var names []string
	var found iter.Seq[[]int]
	switch {
	case search.re == nil:
		found = c.places(in, c.m.units(c.at, sub))
	case search.global:
		names, found = search.re.names, search.all(0)
	default:
		names = search.re.names
		found = func(yield func([]int) bool) {
			if match := search.next(c.arg(0).(*RegExp)); match != nil {
				yield(match)
			}
		}
	}
	if change && all { // a function is only called when all of them are found
		var list [][]int
		for match := range found {
			list = append(list, slices.Clone(match))
		}
		found = slices.Values(list)
	}
	end := -1
	for match := range found {
		if end < 0 {
			end = 0
			out.bytes.Grow(len(out.of.s) + len(out.of.s)/4)
		}
		before := out.len()
		out.cut(end, match[0])
		if change {
			out.add(c.m.str(c.at, c.m.call(c.at, c.arg(1), c.found(out.of, match, names))))
		} else {
			out.expand(with, match, names)
		}
		end = match[1]
		c.m.grow(c.at, out.len(), 2*(out.len()-before))
		if !all {
			break
		}
	}
	if end < 0 {
		return c.this
	}
	out.cut(end, out.of.len())
	return out.text(c.m, c.at)
}

// places yields where a text stands in another one, in the form of jsSearch.all.
func (c *jsCall) places(in, sub jsText) iter.Seq[[]int] {
	return func(yield func([]int) bool) {
		for i := c.m.index(c.at, in, sub, 0); i >= 0; {
			end := i + sub.len()
			if !yield([]int{i, end}) {
				return
			}
			if end == i {
				end++
			}
			if end > in.len() {
				return
			}
			i = c.m.index(c.at, in, sub, end)
		}
	}
}

// found is what a function gets that makes the text to put in the place of a match.
func (c *jsCall) found(in jsText, match []int, names []string) []any {
	args := make([]any, 0, len(match)/2+3)
	for g := 0; g < len(match); g += 2 {
		args = append(args, c.m.group(c.at, in, match[g:]))
	}
	args = append(args, number(float64(match[0])), c.this)
	if names != nil {
		args = append(args, c.m.namedGroups(c.at, in, match, names))
	}
	return args
}

// ---- regular expressions ----

// jsSearch looks for a regular expression in a text.
type jsSearch struct {
	m      *jsModule
	at     jsread.Stmt
	re     *jsRegex
	in     jsText
	global bool // the flag g
	goesOn bool // the flag g or y: exec() begins where its last match ended
}

func (m *jsModule) search(at jsread.Stmt, r *RegExp, text string) jsSearch {
	re := m.run.regexps[*r]
	if re == nil { // a literal in a function is another one each time
		if m.run.regexps == nil {
			m.run.regexps = map[RegExp]*jsRegex{}
		}
		m.run.steps += 8 * len(r.Source)
		re, _ = compileJSRegexFlags(r.Source, r.Flags)
		m.run.regexps[*r] = re
	}
	in := m.units(at, text)
	if re == nil || re.inexact || strings.Contains(r.Flags, "d") ||
		re.flags.unicode && slices.ContainsFunc(in.units, func(u uint16) bool { return utf16.IsSurrogate(rune(u)) }) {
		m.unsupported(at, "using the regular expression "+r.String())
	}
	return jsSearch{m, at, re, in, strings.Contains(r.Flags, "g"), strings.ContainsAny(r.Flags, "gy")}
}

// begin makes a state to look at the text with. That of the last search is used again, except in
// a search that goes on meanwhile.
func (s *jsSearch) begin() *reState {
	state := s.re.last
	if s.re.last = nil; state == nil {
		state = s.re.newState()
	}
	state.m, state.at = s.m, s.at
	if in := s.m.wide(s.in, state.short); s.in.units == nil && len(in) <= shortText {
		state.short = in
		state.begin(in)
	} else {
		state.begin(in)
	}
	return state
}

// quick returns another way to look at the text, if there is one, which is nil if nothing in it can
// match. It counts as the steps that this takes.
func (s *jsSearch) quick() (quick *jsQuick, ok bool) {
	switch {
	case s.re.quick != nil && s.in.units == nil:
		quick = s.re.quick
	case strings.Contains(s.in.s, s.re.text):
		return nil, false
	}
	s.m.looks(len(s.in.s))
	return quick, true
}

func (s *jsSearch) end(state *reState) {
	state.in = nil
	s.re.last = state
}

// from finds the first match that starts at a unit or later: where it starts and
// ends, and the same for each group.
func (s *jsSearch) from(start int) (found []int) {
	if quick, ok := s.quick(); ok {
		if from, to := quick.find(s.in.s, start); from >= 0 {
			return []int{from, to}
		}
		return nil
	}
	state := s.begin()
	if s.re.find(state, start) {
		found = slices.Clone(state.caps)
	}
	s.end(state)
	return found
}

// all yields all matches from a unit on, each as from does it. What it yields only stays that
// until the next one.
func (s *jsSearch) all(start int) iter.Seq[[]int] {
	return func(yield func([]int) bool) {
		if quick, ok := s.quick(); ok {
			var found [2]int
			for from, to := quick.find(s.in.s, start); from >= 0; from, to = quick.find(s.in.s, to) {
				if found = [2]int{from, to}; !yield(found[:]) {
					return
				}
				s.m.run.count(s.m, s.at)
			}
			return
		}
		state := s.begin()
		for s.re.find(state, start) && yield(state.caps) {
			if start = state.caps[1]; start == state.caps[0] {
				start++
			}
		}
		s.end(state)
	}
}

func (s *jsSearch) group(m []int) any { return s.m.group(s.at, s.in, m) }

// group is the text of a group, or undefined.
func (m *jsModule) group(at jsread.Stmt, in jsText, g []int) any {
	if g[0] < 0 {
		return nil
	}
	return m.cut(at, in, g[0], g[1])
}

func (m *jsModule) namedGroups(at jsread.Stmt, in jsText, found []int, names []string) any {
	if names == nil {
		return nil
	}
	o := m.create(at, jsread.Null{})
	for g, name := range names {
		if name != "" {
			o.Set(name, m.group(at, in, found[2*g:]))
		}
	}
	return o
}

// result is what re.exec(text) returns for a match.
func (s *jsSearch) result(m []int) any {
	if m == nil {
		return jsread.Null{}
	}
	out := &jsList{items: make([]any, 0, len(m)/2)}
	for g := 0; g < len(m); g += 2 {
		out.items = append(out.items, s.group(m[g:]))
	}
	out.props = ownObj("index", number(float64(m[0])), "input", s.in.s, "groups", s.m.namedGroups(s.at, s.in, m, s.re.names))
	return out
}

func regexpMethod(name string) func(c *jsCall) any {
	switch name {
	case "exec", "test":
		return func(c *jsCall) any {
			re := c.this.(*RegExp)
			s := c.m.search(c.at, re, c.str(0))
			found := s.next(re)
			if name == "test" {
				return found != nil
			}
			return s.result(found)
		}
	}
	return nil
}

// next finds the match that re.exec() finds.
func (s *jsSearch) next(re *RegExp) (found []int) {
	if !s.goesOn {
		return s.from(0)
	}
	found = s.from(s.m.run.lastIndex[re])
	next := 0
	if found != nil {
		next = found[1]
	}
	s.m.run.goOnFrom(re, next)
	return found
}

// goOnFrom sets the lastIndex of a regular expression.
func (r *jsRun) goOnFrom(re *RegExp, i int) {
	if i == 0 {
		delete(r.lastIndex, re)
		return
	}
	if r.lastIndex == nil {
		r.lastIndex = map[*RegExp]int{}
	}
	r.lastIndex[re] = i
}

// newRegExp is new RegExp(source, flags).
func newRegExp(c *jsCall) any {
	re := &RegExp{Source: "(?:)"}
	if old, ok := c.arg(0).(*RegExp); ok {
		re.Source, re.Flags = old.Source, old.Flags
	} else if s := ""; c.arg(0) != nil {
		if s = c.str(0); s != "" {
			re.Source = escapeSlashes(s)
		}
	}
	if c.arg(1) != nil {
		re.Flags = c.str(1)
	}
	for i, flag := range re.Flags {
		if strings.ContainsRune(re.Flags[:i], flag) {
			c.m.fail(c.at, "a regular expression has the flag %q twice", flag)
		}
	}
	c.m.run.steps += 8 * len(re.Source)
	if _, err := compileJSRegexFlags(re.Source, re.Flags); err != nil {
		c.m.unsupported(c.at, "the regular expression "+re.String())
	}
	return re
}

// escapeSlashes writes the text of a regular expression as it is between two
// slashes, which its source shows.
func escapeSlashes(s string) string {
	var b strings.Builder
	class := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s) && s[i+1] != '\n' && s[i+1] != '\r':
			b.WriteByte(c)
			i++
			b.WriteByte(s[i])
			continue
		case c == '[':
			class = true
		case c == ']':
			class = false
		case c == '/' && !class:
			b.WriteByte('\\')
		case c == '\n':
			b.WriteString(`\n`)
			continue
		case c == '\r':
			b.WriteString(`\r`)
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// ---- numbers ----

func numberMethod(name string) func(c *jsCall) any {
	switch name {
	case "toLocaleString":
		return (*jsCall).localeNumber
	case "toFixed":
		return func(c *jsCall) any {
			digits := c.integer(0, 0)
			if digits < 0 || digits > 100 {
				c.m.fail(c.at, "toFixed() needs a number from 0 to 100")
			}
			return jsmath.ToFixed(c.this.(float64), int(digits))
		}
	case "toPrecision":
		return func(c *jsCall) any {
			x := c.this.(float64)
			if c.arg(0) == nil {
				return jsmath.Format(x)
			}
			digits := c.integer(0, 0)
			if x-x != 0 {
				return jsmath.Format(x)
			}
			if digits < 1 || digits > 100 {
				c.m.fail(c.at, "toPrecision() needs a number from 1 to 100")
			}
			return jsmath.ToPrecision(x, int(digits))
		}
	case "toString":
		return func(c *jsCall) any {
			base := c.integer(0, 10)
			if base < 2 || base > 36 {
				c.m.fail(c.at, "toString() needs a base from 2 to 36")
			}
			return jsmath.ToBase(c.this.(float64), int(base))
		}
	}
	return nil
}

// numberFunction finds what Number has.
func numberFunction(name string) func(c *jsCall) any {
	is := func(f func(x float64) bool) func(c *jsCall) any {
		return func(c *jsCall) any { x, ok := c.arg(0).(float64); return ok && f(x) }
	}
	switch name {
	case "isFinite":
		return is(func(x float64) bool { return x-x == 0 })
	case "isInteger":
		return is(func(x float64) bool { return x-x == 0 && x == math.Trunc(x) })
	case "isNaN":
		return is(func(x float64) bool { return x != x })
	case "isSafeInteger":
		return is(func(x float64) bool { return x == math.Trunc(x) && math.Abs(x) <= maxSafeInteger })
	case "parseFloat":
		return (*jsCall).parseFloat
	case "parseInt":
		return (*jsCall).parseInt
	}
	return nil
}

func (c *jsCall) parseFloat() any {
	return jsmath.ParseFloat(c.str(0))
}

func (c *jsCall) parseInt() any {
	return jsmath.ParseInt(c.str(0), toInt32(c.m.num(c.at, orZero(c.arg(1)))))
}

func orZero(v any) any {
	if v == nil {
		return 0.0
	}
	return v
}

// toInt32 is a number as the operators for bits take it.
func toInt32(x float64) int32 {
	if x-x != 0 {
		return 0
	}
	const all = 1 << 32
	x = math.Mod(math.Trunc(x), all)
	if x < 0 {
		x += all
	}
	return int32(uint32(x))
}

var mathObject = &jsHost{name: "Math", library: true, methods: mathFunction, props: NewObj(
	"E", math.E, "LN10", math.Ln10, "LN2", math.Ln2, "LOG10E", math.Log10E, "LOG2E", math.Log2E,
	"PI", math.Pi, "SQRT1_2", math.Sqrt2/2, "SQRT2", math.Sqrt2,
)}

// mathFunction finds what Math has, except what is random or can differ in the
// last digit.
func mathFunction(name string) func(c *jsCall) any {
	one := func(f func(x float64) float64) func(c *jsCall) any {
		return func(c *jsCall) any { return f(c.m.num(c.at, c.arg(0))) }
	}
	angle := func(f func(x float64) float64) func(c *jsCall) any {
		return func(c *jsCall) any {
			x := c.m.num(c.at, c.arg(0))
			if math.Abs(x) > 800_000 {
				c.m.unsupported(c.at, "Math."+name+"() of so large a number") // see jsmath
			}
			return f(x)
		}
	}
	switch name {
	case "abs":
		return one(math.Abs)
	case "acos":
		return one(jsmath.Acos)
	case "asin":
		return one(jsmath.Asin)
	case "atan":
		return one(jsmath.Atan)
	case "atan2":
		return func(c *jsCall) any { return jsmath.Atan2(c.m.num(c.at, c.arg(0)), c.m.num(c.at, c.arg(1))) }
	case "cbrt":
		return one(jsmath.Cbrt)
	case "ceil":
		return one(math.Ceil)
	case "clz32":
		return one(func(x float64) float64 { return float64(bits.LeadingZeros32(uint32(toInt32(x)))) })
	case "cos":
		return angle(jsmath.Cos)
	case "exp":
		return one(jsmath.Exp)
	case "floor":
		return one(math.Floor)
	case "fround":
		return one(func(x float64) float64 { return float64(float32(x)) })
	case "hypot":
		return func(c *jsCall) any {
			n := make([]float64, len(c.args))
			for i, a := range c.args {
				n[i] = c.m.num(c.at, a)
			}
			return jsmath.Hypot(n...)
		}
	case "imul":
		return func(c *jsCall) any {
			return float64(toInt32(c.m.num(c.at, c.arg(0))) * toInt32(c.m.num(c.at, c.arg(1))))
		}
	case "log":
		return one(jsmath.Log)
	case "log10":
		return one(jsmath.Log10)
	case "log2":
		return one(jsmath.Log2)
	case "max", "min":
		return func(c *jsCall) any {
			result := math.Inf(-1)
			if name == "min" {
				result = math.Inf(1)
			}
			for _, a := range c.args {
				if x := c.m.num(c.at, a); name == "min" {
					result = min(result, x)
				} else {
					result = max(result, x)
				}
			}
			return result
		}
	case "pow":
		return func(c *jsCall) any { return jsmath.Pow(c.m.num(c.at, c.arg(0)), c.m.num(c.at, c.arg(1))) }
	case "round":
		return one(func(x float64) float64 {
			down := math.Floor(x)
			if x-down >= 0.5 {
				return math.Copysign(down+1, x)
			}
			return down
		})
	case "sign":
		return one(func(x float64) float64 {
			if x == 0 || x != x {
				return x
			}
			return math.Copysign(1, x)
		})
	case "sin":
		return angle(jsmath.Sin)
	case "sqrt":
		return one(math.Sqrt)
	case "tan":
		return angle(jsmath.Tan)
	case "trunc":
		return one(math.Trunc)
	}
	return nil
}

func encodeURIComponent(s string) string {
	s = strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
	return strings.NewReplacer("%21", "!", "%27", "'", "%28", "(", "%29", ")", "%2A", "*").Replace(s)
}

// code is one of the functions that write a text in a code, or read it from one.
func (c *jsCall) code(function string) string {
	s, out, ok, mistake := c.str(0), "", true, "URI malformed"
	switch function {
	case "atob":
		out, ok = jsuri.Atob(s)
		mistake = "the text is not in base64"
	case "btoa":
		out, ok = jsuri.Btoa(s)
		mistake = "btoa() has no code for a character of the text"
	case "decodeURI":
		out, ok = jsuri.Decode(s)
	case "decodeURIComponent":
		out, ok = jsuri.DecodeComponent(s)
	case "encodeURI":
		out = jsuri.Encode(s)
	case "encodeURIComponent":
		out = encodeURIComponent(s)
	}
	if !ok {
		c.m.fail(c.at, "%s", mistake)
	}
	c.m.grow(c.at, len(out), 32*len(s)) // it takes longer than to copy them
	return out
}
