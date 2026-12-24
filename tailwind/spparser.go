package tailwind

// Port of postcss-selector-parser 6.1 (MIT, Ben Briggs), for cssnano, which looks
// at each part of a selector and at the space around it. The parser in
// selector.go is a smaller one, for what Tailwind does with selectors.

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

type spKind int

const (
	spRoot spKind = iota
	spSelector
	spTag
	spClass
	spID
	spUniversal
	spAttribute
	spPseudo
	spCombinator
	spNesting
	spComment
	spString
)

// spRaw is a text in raws, which can also be undefined.
type spRaw struct {
	text string
	set  bool
}

type spNode struct {
	kind  spKind
	value string
	raw   string // raws.value, printed in place of value unless it is empty
	// The space before and after the node, and with the comments in it.
	before, after       string
	rawBefore, rawAfter spRaw

	namespace    string // of a tag, a universal selector or an attribute
	rawNamespace string
	hasNamespace bool
	attr         *spAttr

	nodes  []*spNode
	parent *spNode
	loops  []*int // where the loops over nodes are that are running
	comma  bool   // of a root: a comma at the end, which doesn't start a selector

	distinctAt int // for minifyPseudo: 1 + removed when no two nodes were the same
}

// spAttr is what only an attribute selector has. The value is in the node.
type spAttr struct {
	name, rawName string
	operator      string
	rawOperator   string
	hasValue      bool
	quote         string // the quotation mark, empty if there is none
	insensitive   bool
	flag          string // raws.insensitiveFlag
	spaces        [spParts]struct{ before, after string }
	rawSpaces     [spParts]struct{ before, after spRaw }
}

// The parts of an attribute selector that have space around them.
const (
	spName = iota
	spOperator
	spValue
	spFlag
	spNamespace
	spParts
)

func (n *spNode) spaceBefore() string {
	if n.rawBefore.set {
		return n.rawBefore.text
	}
	return n.before
}

func (n *spNode) spaceAfter() string {
	if n.rawAfter.set {
		return n.rawAfter.text
	}
	return n.after
}

// text is the value as it is printed.
func (n *spNode) text() string {
	if n.raw != "" {
		return n.raw
	}
	return n.value
}

// qualified is a name with its namespace.
func (n *spNode) qualified(name string) string {
	if !n.hasNamespace {
		return name
	}
	if n.rawNamespace != "" {
		return n.rawNamespace + "|" + name
	}
	return n.namespace + "|" + name
}

func (n *spNode) String() string {
	var b strings.Builder
	n.write(&b)
	return b.String()
}

func (n *spNode) write(b *strings.Builder) {
	list := func(separator string) {
		for i, c := range n.nodes {
			if i > 0 {
				b.WriteString(separator)
			}
			c.write(b)
		}
	}
	switch n.kind {
	case spRoot:
		list(",")
		if n.comma {
			b.WriteByte(',')
		}
		return
	case spSelector:
		list("")
		return
	}
	b.WriteString(n.spaceBefore())
	switch n.kind {
	case spPseudo:
		b.WriteString(n.text())
		if len(n.nodes) > 0 {
			b.WriteByte('(')
			list(",")
			b.WriteByte(')')
		}
	case spClass:
		b.WriteByte('.')
		b.WriteString(n.text())
	case spID:
		b.WriteByte('#')
		b.WriteString(n.text())
	case spTag, spUniversal:
		b.WriteString(n.qualified(n.text()))
	case spAttribute:
		n.writeAttribute(b)
	default:
		b.WriteString(n.text())
	}
	b.WriteString(n.spaceAfter())
}

func (n *spNode) writeAttribute(b *strings.Builder) {
	a := n.attr
	part := func(at int, text string) {
		before, after := a.spaces[at].before, a.spaces[at].after
		if raw := a.rawSpaces[at]; raw.before.set {
			before = raw.before.text
		}
		if raw := a.rawSpaces[at]; raw.after.set {
			after = raw.after.text
		}
		if at == spFlag && text != "" && a.quote == "" && before == "" && a.spaces[spValue].after == "" {
			before = " "
		}
		b.WriteString(before + text + after)
	}
	b.WriteByte('[')
	name := a.name
	if a.rawName != "" {
		name = a.rawName
	}
	part(spName, n.qualified(name))
	if a.operator != "" && a.hasValue {
		operator := a.operator
		if a.rawOperator != "" {
			operator = a.rawOperator
		}
		part(spOperator, operator)
		part(spValue, n.text())
		flag := a.flag
		if flag == "" && a.insensitive {
			flag = "i"
		}
		part(spFlag, flag)
	}
	b.WriteByte(']')
}

// unquote takes the quotation marks off an attribute's value.
func (n *spNode) unquote() {
	if n.attr.quote == "" {
		return
	}
	n.attr.quote, n.raw = "", ""
	if escaped := cssescIdentifier(n.value); escaped != n.value {
		n.raw = escaped
	}
}

// ---- the tree ----

func (n *spNode) append(c *spNode) {
	c.parent = n
	n.nodes = append(n.nodes, c)
}

func (n *spNode) at(i int) *spNode {
	if i < 0 || i >= len(n.nodes) {
		return nil
	}
	return n.nodes[i]
}

func (n *spNode) last() *spNode { return n.at(len(n.nodes) - 1) }

func (n *spNode) next() *spNode { return n.parent.at(slices.Index(n.parent.nodes, n) + 1) }

func (n *spNode) remove() {
	if n.parent == nil {
		return
	}
	at := slices.Index(n.parent.nodes, n)
	n.parent.nodes = slices.Delete(n.parent.nodes, at, at+1)
	for _, i := range n.parent.loops {
		if *i >= at {
			*i--
		}
	}
	n.parent = nil
}

func (n *spNode) replaceWith(c *spNode) {
	p := n.parent
	if p == nil {
		return
	}
	at := slices.Index(p.nodes, n)
	c.parent = p
	p.nodes = slices.Insert(p.nodes, at, c)
	for _, i := range p.loops {
		if *i <= at {
			*i++
		}
	}
	n.remove()
}

// each calls f for the children until it returns false. f may add and remove
// some of them.
func (n *spNode) each(f func(c *spNode) bool) bool {
	i := new(int)
	n.loops = append(n.loops, i)
	defer func() { n.loops = slices.DeleteFunc(n.loops, func(p *int) bool { return p == i }) }()
	for ; *i < len(n.nodes); *i++ {
		if !f(n.nodes[*i]) {
			return false
		}
	}
	return true
}

// walk calls f for all nodes below n, each before those in it.
func (n *spNode) walk(f func(c *spNode) bool) bool {
	return n.each(func(c *spNode) bool { return f(c) && (len(c.nodes) == 0 || c.walk(f)) })
}

// ---- the parser ----

type spParser struct {
	source  string
	tokens  []selToken
	i       int
	current *spNode // the selector that is being read
	spaces  string  // for the next node
	depth   int     // of the brackets around it
}

// spParse parses a list of selectors. ok is false where the original throws.
func spParse(selector string) (root *spNode, ok bool) {
	tokens, ok := selTokens(selector)
	if !ok {
		return nil, false
	}
	p := &spParser{source: selector, tokens: tokens, current: &spNode{kind: spSelector}}
	root = &spNode{kind: spRoot}
	root.append(p.current)
	threw := throwsSelectorError(func() {
		for p.i < len(p.tokens) {
			p.parse(root, true)
		}
	})
	return root, !threw
}

// fail is where the original throws an error.
func (p *spParser) fail() { panic(selectorError{}) }

// kind is the kind of the token n places further on, 0 where there is none.
func (p *spParser) kind(n int) byte {
	if i := p.i + n; i >= 0 && i < len(p.tokens) {
		return p.tokens[i].kind
	}
	return 0
}

func (p *spParser) content(n int) string {
	if i := p.i + n; i >= 0 && i < len(p.tokens) {
		return p.tokens[i].text
	}
	return ""
}

func (p *spParser) parse(root *spNode, top bool) {
	switch p.kind(0) {
	case ' ':
		p.space()
	case 'c':
		p.add(&spNode{kind: spComment, value: p.content(0)}, "")
		p.i++
	case '(':
		p.parentheses(root)
	case ')':
		if top {
			p.fail()
		}
	case '[':
		p.attribute()
	case '$', '^', '=', 'w':
		p.word("")
	case ':':
		p.pseudo()
	case ',':
		p.comma(root)
	case '*':
		p.universal("")
	case '&':
		if p.content(1) != "|" {
			p.add(&spNode{kind: spNesting, value: "&"}, "")
		}
		p.i++
	case '/', '>':
		p.combinator()
	case '"':
		p.add(&spNode{kind: spString, value: p.content(0)}, "")
		p.i++
	default:
		p.fail()
	}
}

// add is newNode. A namespace of only spaces is an empty one after them.
func (p *spParser) add(n *spNode, namespace string) {
	if namespace != "" {
		n.hasNamespace = true
		if strings.Trim(namespace, " ") == "" {
			p.spaces += namespace
		} else if namespace != noNamespace {
			n.setNamespace(namespace)
		}
	}
	if p.spaces != "" {
		n.before, p.spaces = p.spaces, ""
	}
	p.current.append(n)
}

// noNamespace stands for true, the namespace of "|a" at the start of a selector.
const noNamespace = "\x00"

func (n *spNode) setNamespace(text string) {
	n.namespace, n.rawNamespace = unesc(text), ""
	if n.namespace != "*" && n.namespace != "&" {
		if escaped := cssescIdentifier(n.namespace); escaped != n.namespace {
			n.rawNamespace = escaped
		}
	}
	if n.namespace != text && n.rawNamespace == "" {
		n.rawNamespace = text
	}
}

func (p *spParser) namespace() {
	before := p.content(-1)
	if p.i == 0 {
		before = noNamespace
	}
	switch p.i++; p.kind(0) {
	case 'w':
		p.word(before)
	case '*':
		p.universal(before)
	default:
		p.fail()
	}
}

func (p *spParser) universal(namespace string) {
	if p.content(1) == "|" {
		p.i++
		p.namespace()
		return
	}
	p.add(&spNode{kind: spUniversal, value: "*"}, namespace)
	p.i++
}

func (p *spParser) word(namespace string) {
	if p.content(1) == "|" {
		p.i++
		p.namespace()
		return
	}
	p.splitWord(namespace, nil)
}

var keyframesPercentRe = lazyregexp.New(`^[0-9]+\.[0-9]+%$`)

// splitWord reads a word such as a.b#c, which is several nodes. first gets the
// text of the first one, if it isn't nil, and whether there are more.
func (p *spParser) splitWord(namespace string, first func(text string, more bool)) {
	word := p.content(0)
	for p.kind(1) != 0 && strings.IndexByte("$^=w", p.kind(1)) >= 0 {
		p.i++
		text := p.content(0)
		word += text
		if strings.HasSuffix(text, `\`) && p.kind(1) == ' ' {
			p.i++
			word += p.content(0)
		}
	}
	starts := []int{0}
	isPercent := keyframesPercentRe.MatchString(word)
	begins := func(i int) bool { // a class or an id
		if i > 0 && word[i-1] == '\\' {
			return false
		}
		return word[i] == '.' && !isPercent || word[i] == '#' && !strings.HasPrefix(word[i:], "#{")
	}
	for i := 1; i < len(word); i++ {
		if begins(i) {
			starts = append(starts, i)
		}
	}
	for i, start := range starts {
		text := word[start:]
		if i+1 < len(starts) {
			text = word[start:starts[i+1]]
		}
		if i == 0 && first != nil {
			first(text, len(starts) > 1)
			continue
		}
		n := &spNode{kind: spTag}
		if text != "" && begins(start) {
			if n.kind = spClass; text[0] == '#' {
				n.kind = spID
			}
			text = text[1:]
		}
		if n.value = text; strings.Contains(text, `\`) {
			n.value, n.raw = unesc(text), text
		}
		p.add(n, namespace)
		namespace = ""
	}
	p.i++
}

func (p *spParser) pseudo() {
	colons := ""
	for p.kind(0) == ':' {
		colons += ":"
		p.i++
	}
	if p.kind(0) != 'w' {
		p.fail()
	}
	p.splitWord("", func(text string, more bool) {
		p.add(&spNode{kind: spPseudo, value: colons + text}, "")
		if more && p.kind(1) == '(' {
			p.fail()
		}
	})
}

func (p *spParser) comma(root *spNode) {
	if p.i == len(p.tokens)-1 {
		root.comma = true
		p.i++
		return
	}
	selector := &spNode{kind: spSelector}
	p.current.parent.append(selector)
	p.current = selector
	p.i++
}

func (p *spParser) parentheses(root *spNode) {
	last := p.current.last()
	p.i++
	open := 1
	count := func() {
		switch p.kind(0) {
		case '(':
			open++
		case ')':
			open--
		}
	}
	if last != nil && last.kind == spPseudo {
		around := p.current
		if p.depth++; p.depth > maxBrackets {
			tooManyBrackets(p.source)
		}
		p.current = &spNode{kind: spSelector}
		last.append(p.current)
		for p.i < len(p.tokens) && open > 0 {
			if count(); open > 0 {
				p.parse(root, false)
			} else {
				p.i++
			}
		}
		p.current = around
		p.depth--
	} else {
		text := "("
		for p.i < len(p.tokens) && open > 0 {
			count()
			text += p.content(0)
			p.i++
		}
		switch {
		case last == nil:
			p.add(&spNode{kind: spString, value: text}, "")
		case last.kind == spAttribute && !last.attr.hasValue:
		default:
			if last.raw != "" {
				last.raw += text
			}
			if last.value += text; last.kind == spAttribute {
				last.attr.quote = ""
			}
		}
	}
	if open > 0 {
		p.fail()
	}
}

func (p *spParser) space() {
	comments := !slices.ContainsFunc(p.current.nodes, func(n *spNode) bool { return n.kind != spComment })
	switch before, after := p.kind(-1), p.kind(1); {
	case before == 0 || before == ',' || before == '(' || comments:
		p.spaces = p.content(0)
		p.i++
	case after == 0 || after == ',' || after == ')':
		p.current.last().after = p.content(0)
		p.i++
	default:
		p.combinator()
	}
}

// combinator reads a combinator, which can be only space, and the space and the
// comments around it.
func (p *spParser) combinator() {
	if p.content(0) == "|" {
		p.namespace()
		return
	}
	next := p.i
	for next < len(p.tokens) && (p.tokens[next].kind == ' ' || p.tokens[next].kind == 'c') {
		next++
	}
	if next == len(p.tokens) || p.tokens[next].kind == ',' || p.tokens[next].kind == ')' {
		nodes := p.spaceNodes(next)
		last := p.current.last()
		if last == nil {
			for _, n := range nodes {
				p.add(n, "")
			}
		} else if len(nodes) > 0 {
			space, raw := joinSpace(nodes)
			if raw != space {
				last.rawAfter = spRaw{last.spaceAfter() + raw, true}
			}
			last.after += space
		}
		return
	}
	var nodes []*spNode
	if next > p.i {
		nodes = p.spaceNodes(next)
	}
	n := &spNode{kind: spCombinator}
	switch {
	case p.kind(0) == '/' && p.kind(1) == 'w' && p.kind(2) == '/':
		name := p.content(1)
		if n.value = "/" + strings.ToLower(unesc(name)) + "/"; n.value != "/"+name+"/" {
			n.raw = "/" + name + "/"
		}
		p.i += 3
	case p.kind(0) == '>':
		n.value = p.content(0)
		p.i++
	case nodes == nil:
		p.fail()
	default:
		n.value = " "
	}
	switch space, raw := joinSpace(nodes); {
	case n.value != " ":
		n.before = space
		if raw != space {
			n.rawBefore = spRaw{raw, true}
		}
	case strings.HasSuffix(space, " ") && strings.HasSuffix(raw, " "):
		n.before = space[:len(space)-1]
		n.rawBefore = spRaw{raw[:len(raw)-1], true}
	case strings.HasPrefix(space, " ") && strings.HasPrefix(raw, " "):
		n.after = space[1:]
		n.rawAfter = spRaw{raw[1:], true}
	default:
		n.raw = raw
	}
	if p.kind(0) == ' ' {
		n.after = p.content(0)
		p.i++
	}
	p.add(n, "")
}

// spaceNodes makes nodes of the space and the comments up to a token.
func (p *spParser) spaceNodes(end int) (nodes []*spNode) {
	space := ""
	for ; p.i < end; p.i++ {
		if p.kind(0) == ' ' {
			space += p.content(0)
			continue
		}
		nodes = append(nodes, &spNode{kind: spComment, value: p.content(0), before: space})
		space = ""
	}
	switch {
	case space == "":
	case len(nodes) > 0:
		nodes[len(nodes)-1].after = space
	default:
		nodes = []*spNode{{kind: spString, before: space}}
	}
	return nodes
}

// joinSpace returns the space of such nodes, without and with the comments.
func joinSpace(nodes []*spNode) (space, raw string) {
	for _, n := range nodes {
		space += n.before + n.after
		raw += n.before + n.value + n.after
	}
	return space, raw
}

// attribute reads "[" to "]".
func (p *spParser) attribute() {
	p.i++
	start := p.i
	for p.kind(0) != ']' {
		if p.kind(0) == 0 {
			p.fail()
		}
		p.i++
	}
	in := p.tokens[start:p.i]
	if len(in) == 1 && in[0].kind != 'w' {
		p.fail()
	}
	kind := func(i int) byte {
		if i < len(in) {
			return in[i].kind
		}
		return 0
	}
	// follows is kind for a token that the original takes for granted.
	follows := func(i int) byte {
		if i >= len(in) {
			p.fail()
		}
		return in[i].kind
	}
	a := &spAttr{}
	n := &spNode{kind: spAttribute, attr: a}
	const nothing = -1
	last := nothing      // the part that was read last
	spaced := false      // there is space after it
	raws := false        // something is written in another way than its value says
	space, raw := "", "" // what is in front of the next part, without and with comments
	placed := func(at int) {
		if space != "" {
			a.spaces[at].before = space
		}
		if raw != "" {
			a.rawSpaces[at].before = spRaw{raw, true}
			raws = true
		}
		space, raw = "", ""
	}
	for i, t := range in {
		switch t.kind {
		case ' ':
			if spaced = true; last == nothing {
				space += t.text
				raw += t.text
				continue
			}
			a.spaces[last].after += t.text
			if after := &a.rawSpaces[last].after; after.text != "" {
				after.text += t.text
			}
			continue
		case '*':
			if follows(i+1) == '=' {
				a.operator, last = t.text, spOperator
			} else if !n.hasNamespace || last == spNamespace && !spaced {
				commented := raw != ""
				if placed(spName); commented {
					a.rawSpaces[spName].before.text = "" // as in the original
				}
				if n.namespace += t.text; n.rawNamespace != "" {
					n.rawNamespace += t.text
				}
				n.hasNamespace, last = true, spNamespace
			}
		case '$', '^':
			if t.kind == '$' && last == spValue {
				n.value += "$"
				if n.raw != "" {
					n.raw += "$"
				}
				continue
			}
			if follows(i+1) == '=' {
				a.operator, last = t.text, spOperator
			}
		case '>':
			if t.text != "~" && t.text != "|" {
				break
			}
			if follows(i+1) == '=' {
				a.operator, last = t.text, spOperator
			} else if t.text == "|" && !n.hasNamespace && a.name == "" {
				n.hasNamespace = true
			}
		case 'w':
			switch {
			case kind(i+1) == '>' && in[i+1].text == "|" && kind(i+2) != 0 && kind(i+2) != '=' && a.operator == "" && !n.hasNamespace:
				n.namespace, n.hasNamespace, last = t.text, true, spNamespace
			case a.name == "" || last == spName && !spaced:
				placed(spName)
				a.name += t.text
				if a.rawName != "" {
					a.rawName += t.text
				}
				last = spName
			case !a.hasValue || last == spValue && !spaced && a.quote == "":
				text := unesc(t.text)
				if text != t.text || n.raw != "" {
					n.raw = n.text() + t.text
					raws = true
				}
				n.value += text
				a.hasValue, a.quote, last = true, "", spValue
			case a.quote != "" || spaced:
				a.insensitive = t.text == "i" || t.text == "I"
				if t.text != "i" {
					a.flag = t.text
					raws = true
				}
				last = spFlag
				placed(spFlag)
			case !raws:
				p.fail()
			default:
				if last = spValue; n.raw != "" {
					n.raw += t.text
				}
				n.value += t.text
			}
		case '"':
			if a.name == "" || a.operator == "" {
				p.fail()
			}
			a.quote = t.text[:1]
			n.value, n.raw = unesc(t.text[1:len(t.text)-1]), t.text
			a.hasValue, last, raws = true, spValue, true
		case '=':
			if a.name == "" || n.value != "" {
				p.fail()
			}
			a.operator += t.text
			last = spOperator
		case 'c':
			raws = raws || last != nothing
			switch {
			case last == nothing:
				raw += t.text
			case spaced || kind(i+1) == ' ' || last == spFlag:
				after := &a.rawSpaces[last].after
				if after.text == "" {
					after.text = a.spaces[last].after
				}
				after.text += t.text
				after.set = true
			case last == spName:
				if a.rawName == "" {
					a.rawName = a.name
				}
				a.rawName += t.text
			case last == spOperator:
				if a.rawOperator == "" {
					a.rawOperator = a.operator
				}
				a.rawOperator += t.text
			case last == spValue:
				n.raw = n.text() + t.text
			default:
				if n.rawNamespace == "" {
					n.rawNamespace = n.namespace
				}
				n.rawNamespace += t.text
			}
			continue
		default:
			p.fail()
		}
		spaced = false
	}
	if strings.Contains(a.name, `\`) {
		if a.rawName == "" {
			a.rawName = a.name
		}
		a.name = unesc(a.name)
		raws = true
	}
	switch written := n.namespace; {
	case strings.Contains(written, `\`):
		if n.namespace = unesc(written); n.rawNamespace == "" {
			n.rawNamespace = written
		}
	case !raws:
		n.setNamespace(written)
	}
	p.add(n, "")
	p.i++
}

// setName changes the name, for which it is escaped again.
func (n *spNode) setName(name string) {
	n.attr.name, n.attr.rawName = name, ""
	if escaped := cssescIdentifier(name); escaped != name {
		n.attr.rawName = escaped
	}
}
