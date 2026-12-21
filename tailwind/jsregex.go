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
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type jsRegex struct {
	m      reMatcher
	groups int
	src    string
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
	return &jsRegex{m: compileRe(n), groups: p.groups, src: src}, nil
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
		return &reNode{kind: reUnit, pred: func(c uint16) bool { return !isJSLineTerm(c) }}, nil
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
		return &reNode{kind: reUnit, pred: pred}, nil
	}
	p.i++
	return &reNode{kind: reUnit, pred: unitsOf(c)}, nil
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
		g := n.group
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
				if s.in[i+x] != s.in[st+x] {
					return false
				}
			}
			return k(i + l)
		}
	case reBOL:
		return func(s *reState, i int, k reCont) bool { return i == 0 && k(i) }
	case reEOL:
		return func(s *reState, i int, k reCont) bool { return i == len(s.in) && k(i) }
	case reWordB:
		neg := n.neg
		return func(s *reState, i int, k reCont) bool {
			a := i > 0 && isJSWord(s.in[i-1])
			b := i < len(s.in) && isJSWord(s.in[i])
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
