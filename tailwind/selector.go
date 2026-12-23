package tailwind

// A small selector parser/printer with the parts of postcss-selector-parser
// Tailwind relies on. Whitespace is kept in node raws so selectors round-trip.

import (
	"strconv"
	"strings"
)

type selKind int

const (
	selClass selKind = iota
	selTag
	selID
	selAttr
	selPseudo
	selCombinator
	selNesting
	selUniversal
	selComment
)

type selNode struct {
	kind   selKind
	value  string // class: unescaped name; pseudo: ":hover"; combinator: ">", "+", "~" or " "; others raw
	raw    string // class: text to print after "." when set; combinator " ": raw whitespace
	before string
	after  string
	args   []*selSel // pseudo arguments
	parens bool
}

type selSel struct {
	nodes []*selNode
}

type selRoot struct {
	sels []*selSel
}

func (n *selNode) clone() *selNode {
	c := *n
	c.args = nil
	for _, a := range n.args {
		c.args = append(c.args, a.clone())
	}
	return &c
}

func (s *selSel) clone() *selSel {
	c := &selSel{}
	for _, n := range s.nodes {
		c.nodes = append(c.nodes, n.clone())
	}
	return c
}

func (n *selNode) String() string {
	var b strings.Builder
	b.WriteString(n.before)
	switch n.kind {
	case selClass:
		b.WriteByte('.')
		if n.raw != "" {
			b.WriteString(n.raw)
		} else {
			b.WriteString(n.value)
		}
	case selCombinator:
		if n.value == " " && n.raw != "" {
			b.WriteString(n.raw)
		} else {
			b.WriteString(n.value)
		}
	case selPseudo:
		b.WriteString(n.value)
		if n.parens {
			b.WriteByte('(')
			for i, a := range n.args {
				if i > 0 {
					b.WriteByte(',')
				}
				b.WriteString(a.String())
			}
			b.WriteByte(')')
		}
	default:
		b.WriteString(n.value)
	}
	b.WriteString(n.after)
	return b.String()
}

func (s *selSel) String() string {
	var b strings.Builder
	for _, n := range s.nodes {
		b.WriteString(n.String())
	}
	return b.String()
}

func (r *selRoot) String() string {
	parts := make([]string, len(r.sels))
	for i, s := range r.sels {
		parts[i] = s.String()
	}
	return strings.Join(parts, ",")
}

// setClassValue sets a class value the way the postcss-selector-parser setter
// does on a constructed node: the printed form is the cssesc-escaped value.
func (n *selNode) setClassValue(v string) {
	n.value = v
	esc := cssescIdentifier(v)
	if esc != v {
		n.raw = esc
	} else {
		n.raw = ""
	}
}

// ---- parsing ----

type selParser struct {
	s string
	i int
}

func parseSelector(s string) *selRoot {
	p := &selParser{s: s}
	return &selRoot{sels: p.parseList(false)}
}

func isSelWordEnd(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', '\f', '.', '#', '[', ']', ':', ',', '>', '+', '~', '(', ')', '&', '*', '|', '"', '\'':
		return true
	}
	return false
}

func (p *selParser) readWord() string {
	start := p.i
	for p.i < len(p.s) {
		c := p.s[p.i]
		if c == '\\' {
			p.i = consumeEscape(p.s, p.i)
			continue
		}
		if isSelWordEnd(c) {
			break
		}
		p.i++
	}
	return p.s[start:p.i]
}

func (p *selParser) readWS() string {
	start := p.i
	for p.i < len(p.s) && isSpace(p.s[p.i]) {
		p.i++
	}
	return p.s[start:p.i]
}

// parseList parses comma-separated selectors until end or ")" when inParens.
func (p *selParser) parseList(inParens bool) []*selSel {
	var sels []*selSel
	cur := &selSel{}
	pendingBefore := ""
	addNode := func(n *selNode) {
		n.before = pendingBefore + n.before
		pendingBefore = ""
		cur.nodes = append(cur.nodes, n)
	}
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == ')' && inParens:
			if pendingBefore != "" {
				attachTrailing(cur, &pendingBefore)
			}
			sels = append(sels, cur)
			return sels
		case c == ',':
			if pendingBefore != "" {
				attachTrailing(cur, &pendingBefore)
			}
			sels = append(sels, cur)
			cur = &selSel{}
			p.i++
		case isSpace(c):
			ws := p.readWS()
			if p.i >= len(p.s) || p.s[p.i] == ',' || (p.s[p.i] == ')' && inParens) {
				pendingBefore += ws
				continue
			}
			if len(cur.nodes) == 0 || cur.nodes[len(cur.nodes)-1].kind == selCombinator {
				pendingBefore += ws
				continue
			}
			nc := p.s[p.i]
			if nc == '>' || nc == '+' || nc == '~' {
				p.i++
				after := p.readWS()
				addNode(&selNode{kind: selCombinator, value: string(nc), before: ws, after: after})
				continue
			}
			addNode(&selNode{kind: selCombinator, value: " ", raw: ws})
		case c == '>' || c == '+' || c == '~':
			p.i++
			after := p.readWS()
			addNode(&selNode{kind: selCombinator, value: string(c), after: after})
		case c == '.':
			p.i++
			raw := p.readWord()
			n := &selNode{kind: selClass, value: unesc(raw)}
			if raw != n.value {
				n.raw = raw
			}
			addNode(n)
		case c == '#':
			p.i++
			addNode(&selNode{kind: selID, value: "#" + p.readWord()})
		case c == '[':
			start := p.i
			depth := 0
			var q byte
			for p.i < len(p.s) {
				ch := p.s[p.i]
				if q != 0 {
					if ch == '\\' {
						p.i++
					} else if ch == q {
						q = 0
					}
				} else if ch == '\\' {
					p.i++
				} else if ch == '"' || ch == '\'' {
					q = ch
				} else if ch == '[' {
					depth++
				} else if ch == ']' {
					depth--
					if depth == 0 {
						p.i++
						break
					}
				}
				p.i++
			}
			addNode(&selNode{kind: selAttr, value: p.s[start:p.i]})
		case c == ':':
			start := p.i
			p.i++
			if p.i < len(p.s) && p.s[p.i] == ':' {
				p.i++
			}
			p.readWord()
			n := &selNode{kind: selPseudo, value: p.s[start:p.i]}
			if p.i < len(p.s) && p.s[p.i] == '(' {
				p.i++
				n.parens = true
				n.args = p.parseList(true)
				if p.i < len(p.s) && p.s[p.i] == ')' {
					p.i++
				}
			}
			addNode(n)
		case c == '&':
			p.i++
			addNode(&selNode{kind: selNesting, value: "&"})
		case c == '*':
			p.i++
			addNode(&selNode{kind: selUniversal, value: "*"})
		case c == '/' && strings.HasPrefix(p.s[p.i:], "/*"):
			end := strings.Index(p.s[p.i+2:], "*/")
			if end < 0 {
				end = len(p.s) - p.i - 2
			}
			addNode(&selNode{kind: selComment, value: p.s[p.i : p.i+2+end+2]})
			p.i += end + 4
		default:
			w := p.readWord()
			if w == "" {
				// unknown char: keep it as a tag-like token
				w = p.s[p.i : p.i+1]
				p.i++
			}
			addNode(&selNode{kind: selTag, value: w})
		}
	}
	if pendingBefore != "" {
		attachTrailing(cur, &pendingBefore)
	}
	sels = append(sels, cur)
	return sels
}

func attachTrailing(cur *selSel, ws *string) {
	if len(cur.nodes) > 0 {
		cur.nodes[len(cur.nodes)-1].after += *ws
	} else {
		cur.nodes = append(cur.nodes, &selNode{kind: selComment, value: "", before: *ws})
	}
	*ws = ""
}

// unesc removes CSS escapes (postcss-selector-parser util/unesc).
func unesc(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		i++
		if i >= len(s) {
			b.WriteByte('\\')
			break
		}
		j := i
		for j < len(s) && j-i < 6 && isHexByte(s[j]) {
			j++
		}
		if j > i {
			n, _ := strconv.ParseInt(s[i:j], 16, 32)
			if n == 0 || (n >= 0xd800 && n <= 0xdfff) || n > 0x10ffff {
				b.WriteRune('\ufffd')
			} else {
				b.WriteRune(rune(n))
			}
			if j < len(s) && s[j] == ' ' {
				j++
			}
			i = j - 1
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isHexByte(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// ---- walking ----

// walkSel visits nodes in a selector and its pseudo arguments. fn returns false to stop.
func walkSel(s *selSel, fn func(n *selNode, parent *selSel) bool) bool {
	for _, n := range append([]*selNode{}, s.nodes...) {
		if !fn(n, s) {
			return false
		}
		for _, a := range n.args {
			if !walkSel(a, fn) {
				return false
			}
		}
	}
	return true
}

func (r *selRoot) walk(fn func(n *selNode, parent *selSel) bool) {
	for _, s := range r.sels {
		if !walkSel(s, fn) {
			return
		}
	}
}

func (s *selSel) index(n *selNode) int {
	for i, x := range s.nodes {
		if x == n {
			return i
		}
	}
	return -1
}

func (s *selSel) remove(n *selNode) {
	if i := s.index(n); i >= 0 {
		s.nodes = append(s.nodes[:i], s.nodes[i+1:]...)
	}
}

func (s *selSel) replace(n *selNode, with []*selNode) {
	i := s.index(n)
	if i < 0 {
		return
	}
	rest := append([]*selNode{}, s.nodes[i+1:]...)
	s.nodes = append(append(s.nodes[:i], with...), rest...)
}

func (s *selSel) insertAt(i int, nodes ...*selNode) {
	rest := append([]*selNode{}, s.nodes[i:]...)
	s.nodes = append(append(s.nodes[:i], nodes...), rest...)
}

// getClasses returns the classes of a selector, ignoring those inside :not().
func getClassesIgnoringNot(selector string) []string {
	r := parseSelector(selector)
	var out []string
	var walk func(s *selSel)
	walk = func(s *selSel) {
		for _, n := range s.nodes {
			if n.kind == selPseudo && n.value == ":not" {
				continue
			}
			if n.kind == selClass {
				out = append(out, n.value)
			}
			for _, a := range n.args {
				walk(a)
			}
		}
	}
	for _, s := range r.sels {
		walk(s)
	}
	return out
}

// ClassOf returns the last class at the top level of the first selector, which
// JavaScript's modifySelectors() gives as className.
func ClassOf(selector string) string {
	r := parseSelector(selector)
	if len(r.sels) == 0 {
		return ""
	}
	last := ""
	for _, n := range r.sels[0].nodes {
		if n.kind == selClass {
			last = n.value
		}
	}
	return last
}

// consumeEscape returns the index after the escape starting at s[i] == '\\'
// (postcss-selector-parser tokenize consumeEscape: up to 6 hex digits plus
// one following space, or a single character).
func consumeEscape(s string, i int) int {
	j := i + 1
	if j >= len(s) {
		return len(s)
	}
	if isHexByte(s[j]) {
		k := j
		for k < len(s) && k-j < 6 && isHexByte(s[k]) {
			k++
		}
		if k-j < 6 && k < len(s) && s[k] == ' ' {
			k++
		}
		return k
	}
	if strings.IndexByte("\t\n\r\f", s[j]) >= 0 {
		return j
	}
	return j + 1
}
