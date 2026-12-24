package tailwind

// A small selector parser/printer with the parts of postcss-selector-parser
// Tailwind relies on. Whitespace is kept in node raws so selectors round-trip.

import (
	"slices"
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
	selString
	selGroup // a selector inside a selector
	selList  // an array put in as if it were one node, as Tailwind does with :merge()
)

type selNode struct {
	kind   selKind
	value  string // class: unescaped name; pseudo: ":hover"; combinator: ">", "+", "~" or " "; others raw
	raw    string // class: text to print after "." when set; combinator " ": raw whitespace
	before string
	after  string
	args   []*selSel // pseudo arguments
	parens bool
	parent *selSel // the selector it was put in last: Tailwind can leave one node in several
}

type selSel struct {
	nodes []*selNode
	walks []*int // where the walks under way are in nodes
}

type selRoot struct {
	sels  []*selSel
	comma bool // a comma at the very end, which does not start a selector
}

func (n *selNode) clone() *selNode {
	c := *n
	c.args, c.parent = nil, nil
	for _, a := range n.args {
		c.args = append(c.args, a.clone())
	}
	return &c
}

func (s *selSel) clone() *selSel {
	c := &selSel{}
	for _, n := range s.nodes {
		c.push(n.clone())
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
	case selGroup, selList:
		b.WriteString((&selRoot{sels: n.args}).String())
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
	s := strings.Join(parts, ",")
	if r.comma {
		s += ","
	}
	return s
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
	s      string
	i      int
	spaces string // before the next node, which can be in the next selector
	comma  bool   // see selRoot
}

// parseSelector reads a selector. It fails where postcss-selector-parser does.
func parseSelector(s string) *selRoot {
	if mistake := selectorMistake(s); mistake != "" {
		fail("%s", mistake)
	}
	return parseValidSelector(s)
}

func parseValidSelector(s string) *selRoot {
	p := &selParser{s: s}
	r := &selRoot{sels: p.parseList(false)}
	r.comma = p.comma
	return r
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
		if isSelWordEnd(c) || strings.HasPrefix(p.s[p.i:], "/*") {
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

// readParens reads from "(" to the ")" that closes it.
func (p *selParser) readParens() string {
	start, depth := p.i, 0
	var quote byte
	for p.i < len(p.s) {
		c := p.s[p.i]
		if c == '\\' {
			p.i = consumeEscape(p.s, p.i)
			continue
		}
		p.i++
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			if depth--; depth == 0 {
				return p.s[start:p.i]
			}
		}
	}
	return p.s[start:]
}

// readNamespace reads what is in front of a name, such as "svg|", and returns
// it the way the original prints it.
func (p *selParser) readNamespace() string {
	end := p.i
	if p.s[end] == '*' || p.s[end] == '&' {
		end++
	} else {
		for end < len(p.s) && (p.s[end] == '.' || p.s[end] == '#' || !isSelWordEnd(p.s[end])) {
			if end++; p.s[end-1] == '\\' {
				end = consumeEscape(p.s, end-1)
			}
		}
	}
	if end == p.i || end+1 >= len(p.s) || p.s[end] != '|' {
		return ""
	}
	if next := p.s[end+1]; next != '*' && next != '.' && next != '#' && isSelWordEnd(next) {
		return ""
	}
	ns := p.s[p.i:end]
	p.i = end + 1
	if ns == "*" || ns == "&" {
		return ns + "|"
	}
	name := unesc(ns)
	if esc := cssescIdentifier(name); esc != name {
		ns = esc
	}
	return ns + "|"
}

// parseList parses comma-separated selectors until end or ")" when inParens.
func (p *selParser) parseList(inParens bool) []*selSel {
	var sels []*selSel
	cur := &selSel{}
	addNode := func(n *selNode) {
		if p.spaces != "" {
			n.before, p.spaces = p.spaces, ""
		}
		cur.push(n)
	}
	for p.i < len(p.s) {
		namespace := p.readNamespace() // which the original loses in front of a class or an id
		c := p.s[p.i]
		switch {
		case c == ')' && inParens:
			sels = append(sels, cur)
			return sels
		case c == ',':
			p.i++
			if p.i == len(p.s) {
				p.comma = true
				continue
			}
			sels = append(sels, cur)
			cur = &selSel{}
		case isSpace(c):
			ws := p.readWS()
			if len(cur.nodes) == 0 {
				p.spaces = ws
				continue
			}
			if p.i >= len(p.s) || p.s[p.i] == ',' || (p.s[p.i] == ')' && inParens) {
				cur.nodes[len(cur.nodes)-1].after += ws
				continue
			}
			nc := p.s[p.i]
			if nc == '>' || nc == '+' || nc == '~' {
				p.i++
				after := p.readWS()
				addNode(&selNode{kind: selCombinator, value: string(nc), before: ws, after: after})
				continue
			}
			if strings.HasSuffix(ws, " ") {
				p.spaces = "" // the original does not print them here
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
			for p.i < len(p.s) && p.s[p.i] == ':' {
				p.i++
			}
			if p.i < len(p.s) && (p.s[p.i] == '.' || p.s[p.i] == '#') {
				p.i++ // which begins no class here
			}
			p.readWord()
			addNode(&selNode{kind: selPseudo, value: p.s[start:p.i]})
		case c == '(' && len(cur.nodes) > 0 && cur.nodes[len(cur.nodes)-1].kind == selPseudo:
			n := cur.nodes[len(cur.nodes)-1]
			p.i++
			n.parens = true
			n.args = append(n.args, p.parseList(true)...)
			if p.i < len(p.s) && p.s[p.i] == ')' {
				p.i++
			}
		case c == '(':
			// Only a pseudo-class can have these. They stay as they are, and
			// belong to what is in front of them.
			text := p.readParens()
			if len(cur.nodes) == 0 {
				addNode(&selNode{kind: selString, value: text})
				continue
			}
			last := cur.nodes[len(cur.nodes)-1]
			if last.kind == selAttr {
				continue // the original loses them
			}
			if last.raw != "" {
				last.raw += text
			}
			last.value += text
		case c == '&':
			p.i++
			addNode(&selNode{kind: selNesting, value: "&"})
		case c == '*':
			p.i++
			addNode(&selNode{kind: selUniversal, value: namespace + "*"})
		case c == '/' && strings.HasPrefix(p.s[p.i:], "/*"):
			end := len(p.s)
			if n := strings.Index(p.s[p.i+2:], "*/"); n >= 0 {
				end = p.i + n + 4
			}
			addNode(&selNode{kind: selComment, value: p.s[p.i:end]})
			p.i = end
		case c == '"' || c == '\'':
			end := p.i + 1
			for end < len(p.s) && p.s[end] != c {
				if p.s[end] == '\\' {
					end++
				}
				end++
			}
			end = min(end+1, len(p.s))
			addNode(&selNode{kind: selString, value: p.s[p.i:end]})
			p.i = end
		default:
			w := percentStep(p.s[p.i:])
			if p.i += len(w); w == "" {
				w = p.readWord()
			}
			if w == "" {
				// unknown char: keep it as a tag-like token
				w = p.s[p.i : p.i+1]
				p.i++
			}
			addNode(&selNode{kind: selTag, value: namespace + w})
		}
	}
	sels = append(sels, cur)
	return sels
}

// percentStep is a step of @keyframes such as 33.3% at the start of s, or "". It
// has no class in it.
func percentStep(s string) string {
	if s[0] < '0' || s[0] > '9' {
		return ""
	}
	if end := strings.IndexAny(s, ", \t\n\r\f"); end >= 0 {
		s = s[:end]
	}
	number, percent := strings.CutSuffix(s, "%")
	whole, part, point := strings.Cut(number, ".")
	if percent && point && part != "" && strings.Trim(whole+part, "0123456789") == "" {
		return s
	}
	return ""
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

// ---- walking and changing ----

// These are the methods of postcss-selector-parser's Container and Node.
// Tailwind changes selectors while it walks them, and which nodes the walk
// still visits then depends on the position each keeps for it.

// maxSelectorDepth is how deep the original goes into a selector before it throws.
// When it walks one, a pseudo-class and the selector in it are a level each.
const (
	maxSelectorDepth = 256
	tooDeep          = "Cannot %s selector: nesting depth exceeds the maximum of %d."
)

// walk visits the nodes and those in their arguments. fn returns false to stop.
func (s *selSel) walk(fn func(n *selNode) bool) bool { return s.walkAt(0, fn) }

func (s *selSel) walkAt(depth int, fn func(n *selNode) bool) bool {
	if depth > maxSelectorDepth && len(s.nodes) > 0 {
		fail(tooDeep, "walk", maxSelectorDepth)
	}
	i := 0
	s.walks = append(s.walks, &i)
	defer func() { s.walks = s.walks[:len(s.walks)-1] }()
	for ; i < len(s.nodes); i++ {
		n := s.nodes[i]
		if n.kind == selList && len(n.args) > 0 {
			fail("node.walk is not a function") // it is an array
		}
		if !fn(n) {
			return false
		}
		if depth == maxSelectorDepth && len(n.args) > 0 {
			fail(tooDeep, "walk", maxSelectorDepth)
		}
		for _, a := range n.args {
			if !a.walkAt(depth+2, fn) {
				return false
			}
		}
	}
	return true
}

func (r *selRoot) walk(fn func(n *selNode) bool) {
	for _, s := range r.sels {
		if !s.walkAt(1, fn) {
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

func (s *selSel) push(n *selNode) {
	n.parent = s
	s.nodes = append(s.nodes, n)
}

// insertBefore adds nodes one by one, because each moves the walks.
func (s *selSel) insertBefore(old *selNode, nodes ...*selNode) {
	for _, n := range nodes {
		n.parent = s
		at := s.index(old)
		s.nodes = slices.Insert(s.nodes, at, n)
		for _, i := range s.walks {
			if *i <= at {
				*i++
			}
		}
	}
}

func (s *selSel) insertAfter(old, n *selNode) {
	n.parent = s
	at := s.index(old)
	s.nodes = slices.Insert(s.nodes, at+1, n)
	for _, i := range s.walks {
		if at <= *i {
			*i++
		}
	}
}

func (s *selSel) removeChild(n *selNode) {
	at := s.index(n)
	if at < 0 {
		fail("Cannot set properties of undefined (setting 'parent')")
	}
	n.parent = nil
	s.nodes = slices.Delete(s.nodes, at, at+1)
	for _, i := range s.walks {
		if *i >= at {
			*i--
		}
	}
}

func (n *selNode) remove() {
	if n.parent != nil {
		n.parent.removeChild(n)
	}
}

func (n *selNode) replaceWith(nodes ...*selNode) {
	if n.parent == nil {
		return
	}
	n.parent.insertBefore(n, nodes...)
	n.remove()
}

// next is the node after n, or nil.
func (n *selNode) next() *selNode {
	if i := n.parent.index(n) + 1; i < len(n.parent.nodes) {
		return n.parent.nodes[i]
	}
	return nil
}

// prev is the node before n, or nil.
func (n *selNode) prev() *selNode {
	if i := n.parent.index(n) - 1; i >= 0 {
		return n.parent.nodes[i]
	}
	return nil
}

// getClasses returns the classes of a selector, ignoring those inside :not().
func getClassesIgnoringNot(selector string) []string {
	r := parseSelector(selector)
	r.walk(func(n *selNode) bool {
		if n.kind == selPseudo && n.value == ":not" {
			n.remove()
		}
		return true
	})
	var out []string
	r.walk(func(n *selNode) bool {
		if n.kind == selClass {
			out = append(out, n.value)
		}
		return true
	})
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
