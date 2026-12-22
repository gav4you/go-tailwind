package tailwind

// A small backtracking regular-expression engine with JavaScript semantics
// (non-unicode mode, UTF-16 code units), for the patterns of Tailwind's
// default extractor. Go's regexp (RE2) has no lookahead or backreferences.
//
// Supported: literals, `.`, classes with ranges/negation (Annex B: `]`
// closes a class even when first, a lone `]` or `{` is a literal), \w \W
// \s \S \d \D \b \B, identity escapes, \n \t \r \f \v \0, \xHH, \uHHHH,
// groups (capturing, `(?:`), lookahead `(?=` `(?!`, backreferences \1-\9,
// quantifiers * + ? {n} {n,} {n,m} (greedy and lazy), ^ and $ (no flags).

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type jsRegex struct {
	m    *guarded
	size reSize
	src  string
}

// reSize is how many of each thing a regex keeps in its state.
type reSize struct{ groups, loops, needs int }

type reState struct {
	in     []uint16
	end    int   // of the match
	caps   []int // the start and end of each group
	starts []int // of the groups that have not ended yet
	loops  []reLoop
	needs  []needed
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
	src    []rune
	i      int
	groups int
}

func compileJSRegex(src string) (*jsRegex, error) {
	p := &reParser{src: []rune(src)}
	n, err := p.parseAlt()
	if err != nil {
		return nil, err
	}
	if p.i < len(p.src) {
		return nil, fmt.Errorf("jsregex: unexpected %q at %d in %s", p.src[p.i], p.i, src)
	}
	c := &reCompiler{reSize{groups: p.groups + 1}}
	m := c.guard(n, anything, func(s *reState, i int) bool { s.end = i; return true })
	return &jsRegex{m: m, size: c.size, src: src}, nil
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
		j := p.i + 1
		start := j
		for j < len(p.src) && p.src[j] >= '0' && p.src[j] <= '9' {
			j++
		}
		if j == start {
			return atom, nil // literal '{' (Annex B)
		}
		n1, _ := strconv.Atoi(string(p.src[start:j]))
		n2 := n1
		if j < len(p.src) && p.src[j] == ',' {
			j++
			s2 := j
			for j < len(p.src) && p.src[j] >= '0' && p.src[j] <= '9' {
				j++
			}
			if j == s2 {
				n2 = -1
			} else {
				n2, _ = strconv.Atoi(string(p.src[s2:j]))
			}
		}
		if j >= len(p.src) || p.src[j] != '}' {
			return atom, nil
		}
		p.i = j + 1
		min, max = n1, n2
	default:
		return atom, nil
	}
	lazy := false
	if p.i < len(p.src) && p.src[p.i] == '?' {
		lazy = true
		p.i++
	}
	if atom.kind == reLook || atom.kind == reBOL || atom.kind == reEOL {
		return atom, nil
	}
	return &reNode{kind: reRepeat, kids: []*reNode{atom}, min: min, max: max, lazy: lazy}, nil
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
		if p.i+1 < len(p.src) && p.src[p.i] == '?' {
			switch p.src[p.i+1] {
			case ':':
				p.i += 2
				n, err := p.parseAlt()
				if err != nil {
					return nil, err
				}
				return n, p.expect(')')
			case '=', '!':
				neg := p.src[p.i+1] == '!'
				p.i += 2
				n, err := p.parseAlt()
				if err != nil {
					return nil, err
				}
				return &reNode{kind: reLook, kids: []*reNode{n}, neg: neg}, p.expect(')')
			}
			return nil, fmt.Errorf("jsregex: unsupported group syntax at %d", p.i)
		}
		p.groups++
		g := p.groups
		n, err := p.parseAlt()
		if err != nil {
			return nil, err
		}
		return &reNode{kind: reGroup, kids: []*reNode{n}, group: g}, p.expect(')')
	case '[':
		return p.parseClass()
	case '.':
		p.i++
		return &reNode{kind: reUnit, unit: newUnitSet(func(c uint16) bool { return !isJSLineTerm(c) })}, nil
	case '^':
		p.i++
		return &reNode{kind: reBOL}, nil
	case '$':
		p.i++
		return &reNode{kind: reEOL}, nil
	case '\\':
		p.i++
		if p.i >= len(p.src) {
			return nil, fmt.Errorf("jsregex: trailing backslash")
		}
		e := p.src[p.i]
		if e >= '1' && e <= '9' {
			p.i++
			return &reNode{kind: reBackref, group: int(e - '0')}, nil
		}
		if e == 'b' || e == 'B' {
			p.i++
			return &reNode{kind: reWordB, neg: e == 'B'}, nil
		}
		pred, err := p.parseEscapePred(false)
		if err != nil {
			return nil, err
		}
		n := &reNode{kind: reUnit, unit: newUnitSet(pred)}
		if !strings.ContainsRune("wWsSdD", e) {
			for u := range uint16(128) {
				if pred(u) {
					n.lit = u
				}
			}
		}
		return n, nil
	}
	p.i++
	n := &reNode{kind: reUnit, unit: newUnitSet(unitsOf(c))}
	if c < 128 {
		n.lit = uint16(c)
	}
	return n, nil
}

// unitsOf matches a literal rune (BMP only; astral literals are not used).
func unitsOf(r rune) unitPred {
	return unitIs(uint16(r))
}

func (p *reParser) expect(c rune) error {
	if p.i >= len(p.src) || p.src[p.i] != c {
		return fmt.Errorf("jsregex: expected %q at %d", c, p.i)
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
		return isJSWord, nil
	case 'W':
		return func(c uint16) bool { return !isJSWord(c) }, nil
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
		return unitIs(0), nil
	case 'b':
		if inClass {
			return unitIs('\b'), nil
		}
	case 'x', 'u':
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
				return item{}, fmt.Errorf("jsregex: bad escape in class")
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
			return nil, fmt.Errorf("jsregex: unterminated class")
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
		preds[i] = it.pred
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

// ahead is what can come at some point of a match: a set of ASCII units,
// always any other unit, and maybe the end of the input.
type ahead struct {
	ascii asciiSet
	end   bool
}

var anything = ahead{asciiSet{^uint64(0), ^uint64(0)}, true}

func (a *ahead) at(in []uint16, i int) bool {
	if i >= len(in) {
		return a.end
	}
	return in[i] >= 128 || a.ascii.has(in[i])
}

func (a ahead) or(b ahead) ahead { return ahead{a.ascii.or(b.ascii), a.end || b.end} }

func (a ahead) and(b ahead) ahead { return ahead{a.ascii.and(b.ascii), a.end && b.end} }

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
			j++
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
		return ahead{ascii: n.unit.ascii}
	case reSeq:
		for i := len(n.kids) - 1; i >= 0; i-- {
			next = firstOf(n.kids[i], next)
		}
		return next
	case reAlt:
		var out ahead
		for _, kid := range n.kids {
			out = out.or(firstOf(kid, next))
		}
		return out
	case reGroup:
		return firstOf(n.kids[0], next)
	case reRepeat:
		out := firstOf(n.kids[0], anything)
		if n.min == 0 {
			out = out.or(next)
		}
		return out
	case reLook:
		if n.neg {
			return next
		}
		return next.and(firstOf(n.kids[0], anything))
	case reBOL, reEOL, reWordB:
		return next
	}
	return anything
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

type reCompiler struct{ size reSize }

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
		for i := len(n.kids) - 1; i >= 0; i-- {
			k = c.compile(n.kids[i], next, k)
			next = firstOf(n.kids[i], next)
		}
		return k
	case reAlt:
		alts := make([]*guarded, len(n.kids))
		for i, kid := range n.kids {
			alts[i] = c.guard(kid, next, k)
		}
		return func(s *reState, i int) bool {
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
		inner := c.guard(n.kids[0], anything, func(*reState, int) bool { return true })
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
		g := n.group
		return func(s *reState, i int) bool {
			if 2*g+1 >= len(s.caps) || s.caps[2*g] < 0 || s.caps[2*g+1] < 0 {
				return k(s, i)
			}
			group := s.in[s.caps[2*g]:s.caps[2*g+1]]
			end := i + len(group)
			return end <= len(s.in) && slices.Equal(s.in[i:end], group) && k(s, end)
		}
	case reBOL:
		return func(s *reState, i int) bool { return i == 0 && k(s, i) }
	case reEOL:
		return func(s *reState, i int) bool { return i == len(s.in) && k(s, i) }
	case reWordB:
		neg := n.neg
		return func(s *reState, i int) bool {
			a := i > 0 && isJSWord(s.in[i-1])
			b := i < len(s.in) && isJSWord(s.in[i])
			return (a != b) != neg && k(s, i)
		}
	case reRepeat:
		if n.kids[0].kind == reUnit {
			return repeatUnit(n, next, k)
		}
		return c.repeat(n, next, k)
	}
	panic("jsregex: bad node")
}

func repeatUnit(n *reNode, next ahead, k reMatcher) reMatcher {
	u := n.kids[0].unit
	min, max, lazy := n.min, n.max, n.lazy
	return func(s *reState, i int) bool {
		end := i
		for end < len(s.in) && (max < 0 || end-i < max) && u.has(s.in[end]) {
			end++
		}
		if lazy {
			for j := i + min; j <= end; j++ {
				if next.at(s.in, j) && k(s, j) {
					return true
				}
			}
			return false
		}
		for j := end; j >= i+min; j-- {
			if next.at(s.in, j) && k(s, j) {
				return true
			}
		}
		return false
	}
}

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
		s.loops[slot] = reLoop{loop.count + 1, i}
		// JS clears the captures of the quantified atom at each iteration
		var buf [16]int
		saved := buf[:0]
		for _, g := range groups {
			saved = append(saved, s.caps[2*g], s.caps[2*g+1])
			s.caps[2*g], s.caps[2*g+1] = -1, -1
		}
		if once.match(s, i) {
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
	once = c.guard(kid, firstOf(kid, anything).or(next), func(s *reState, i int) bool {
		if loop := s.loops[slot]; i == loop.start && loop.count > min {
			return false // an empty iteration that is not needed
		}
		return goOn(s, i)
	})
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

// matchAllUnits is String.prototype.match with a /g regex: all match
// strings, scanning by UTF-16 code unit.
func (r *jsRegex) matchAllUnits(in []uint16) [][2]int {
	s := &reState{
		in: in, caps: make([]int, 2*r.size.groups), starts: make([]int, r.size.groups),
		loops: make([]reLoop, r.size.loops), needs: make([]needed, r.size.needs),
	}
	var out [][2]int
	pos := 0
	for pos <= len(in) {
		found := false
		for start := pos; start <= len(in); start++ {
			for x := range s.caps {
				s.caps[x] = -1
			}
			if r.m.match(s, start) {
				out = append(out, [2]int{start, s.end})
				if s.end == start {
					pos = s.end + 1
				} else {
					pos = s.end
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

func utf16Encode(s string) []uint16 {
	out := make([]uint16, len(s))
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return utf16.Encode([]rune(s))
		}
		out[i] = uint16(s[i])
	}
	return out
}

func utf16Decode(u []uint16) string { return string(utf16.Decode(u)) }

func decodeRuneAt(s string, i int) (rune, int) {
	r, size := utf8.DecodeRuneInString(s[i:])
	return r, size
}
