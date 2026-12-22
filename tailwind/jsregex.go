package tailwind

// A small backtracking regular-expression engine with JavaScript semantics
// (on UTF-16 code units), for the patterns of Tailwind's default extractor and
// of a config's safelist. Go's regexp (RE2) has no lookahead or
// backreferences.
//
// Supported: literals, `.`, classes with ranges/negation (Annex B: `]`
// closes a class even when first, a lone `]` or `{` is a literal), \w \W
// \s \S \d \D \b \B, identity escapes, \n \t \r \f \v \0 \cX, \xHH, \uHHHH,
// groups (capturing, `(?:`, `(?<name>`), lookahead `(?=` `(?!`, lookbehind
// `(?<=` `(?<!`, backreferences \1-\9 \k<name>, quantifiers * + ? {n} {n,}
// {n,m} (greedy and lazy), ^ and $, and the flags d g i m s u y.
//
// Anything else is an error, never a different match: the v flag, \p{...}
// and \u{...}, modifiers such as `(?i:`, octal escapes, and backreferences
// in a pattern whose lookbehind has groups.

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

type jsRegex struct {
	m      reMatcher
	groups int
	src    string
	flags  reFlags
	start  bool     // it can only match at the start: `^` or the y flag
	first  unitPred // what a match can begin with; nil if it can be empty
}

// reFlags are the flags that change what a pattern matches. d and g don't:
// d only adds indices, and a search with g starts at lastIndex, always 0.
type reFlags struct {
	ignoreCase, multiline, dotAll, unicode, sticky bool
}

func parseReFlags(flags string) (reFlags, error) {
	var f reFlags
	for _, c := range flags {
		switch c {
		case 'd', 'g':
		case 'i':
			f.ignoreCase = true
		case 'm':
			f.multiline = true
		case 's':
			f.dotAll = true
		case 'u':
			f.unicode = true
		case 'y':
			f.sticky = true
		default:
			return f, fmt.Errorf("the flag %q is not supported", string(c))
		}
	}
	return f, nil
}

type reState struct {
	in   []uint16
	caps []int
}

type reCont func(i int) bool
type reMatcher func(s *reState, i int, k reCont) bool

// single-unit predicate (for fast repetition)
type unitPred func(c uint16) bool

type reNode struct {
	kind     int // see constants
	pred     unitPred
	kids     []*reNode
	min, max int // max -1 = infinite
	lazy     bool
	group    int
	neg      bool
	behind   bool     // a lookbehind
	lines    bool     // ^ and $ with the m flag
	word     unitPred // what \b and \B take for a word character
	// same reports whether a backreference takes b for a; nil: only if equal.
	same func(a, b uint16) bool
}

const (
	reUnit = iota
	reSeq
	reAlt
	reGroup
	reRepeat
	reLook
	reBackref
	reBOL
	reEOL
	reWordB
)

type reParser struct {
	src    []rune // UTF-16 code units
	i      int
	groups int
	flags  reFlags
	names  map[string]int // named groups
	refs   []*reNode      // backreferences
	named  []string       // the name each of refs was written with, or ""
	behind bool           // a lookbehind has a group or a backreference in it
}

// compileJSRegex compiles new RegExp(src).
func compileJSRegex(src string) (*jsRegex, error) { return compileJSRegexFlags(src, "") }

// compileJSRegexFlags compiles new RegExp(src, flags).
func compileJSRegexFlags(src, flags string) (*jsRegex, error) {
	f, err := parseReFlags(flags)
	if err != nil {
		return nil, err
	}
	p := &reParser{flags: f, names: map[string]int{}}
	for _, u := range utf16Encode(src) {
		if f.unicode && utf16.IsSurrogate(rune(u)) {
			return nil, fmt.Errorf("characters above U+FFFF are not supported with the flag \"u\"")
		}
		p.src = append(p.src, rune(u))
	}
	n, err := p.parseAlt()
	if err != nil {
		return nil, err
	}
	if p.i < len(p.src) {
		return nil, fmt.Errorf("unexpected %q at %d", p.src[p.i], p.i)
	}
	for i, r := range p.refs {
		if name := p.named[i]; name != "" {
			if r.group = p.names[name]; r.group == 0 {
				return nil, fmt.Errorf("there is no group named %q", name)
			}
		}
		if r.group > p.groups {
			return nil, fmt.Errorf("\\%d has no group to refer to", r.group)
		}
		if p.behind {
			return nil, fmt.Errorf("backreferences next to a lookbehind with groups are not supported")
		}
	}
	r := &jsRegex{m: compileRe(n), groups: p.groups, src: src, flags: f, start: f.sticky || startsAtBOL(n)}
	if preds, empty := firstUnits(n); !empty {
		r.first = anyOf(preds)
	}
	return r, nil
}

// firstUnits returns what the first unit of a match of n can be, and whether
// n can match without taking one.
func firstUnits(n *reNode) (preds []unitPred, empty bool) {
	switch n.kind {
	case reUnit:
		return []unitPred{n.pred}, false
	case reSeq:
		for _, k := range n.kids {
			p, e := firstUnits(k)
			preds = append(preds, p...)
			if !e {
				return preds, false
			}
		}
		return preds, true
	case reAlt:
		for _, k := range n.kids {
			p, e := firstUnits(k)
			preds = append(preds, p...)
			empty = empty || e
		}
		return preds, empty
	case reGroup, reRepeat:
		preds, empty = firstUnits(n.kids[0])
		return preds, empty || n.kind == reRepeat && n.min == 0
	case reBackref: // whatever its group matched
		return []unitPred{func(uint16) bool { return true }}, true
	}
	return nil, true // the others only look
}

// anyOf is a predicate for units that one of preds takes, quick for ASCII.
func anyOf(preds []unitPred) unitPred {
	slow := func(c uint16) bool {
		for _, p := range preds {
			if p(c) {
				return true
			}
		}
		return false
	}
	var ascii [128]bool
	for c := range ascii {
		ascii[c] = slow(uint16(c))
	}
	return func(c uint16) bool {
		if c < 128 {
			return ascii[c]
		}
		return slow(c)
	}
}

// startsAtBOL reports whether every way through n begins with a `^` that
// only matches at the start of the text.
func startsAtBOL(n *reNode) bool {
	switch n.kind {
	case reBOL:
		return !n.lines
	case reSeq:
		return len(n.kids) > 0 && startsAtBOL(n.kids[0])
	case reGroup:
		return startsAtBOL(n.kids[0])
	case reAlt:
		for _, k := range n.kids {
			if !startsAtBOL(k) {
				return false
			}
		}
		return true
	}
	return false
}

func mustJSRegex(src string) *jsRegex {
	r, err := compileJSRegex(src)
	if err != nil {
		panic(err)
	}
	return r
}

func (p *reParser) parseAlt() (*reNode, error) {
	var alts []*reNode
	for {
		seq, err := p.parseSeq()
		if err != nil {
			return nil, err
		}
		alts = append(alts, seq)
		if p.i < len(p.src) && p.src[p.i] == '|' {
			p.i++
			continue
		}
		break
	}
	if len(alts) == 1 {
		return alts[0], nil
	}
	return &reNode{kind: reAlt, kids: alts}, nil
}

func (p *reParser) parseSeq() (*reNode, error) {
	seq := &reNode{kind: reSeq}
	for p.i < len(p.src) {
		c := p.src[p.i]
		if c == '|' || c == ')' {
			break
		}
		atom, err := p.parseAtom()
		if err != nil {
			return nil, err
		}
		atom, err = p.parseQuant(atom)
		if err != nil {
			return nil, err
		}
		seq.kids = append(seq.kids, atom)
	}
	return seq, nil
}

func (p *reParser) parseQuant(atom *reNode) (*reNode, error) {
	if p.i >= len(p.src) {
		return atom, nil
	}
	min, max := -1, -1
	switch p.src[p.i] {
	case '*':
		min, max = 0, -1
		p.i++
	case '+':
		min, max = 1, -1
		p.i++
	case '?':
		min, max = 0, 1
		p.i++
	case '{':
		n1, n2, end := p.braces()
		if end == 0 {
			return atom, nil // literal '{' (Annex B)
		}
		if n2 >= 0 && n1 > n2 {
			return nil, fmt.Errorf("numbers out of order in the quantifier at %d", p.i)
		}
		p.i = end
		min, max = n1, n2
	default:
		return atom, nil
	}
	lazy := false
	if p.i < len(p.src) && p.src[p.i] == '?' {
		lazy = true
		p.i++
	}
	switch atom.kind {
	case reLook:
		if atom.behind {
			return nil, fmt.Errorf("nothing to repeat at %d", p.i)
		}
		if min == 0 {
			return &reNode{kind: reSeq}, nil // zero times is always enough
		}
		return atom, nil
	case reBOL, reEOL, reWordB:
		return nil, fmt.Errorf("nothing to repeat at %d", p.i)
	}
	return &reNode{kind: reRepeat, kids: []*reNode{atom}, min: min, max: max, lazy: lazy}, nil
}

// braces parses the quantifier {n}, {n,} or {n,m} at p.i. end is the index
// after it, or 0 when there is none.
func (p *reParser) braces() (min, max, end int) {
	number := func(j int) (int, int) {
		start := j
		for j < len(p.src) && p.src[j] >= '0' && p.src[j] <= '9' {
			j++
		}
		if j == start {
			return -1, j
		}
		n, _ := strconv.Atoi(string(p.src[start:j]))
		return n, j
	}
	min, j := number(p.i + 1)
	if min < 0 {
		return 0, 0, 0
	}
	max = min
	if j < len(p.src) && p.src[j] == ',' {
		max, j = number(j + 1)
	}
	if j >= len(p.src) || p.src[j] != '}' {
		return 0, 0, 0
	}
	return min, max, j + 1
}

func unitIs(r uint16) unitPred { return func(c uint16) bool { return c == r } }

func isJSSpace(c uint16) bool {
	switch c {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return c >= 0x2000 && c <= 0x200a
}

func isJSWord(c uint16) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func isJSLineTerm(c uint16) bool { return c == '\n' || c == '\r' || c == 0x2028 || c == 0x2029 }

func (p *reParser) parseAtom() (*reNode, error) {
	c := p.src[p.i]
	switch c {
	case '(':
		p.i++
		name := ""
		if p.i < len(p.src) && p.src[p.i] == '?' {
			switch {
			case p.has("?:"):
				p.i += 2
				n, err := p.parseAlt()
				if err != nil {
					return nil, err
				}
				return n, p.expect(')')
			case p.has("?="), p.has("?!"), p.has("?<="), p.has("?<!"):
				behind := p.src[p.i+1] == '<'
				if p.i += 2; behind {
					p.i++
				}
				neg := p.src[p.i-1] == '!'
				groups, refs := p.groups, len(p.refs)
				n, err := p.parseAlt()
				if err != nil {
					return nil, err
				}
				if behind && (p.groups > groups || len(p.refs) > refs) {
					p.behind = true
				}
				return &reNode{kind: reLook, kids: []*reNode{n}, neg: neg, behind: behind}, p.expect(')')
			case p.has("?<"):
				p.i++
				var err error
				if name, err = p.parseName(); err != nil {
					return nil, err
				}
				if p.names[name] != 0 {
					return nil, fmt.Errorf("two groups named %q are not supported", name)
				}
			default:
				return nil, fmt.Errorf("unsupported group syntax at %d", p.i)
			}
		}
		p.groups++
		g := p.groups
		if name != "" {
			p.names[name] = g
		}
		n, err := p.parseAlt()
		if err != nil {
			return nil, err
		}
		return &reNode{kind: reGroup, kids: []*reNode{n}, group: g}, p.expect(')')
	case '[':
		return p.parseClass()
	case '*', '+', '?', '{':
		if _, _, end := p.braces(); c != '{' || end > 0 {
			return nil, fmt.Errorf("nothing to repeat at %d", p.i)
		}
	case '.':
		p.i++
		if p.flags.dotAll {
			return &reNode{kind: reUnit, pred: func(uint16) bool { return true }}, nil
		}
		return &reNode{kind: reUnit, pred: func(c uint16) bool { return !isJSLineTerm(c) }}, nil
	case '^':
		p.i++
		return &reNode{kind: reBOL, lines: p.flags.multiline}, nil
	case '$':
		p.i++
		return &reNode{kind: reEOL, lines: p.flags.multiline}, nil
	case '\\':
		p.i++
		if p.i >= len(p.src) {
			return nil, fmt.Errorf("trailing backslash")
		}
		e := p.src[p.i]
		if e >= '1' && e <= '9' {
			p.i++
			if p.i < len(p.src) && p.src[p.i] >= '0' && p.src[p.i] <= '9' {
				return nil, fmt.Errorf("a backslash before a number above 9 is not supported (at %d)", p.i-2)
			}
			return p.backref(int(e-'0'), ""), nil
		}
		if e == 'k' && p.hasNamedGroup() {
			p.i++
			name, err := p.parseName()
			if err != nil {
				return nil, err
			}
			return p.backref(0, name), nil
		}
		if e == 'b' || e == 'B' {
			p.i++
			return &reNode{kind: reWordB, neg: e == 'B', word: p.isWord}, nil
		}
		pred, err := p.parseEscapePred(false)
		if err != nil {
			return nil, err
		}
		return &reNode{kind: reUnit, pred: p.fold(pred)}, nil
	}
	p.i++
	return &reNode{kind: reUnit, pred: p.fold(unitsOf(c))}, nil
}

// has reports whether the source goes on with s.
func (p *reParser) has(s string) bool {
	for i, c := range s {
		if p.i+i >= len(p.src) || p.src[p.i+i] != c {
			return false
		}
	}
	return true
}

func (p *reParser) backref(group int, name string) *reNode {
	n := &reNode{kind: reBackref, group: group}
	if p.flags.ignoreCase {
		n.same = func(a, b uint16) bool { return p.fold(unitIs(a))(b) }
	}
	p.refs = append(p.refs, n)
	p.named = append(p.named, name)
	return n
}

// parseName parses <name>.
func (p *reParser) parseName() (string, error) {
	start := p.i
	if err := p.expect('<'); err != nil {
		return "", err
	}
	for p.i < len(p.src) && p.src[p.i] != '>' {
		p.i++
	}
	if p.i >= len(p.src) || p.i == start+1 {
		return "", fmt.Errorf("invalid group name at %d", start)
	}
	name := string(p.src[start+1 : p.i])
	p.i++
	return name, nil
}

// hasNamedGroup reports whether the source has a named group: only then is
// \k a backreference.
func (p *reParser) hasNamedGroup() bool {
	for i := 0; i+3 < len(p.src); i++ {
		if p.src[i] == '(' && p.src[i+1] == '?' && p.src[i+2] == '<' && p.src[i+3] != '=' && p.src[i+3] != '!' {
			return true
		}
	}
	return false
}

// fold makes pred ignore case with the i flag: a unit matches if any unit
// that is the same letter does (JavaScript's Canonicalize: the same in upper
// case or, with u, in Unicode's simple case folding).
func (p *reParser) fold(pred unitPred) unitPred {
	if !p.flags.ignoreCase {
		return pred
	}
	return func(c uint16) bool {
		if pred(c) {
			return true
		}
		for r := unicode.SimpleFold(rune(c)); r != rune(c); r = unicode.SimpleFold(r) {
			if r < 0x10000 && pred(uint16(r)) && (p.flags.unicode || jsUpper(uint16(r)) == jsUpper(c)) {
				return true
			}
		}
		return false
	}
}

// isWord is \w. With i and u it has the two other characters that fold to a
// letter from a to z.
func (p *reParser) isWord(c uint16) bool {
	return isJSWord(c) || p.flags.ignoreCase && p.flags.unicode && (c == 0x17f || c == 0x212a)
}

func jsUpper(c uint16) uint16 {
	up := unicode.ToUpper(rune(c))
	if up >= 0x10000 || (c >= 128 && up < 128) {
		return c
	}
	return uint16(up)
}

// unitsOf matches a literal code unit.
func unitsOf(r rune) unitPred {
	return unitIs(uint16(r))
}

func (p *reParser) expect(c rune) error {
	if p.i >= len(p.src) || p.src[p.i] != c {
		return fmt.Errorf("expected %q at %d", c, p.i)
	}
	p.i++
	return nil
}

// parseEscapePred parses the escape after `\` (p.i at the escape letter).
func (p *reParser) parseEscapePred(inClass bool) (unitPred, error) {
	e := p.src[p.i]
	p.i++
	switch e {
	case 'w':
		return p.isWord, nil
	case 'W':
		return func(c uint16) bool { return !p.isWord(c) }, nil
	case 's':
		return isJSSpace, nil
	case 'S':
		return func(c uint16) bool { return !isJSSpace(c) }, nil
	case 'd':
		return func(c uint16) bool { return c >= '0' && c <= '9' }, nil
	case 'D':
		return func(c uint16) bool { return !(c >= '0' && c <= '9') }, nil
	case 'n':
		return unitIs('\n'), nil
	case 't':
		return unitIs('\t'), nil
	case 'r':
		return unitIs('\r'), nil
	case 'f':
		return unitIs('\f'), nil
	case 'v':
		return unitIs('\v'), nil
	case '0':
		if p.i < len(p.src) && p.src[p.i] >= '0' && p.src[p.i] <= '9' {
			return nil, fmt.Errorf("octal escapes are not supported (at %d)", p.i-2)
		}
		return unitIs(0), nil
	case '1', '2', '3', '4', '5', '6', '7':
		return nil, fmt.Errorf("octal escapes are not supported (at %d)", p.i-2) // in a class
	case 'b':
		if inClass {
			return unitIs('\b'), nil
		}
	case 'c':
		if p.i < len(p.src) && (p.src[p.i] >= 'a' && p.src[p.i] <= 'z' || p.src[p.i] >= 'A' && p.src[p.i] <= 'Z') {
			p.i++
			return unitIs(uint16(p.src[p.i-1] % 32)), nil
		}
		return nil, fmt.Errorf("\\c without a letter is not supported (at %d)", p.i-2)
	case 'p', 'P':
		if p.flags.unicode {
			return nil, fmt.Errorf("\\%c{...} is not supported (at %d)", e, p.i-2)
		}
	case 'x', 'u':
		if p.flags.unicode && e == 'u' && p.i < len(p.src) && p.src[p.i] == '{' {
			return nil, fmt.Errorf("\\u{...} is not supported (at %d)", p.i-2)
		}
		n := 2
		if e == 'u' {
			n = 4
		}
		if p.i+n <= len(p.src) {
			if v, err := strconv.ParseUint(string(p.src[p.i:p.i+n]), 16, 32); err == nil {
				p.i += n
				return unitIs(uint16(v)), nil
			}
		}
	}
	return unitsOf(e), nil
}

func (p *reParser) parseClass() (*reNode, error) {
	p.i++ // [
	neg := false
	if p.i < len(p.src) && p.src[p.i] == '^' {
		neg = true
		p.i++
	}
	type item struct {
		pred   unitPred
		single int // -1 if not a single unit
	}
	var items []item
	readItem := func() (item, error) {
		c := p.src[p.i]
		if c == '\\' {
			p.i++
			if p.i >= len(p.src) {
				return item{}, fmt.Errorf("trailing backslash")
			}
			e := p.src[p.i]
			pred, err := p.parseEscapePred(true)
			if err != nil {
				return item{}, err
			}
			switch e {
			case 'w', 'W', 's', 'S', 'd', 'D':
				return item{pred, -1}, nil
			}
			// single-unit escape: find its value
			for v := 0; v < 0x10000; v++ {
				if pred(uint16(v)) {
					return item{pred, v}, nil
				}
			}
			return item{pred, -1}, nil
		}
		p.i++
		return item{unitsOf(c), int(c)}, nil
	}
	for {
		if p.i >= len(p.src) {
			return nil, fmt.Errorf("unterminated character class")
		}
		if p.src[p.i] == ']' {
			p.i++
			break
		}
		a, err := readItem()
		if err != nil {
			return nil, err
		}
		if a.single >= 0 && p.i+1 < len(p.src) && p.src[p.i] == '-' && p.src[p.i+1] != ']' {
			save := p.i
			p.i++
			b, err := readItem()
			if err != nil {
				return nil, err
			}
			if b.single >= 0 {
				lo, hi := uint16(a.single), uint16(b.single)
				if lo > hi {
					return nil, fmt.Errorf("range out of order in a character class at %d", save)
				}
				items = append(items, item{func(c uint16) bool { return c >= lo && c <= hi }, -1})
				continue
			}
			// Annex B: class escape after '-' makes '-' literal
			p.i = save
		}
		items = append(items, a)
	}
	preds := make([]unitPred, len(items))
	for i, it := range items {
		preds[i] = p.fold(it.pred)
	}
	return &reNode{kind: reUnit, pred: func(c uint16) bool {
		for _, f := range preds {
			if f(c) {
				return !neg
			}
		}
		return neg
	}}, nil
}

func compileRe(n *reNode) reMatcher {
	switch n.kind {
	case reUnit:
		pred := n.pred
		return func(s *reState, i int, k reCont) bool {
			if i < len(s.in) && pred(s.in[i]) {
				return k(i + 1)
			}
			return false
		}
	case reSeq:
		ms := make([]reMatcher, len(n.kids))
		for i, kid := range n.kids {
			ms[i] = compileRe(kid)
		}
		if len(ms) == 0 {
			return func(s *reState, i int, k reCont) bool { return k(i) }
		}
		var run func(idx int, s *reState, i int, k reCont) bool
		run = func(idx int, s *reState, i int, k reCont) bool {
			if idx == len(ms)-1 {
				return ms[idx](s, i, k)
			}
			return ms[idx](s, i, func(j int) bool { return run(idx+1, s, j, k) })
		}
		return func(s *reState, i int, k reCont) bool { return run(0, s, i, k) }
	case reAlt:
		ms := make([]reMatcher, len(n.kids))
		for i, kid := range n.kids {
			ms[i] = compileRe(kid)
		}
		return func(s *reState, i int, k reCont) bool {
			for _, m := range ms {
				if m(s, i, k) {
					return true
				}
			}
			return false
		}
	case reGroup:
		m := compileRe(n.kids[0])
		g := n.group
		return func(s *reState, i int, k reCont) bool {
			return m(s, i, func(j int) bool {
				os, oe := s.caps[2*g], s.caps[2*g+1]
				s.caps[2*g], s.caps[2*g+1] = i, j
				if k(j) {
					return true
				}
				s.caps[2*g], s.caps[2*g+1] = os, oe
				return false
			})
		}
	case reLook:
		m := compileRe(n.kids[0])
		neg := n.neg
		if n.behind {
			// JavaScript matches a lookbehind backwards from i. Which text
			// it finds only shows in its groups, and those are refused with
			// a backreference, so any start that ends at i will do.
			ahead := m
			m = func(s *reState, i int, k reCont) bool {
				for start := i; start >= 0; start-- {
					if ahead(s, start, func(j int) bool { return j == i }) {
						return k(i)
					}
				}
				return false
			}
		}
		return func(s *reState, i int, k reCont) bool {
			snap := append([]int(nil), s.caps...)
			ok := m(s, i, func(int) bool { return true })
			if neg {
				copy(s.caps, snap)
				if ok {
					return false
				}
				return k(i)
			}
			if !ok {
				copy(s.caps, snap)
				return false
			}
			if k(i) {
				return true
			}
			copy(s.caps, snap)
			return false
		}
	case reBackref:
		g, same := n.group, n.same
		return func(s *reState, i int, k reCont) bool {
			if 2*g+1 >= len(s.caps) || s.caps[2*g] < 0 || s.caps[2*g+1] < 0 {
				return k(i)
			}
			st, en := s.caps[2*g], s.caps[2*g+1]
			l := en - st
			if i+l > len(s.in) {
				return false
			}
			for x := 0; x < l; x++ {
				if a, b := s.in[st+x], s.in[i+x]; a != b && (same == nil || !same(a, b)) {
					return false
				}
			}
			return k(i + l)
		}
	case reBOL:
		if n.lines {
			return func(s *reState, i int, k reCont) bool { return (i == 0 || isJSLineTerm(s.in[i-1])) && k(i) }
		}
		return func(s *reState, i int, k reCont) bool { return i == 0 && k(i) }
	case reEOL:
		if n.lines {
			return func(s *reState, i int, k reCont) bool { return (i == len(s.in) || isJSLineTerm(s.in[i])) && k(i) }
		}
		return func(s *reState, i int, k reCont) bool { return i == len(s.in) && k(i) }
	case reWordB:
		neg, word := n.neg, n.word
		return func(s *reState, i int, k reCont) bool {
			a := i > 0 && word(s.in[i-1])
			b := i < len(s.in) && word(s.in[i])
			if (a != b) != neg {
				return k(i)
			}
			return false
		}
	case reRepeat:
		kid := n.kids[0]
		min, max, lazy := n.min, n.max, n.lazy
		if kid.kind == reUnit {
			pred := kid.pred
			return func(s *reState, i int, k reCont) bool {
				cnt := 0
				for i+cnt < len(s.in) && (max < 0 || cnt < max) && pred(s.in[i+cnt]) {
					cnt++
				}
				if cnt < min {
					return false
				}
				if lazy {
					for c := min; c <= cnt; c++ {
						if k(i + c) {
							return true
						}
					}
					return false
				}
				for c := cnt; c >= min; c-- {
					if k(i + c) {
						return true
					}
				}
				return false
			}
		}
		m := compileRe(kid)
		groups := groupsIn(kid)
		var rep func(s *reState, i, count int, k reCont) bool
		rep = func(s *reState, i, count int, k reCont) bool {
			tryMore := func() bool {
				if max >= 0 && count >= max {
					return false
				}
				// JS clears the captures of the quantified atom at each iteration
				var saved []int
				for _, g := range groups {
					saved = append(saved, s.caps[2*g], s.caps[2*g+1])
					s.caps[2*g], s.caps[2*g+1] = -1, -1
				}
				ok := m(s, i, func(j int) bool {
					if j == i && count >= min {
						return false
					}
					return rep(s, j, count+1, k)
				})
				if !ok {
					for x, g := range groups {
						s.caps[2*g], s.caps[2*g+1] = saved[2*x], saved[2*x+1]
					}
				}
				return ok
			}
			if lazy {
				if count >= min && k(i) {
					return true
				}
				return tryMore()
			}
			if tryMore() {
				return true
			}
			return count >= min && k(i)
		}
		return func(s *reState, i int, k reCont) bool { return rep(s, i, 0, k) }
	}
	panic("jsregex: bad node")
}

func groupsIn(n *reNode) []int {
	var out []int
	var walk func(n *reNode)
	walk = func(n *reNode) {
		if n.kind == reGroup {
			out = append(out, n.group)
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	walk(n)
	return out
}

// matchAllUnits is String.prototype.match with a /g regex: all match
// strings, scanning by UTF-16 code unit.
func (r *jsRegex) matchAllUnits(in []uint16) [][2]int {
	s := &reState{in: in, caps: make([]int, 2*(r.groups+1))}
	var out [][2]int
	pos := 0
	for pos <= len(in) {
		found := false
		for start := pos; start <= len(in); start++ {
			for x := range s.caps {
				s.caps[x] = -1
			}
			end := -1
			if r.m(s, start, func(j int) bool { end = j; return true }) {
				out = append(out, [2]int{start, end})
				if end == start {
					pos = end + 1
				} else {
					pos = end
				}
				found = true
				break
			}
		}
		if !found {
			break
		}
	}
	return out
}

// Test reports whether the regex matches anywhere in str (JS `re.test(str)`
// with lastIndex 0).
func (r *jsRegex) Test(str string) bool {
	if r.flags.unicode {
		// With u a character above U+FFFF is one character, and no pattern
		// accepted here names one: any other single unit does for it.
		str = strings.Map(func(c rune) rune {
			if c > 0xffff {
				return 0xe000
			}
			return c
		}, str)
	}
	s := &reState{in: utf16Encode(str), caps: make([]int, 2*(r.groups+1))}
	for start := 0; start <= len(s.in); start++ {
		if r.first == nil || start < len(s.in) && r.first(s.in[start]) {
			for x := range s.caps {
				s.caps[x] = -1
			}
			if r.m(s, start, func(int) bool { return true }) {
				return true
			}
		}
		if r.start {
			break
		}
	}
	return false
}

// MatchAll returns all matches of the regex in s (JS `s.match(re)` with g).
func (r *jsRegex) MatchAll(str string) []string {
	in := utf16.Encode([]rune(str))
	var out []string
	for _, m := range r.matchAllUnits(in) {
		out = append(out, string(utf16.Decode(in[m[0]:m[1]])))
	}
	return out
}

// jsTrim is String.prototype.trim.
func jsTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r < 0x10000 && isJSSpace(uint16(r)) })
}

func utf16Encode(s string) []uint16 { return utf16.Encode([]rune(s)) }
func utf16Decode(u []uint16) string { return string(utf16.Decode(u)) }

func decodeRuneAt(s string, i int) (rune, int) {
	r, size := utf8.DecodeRuneInString(s[i:])
	return r, size
}
