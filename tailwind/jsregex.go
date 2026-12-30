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
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/jsread"
)

type jsRegex struct {
	m       *guarded
	size    reSize
	src     string
	flags   reFlags
	start   bool      // it can only match at the start: `^` or the y flag
	names   []string  // of the groups by number, nil when none has one
	inexact bool      // a group is in a lookbehind, which JavaScript goes through from its end
	quick   *jsQuick  // another way to look for it in a text of ASCII, or nil
	text    string    // that every match has in it, or ""
	free    sync.Pool // states that matchAllUnits can use again
	last    *reState  // the one of a config's last search, see jsSearch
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

// reSize is how many of each thing a regex keeps in its state.
type reSize struct{ groups, loops, needs, runs int }

type reState struct {
	in     []uint16
	end    int   // of the match
	caps   []int // the start and end of each group
	starts []int // of the groups that have not ended yet
	loops  []reLoop
	needs  []needed
	runs   []unitRun
	rounds int // of the groups that repeat, in the match so far
	behind int // where the lookbehind has to end that is being matched

	m     *jsModule   // the file whose code searches, or nil
	at    jsread.Stmt // the place in it
	short []uint16    // memory for the units of a short text
}

// tries counts work that can repeat without end, as in /(a+)+b/.
func (s *reState) tries(units int) {
	if s.m != nil {
		s.m.run.steps += units / 16
		s.m.run.count(s.m, s.at)
	}
}

// reLoop is where a quantifier is in its loop.
type reLoop struct{ count, start int }

// reMatcher matches a part of the regex at i, and then everything after it.
// If it fails it leaves the state as it was.
type reMatcher func(s *reState, i int) bool

// single-unit predicate (for fast repetition)
type unitPred func(c uint16) bool

type reNode struct {
	kind     int // see constants
	unit     *unitSet
	lit      uint16 // the only unit of the set, if it is ASCII; or 0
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
	c := &reCompiler{size: reSize{groups: p.groups + 1}}
	m := c.guard(n, anything, func(s *reState, i int) bool { s.end = i; return true })
	re := &jsRegex{m: m, size: c.size, src: src, flags: f, start: f.sticky || startsAtBOL(n), inexact: p.behind, text: sureText(n)}
	if !re.start {
		re.quick = quickOf(n)
	}
	if len(p.names) > 0 {
		re.names = make([]string, p.groups+1)
		for name, group := range p.names {
			re.names[group] = name
		}
	}
	return re, nil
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
		return &reNode{kind: reUnit, unit: newUnitSet(func(c uint16) bool { return p.flags.dotAll || !isJSLineTerm(c) })}, nil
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
		return p.unit(pred, !strings.ContainsRune("wWsSdD", e)), nil
	}
	p.i++
	return p.unit(unitsOf(c), true), nil
}

// unit returns the node for a unit that pred takes. single says that pred
// takes only one.
func (p *reParser) unit(pred unitPred, single bool) *reNode {
	n := &reNode{kind: reUnit, unit: newUnitSet(p.fold(pred))}
	if single {
		for u := range uint16(128) {
			if pred(u) && (!p.flags.ignoreCase || unicode.SimpleFold(rune(u)) == rune(u)) {
				n.lit = u
			}
		}
	}
	return n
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
			if v, err := strconv.ParseUint(string(p.src[p.i:p.i+n]), 16, 16); err == nil {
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
	return &reNode{kind: reUnit, unit: newUnitSet(func(c uint16) bool {
		for _, f := range preds {
			if f(c) {
				return !neg
			}
		}
		return neg
	})}, nil
}

// asciiSet is a set of code units below 128.
type asciiSet [2]uint64

func (a *asciiSet) has(c uint16) bool { return a[c>>6]>>(c&63)&1 != 0 }

func (a asciiSet) with(c uint16) asciiSet {
	a[c>>6] |= 1 << (c & 63)
	return a
}

func (a asciiSet) or(b asciiSet) asciiSet { return asciiSet{a[0] | b[0], a[1] | b[1]} }

func (a asciiSet) and(b asciiSet) asciiSet { return asciiSet{a[0] & b[0], a[1] & b[1]} }

// unitSet is a unitPred that looks ASCII units up in a table.
type unitSet struct {
	ascii asciiSet
	pred  unitPred
}

func newUnitSet(pred unitPred) *unitSet {
	u := &unitSet{pred: pred}
	for c := range uint16(128) {
		if pred(c) {
			u.ascii = u.ascii.with(c)
		}
	}
	return u
}

func (u *unitSet) has(c uint16) bool {
	if c < 128 {
		return u.ascii.has(c)
	}
	return u.pred(c)
}

// Most calls of a backtracking matcher fail. ahead and need find out sooner,
// from what comes next in the input.

// ahead is what can come at some point of a match: a set of ASCII units and
// always any other unit, and how many units have to come at least.
type ahead struct {
	ascii asciiSet
	least int
}

var anything = ahead{ascii: asciiSet{^uint64(0), ^uint64(0)}}

func (a *ahead) at(in []uint16, i int) bool {
	return i+a.least <= len(in) && (i == len(in) || in[i] >= 128 || a.ascii.has(in[i]))
}

// any is anything with as many units.
func (a ahead) any() ahead { return ahead{anything.ascii, a.least} }

func (a ahead) or(b ahead) ahead { return ahead{a.ascii.or(b.ascii), min(a.least, b.least)} }

func (a ahead) and(b ahead) ahead { return ahead{a.ascii.and(b.ascii), max(a.least, b.least)} }

// need is a unit that every match of a node takes. It has to be in the run of
// units, from the start of the match, that the node can take at all.
type need struct {
	unit uint16
	run  asciiSet // and any unit above
	slot int      // in reState.needs
}

// needed is the last answer for a need: from the units lo to hi-1 it is met,
// or not.
type needed struct {
	lo, hi int
	ok     bool
}

func (n *need) met(s *reState, i int) bool {
	last := &s.needs[n.slot]
	if i < last.lo || i >= last.hi {
		j := i
		for j < len(s.in) && s.in[j] != n.unit && (s.in[j] >= 128 || n.run.has(s.in[j])) {
			if j++; j == last.lo { // from here on it is known
				last.lo = i
				return last.ok
			}
		}
		*last = needed{i, j + 1, j < len(s.in) && s.in[j] == n.unit}
	}
	return last.ok
}

// firstOf is what can come where n begins, if next comes where it ends. It
// may be too much, never too little.
func firstOf(n *reNode, next ahead) ahead {
	switch n.kind {
	case reUnit:
		return ahead{n.unit.ascii, 1 + next.least}
	case reSeq:
		for i := len(n.kids) - 1; i >= 0; i-- {
			next = firstOf(n.kids[i], next)
		}
		return next
	case reAlt:
		out := firstOf(n.kids[0], next)
		for _, kid := range n.kids[1:] {
			out = out.or(firstOf(kid, next))
		}
		return out
	case reGroup:
		return firstOf(n.kids[0], next)
	case reRepeat:
		out := firstOf(n.kids[0], next.any())
		if n.min == 0 {
			out = out.or(next)
		}
		return out
	case reLook:
		if n.neg || n.behind {
			return next
		}
		return next.and(firstOf(n.kids[0], anything))
	case reBackref:
		return next.any()
	}
	return next // of what takes nothing
}

// takes returns the units that every match of n takes, and those that one can
// take. It leaves out some of the first and none of the second.
func takes(n *reNode) (all, any asciiSet) {
	switch n.kind {
	case reUnit:
		any = n.unit.ascii
		if n.lit != 0 {
			all = any
		}
	case reSeq, reGroup:
		for _, kid := range n.kids {
			kidAll, kidAny := takes(kid)
			all, any = all.or(kidAll), any.or(kidAny)
		}
	case reAlt:
		all = anything.ascii
		for _, kid := range n.kids {
			kidAll, kidAny := takes(kid)
			all, any = all.and(kidAll), any.or(kidAny)
		}
	case reRepeat:
		all, any = takes(n.kids[0])
		if n.min == 0 {
			all = asciiSet{}
		}
	case reBackref:
		any = anything.ascii
	}
	return all, any
}

type reCompiler struct {
	size reSize
	// varies says that whether k matches at a place, in the calls of compile,
	// can change during a search: it depends on a group, a loop or a lookbehind.
	varies bool
}

// guarded is a matcher that is only called where a match is possible.
type guarded struct {
	m     reMatcher
	first ahead
	need  *need
}

func (g *guarded) match(s *reState, i int) bool {
	return g.first.at(s.in, i) && (g.need == nil || g.need.met(s, i)) && g.m(s, i)
}

func (c *reCompiler) guard(n *reNode, next ahead, k reMatcher) *guarded {
	g := &guarded{m: c.compile(n, next, k), first: firstOf(n, next)}
	all, any := takes(n)
	for u := range uint16(128) {
		if all.has(u) && g.first.ascii != (asciiSet{}).with(u) {
			g.need = &need{u, any, c.size.needs}
			c.size.needs++
			break
		}
	}
	return g
}

// compile makes the matcher for n and then k, which matches all that comes
// after n. next is what k can begin with.
func (c *reCompiler) compile(n *reNode, next ahead, k reMatcher) reMatcher {
	switch n.kind {
	case reUnit:
		u := n.unit
		return func(s *reState, i int) bool {
			return i < len(s.in) && u.has(s.in[i]) && k(s, i+1)
		}
	case reSeq:
		outer := c.varies
		for i := len(n.kids) - 1; i >= 0; i-- {
			k = c.compile(n.kids[i], next, k)
			next = firstOf(n.kids[i], next)
			c.varies = c.varies || hasBackref(n.kids[i])
		}
		c.varies = outer
		return k
	case reAlt:
		alts := make([]*guarded, len(n.kids))
		for i, kid := range n.kids {
			alts[i] = c.guard(kid, next, k)
		}
		return func(s *reState, i int) bool {
			s.tries(len(alts))
			for _, alt := range alts {
				if alt.match(s, i) {
					return true
				}
			}
			return false
		}
	case reGroup:
		g := n.group
		m := c.compile(n.kids[0], next, func(s *reState, i int) bool {
			start, end := s.caps[2*g], s.caps[2*g+1]
			s.caps[2*g], s.caps[2*g+1] = s.starts[g], i
			if k(s, i) {
				return true
			}
			s.caps[2*g], s.caps[2*g+1] = start, end
			return false
		})
		return func(s *reState, i int) bool {
			outer := s.starts[g]
			s.starts[g] = i
			if m(s, i) {
				return true
			}
			s.starts[g] = outer
			return false
		}
	case reLook:
		outer := c.varies
		c.varies = n.behind // that has to end at s.behind
		var inner *guarded
		if n.behind {
			inner = &guarded{m: c.lookBehind(n.kids[0]), first: anything}
		} else {
			inner = c.guard(n.kids[0], anything, func(*reState, int) bool { return true })
		}
		c.varies = outer
		neg := n.neg
		return func(s *reState, i int) bool {
			var buf [16]int
			snap := append(buf[:0], s.caps...)
			ok := inner.match(s, i)
			if neg {
				copy(s.caps, snap)
			}
			if ok != neg && k(s, i) {
				return true
			}
			copy(s.caps, snap)
			return false
		}
	case reBackref:
		g, same := n.group, n.same
		return func(s *reState, i int) bool {
			if 2*g+1 >= len(s.caps) || s.caps[2*g] < 0 || s.caps[2*g+1] < 0 {
				return k(s, i)
			}
			if s.caps[2*g] == i {
				return k(s, s.caps[2*g+1]) // as in (?=(a+))\1
			}
			group := s.in[s.caps[2*g]:s.caps[2*g+1]]
			end := i + len(group)
			if end > len(s.in) || !slices.Equal(group, s.in[i:end]) && (same == nil || !slices.EqualFunc(group, s.in[i:end], same)) {
				return false
			}
			return k(s, end)
		}
	case reBOL:
		if n.lines {
			return func(s *reState, i int) bool { return (i == 0 || isJSLineTerm(s.in[i-1])) && k(s, i) }
		}
		return func(s *reState, i int) bool { return i == 0 && k(s, i) }
	case reEOL:
		if n.lines {
			return func(s *reState, i int) bool { return (i == len(s.in) || isJSLineTerm(s.in[i])) && k(s, i) }
		}
		return func(s *reState, i int) bool { return i == len(s.in) && k(s, i) }
	case reWordB:
		neg, word := n.neg, n.word
		return func(s *reState, i int) bool {
			a := i > 0 && word(s.in[i-1])
			b := i < len(s.in) && word(s.in[i])
			return (a != b) != neg && k(s, i)
		}
	case reRepeat:
		if n.kids[0].kind == reUnit {
			return c.repeatUnit(n, next, k)
		}
		return c.repeat(n, next, k)
	}
	panic("jsregex: bad node")
}

// lookBehind makes the matcher for what a lookbehind has in it. JavaScript
// matches that backwards from i. Which text it finds only shows in its groups,
// and those are refused with a backreference, so any start that ends at i will
// do.
func (c *reCompiler) lookBehind(n *reNode) reMatcher {
	m := c.guard(n, anything, func(s *reState, i int) bool { return i == s.behind })
	return func(s *reState, i int) bool {
		s.tries(i)
		outer := s.behind
		s.behind = i
		start := i
		for start >= 0 && !m.match(s, start) {
			start--
		}
		s.behind = outer
		return start >= 0
	}
}

func (c *reCompiler) repeatUnit(n *reNode, next ahead, k reMatcher) reMatcher {
	u := n.kids[0].unit
	least, most, lazy := n.min, n.max, n.lazy
	var long reMatcher
	if most < 0 && !c.varies {
		long, most = c.repeatLong(n, next, k), longRun
	}
	return func(s *reState, i int) bool {
		stop := len(s.in)
		if most >= 0 {
			stop = min(stop, i+most)
		}
		end := i
		for end < stop && u.has(s.in[end]) {
			end++
		}
		s.tries(end - i)
		if long != nil && end-i == longRun {
			return long(s, i)
		}
		if lazy {
			for j := i + least; j <= end; j++ {
				if next.at(s.in, j) && k(s, j) {
					return true
				}
			}
			return false
		}
		for j := end; j >= i+least; j-- {
			if next.at(s.in, j) && k(s, j) {
				return true
			}
		}
		return false
	}
}

// longRun is how many units a repeat takes before it uses a unitRun: for fewer
// that takes longer than it saves.
const longRun = 32

// unitRun is what an unlimited repeat of a unit knows about the text from its
// earlier calls. With that it looks at each place about once. Else the time
// can grow with the third power of the length, as for `[a:[a:[a:` in the
// patterns of the extractor.
type unitRun struct {
	start, end int // the units from start to end-1 are in its set, that at end is not
	lo, hi     int // at the places from lo to hi-1 the rest of the regex fails
}

// failed adds places at which the rest of the regex fails.
func (r *unitRun) failed(lo, hi int) {
	if lo <= r.hi && hi >= r.lo {
		lo, hi = min(lo, r.lo), max(hi, r.hi)
	}
	r.lo, r.hi = lo, hi
}

// repeatLong is repeatUnit for long runs, when k only depends on the place.
func (c *reCompiler) repeatLong(n *reNode, next ahead, k reMatcher) reMatcher {
	u := n.kids[0].unit
	least, lazy := n.min, n.lazy
	slot := c.size.runs
	c.size.runs++
	return func(s *reState, i int) bool {
		run := &s.runs[slot]
		if i < run.start || i >= run.end {
			end := i
			for end < len(s.in) && u.has(s.in[end]) {
				if end++; end == run.start {
					end = run.end
					break
				}
			}
			s.tries(end - i)
			run.start, run.end = i, end
		}
		end := run.end
		if lazy {
			for j := i + least; j <= end; j++ {
				if j >= run.lo && j < run.hi {
					j = run.hi - 1
				} else if next.at(s.in, j) && k(s, j) {
					run.failed(i+least, j)
					return true
				}
			}
		} else {
			for j := end; j >= i+least; j-- {
				if j >= run.lo && j < run.hi {
					j = run.lo
				} else if next.at(s.in, j) && k(s, j) {
					run.failed(j+1, end+1)
					return true
				}
			}
		}
		run.failed(i+least, end+1)
		return false
	}
}

// maxRounds is how often the groups of a regex can repeat in one match. Each
// time takes about 1 KB of the stack, and Go ends the process when that has
// 1 GB. No class name needs as many.
const maxRounds = 10_000

func (c *reCompiler) repeat(n *reNode, next ahead, k reMatcher) reMatcher {
	kid := n.kids[0]
	min, max, lazy := n.min, n.max, n.lazy
	slot := c.size.loops
	c.size.loops++
	groups := groupsIn(kid)
	var once *guarded
	more := func(s *reState, i int) bool {
		loop := s.loops[slot]
		if max >= 0 && loop.count >= max {
			return false
		}
		if s.rounds == maxRounds {
			s.tries(math.MaxInt32) // JavaScript goes on
			return false
		}
		s.tries(1)
		s.loops[slot] = reLoop{loop.count + 1, i}
		// JS clears the captures of the quantified atom at each iteration
		var buf [16]int
		saved := buf[:0]
		for _, g := range groups {
			saved = append(saved, s.caps[2*g], s.caps[2*g+1])
			s.caps[2*g], s.caps[2*g+1] = -1, -1
		}
		s.rounds++
		matches := once.match(s, i)
		s.rounds--
		if matches {
			return true
		}
		for x, g := range groups {
			s.caps[2*g], s.caps[2*g+1] = saved[2*x], saved[2*x+1]
		}
		s.loops[slot] = loop
		return false
	}
	goOn := func(s *reState, i int) bool {
		if !lazy && more(s, i) {
			return true
		}
		if s.loops[slot].count >= min && next.at(s.in, i) && k(s, i) {
			return true
		}
		return lazy && more(s, i)
	}
	// Inside of kid it doesn't matter how often it was repeated, unless that has
	// to be more than once or has a limit
	outer := c.varies
	c.varies = outer || min > 1 || max > 1 || canBeEmpty(kid) || hasBackref(kid)
	once = c.guard(kid, firstOf(kid, next.any()).or(next), func(s *reState, i int) bool {
		if loop := s.loops[slot]; i == loop.start && loop.count > min {
			return false // an empty iteration that is not needed
		}
		return goOn(s, i)
	})
	c.varies = outer
	return func(s *reState, i int) bool {
		outer := s.loops[slot]
		s.loops[slot] = reLoop{}
		if goOn(s, i) {
			return true
		}
		s.loops[slot] = outer
		return false
	}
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

func hasBackref(n *reNode) bool {
	return n.kind == reBackref || slices.ContainsFunc(n.kids, hasBackref)
}

// canBeEmpty reports whether n can match without taking a unit.
func canBeEmpty(n *reNode) bool {
	switch n.kind {
	case reUnit:
		return false
	case reSeq, reGroup:
		return !slices.ContainsFunc(n.kids, func(kid *reNode) bool { return !canBeEmpty(kid) })
	case reAlt:
		return slices.ContainsFunc(n.kids, canBeEmpty)
	case reRepeat:
		return n.min == 0 || canBeEmpty(n.kids[0])
	}
	return true
}

func (r *jsRegex) newState() *reState {
	return &reState{
		caps: make([]int, 2*r.size.groups), starts: make([]int, r.size.groups), loops: make([]reLoop, r.size.loops),
		needs: make([]needed, r.size.needs), runs: make([]unitRun, r.size.runs),
	}
}

// begin sets the text to search.
func (s *reState) begin(in []uint16) {
	s.in = in
	clear(s.needs) // these are about the last text
	clear(s.runs)
}

// matchAt reports whether the regex matches at start. The match ends at s.end.
func (r *jsRegex) matchAt(s *reState, start int) bool {
	for x := range s.caps {
		s.caps[x] = -1
	}
	return r.m.match(s, start)
}

// find looks for the first match that starts at a unit or later. caps begins with where that
// starts and ends.
func (r *jsRegex) find(s *reState, start int) (found bool) {
	from, tried := start, 0
	for last := len(s.in) - r.m.first.least; start <= last && !found; start++ {
		if r.m.first.at(s.in, start) {
			tried++
			if found = r.matchAt(s, start); found {
				s.caps[0], s.caps[1] = start, s.end
			}
		}
		if r.start {
			break
		}
	}
	if s.m != nil {
		s.m.run.steps += tried*(1+min(len(r.src)/64, 100)) + (start-from)/16
	}
	return found
}

// matchAllUnits is String.prototype.match with a /g regex: all match
// strings, scanning by UTF-16 code unit.
func (r *jsRegex) matchAllUnits(in []uint16) [][2]int {
	s, _ := r.free.Get().(*reState)
	if s == nil {
		s = r.newState()
	}
	s.begin(in)
	var out [][2]int
	for pos := 0; r.find(s, pos); {
		out = append(out, [2]int(s.caps))
		if pos = s.caps[1]; pos == s.caps[0] {
			pos++
		}
	}
	s.in = nil
	r.free.Put(s)
	return out
}

// Test reports whether the regex matches anywhere in str (JS `re.test(str)`
// with lastIndex 0).
func (r *jsRegex) Test(str string) bool { return r.tester()(str) }

// tester returns Test for many strings. It uses the same memory for all of
// them, so only one goroutine can call it.
func (r *jsRegex) tester() func(str string) bool {
	s := r.newState()
	return func(str string) bool {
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
		s.begin(appendUTF16(s.in[:0], str))
		return r.find(s, 0)
	}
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
func jsTrim(s string) string { return strings.TrimFunc(s, isJSSpaceRune) }

func isJSSpaceRune(r rune) bool { return r < 0x10000 && isJSSpace(uint16(r)) }

func isASCII(s string) bool {
	for ; len(s) >= 8; s = s[8:] {
		half := uint32(s[0]) | uint32(s[1])<<8 | uint32(s[2])<<16 | uint32(s[3])<<24
		if other := uint32(s[4]) | uint32(s[5])<<8 | uint32(s[6])<<16 | uint32(s[7])<<24; (half|other)&0x80808080 != 0 {
			return false
		}
	}
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func utf16Encode(s string) []uint16 { return appendUTF16(make([]uint16, 0, len(s)), s) }

func appendUTF16(out []uint16, s string) []uint16 {
	if !isASCII(s) {
		return append(out, utf16.Encode([]rune(s))...)
	}
	for i := range len(s) {
		out = append(out, uint16(s[i]))
	}
	return out
}

func utf16Decode(u []uint16) string {
	var ascii strings.Builder
	ascii.Grow(len(u))
	for _, c := range u {
		if c >= utf8.RuneSelf {
			return string(utf16.Decode(u))
		}
		ascii.WriteByte(byte(c))
	}
	return ascii.String()
}

func decodeRuneAt(s string, i int) (rune, int) {
	r, size := utf8.DecodeRuneInString(s[i:])
	return r, size
}
