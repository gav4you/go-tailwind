package tailwind

// Port of postcss-selector-parser 6.1 (MIT, Ben Briggs), for cssnano, which looks
// at each part of a selector and at the space around it. It leaves comments out,
// but those in an attribute stay until that is minified. The parser in selector.go
// is a smaller one, for what Tailwind does with selectors.

import (
	"cmp"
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
	spString
)

type spNode struct {
	kind  spKind
	value string
	raw   string // raws.value, printed in place of value unless it is empty

	before, after string // the space around the node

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

// spAttr is what only an attribute selector has. The value is in the node. What is
// raw has the comments, and is printed unless it is empty.
type spAttr struct {
	name, rawName         string
	operator, rawOperator string
	hasValue              bool
	quote                 string // the quotation mark, empty if there is none
	insensitive           bool
	flag                  string // raws.insensitiveFlag
	spaces                [spParts]spSpaces
}

// spSpaces is the space around a part of an attribute selector.
type spSpaces struct{ before, after, rawAfter string }

// The parts of an attribute selector that have space around them.
const (
	spName = iota
	spOperator
	spValue
	spFlag
	spNamespace
	spParts
)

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
	b.WriteString(n.before)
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
	b.WriteString(n.after)
}

func (n *spNode) writeAttribute(b *strings.Builder) {
	a := n.attr
	part := func(at int, text string) {
		space := a.spaces[at]
		if at == spFlag && text != "" && a.quote == "" && space.before == "" && a.spaces[spValue].after == "" {
			space.before = " "
		}
		b.WriteString(space.before + text + cmp.Or(space.rawAfter, space.after))
	}
	b.WriteByte('[')
	part(spName, n.qualified(cmp.Or(a.rawName, a.name)))
	if a.operator != "" && a.hasValue {
		part(spOperator, cmp.Or(a.rawOperator, a.operator))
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
	tokens  []selToken // without the comments
	starts  []int      // where in source they are
	i       int
	current *spNode // the selector that is being read
	spaces  string  // for the next node
	depth   int     // of the brackets around it
}

// spParse parses a list of selectors. ok is false where the original throws.
func spParse(selector string) (root *spNode, ok bool) {
	tokens, mistake := selTokens(selector)
	if mistake != "" {
		return nil, false
	}
	p := &spParser{source: selector, current: &spNode{kind: spSelector}}
	at := 0
	for _, t := range tokens {
		switch last := len(p.tokens) - 1; {
		case t.kind == 'c':
		case t.kind == ' ' && last >= 0 && p.tokens[last].kind == ' ':
			p.tokens[last].text += t.text // there was a comment between them
		default:
			p.tokens, p.starts = append(p.tokens, t), append(p.starts, at)
		}
		at += len(t.text)
	}
	root = &spNode{kind: spRoot}
	root.append(p.current)
	threw := throws(func() {
		for p.i < len(p.tokens) {
			p.parse(root, true)
		}
	})
	return root, !threw
}

// fail is where the original throws an error.
func (p *spParser) fail() { fail("the selector %q is not valid", p.source) }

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
	n.escapeNamespace(unesc(text))
	if n.namespace != text && n.rawNamespace == "" {
		n.rawNamespace = text
	}
}

// escapeNamespace takes a namespace without escapes.
func (n *spNode) escapeNamespace(name string) {
	n.namespace, n.rawNamespace = name, ""
	if escaped := cssescIdentifier(name); escaped != name && name != "*" && name != "&" {
		n.rawNamespace = escaped
	}
}

func (p *spParser) namespace() {
	before := p.content(-1)
	if last := p.kind(-1); last == 0 || last == ',' || last == '(' {
		before = noNamespace // the original takes a comma or a bracket for one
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
			if last.attr.operator != "" {
				p.fail() // The original writes "[a=](b)" as "[a=undefined(b)]".
			}
		default:
			if last.raw != "" {
				last.raw += text
			}
			if last.value += text; last.kind == spAttribute { // takes values with escapes
				last.value, last.attr.quote = unesc(last.value), ""
			}
		}
	}
	if open > 0 {
		p.fail()
	}
}

func (p *spParser) space() {
	switch after := p.kind(1); {
	case len(p.current.nodes) == 0:
		p.spaces = p.content(0)
		p.i++
	case after == 0 || after == ',' || after == ')':
		p.current.last().after = p.content(0)
		p.i++
	default:
		p.combinator()
	}
}

// combinator reads a combinator, which can be only space, and the space around
// it.
func (p *spParser) combinator() {
	if p.content(0) == "|" {
		p.namespace()
		return
	}
	space := ""
	if p.kind(0) == ' ' {
		space = p.content(0)
		p.i++
	}
	n := &spNode{kind: spCombinator, before: space}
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
	case space == "":
		p.fail()
	default: // one of the spaces is the combinator
		n.value, n.before = " ", ""
		if before, found := strings.CutSuffix(space, " "); found {
			n.before, p.spaces = before, "" // raws.spaces.before is what gets printed
		} else if after, found := strings.CutPrefix(space, " "); found {
			n.after = after
		} else {
			n.raw = space
		}
	}
	if p.kind(0) == ' ' {
		n.after = p.content(0)
		p.i++
	}
	p.add(n, "")
}

// attribute reads "[" to "]".
func (p *spParser) attribute() {
	start := p.starts[p.i] + 1
	for p.i++; p.kind(0) != ']'; p.i++ {
		if p.kind(0) == 0 {
			p.fail()
		}
	}
	in, _ := selTokens(p.source[start:p.starts[p.i]]) // which has the comments, too
	p.i++
	if len(in) == 1 && in[0].kind != 'w' {
		p.fail()
	}
	// next is the kind of what comes after token i, and 0 at the end.
	next := func(i int) byte {
		if i+1 < len(in) {
			return in[i+1].kind
		}
		return 0
	}
	// follows is next where the original takes it for granted that there is something.
	follows := func(i int) byte {
		kind := next(i)
		if kind == 0 {
			p.fail()
		}
		return kind
	}
	a := &spAttr{}
	n := &spNode{kind: spAttribute, attr: a}
	const nothing = -1
	last := nothing // the part that was read last
	spaced := false // there is space after it
	raws := false   // the original has an object for what is raw
	early := false  // and had it when it came to the namespace
	space := ""     // in front of the first part, with the comments
	first := func() (before string) {
		raws = raws || space != ""
		before, space = space, ""
		return before
	}
	namespace := func(text string) {
		if !n.hasNamespace {
			early = raws
		}
		n.namespace += text
		if n.rawNamespace != "" {
			n.rawNamespace += text
		}
		n.hasNamespace, last = true, spNamespace
	}
	for i, t := range in {
		switch t.kind {
		case ' ':
			if spaced = true; last == nothing {
				space += t.text
				continue
			}
			around := &a.spaces[last]
			if around.after += t.text; around.rawAfter != "" {
				around.rawAfter += t.text
			}
			continue
		case 'c':
			if last == nothing {
				space += t.text
				continue
			}
			raws = true
			if around := &a.spaces[last]; spaced || next(i) == ' ' || last == spFlag {
				around.rawAfter = cmp.Or(around.rawAfter, around.after) + t.text
				continue
			}
			switch last {
			case spName:
				a.rawName = cmp.Or(a.rawName, a.name) + t.text
			case spOperator:
				a.rawOperator = cmp.Or(a.rawOperator, a.operator) + t.text
			case spValue:
				n.raw = n.text() + t.text
			case spNamespace:
				n.rawNamespace = cmp.Or(n.rawNamespace, n.namespace) + t.text
			}
			continue
		case '*':
			if follows(i) == '=' {
				a.operator, last = t.text, spOperator
			} else if !n.hasNamespace || last == spNamespace && !spaced {
				first() // without the space, as in the original
				namespace(t.text)
			}
		case '$', '^':
			if t.kind == '$' && last == spValue {
				n.value += "$"
				if n.raw != "" {
					n.raw += "$"
				}
				continue
			}
			if follows(i) == '=' {
				a.operator, last = t.text, spOperator
			}
		case '>':
			if t.text != "~" && t.text != "|" {
				break
			}
			if follows(i) == '=' {
				a.operator, last = t.text, spOperator
			} else if t.text == "|" && !n.hasNamespace && a.name == "" {
				n.hasNamespace = true
			}
		case 'w':
			switch {
			case isNamespace(in[i+1:]) && a.operator == "" && !n.hasNamespace:
				namespace(t.text)
			case a.name == "" || last == spName && !spaced:
				if before := first(); before != "" {
					a.spaces[spName].before = before
				}
				if a.name += t.text; a.rawName != "" {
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
		default:
			p.fail()
		}
		spaced = false
	}
	if strings.Contains(a.name, `\`) {
		a.name, a.rawName, raws = unesc(a.name), cmp.Or(a.rawName, a.name), true
	}
	switch written := n.namespace; {
	case !strings.Contains(written, `\`) && raws && !early:
	case strings.Contains(written, `\`) && !early:
		n.namespace, n.rawNamespace = unesc(written), cmp.Or(n.rawNamespace, written)
	default:
		n.escapeNamespace(unesc(written))
	}
	p.add(n, "")
}

// isNamespace reports whether what follows a word in an attribute makes a namespace
// of it. The original doesn't look behind comments, and reads [a/**/|b] as [ab].
func isNamespace(next []selToken) bool {
	for len(next) > 0 && next[0].kind == 'c' {
		next = next[1:]
	}
	return len(next) > 1 && next[0].text == "|" && next[1].kind != '='
}

// setName changes the name, for which it is escaped again.
func (n *spNode) setName(name string) {
	n.attr.name, n.attr.rawName = name, ""
	if escaped := cssescIdentifier(name); escaped != name {
		n.attr.rawName = escaped
	}
}
