package tailwind

// The part of JavaScript's library that is about texts, regular expressions
// (jsregex.go matches them) and numbers. See jslib.go.

import (
	"math"
	"math/big"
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

// text makes a text of UTF-16 units, which JavaScript counts and cuts by. A
// text in Go can't have half of a character.
func (m *jsModule) text(at jsread.Stmt, u []uint16) string {
	for i := 0; i < len(u); i++ {
		if !utf16.IsSurrogate(rune(u[i])) {
			continue
		}
		if i+1 == len(u) || utf16.DecodeRune(rune(u[i]), rune(u[i+1])) == unicode.ReplacementChar {
			m.unsupported(at, "half of a character")
		}
		i++
	}
	m.grow(at, len(u), len(u))
	return utf16Decode(u)
}

// units is the opposite of text. Nobody may change them: those of the last long texts are
// kept, for code that goes through them step by step.
func (m *jsModule) units(at jsread.Stmt, s string) []uint16 {
	long := &m.run.long
	if len(s) > 100 {
		for i := range long.texts {
			if long.texts[i] == s {
				return long.units[i]
			}
		}
	}
	m.grow(at, len(s), 2*len(s))
	u := utf16Encode(s)
	if len(s) > 100 {
		long.texts[long.next], long.units[long.next] = s, u
		long.next = (long.next + 1) % len(long.texts)
	}
	return u
}

func indexUnits(s, sub []uint16, from int) int {
	for i := from; i+len(sub) <= len(s); i++ {
		if slices.Equal(s[i:i+len(sub)], sub) {
			return i
		}
	}
	return -1
}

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
	units := func(c *jsCall) []uint16 { return c.m.units(c.at, c.this.(string)) }
	switch name {
	case "at", "charAt", "charCodeAt", "codePointAt":
		return func(c *jsCall) any {
			s, i := units(c), c.integer(0, 0)
			if name == "at" && i < 0 {
				i += float64(len(s))
			}
			if i < 0 || i >= float64(len(s)) {
				return map[string]any{"at": nil, "charAt": "", "charCodeAt": math.NaN(), "codePointAt": nil}[name]
			}
			u := s[int(i):]
			switch name {
			case "charCodeAt":
				return float64(u[0])
			case "codePointAt":
				if len(u) > 1 {
					if r := utf16.DecodeRune(rune(u[0]), rune(u[1])); r != unicode.ReplacementChar {
						return float64(r)
					}
				}
				return float64(u[0])
			}
			return c.m.text(c.at, u[:1])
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
			s, sub := units(c), utf16Encode(c.str(0))
			at := func(def float64) int { return int(min(max(0, c.integer(1, def)), float64(len(s)))) }
			switch name {
			case "endsWith":
				to := at(float64(len(s)))
				return to >= len(sub) && slices.Equal(s[to-len(sub):to], sub)
			case "startsWith":
				from := at(0)
				return len(s)-from >= len(sub) && slices.Equal(s[from:from+len(sub)], sub)
			case "lastIndexOf":
				from := len(s)
				if v := c.arg(1); v != nil && !math.IsNaN(c.m.num(c.at, v)) {
					from = at(0)
				}
				for i := min(from, len(s)-len(sub)); i >= 0; i-- {
					if slices.Equal(s[i:i+len(sub)], sub) {
						return float64(i)
					}
				}
				return -1.0
			}
			i := indexUnits(s, sub, at(0))
			if name == "includes" {
				return i >= 0
			}
			return float64(i)
		}
	case "localeCompare":
		return func(c *jsCall) any {
			a, b := c.this.(string), c.str(0)
			if a == b {
				return 0.0
			}
			c.m.unsupported(c.at, "."+name)
			return nil
		}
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
				return s.result(s.from(0))
			}
			if name == "matchAll" {
				all := s.all(c.m.run.lastIndex[re])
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
			all := s.all(0)
			if all == nil {
				return jsread.Null{}
			}
			out := &jsList{items: make([]any, len(all))}
			for i, m := range all {
				out.items[i] = c.m.text(c.at, s.in[m[0]:m[1]])
			}
			return out
		}
	case "padEnd", "padStart":
		return func(c *jsCall) any {
			s, fill := units(c), []uint16{' '}
			if c.arg(1) != nil {
				fill = utf16Encode(c.str(1))
			}
			missing := c.integer(0, 0) - float64(len(s))
			if missing <= 0 || len(fill) == 0 {
				return c.this
			}
			c.m.newItems(c.at, missing)
			var pad []uint16
			for len(pad) < int(missing) {
				pad = append(pad, fill...)
			}
			pad = pad[:int(missing)]
			if name == "padStart" {
				return c.m.text(c.at, pad) + c.this.(string)
			}
			return c.this.(string) + c.m.text(c.at, pad)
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
			from, to := c.position(0, len(s), 0), c.position(1, len(s), float64(len(s)))
			return c.m.text(c.at, s[min(from, to):to])
		}
	case "split":
		return (*jsCall).split
	case "substr":
		return func(c *jsCall) any {
			s := units(c)
			from := c.position(0, len(s), 0)
			n := min(max(0, c.integer(1, math.Inf(1))), float64(len(s)-from))
			return c.m.text(c.at, s[from:from+int(n)])
		}
	case "substring":
		return func(c *jsCall) any {
			s := units(c)
			clamp := func(p float64) int { return int(min(max(0, p), float64(len(s)))) }
			from, to := clamp(c.integer(0, 0)), clamp(c.integer(1, float64(len(s))))
			return c.m.text(c.at, s[min(from, to):max(from, to)])
		}
	case "toLowerCase", "toUpperCase":
		return func(c *jsCall) any {
			if name == "toLowerCase" {
				return c.m.lower(c.at, c.this.(string))
			}
			s := c.this.(string)
			c.m.plainLetters(c.at, name, s)
			return strings.ToUpper(strings.ReplaceAll(s, "ß", "ss"))
		}
	case "trim":
		return func(c *jsCall) any { return jsTrim(c.this.(string)) }
	case "trimEnd", "trimRight":
		return func(c *jsCall) any { return strings.TrimRightFunc(c.this.(string), isSpaceRune) }
	case "trimLeft", "trimStart":
		return func(c *jsCall) any { return strings.TrimLeftFunc(c.this.(string), isSpaceRune) }
	}
	return nil
}

// lower is s.toLowerCase().
func (m *jsModule) lower(at jsread.Stmt, s string) string {
	m.plainLetters(at, "toLowerCase", s)
	return strings.ToLower(s)
}

// plainLetters stops at letters that become two, or another one at the end of a word, and
// where Go and Node can know different versions of Unicode.
func (m *jsModule) plainLetters(at jsread.Stmt, method, s string) {
	for _, r := range s {
		if strings.ContainsRune("ŉǰΐΰİΣ", r) || r > 0x0530 && unicode.In(r, unicode.Lu, unicode.Ll, unicode.Lt) {
			m.unsupported(at, "."+method+" of "+strconv.Quote(string(r)))
		}
	}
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
		s := c.m.search(c.at, re, c.this.(string))
		if len(in) == 0 {
			if found := s.from(0); found == nil {
				add("")
			}
			break
		}
		start := 0
		for i := 0; i < len(in); {
			if !s.re.matchAt(s.state, i) || s.state.end == start || s.state.end > len(in) {
				i++
				continue
			}
			more := add(c.m.text(c.at, in[start:i]))
			start, i = s.state.end, s.state.end
			for g := 2; g < len(s.state.caps) && more; g += 2 {
				more = add(s.group(s.state.caps[g:]))
			}
			if !more {
				return out
			}
		}
		add(c.m.text(c.at, in[start:]))
	default:
		sep := utf16Encode(c.str(0))
		if len(sep) == 0 {
			for i := range in {
				if !add(c.m.text(c.at, in[i:i+1])) {
					break
				}
			}
			break
		}
		start := 0
		for i := indexUnits(in, sep, 0); i >= 0; i = indexUnits(in, sep, start) {
			if !add(c.m.text(c.at, in[start:i])) {
				return out
			}
			start = i + len(sep)
		}
		add(c.m.text(c.at, in[start:]))
	}
	return out
}

func (c *jsCall) replace(all bool) any {
	var in []uint16
	var found [][]int
	var names []string
	re, isRE := c.arg(0).(*RegExp)
	var with any = c.arg(1)
	if isRE {
		s := c.m.search(c.at, re, c.this.(string))
		in, names = s.in, s.names
		switch {
		case s.global:
			delete(c.m.run.lastIndex, re)
			found = s.all(0)
		case all:
			c.m.fail(c.at, `replaceAll() needs a regular expression with the flag "g"`)
		default:
			if m := s.from(0); m != nil {
				found = append(found, m)
			}
		}
	} else {
		in = c.m.units(c.at, c.this.(string))
		sub := utf16Encode(c.str(0))
		for i := indexUnits(in, sub, 0); i >= 0; i = indexUnits(in, sub, i+max(1, len(sub))) {
			found = append(found, []int{i, i + len(sub)})
			if !all {
				break
			}
		}
	}
	if !isFunction(with) {
		with = utf16Encode(c.m.str(c.at, with))
	}
	if len(found) == 0 {
		return c.this
	}
	out := make([]uint16, 0, len(in)+len(in)/4)
	end := 0
	for _, m := range found {
		before := len(out)
		out = append(out, in[end:m[0]]...)
		if template, ok := with.([]uint16); ok {
			out = append(out, expand(template, in, m, names)...)
		} else {
			args := []any{c.m.text(c.at, in[m[0]:m[1]])}
			for g := 2; g < len(m); g += 2 {
				args = append(args, c.m.group(c.at, in, m[g:]))
			}
			args = append(args, float64(m[0]), c.this)
			if names != nil {
				args = append(args, c.m.namedGroups(c.at, in, m, names))
			}
			out = append(out, utf16Encode(c.m.str(c.at, c.m.call(c.at, with, args)))...)
		}
		end = m[1]
		c.m.grow(c.at, len(out), 2*(len(out)-before))
	}
	return c.m.text(c.at, append(out, in[end:]...))
}

// expand fills in $1, $& and the like in what replaces a match.
func expand(template, in []uint16, m []int, names []string) []uint16 {
	digit := func(i int) int {
		if i < len(template) && template[i] >= '0' && template[i] <= '9' {
			return int(template[i] - '0')
		}
		return -1
	}
	group := func(g int) []uint16 {
		if m[2*g] < 0 {
			return nil
		}
		return in[m[2*g]:m[2*g+1]]
	}
	var out []uint16
	for i := 0; i < len(template) && len(out) <= maxJSLength; i++ {
		if template[i] != '$' || i+1 == len(template) {
			out = append(out, template[i])
			continue
		}
		switch next := template[i+1]; {
		case next == '$':
			out = append(out, '$')
			i++
		case next == '&':
			out = append(out, group(0)...)
			i++
		case next == '`':
			out = append(out, in[:m[0]]...)
			i++
		case next == '\'':
			out = append(out, in[m[1]:]...)
			i++
		case next == '<' && names != nil:
			end := slices.Index(template[i:], '>')
			if end < 0 {
				out = append(out, '$')
				continue
			}
			if g := slices.Index(names, utf16Decode(template[i+2:i+end])); g >= 0 {
				out = append(out, group(g)...)
			}
			i += end
		case digit(i+1) >= 0:
			g, n := digit(i+1), 1
			if d := digit(i + 2); d >= 0 && 2*(10*g+d) < len(m) {
				g, n = 10*g+d, 2
			}
			if g == 0 || 2*g >= len(m) {
				out = append(out, '$')
				continue
			}
			out = append(out, group(g)...)
			i += n
		default:
			out = append(out, '$')
		}
	}
	return out
}

// ---- regular expressions ----

// jsSearch looks for a regular expression in a text.
type jsSearch struct {
	m      *jsModule
	at     jsread.Stmt
	re     *jsRegex
	state  *reState
	in     []uint16
	text   string
	names  []string // of the groups by number, nil without names
	global bool
}

func (m *jsModule) search(at jsread.Stmt, r *RegExp, text string) *jsSearch {
	re := m.run.regexps[*r]
	if re == nil { // a literal in a function is another one each time
		if m.run.regexps == nil {
			m.run.regexps = map[RegExp]*jsRegex{}
		}
		re, _ = compileJSRegexFlags(r.Source, r.Flags)
		m.run.regexps[*r] = re
	}
	in := m.units(at, text)
	if re == nil || re.inexact || strings.ContainsAny(r.Flags, "dy") ||
		re.flags.unicode && slices.ContainsFunc(in, func(u uint16) bool { return utf16.IsSurrogate(rune(u)) }) {
		m.unsupported(at, "using the regular expression "+r.String())
	}
	state := re.newState()
	state.begin(in)
	state.count = func(units int) {
		m.run.steps += units / 16
		m.run.count(m, at)
	}
	return &jsSearch{m, at, re, state, in, text, re.names, strings.Contains(r.Flags, "g")}
}

// from finds the first match that starts at a unit or later: where it starts and
// ends, and the same for each group.
func (s *jsSearch) from(start int) []int {
	for ; start <= len(s.in); start++ {
		if s.re.matchAt(s.state, start) {
			return append([]int{start, s.state.end}, s.state.caps[2:]...)
		}
	}
	return nil
}

// all finds all matches from a unit on.
func (s *jsSearch) all(start int) (found [][]int) {
	for m := s.from(start); m != nil; {
		found = append(found, m)
		next := m[1]
		if m[1] == m[0] {
			next++
		}
		m = s.from(next)
	}
	return found
}

func (s *jsSearch) group(m []int) any { return s.m.group(s.at, s.in, m) }

// group is the text of a group, or undefined.
func (m *jsModule) group(at jsread.Stmt, in []uint16, g []int) any {
	if g[0] < 0 {
		return nil
	}
	return m.text(at, in[g[0]:g[1]])
}

func (m *jsModule) namedGroups(at jsread.Stmt, in []uint16, found []int, names []string) any {
	if names == nil {
		return nil
	}
	o := ownObj()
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
	out := &jsList{props: NewObj("index", float64(m[0]), "input", s.text, "groups", s.m.namedGroups(s.at, s.in, m, s.names))}
	for g := 0; g < len(m); g += 2 {
		out.items = append(out.items, s.group(m[g:]))
	}
	return out
}

func regexpMethod(name string) func(c *jsCall) any {
	switch name {
	case "exec", "test":
		return func(c *jsCall) any {
			re := c.this.(*RegExp)
			s := c.m.search(c.at, re, c.str(0))
			start := 0
			if s.global {
				start = c.m.run.lastIndex[re]
			}
			m := s.from(start)
			if s.global { // it goes on from there the next time
				next := 0
				if m != nil {
					next = m[1]
				}
				c.m.run.goOnFrom(re, next)
			}
			if name == "test" {
				return m != nil
			}
			return s.result(m)
		}
	}
	return nil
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
			if c.arg(0) == nil || x-x != 0 {
				return jsmath.Format(x)
			}
			digits := c.integer(0, 0)
			if digits < 1 || digits > 100 {
				c.m.fail(c.at, "toPrecision() needs a number from 1 to 100")
			}
			return jsmath.ToPrecision(x, int(digits))
		}
	case "toString":
		return func(c *jsCall) any {
			x, base := c.this.(float64), c.integer(0, 10)
			switch {
			case base < 2 || base > 36:
				c.m.fail(c.at, "toString() needs a base from 2 to 36")
			case base == 10 || x-x != 0:
				return jsmath.Format(x)
			case x != math.Trunc(x) || math.Abs(x) > 1<<53:
				c.m.unsupported(c.at, "."+name+" of such a number with a base")
			}
			return strconv.FormatInt(int64(x), int(base))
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
	case "parseFloat":
		return (*jsCall).parseFloat
	case "parseInt":
		return (*jsCall).parseInt
	}
	return nil
}

func (c *jsCall) parseFloat() any { return jsmath.ParseFloat(c.str(0)) }

func (c *jsCall) parseInt() any {
	x, exact := parseInt(c.str(0), toInt32(c.m.num(c.at, orZero(c.arg(1)))))
	if !exact {
		c.m.unsupported(c.at, "parseInt with so large a number")
	}
	return x
}

// parseInt is JavaScript's parseInt. exact is false for a number with another base
// than 10 that is so large that Node rounds it in a way of its own.
func parseInt(s string, base int32) (x float64, exact bool) {
	digits, negative := strings.CutPrefix(jsTrim(s), "-")
	if !negative {
		digits = strings.TrimPrefix(digits, "+")
	}
	if base == 0 || base == 16 {
		if len(digits) > 1 && digits[0] == '0' && (digits[1] == 'x' || digits[1] == 'X') {
			digits, base = digits[2:], 16
		} else if base == 0 {
			base = 10
		}
	}
	if base < 2 || base > 36 {
		return math.NaN(), true
	}
	end := strings.IndexFunc(digits, func(r rune) bool {
		_, err := strconv.ParseInt(string(r), int(base), 32)
		return err != nil
	})
	if end >= 0 {
		digits = digits[:end]
	}
	n, ok := new(big.Int).SetString(digits, int(base))
	if !ok {
		return math.NaN(), true
	}
	x, _ = new(big.Float).SetInt(n).Float64()
	if negative {
		x = -x
	}
	return x, n.BitLen() <= 53 || base == 10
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
