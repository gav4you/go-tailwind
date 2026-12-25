package tailwind

import (
	"iter"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file has the package postcss-selector-parser, as far as plugins take a selector
// apart and change it:
//
//	selectorParser((root) => root.walkClasses((c) => {
//	  c.value = 'children:' + c.value
//	  c.parent.insertAfter(c, selectorParser().astSync(' > *'))
//	})).processSync(selector)
//
// @tailwindcss/typography does that with the pseudo-elements at the end of a selector.

type (
	// jsSelector is a node of a selector. In JavaScript it is host.
	jsSelector struct {
		kind          string
		value         any     // undefined for a root and a selector
		text          string  // how the value is written, if that is another way
		escaped       bool    // for a class: it has or had such a text
		before, after string  // the spaces around it
		nodes         *jsList // nil for one that can't have any
		parent        *jsHost // the node that it was put in last
		walks         []*int  // where the walks under way are in nodes
		by            *selectorParser
		host          *jsHost
	}
	// selectorParser is a version of the package.
	selectorParser struct{ v7 bool }
)

// selectorVersions are the versions of the package that work like this file. What
// changed with 7 is in it. Only 7.2.0 escaped more.
var selectorVersions = lazyregexp.New(`^(?:[~^]?[67](?:\.|$)|$)`)

// selectorParser finds the package for the file m. A project need not have it installed.
func (m *jsModule) selectorParser() (any, bool) {
	version := jsmodule.ReadFile(m.run.readFile).Version(filepath.Dir(m.path), "postcss-selector-parser")
	if !selectorVersions.MatchString(version) || version == "7.2.0" {
		return nil, false
	}
	p := &selectorParser{v7: strings.HasPrefix(strings.TrimLeft(version, "~^"), "7")}
	props := NewObj("attribute", notHere("postcss-selector-parser.attribute"), "comment", notHere("postcss-selector-parser.comment"),
		"string", notHere("postcss-selector-parser.string"))
	is := func(name string, test func(n *jsSelector) bool) {
		props.Set(name, &jsNative{name: name, partly: true, call: func(c *jsCall) any {
			n := selectorNode(c.arg(0))
			if n == nil && c.arg(0) != nil {
				c.m.unsupported(c.at, "postcss-selector-parser."+name+"() of this value")
			}
			return n != nil && test(n)
		}})
	}
	for _, kind := range [][3]string{{"attribute", "", "isAttribute"}, {"class", "className", "isClassName"}, {"combinator", "combinator", "isCombinator"},
		{"comment", "", "isComment"}, {"id", "id", "isIdentifier"}, {"nesting", "nesting", "isNesting"}, {"pseudo", "pseudo", "isPseudo"},
		{"root", "root", "isRoot"}, {"selector", "selector", "isSelector"}, {"string", "", "isString"}, {"tag", "tag", "isTag"},
		{"universal", "universal", "isUniversal"}} {
		props.Set(strings.ToUpper(kind[0]), kind[0])
		is(kind[2], func(n *jsSelector) bool { return n.kind == kind[0] })
		if kind[1] != "" {
			props.Set(kind[1], &jsNative{name: kind[1], partly: true, call: func(c *jsCall) any { return p.create(c, kind[0]) }})
		}
	}
	isElement := func(n *jsSelector) bool {
		s, _ := n.value.(string)
		return n.kind == "pseudo" && (strings.HasPrefix(s, "::") || slices.Contains([]string{":before", ":after", ":first-letter", ":first-line"}, strings.ToLower(s)))
	}
	is("isNode", func(*jsSelector) bool { return true })
	is("isContainer", func(n *jsSelector) bool { return n.nodes != nil })
	is("isNamespace", func(n *jsSelector) bool { return n.kind == "attribute" || n.kind == "tag" })
	is("isPseudoElement", isElement)
	is("isPseudoClass", func(n *jsSelector) bool { return n.kind == "pseudo" && !isElement(n) })
	return &jsNative{name: "parser", names: strictFunction, props: props, call: func(c *jsCall) any { return p.processor(c, c.arg(0)) }}, true
}

// create is what the functions parser.pseudo({ value }) and so on do.
func (p *selectorParser) create(c *jsCall, kind string) any {
	var value any
	for k, v := range c.options() {
		if value = v; k != "value" || !isText(v) {
			c.m.unsupported(c.at, "."+c.name+"() with this argument")
		}
	}
	switch kind {
	case "nesting":
		value = "&"
	case "universal":
		value = "*"
	}
	return p.node(kind, value, "").host
}

// processor is what parser(change) gives.
func (p *selectorParser) processor(c *jsCall, change any) any {
	if change != nil && !isFunction(change) || len(c.args) > 1 {
		c.m.unsupported(c.at, "postcss-selector-parser with this argument")
	}
	run := func(c *jsCall) (root *jsSelector, result any) {
		s, ok := c.arg(0).(string)
		if !ok || c.arg(1) != nil {
			c.m.unsupported(c.at, "."+c.name+"() with this argument")
		}
		root = p.parse(c, s)
		if change != nil {
			result = c.m.call(c.at, change, []any{root.host})
		}
		if h, ok := result.(*jsHost); ok && selectorNode(h) == nil {
			c.m.unsupported(c.at, "this result of a function")
		}
		return root, result
	}
	return &jsHost{name: "a processor of selectors", methods: func(name string) func(c *jsCall) any {
		switch name {
		case "astSync":
			return func(c *jsCall) any { root, _ := run(c); return root.host }
		case "processSync":
			return func(c *jsCall) any { root, _ := run(c); return root.print(c.m, c.at) }
		case "transformSync":
			return func(c *jsCall) any { _, result := run(c); return result }
		}
		return nil
	}}
}

// ---- reading a selector ----

// plainAttribute matches the attributes that are printed as they were.
var plainAttribute = lazyregexp.New(`^\[[\w-]+(?:[~|^$*]?=(?:[a-zA-Z][\w-]*|"[\w -]*"|'[\w -]*')(?: [isIS])?)?\]$`)

func (p *selectorParser) parse(c *jsCall, s string) *jsSelector {
	c.m.grow(c.at, len(s), 64*len(s))
	if strings.Count(s, "(") > maxSelectorDepth/2 {
		c.m.unsupported(c.at, "so deep a selector")
	}
	if mistake := selectorMistake(s); mistake != "" {
		c.m.fail(c.at, "%s", mistake)
	}
	parsed := parseValidSelector(s)
	if parsed.comma || strings.Contains(strings.ReplaceAll(s, "|=", ""), "|") || strings.Contains(s, "/*") || s != "" && strings.TrimSpace(s) == "" {
		c.m.unsupported(c.at, "a selector like "+strconv.Quote(s))
	}
	var selectors func(list []*selSel) []*jsSelector
	selectors = func(list []*selSel) (out []*jsSelector) {
		for _, sel := range list {
			var nodes []*jsSelector
			for _, x := range sel.nodes {
				kind, value, text, before, after := selectorKinds[x.kind], x.value, "", x.before, x.after
				switch {
				case kind == "", kind == "attribute" && !plainAttribute.MatchString(x.value):
					c.m.unsupported(c.at, "a selector like "+strconv.Quote(s))
				case kind == "class":
					text = x.raw
				case kind == "combinator" && strings.HasSuffix(x.raw, " "): // a space, and others beside it
					before = x.raw[:len(x.raw)-1]
				case kind == "combinator" && strings.HasPrefix(x.raw, " "):
					after = x.raw[1:]
				case kind == "combinator":
					text = x.raw
				case kind == "id", kind == "tag":
					text = strings.TrimPrefix(value, "#")
					value = unesc(text)
				}
				n := p.node(kind, value, text, selectors(x.args)...)
				n.before, n.after = before, after
				nodes = append(nodes, n)
			}
			out = append(out, p.node("selector", nil, "", nodes...))
		}
		return out
	}
	return p.node("root", nil, "", selectors(parsed.sels)...)
}

var selectorKinds = map[selKind]string{selAttr: "attribute", selClass: "class", selCombinator: "combinator", selID: "id",
	selNesting: "nesting", selPseudo: "pseudo", selTag: "tag", selUniversal: "universal"}

// node makes a node.
func (p *selectorParser) node(kind string, value any, text string, nodes ...*jsSelector) *jsSelector {
	n := &jsSelector{kind: kind, value: value, by: p}
	if text != value {
		n.text, n.escaped = text, kind == "class" && text != ""
	}
	n.host = &jsHost{name: "a node of a selector", methods: selectorMethod, node: n}
	if kind == "root" || kind == "selector" || kind == "pseudo" {
		n.nodes = &jsList{}
	}
	for _, child := range nodes {
		child.parent = n.host
		n.nodes.items = append(n.nodes.items, child.host)
	}
	return n
}

// ---- printing it ----

func (n *jsSelector) print(m *jsModule, at jsread.Stmt) string {
	var b strings.Builder
	n.write(m, at, &b, 0)
	return b.String()
}

func (n *jsSelector) write(m *jsModule, at jsread.Stmt, b *strings.Builder, depth int) {
	if depth > maxSelectorDepth {
		m.unsupported(at, "so deep a selector")
	}
	m.grow(at, b.Len(), 64)
	between := ","
	switch n.kind {
	case "root":
	case "selector":
		between = ""
	default:
		b.WriteString(n.before)
		defer func() { b.WriteString(n.after) }()
		switch n.kind {
		case "class":
			b.WriteByte('.')
		case "id":
			b.WriteByte('#')
		}
		if n.text != "" {
			b.WriteString(n.text)
		} else {
			b.WriteString(m.str(at, n.value))
		}
		if n.kind != "pseudo" || len(n.nodes.items) == 0 {
			return
		}
		b.WriteByte('(')
		defer b.WriteByte(')')
	}
	for i, child := range n.nodes.items {
		if i > 0 {
			b.WriteString(between)
		}
		x := selectorNode(child)
		if x == nil {
			m.unsupported(at, "a selector with this value in it")
		}
		x.write(m, at, b, depth+1)
	}
}

// ---- what a node has ----

// get finds a property that is no method.
func (n *jsSelector) get(_ *jsModule, _ jsread.Stmt, name string) (v any, ok bool) {
	switch name {
	case "type":
		return n.kind, true
	case "value":
		return n.value, n.kind != "attribute"
	case "parent":
		if n.parent == nil {
			return nil, true
		}
		return n.parent, true
	case "raws": // how a class is written, if that is not as its value
		if n.kind != "class" || !n.escaped {
			return nil, n.kind == "class"
		}
		raws := &jsHost{name: "raws", props: NewObj(), names: []string{}}
		if n.text != "" {
			raws.props.Set("value", n.text)
		}
		return raws, true
	}
	if n.nodes == nil {
		return nil, slices.Contains(selectorListNames, name)
	}
	switch items := n.nodes.items; {
	case name == "nodes":
		return n.nodes, true
	case name == "length":
		return float64(len(items)), true
	case name != "first" && name != "last":
		return nil, false
	case len(items) == 0:
		return nil, true
	case name == "first":
		return items[0], true
	default:
		return items[len(items)-1], true
	}
}

// selectorListNames are the names that only a node with others in it has.
var selectorListNames = strings.Fields(`append at atPosition each empty every filter first index insertAfter insertBefore last length map
	nodes prepend reduce removeAll removeChild some sort split walk walkAttributes walkClasses walkCombinators walkComments walkIds
	walkNesting walkPseudos walkTags walkUniversals`)

// set is node[name] = v.
func (n *jsSelector) set(m *jsModule, at jsread.Stmt, name string, v any) {
	s, ok := v.(string)
	if name != "value" || !ok || slices.Contains([]string{"attribute", "root", "selector"}, n.kind) ||
		n.kind == "combinator" && n.text != "" && n.by.v7 { // from 7.1.7 on it is written as its new value
		m.unsupported(at, "this change to a node of a selector")
	}
	n.value = s
	if n.kind == "class" { // the others go on being written as they were
		n.text = ""
		if escaped := cssescIdentifier(s); escaped != s {
			n.text, n.escaped = escaped, true
		}
	}
}

// walkedKinds are the functions that walk through the nodes of one kind.
var walkedKinds = map[string]string{"walkAttributes": "attribute", "walkClasses": "class", "walkCombinators": "combinator", "walkComments": "comment",
	"walkIds": "id", "walkNesting": "nesting", "walkPseudos": "pseudo", "walkTags": "tag", "walkUniversals": "universal"}

// selectorMethod finds a method of a node.
func selectorMethod(name string) func(c *jsCall) any {
	var method func(n *jsSelector, c *jsCall) any
	switch kind := walkedKinds[name]; name {
	case "append":
		method = func(n *jsSelector, c *jsCall) any { return n.insert(c, len(n.nodes.items), c.arg(0), nil) }
	case "at":
		method = func(n *jsSelector, c *jsCall) any { return n.at(c.integer(0, 0)) }
	case "clone":
		method = func(n *jsSelector, c *jsCall) any {
			copied := n.clone(c, 0)
			for k, v := range c.options() {
				copied.set(c.m, c.at, k, v)
			}
			return copied.host
		}
	case "each":
		method = func(n *jsSelector, c *jsCall) any {
			return n.each(c, func(child, i any) any { return c.call(child, i) })
		}
	case "every", "filter", "map", "reduce", "some", "sort":
		method = func(n *jsSelector, c *jsCall) any {
			args := []any{c.arg(0)}
			if name == "reduce" {
				args = append(args, c.arg(1))
			}
			return (&jsNative{method: listMethod(name)}).run(&jsCall{name: name, m: c.m, at: c.at, this: n.nodes, args: args})
		}
	case "index":
		method = func(n *jsSelector, c *jsCall) any { return n.index(c, c.arg(0)) }
	case "insertAfter", "insertBefore":
		method = func(n *jsSelector, c *jsCall) any {
			if len(c.args) != 2 {
				c.m.unsupported(c.at, "."+name+"() with other than two arguments")
			}
			return n.insertBeside(c, c.arg(0), c.arg(1), name == "insertAfter")
		}
	case "next", "prev":
		method = func(n *jsSelector, c *jsCall) any {
			parent, at := n.place(c), 1.0
			if name == "prev" {
				at = -1
			}
			return parent.at(parent.index(c, n.host) + at)
		}
	case "prepend":
		method = func(n *jsSelector, c *jsCall) any {
			return n.insert(c, 0, c.arg(0), func(int) bool { return n.by.v7 })
		}
	case "remove":
		method = func(n *jsSelector, c *jsCall) any { n.remove(c); return n.host }
	case "removeAll", "empty":
		method = func(n *jsSelector, c *jsCall) any {
			for _, child := range n.nodes.items {
				n.child(c, child).parent = nil
			}
			n.nodes = &jsList{}
			return n.host
		}
	case "removeChild":
		method = func(n *jsSelector, c *jsCall) any { n.removeChild(c, c.arg(0)); return n.host }
	case "replaceWith":
		method = func(n *jsSelector, c *jsCall) any {
			if n.parent != nil {
				for _, other := range c.args {
					n.place(c).insertBeside(c, n.host, other, false)
				}
				n.remove(c)
			}
			return n.host
		}
	case "toString":
		method = func(n *jsSelector, c *jsCall) any { return n.print(c.m, c.at) }
	case "walk":
		method = func(n *jsSelector, c *jsCall) any {
			return n.walk(c, func(child, i any) any { return c.call(child, i) })
		}
	default:
		if kind == "" {
			return nil
		}
		method = func(n *jsSelector, c *jsCall) any {
			return n.walk(c, func(child, _ any) any {
				if selectorNode(child).kind != kind {
					return nil
				}
				return c.m.callWith(c.at, c.arg(0), n.host, []any{child})
			})
		}
	}
	return func(c *jsCall) any {
		n := selectorNode(c.this)
		if n == nil || n.nodes == nil && slices.Contains(selectorListNames, name) {
			c.m.unsupported(c.at, "."+name+"() of this value")
		}
		return method(n, c)
	}
}

// selectorNode is the node that v is, or nil.
func selectorNode(v any) *jsSelector {
	if h, ok := v.(*jsHost); ok {
		n, _ := h.node.(*jsSelector)
		return n
	}
	return nil
}

// child is the node that v is.
func (n *jsSelector) child(c *jsCall, v any) *jsSelector {
	child := selectorNode(v)
	if child == nil {
		c.m.unsupported(c.at, "a value that is no node in a selector")
	}
	return child
}

// place is the node that n is in.
func (n *jsSelector) place(c *jsCall) *jsSelector {
	if n.parent == nil {
		c.m.fail(c.at, ".%s() of a node that is in no selector", c.name)
	}
	return selectorNode(n.parent)
}

func (n *jsSelector) at(i float64) any {
	if i < 0 || i >= float64(len(n.nodes.items)) {
		return nil
	}
	return n.nodes.items[int(i)]
}

// index is where v is in the nodes, or -1. It can be a number already.
func (n *jsSelector) index(c *jsCall, v any) float64 {
	if i, ok := v.(float64); ok {
		if i != math.Trunc(i) {
			c.m.unsupported(c.at, "this place in a selector")
		}
		return i
	}
	return float64(slices.IndexFunc(n.nodes.items, func(item any) bool { return sameValue(item, v) }))
}

// insert puts a node at a place. moves tells which walks go on one place further.
func (n *jsSelector) insert(c *jsCall, place int, v any, moves func(at int) bool) any {
	n.child(c, v).parent = n.host
	n.nodes.items = slices.Insert(n.nodes.items, place, v)
	c.m.grow(c.at, len(n.nodes.items), itemSize*len(n.nodes.items))
	for _, at := range n.walks {
		if moves != nil && moves(*at) {
			*at++
		}
	}
	return n.host
}

// insertBeside puts a node before or after another one.
func (n *jsSelector) insertBeside(c *jsCall, old, v any, after bool) any {
	n.child(c, v)
	i := int(n.index(c, old))
	place := i // as list.splice() takes it
	if after {
		place++
	}
	if place < 0 {
		place = max(0, len(n.nodes.items)+place)
	}
	return n.insert(c, min(place, len(n.nodes.items)), v, func(at int) bool {
		switch {
		case after && n.by.v7:
			return i < at
		case after:
			return i <= at
		case n.by.v7:
			return at >= i
		}
		return at <= i
	})
}

func (n *jsSelector) remove(c *jsCall) {
	if n.parent != nil {
		n.place(c).removeChild(c, n.host)
	}
	n.parent = nil
}

func (n *jsSelector) removeChild(c *jsCall, v any) {
	i := n.index(c, v)
	child := n.at(i)
	if child == nil {
		c.m.fail(c.at, ".%s() of a node that is not there", c.name)
	}
	n.child(c, child).parent = nil
	n.nodes.items = slices.Delete(n.nodes.items, int(i), int(i)+1)
	for _, at := range n.walks {
		if *at >= int(i) {
			*at--
		}
	}
}

// each calls f with the nodes and their places, until that returns false.
func (n *jsSelector) each(c *jsCall, f func(child, i any) any) any {
	c.needsFunction()
	at := 0
	n.walks = append(n.walks, &at)
	defer func() { n.walks = slices.DeleteFunc(n.walks, func(other *int) bool { return other == &at }) }()
	for ; at < len(n.nodes.items); at++ {
		c.m.grow(c.at, 0, 64)
		if f(n.nodes.items[at], float64(at)) == false {
			return false
		}
	}
	return nil
}

// walk is each for the nodes in the nodes too.
func (n *jsSelector) walk(c *jsCall, f func(child, i any) any) any {
	return n.each(c, func(v, i any) any {
		child := n.child(c, v)
		if result := f(v, i); result == false {
			return false
		}
		if child.nodes != nil && len(child.nodes.items) > 0 {
			return child.walk(c, f)
		}
		return nil
	})
}

func (n *jsSelector) clone(c *jsCall, depth int) *jsSelector {
	if c.m.grow(c.at, 0, 64); depth > maxSelectorDepth {
		c.m.unsupported(c.at, "so deep a selector")
	}
	copied := n.by.node(n.kind, n.value, n.text)
	copied.before, copied.after, copied.escaped = n.before, n.after, n.escaped
	if n.nodes != nil {
		for _, v := range n.nodes.items {
			child := n.child(c, v).clone(c, depth+1)
			child.parent = copied.host
			copied.nodes.items = append(copied.nodes.items, child.host)
		}
	}
	return copied
}

// options are the properties of an object that a function can be called with.
func (c *jsCall) options() iter.Seq2[string, any] {
	switch o := c.arg(0).(type) {
	case nil:
		return NewObj().All()
	case *Obj:
		if o.js == nil {
			return c.m.run.all(o)
		}
	}
	c.m.unsupported(c.at, "."+c.name+"() with this argument")
	return nil
}
