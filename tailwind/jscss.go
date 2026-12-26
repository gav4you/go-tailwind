package tailwind

import (
	"cmp"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file has the nodes of a stylesheet as PostCSS gives them to plugins: the
// container that the function of a variant gets, and the package postcss for making
// and reading styles.
//
//	addVariant('children', ({ container }) => container.walkRules((rule) => {
//	  rule.selector = `${rule.selector} > *`
//	}))
//
// The nodes are those of the build itself. What they have in raws and source needs an
// engine. A config can put properties of its own on them, such as rule.done = true. How
// PostCSS runs its plugins is in jspostcss.go.

// jsCSS is a node as JavaScript sees it: the Object of the node.
type jsCSS struct {
	n    *Node
	host *jsHost
	// nodes is the list of its nodes, always the same one, once a config has asked for
	// it. A config can't change that list, only have the node do it.
	nodes   *jsList
	proxies bool           // some in that list are proxies
	proxy   *jsHost        // see cssProxy
	marks   map[string]any // see mark
}

var cssTypes = map[NodeType]string{RootNode: "root", RuleNode: "rule", AtRuleNode: "atrule", DeclNode: "decl", CommentNode: "comment"}

// cssOf is what a node has as its Object, always the same for one.
func cssOf(n *Node) *jsCSS {
	x, ok := n.Object.(*jsCSS)
	if !ok {
		x = &jsCSS{n: n}
		x.host = &jsHost{name: "a CSS node", node: x, methods: containerMethod}
		if n.Type == DeclNode || n.Type == CommentNode {
			x.host.methods = cssMethod
		}
		n.Object = x
	}
	return x
}

// cssNode is what JavaScript gets for a node.
func cssNode(n *Node) any {
	if n == nil {
		return nil
	}
	return cssOf(n).host
}

func cssNodes(nodes []*Node) []any {
	list := make([]any, len(nodes))
	for i, n := range nodes {
		list[i] = cssNode(n)
	}
	return list
}

// list is the list of its nodes.
func (x *jsCSS) list() *jsList {
	if x.nodes == nil {
		x.nodes = &jsList{items: cssNodes(x.n.Nodes), css: true}
	}
	return x.nodes
}

func (x *jsCSS) changed(i, del int, added []*Node) {
	switch {
	case x.nodes == nil:
	case i == 0 && len(added) == 0:
		x.nodes.items = x.nodes.items[del:]
	default:
		x.nodes.items = slices.Replace(x.nodes.items, i, i+del, cssNodes(added)...)
	}
}

// replaced leaves the list that the node had to the config.
func (x *jsCSS) replaced() {
	if x.proxies = false; x.nodes != nil {
		x.nodes.css, x.nodes = false, nil
	}
}

// setNodes is node.nodes = v. Proxies stay proxies there.
func (x *jsCSS) setNodes(m *jsModule, at jsread.Stmt, v any) {
	l, ok := v.(*jsList)
	if ok && l == x.nodes {
		return
	}
	if !ok || x.n.Type == DeclNode || x.n.Type == CommentNode || l.css || l.frozen || l.holes || l.props != nil {
		m.unsupported(at, "this change to a CSS node")
	}
	m.grow(at, 0, 128*(len(l.items)+len(x.n.Nodes)))
	nodes, proxies := make([]*Node, len(l.items)), false
	for i, v := range l.items {
		if nodes[i] = cssNodeOf(v); nodes[i] == nil {
			m.unsupported(at, "this change to a CSS node")
		}
		proxies = proxies || isCSSProxy(v)
	}
	if !x.n.SetNodes(nodes) {
		m.unsupported(at, "this change to a CSS node")
	}
	x.nodes, x.proxies, l.css = l, proxies, true
}

// mark sets a property that PostCSS doesn't know, such as rule.done = true. That can also be one
// that only other types of nodes have, such as rule.prop.
func (x *jsCSS) mark(m *jsModule, at jsread.Stmt, name string, v any) {
	text, isText := v.(string)
	switch {
	case isSymbol(name):
	case isAnyObject(v) && !isFunction(v):
		m.unsupported(at, "this change to a CSS node") // each clone gets a copy of the object
	case !slices.Contains(cssNames, name):
	case x.n.Type == AtRuleNode && name == "selector" && isText:
		x.n.Selector = text // Tailwind compares it with that of the next rule
	case x.n.Type != RuleNode && name == "selector", x.n.Type != DeclNode && slices.Contains([]string{"important", "prop", "value"}, name), x.n.Type != CommentNode && name == "text":
	default:
		m.unsupported(at, "this change to a CSS node")
	}
	m.grow(at, len(name), entrySize)
	if x.marks == nil {
		x.marks = map[string]any{}
	}
	x.marks[name] = v
}

// CloneFor gives a clone of the node the same marks. As in PostCSS those with a symbol for a
// name are left out.
func (x *jsCSS) CloneFor(n *Node) {
	for name, v := range x.marks {
		if !isSymbol(name) {
			c := cssOf(n)
			if c.marks == nil {
				c.marks = map[string]any{}
			}
			c.marks[name] = v
		}
	}
}

// marked is the node of a stylesheet that an object is, or nil. It can have marks.
func marked(h *jsHost) (x *jsCSS) {
	switch n := h.node.(type) {
	case *jsCSS:
		return n
	case *cssProxy:
		return n.jsCSS
	}
	return nil
}

// noProxies stops for a node whose list has proxies, because PostCSS does not find a node
// there any more.
func (c *jsCall) noProxies(parent *Node) {
	if x, ok := parent.Object.(*jsCSS); ok && x.proxies {
		c.m.unsupported(c.at, "."+c.name+"() after a change to the list of nodes that a CSS node has")
	}
}

var (
	// cssProperties are those that some nodes have. The others have undefined there.
	cssProperties = strings.Fields("first important last name nodes params prop selector selectors text value variable")
	// containerMethods are what a declaration and a comment have not.
	containerMethods = strings.Fields(`append each every index insertAfter insertBefore normalize prepend push removeAll removeChild
		replaceValues some walk walkAtRules walkComments walkDecls walkRules`)
	// cssNames is all that nodes of any type have, in every version of PostCSS from 8.0 on.
	cssNames = slices.Concat(cssProperties, containerMethods, strings.Fields(`addToError after assign before cleanRaws clone cloneAfter cloneBefore error
		getIterator getProxyProcessor indexes lastEach markClean markDirty next parent positionBy positionInside prev proxyCache proxyOf rangeBy raw raws remove
		replaceWith root source toJSON toProxy toResult toString type warn constructor hasOwnProperty isPrototypeOf propertyIsEnumerable toLocaleString valueOf
		__proto__ __defineGetter__ __defineSetter__ __lookupGetter__ __lookupSetter__`))
)

func (x *jsCSS) get(m *jsModule, at jsread.Stmt, name string) (v any, ok bool) {
	n := x.n
	if v, ok := x.marks[name]; ok {
		return v, true
	}
	switch name {
	case "type":
		return cssTypes[n.Type], true
	case "parent":
		return cssNode(n.Up()), true
	case "proxyOf":
		return x.host, true
	case "nodes", "first", "last":
		switch {
		case !hasNodes(n):
			return nil, true
		case name == "nodes":
			return x.list(), true
		case x.proxies && len(n.Nodes) > 0:
			list := x.list().items
			return list[map[string]int{"last": len(list) - 1}[name]], true
		case name == "first":
			return cssNode(n.first()), true
		}
		return cssNode(n.last()), true
	}
	switch n.Type {
	case RuleNode:
		switch name {
		case "selector":
			return n.Selector, true
		case "selectors":
			m.grow(at, len(n.Selector), 32*len(n.Selector))
			list := &jsList{}
			for _, s := range n.Selectors() {
				list.items = append(list.items, s)
			}
			return list, true
		}
	case AtRuleNode:
		switch name {
		case "name":
			return n.Name, true
		case "params":
			if n.NoParams {
				return nil, true
			}
			return n.Params, true
		}
	case DeclNode:
		switch name {
		case "prop":
			return n.Prop, true
		case "value":
			return n.Value, true
		case "important":
			if n.Important || n.ImportantSet {
				return n.Important, true
			}
		case "variable":
			return strings.HasPrefix(n.Prop, "--") || strings.HasPrefix(n.Prop, "$"), true
		}
	case CommentNode:
		if name == "text" && n.NoRaws {
			return n.Text, true
		} else if name == "text" {
			return jsTrim(n.Text), true
		}
	}
	return nil, slices.Contains(cssProperties, name) || (n.Type == DeclNode || n.Type == CommentNode) && slices.Contains(containerMethods, name) ||
		!slices.Contains(cssNames, name)
}

func (x *jsCSS) set(m *jsModule, at jsread.Stmt, name string, v any) {
	n := x.n
	s, isText := v.(string)
	b, isBool := v.(bool)
	switch kind := cssTypes[n.Type]; {
	case isText && kind == "rule" && name == "selector":
		n.Selector = s
	case isText && kind == "atrule" && name == "name":
		n.Name = s
	case isText && kind == "atrule" && name == "params":
		n.Params, n.NoParams = s, false
	case isText && kind == "decl" && name == "prop":
		n.Prop = s
	case isText && kind == "decl" && name == "value":
		n.Value = s
	case (isBool || v == nil) && kind == "decl" && name == "important":
		n.Important, n.ImportantSet = b, isBool
	case kind == "rule" && name == "selectors":
		items, ok := listOf(v)
		if !ok {
			m.unsupported(at, "this change to a CSS node")
		}
		list := make([]string, len(items))
		for i, s := range items {
			list[i] = m.str(at, s)
		}
		n.SetSelectors(list)
	case name == "nodes":
		x.setNodes(m, at, v)
	default:
		x.mark(m, at, name, v)
	}
}

func (x *jsCSS) print(m *jsModule, at jsread.Stmt) string {
	return m.styles(at, x.n.write(&stringifier{postcss: m.postcssVersion()}))
}

// ---- what a node can do ----

// cssMethod finds a method that every node has.
func cssMethod(name string) func(c *jsCall) any {
	switch name {
	case "after", "before", "cloneAfter", "cloneBefore":
		return ofCSS(func(c *jsCall, n *Node) any {
			parent := c.parentCSS(n)
			if parent == nil {
				c.m.fail(c.at, "%s() of a CSS node that is in no other", name)
			}
			result, v := c.this, c.arg(0)
			if strings.HasPrefix(name, "clone") {
				result = cssNode(c.cloneCSS(n))
				v = result
			}
			if name == "before" || name == "cloneBefore" {
				parent.InsertBefore(n, c.nodesFor(parent, nil, n, v)...)
			} else {
				parent.InsertAfter(n, c.nodesFor(parent, n, nil, v)...)
			}
			return result
		})
	case "assign":
		return ofCSS(func(c *jsCall, _ *Node) any {
			for k, v := range c.options() {
				c.this.(*jsHost).node.set(c.m, c.at, k, v)
			}
			return c.this
		})
	case "clone":
		return ofCSS(func(c *jsCall, n *Node) any { return cssNode(c.cloneCSS(n)) })
	case "next", "prev":
		return ofCSS(func(c *jsCall, n *Node) any {
			parent := n.Up()
			if parent == nil {
				return nil
			}
			i := c.indexCSS(parent, n) + 1
			if name == "prev" {
				i -= 2
			}
			if i < 0 || i >= len(parent.Nodes) {
				return nil
			}
			return cssNode(parent.Nodes[i])
		})
	case "remove":
		return ofCSS(func(c *jsCall, n *Node) any {
			c.leaves(n)
			n.Remove()
			return c.this
		})
	case "replaceWith":
		return ofCSS(func(c *jsCall, n *Node) any {
			parent := c.parentCSS(n)
			if parent == nil {
				return c.this
			}
			after, found := c.this, false
			for _, v := range c.args {
				if v == c.this {
					found = true
					continue
				}
				if !found {
					parent.InsertBefore(n, c.nodesFor(parent, nil, n, v)...)
					continue
				}
				nodes := c.nodesFor(parent, n, nil, v)
				// The next one comes after this argument. PostCSS puts it at the start if that is
				// styles or a list and not a node.
				switch ref := cssNodeOf(after); {
				case after == nil:
					c.m.fail(c.at, "replaceWith() with something after undefined")
				case ref != nil && ref.Type != RootNode:
					parent.InsertAfter(ref, nodes...)
				default:
					parent.InsertFirst(nodes)
				}
				after = v
			}
			if !found {
				n.Remove()
			}
			return c.this
		})
	case "root":
		return ofCSS(func(c *jsCall, n *Node) any { return c.given(n.top()) })
	case "toString":
		return ofCSS(func(c *jsCall, _ *Node) any { return c.this.(*jsHost).node.print(c.m, c.at) })
	}
	return nil
}

// containerMethod is cssMethod for a node that can have others in it.
func containerMethod(name string) func(c *jsCall) any {
	switch name {
	case "append", "prepend":
		return ofCSS(func(c *jsCall, n *Node) any {
			add, args := n.Append, slices.Clone(c.args)
			if name == "prepend" {
				add = n.Prepend
				slices.Reverse(args)
			}
			for _, v := range args {
				if name == "prepend" {
					c.m.grow(c.at, 0, 8*len(n.Nodes))
				}
				add(c.nodesFor(n, nil, nil, v)...)
			}
			if n.Type == AtRuleNode {
				n.HasBody = true
			}
			n.markDirty()
			return c.this
		})
	case "each":
		return ofCSS(func(c *jsCall, n *Node) any {
			if len(n.Nodes) > 0 {
				c.needsFunction()
			}
			return c.eachCSS(n, func(n *Node, i int) any { return c.call(c.given(n), float64(i)) })
		})
	case "every", "some":
		return ofCSS(func(c *jsCall, n *Node) any {
			c.hasList(n)
			args := c.args
			if isCSSProxy(c.this) {
				f := c.arg(0)
				args = []any{&jsNative{name: name, partly: true, call: func(c *jsCall) any {
					return c.m.call(c.at, f, append([]any{cssProxyOf(cssNodeOf(c.args[0]))}, c.args[1:]...))
				}}}
			}
			return (&jsNative{method: listMethod(name)}).run(&jsCall{name: name, m: c.m, at: c.at, this: cssOf(n).list(), args: args})
		})
	case "index":
		return ofCSS(func(c *jsCall, n *Node) any {
			if i, ok := c.arg(0).(float64); ok {
				return i
			}
			c.hasList(n)
			return float64(c.indexCSS(n, c.cssNode(c.arg(0))))
		})
	case "insertAfter", "insertBefore":
		return ofCSS(func(c *jsCall, n *Node) any {
			c.hasList(n)
			ref := c.child(n, c.arg(0))
			if name == "insertBefore" {
				n.InsertBefore(ref, c.nodesFor(n, nil, ref, c.arg(1))...)
				return c.this
			}
			nodes := c.nodesFor(n, ref, nil, c.arg(1))
			var spaced []*Node
			if n.Type == RootNode && ref == n.first() && isCSSProxy(c.this) {
				// After any node but the first, new ones get the space before that. A proxy
				// takes the first for another one.
				for _, x := range nodes {
					if x.Parent != nil || !x.BeforeSet {
						spaced = append(spaced, x)
					}
				}
			}
			n.InsertAfter(ref, nodes...)
			for _, x := range spaced {
				x.Before, x.BeforeSet = ref.Before, ref.BeforeSet
			}
			return c.this
		})
	case "push":
		return ofCSS(func(c *jsCall, n *Node) any {
			// The node gets a parent and nothing else, not even the spaces of the others.
			c.hasList(n)
			added := c.cssNode(c.arg(0))
			if added.Parent != nil || added.Type == RootNode || n.isIn(added) || isCSSProxy(c.this) || isCSSProxy(c.arg(0)) {
				c.m.unsupported(c.at, ".push() of this CSS node")
			}
			c.m.grow(c.at, 0, 64)
			added.Parent = n
			n.Nodes = append(n.Nodes, added)
			n.changed(len(n.Nodes)-1, 0, []*Node{added})
			return c.this
		})
	case "removeAll":
		return ofCSS(func(c *jsCall, n *Node) any {
			c.hasList(n)
			n.RemoveAll()
			return c.this
		})
	case "removeChild":
		return ofCSS(func(c *jsCall, n *Node) any {
			c.hasList(n)
			child := c.child(n, c.arg(0))
			c.leaves(child)
			n.RemoveChild(child)
			return c.this
		})
	case "walk", "walkAtRules", "walkComments", "walkDecls", "walkRules":
		return ofCSS(func(c *jsCall, n *Node) any {
			return c.walkCSS(n, map[string]string{"walkAtRules": "atrule", "walkComments": "comment",
				"walkDecls": "decl", "walkRules": "rule"}[name])
		})
	}
	return cssMethod(name)
}

func ofCSS(method func(c *jsCall, n *Node) any) func(c *jsCall) any {
	return func(c *jsCall) any { return method(c, c.cssNode(c.this)) }
}

// cssNodeOf is the node that v is, or nil.
func cssNodeOf(v any) *Node {
	if h, ok := v.(*jsHost); ok {
		switch x := h.node.(type) {
		case *jsCSS:
			return x.n
		case *cssProxy:
			return x.n
		}
	}
	return nil
}

func (c *jsCall) cssNode(v any) *Node {
	n := cssNodeOf(v)
	if n == nil {
		c.m.unsupported(c.at, "."+c.name+"() with this for a CSS node")
	}
	return n
}

// hasList stops at an at-rule that ends with a semicolon.
func (c *jsCall) hasList(n *Node) {
	if !hasNodes(n) {
		c.m.fail(c.at, "%s() of an at-rule without a block", c.name)
	}
}

// indexCSS is where n is among the nodes of its parent, or -1.
func (c *jsCall) indexCSS(parent, n *Node) int {
	c.noProxies(parent)
	from := parent.near
	i := parent.Index(n)
	c.m.grow(c.at, 0, 16*max(i-from, from-i))
	return i
}

// parentCSS is the parent of n, for a method that changes what is around n.
func (c *jsCall) parentCSS(n *Node) *Node {
	parent := n.Up()
	if parent != nil && c.indexCSS(parent, n) < 0 {
		c.m.unsupported(c.at, "."+c.name+"() of a CSS node that is not in its parent any more")
	}
	return parent
}

// leaves is for a node that is taken out of its parent.
func (c *jsCall) leaves(n *Node) {
	if parent := n.Up(); parent != nil {
		i := c.indexCSS(parent, n)
		if i < 0 {
			c.m.fail(c.at, "%s() of a CSS node that is not in its parent any more", c.name)
		}
		if i > 0 {
			c.m.grow(c.at, 0, 16*(len(parent.Nodes)-i))
		}
	}
}

// child is the node in n that v is, or whose index it is.
func (c *jsCall) child(n *Node, v any) *Node {
	c.noProxies(n)
	i, ok := v.(float64)
	if !ok {
		i = float64(c.indexCSS(n, c.cssNode(v)))
	}
	if i < 0 || i >= float64(len(n.Nodes)) || i != float64(int(i)) {
		c.m.unsupported(c.at, "."+c.name+"() of a CSS node with one that is not in it")
	}
	return n.Nodes[int(i)]
}

// eachCSS calls f for the nodes in n until that returns false. What it returned last is the
// result.
func (c *jsCall) eachCSS(n *Node, f func(n *Node, i int) any) (result any) {
	if !isCSSProxy(c.this) {
		c.noProxies(n)
	}
	n.Each(func(n *Node, i int) bool {
		c.m.grow(c.at, 0, 64)
		result = f(n, i)
		return result != false
	})
	return result
}

// walkCSS is a method such as walkDecls(filter, f), for the nodes of a type at any depth.
func (c *jsCall) walkCSS(n *Node, typ string) any {
	f, wanted := c.arg(0), func(*Node) bool { return true }
	if truthy(c.arg(1)) && typ != "" {
		f = c.arg(1)
		key := map[string]string{"atrule": "name", "decl": "prop", "rule": "selector"}[typ]
		wanted = func(n *Node) bool {
			v, _ := (&jsCSS{n: n}).get(c.m, c.at, key)
			if re, ok := c.arg(0).(*RegExp); ok {
				return truthy(regexpMethod("test")(&jsCall{name: "test", m: c.m, at: c.at, this: re, args: []any{v}}))
			}
			return v == c.arg(0)
		}
	}
	if !isFunction(f) {
		c.m.unsupported(c.at, "."+c.name+"() without a function")
	}
	var walk func(n *Node) any
	walk = func(n *Node) any {
		return c.eachCSS(n, func(n *Node, i int) (result any) {
			if typ == "" || cssTypes[n.Type] == typ && wanted(n) {
				result = c.m.call(c.at, f, []any{c.given(n), float64(i)})
			}
			if result != false && n.Type != DeclNode && n.Type != CommentNode {
				result = walk(n)
			}
			return result
		})
	}
	if result := walk(n); result == false || c.m.postcssBefore(5, 17) {
		return result
	}
	return nil
}

// ---- making nodes ----

// cloneCSS is a copy of the node, with the properties of the argument.
func (c *jsCall) cloneCSS(n *Node) *Node {
	count := 1
	n.Walk(func(*Node) bool { count++; return true })
	c.m.grow(c.at, 0, 256*count)
	copied := n.Clone()
	for k, v := range c.options() {
		cssOf(copied).set(c.m, c.at, k, v)
	}
	return copied
}

// nodesFor are the nodes that v stands for, to put them into n: styles as text, a node, a
// list of nodes, or the properties of a node. If they go after a node, that is prev, and
// next if they go before it.
func (c *jsCall) nodesFor(n, prev, next *Node, v any) (nodes []*Node) {
	switch x := v.(type) {
	case nil:
		if c.m.postcssBefore(4, 35) {
			c.m.fail(c.at, "%s() of undefined", c.name)
		}
		return nil
	case string:
		nodes = slices.Clone(c.parseCSS(x).Nodes)
		for _, n := range nodes { // each was the first when it left the others
			n.Before, n.BeforeSet = nodes[0].Before, nodes[0].BeforeSet
		}
		return nodes
	case *jsList, []any:
		items, _ := listOf(x)
		for _, v := range items {
			nodes = append(nodes, c.cssNode(v))
		}
	case *Obj:
		for _, kind := range [][2]string{{"prop", "decl"}, {"selector", "rule"}, {"selectors", "rule"}, {"name", "atrule"}, {"text", "comment"}} {
			if v := c.m.run.get(x, kind[0]); truthy(v) {
				return []*Node{c.newCSS(kind[1], x)}
			}
		}
		c.m.unsupported(c.at, "making this CSS node")
	default:
		if nodes = []*Node{c.cssNode(v)}; nodes[0].Type == RootNode {
			nodes = slices.Clone(nodes[0].Nodes)
		}
	}
	c.m.grow(c.at, 0, 64*len(nodes))
	ref := cmp.Or(prev, next)
	for _, x := range nodes {
		c.leaves(x)
		// PostCSS does not take an orphan out of where it is, and a node before itself or in
		// itself breaks the tree.
		if x.orphan && x.Parent != nil || x == next || n.isIn(x) || x.Type == RootNode {
			c.m.unsupported(c.at, "."+c.name+"() that puts this CSS node here")
		}
		switch {
		case n.Type == RootNode && x.Parent == nil && x.BeforeSet && c.m.postcssBefore(5, 19):
			// Later versions leave a node that is in no other the space before it.
			x.Parent = &Node{Nodes: []*Node{x}}
		case ref != nil && x.Parent == n && c.m.postcssBefore(4, 17) && n.Index(x) <= n.Index(ref):
			c.m.unsupported(c.at, "."+c.name+"() that moves a CSS node to the back with this version of PostCSS")
		}
	}
	return nodes
}

// newCSS makes a node with the properties of an object.
func (c *jsCall) newCSS(typ string, props any) *Node {
	n := &Node{NoRaws: typ == "comment", Type: -1}
	for t, name := range cssTypes {
		if name == typ {
			n.Type = t
		}
	}
	o, ok := props.(*Obj)
	bundled := ok && bundledCSS(o, typ)
	if n.Type < 0 || props != nil && (!ok || o.js != nil && !bundled) {
		c.m.unsupported(c.at, "making this CSS node")
	}
	c.m.grow(c.at, 0, 256)
	for k, v := range c.m.run.all(o) {
		switch {
		case k == "type" && v == typ, k == "raws" && bundled:
		case k == "nodes" && isList(v) && n.Type != DeclNode && n.Type != CommentNode:
			n.HasBody = n.Type == AtRuleNode
			items, _ := listOf(v)
			for _, v := range items {
				if x := cssNodeOf(v); x != nil && (x.Up() != nil || c.m.postcssBefore(5, 16)) {
					v = cssNode(x.Clone())
				}
				if v == nil {
					c.m.fail(c.at, "a CSS node with undefined in it")
				}
				n.Append(c.nodesFor(n, nil, nil, v)...)
			}
		case k == "text" && n.Type == CommentNode && isText(v):
			n.Text = v.(string)
		case k == "value" && n.Type == DeclNode && v != nil:
			n.Value = c.m.str(c.at, v)
		default:
			cssOf(n).set(c.m, c.at, k, v)
		}
	}
	for _, name := range map[NodeType][]string{AtRuleNode: {"name"}, CommentNode: {"text"}, DeclNode: {"prop", "value"}, RuleNode: {"selector"}}[n.Type] {
		if !o.Has(name) && !(n.Type == RuleNode && o.Has("selectors")) {
			c.m.unsupported(c.at, "making a CSS node without its "+name)
		}
	}
	n.NoParams = n.Type == AtRuleNode && !o.Has("params")
	if bundled {
		// PostCSS puts the object itself into the styles. Here n is there, so nothing may
		// change the object any more, or ask where it is.
		o.own = false
		o.put("parent", &jsGetter{m: c.m, at: jsread.At(c.at.Offset()), no: "a CSS node of another PostCSS, once it is in a stylesheet,"}, hidden)
	}
	return n
}

// bundledCSS reports whether an object is a new comment or declaration that was made with a
// copy of PostCSS in the bundle of a plugin.
func bundledCSS(o *Obj, typ string) bool {
	if o.js == nil || typ != "comment" && typ != "decl" || o.lookup("type") != any(typ) || o.js.hidden.Has("parent") {
		return false
	}
	raws, ok := o.lookup("raws").(*Obj)
	return ok && raws.js == nil && raws.Len() == 0
}

// parseCSS reads styles.
func (c *jsCall) parseCSS(s string) (root *Node) {
	c.m.grow(c.at, len(s), 64*len(s))
	if throws(func() { root = ParseCSS(s) }) {
		c.m.fail(c.at, "%s() of styles that are not valid", c.name)
	}
	if c.m.postcssBefore(4, 7) {
		root.Walk(func(n *Node) bool {
			if n.RawText != "" || strings.HasPrefix(n.Prop, "--") && (strings.TrimSpace(n.Value) != n.Value || strings.Contains(n.Value, "/*")) {
				c.m.unsupported(c.at, "a comment or space that this version of PostCSS reads in another way")
			}
			return true
		})
	}
	return root
}

// ---- the package ----

var (
	// postcssVersions are the versions of the package that work like this file.
	postcssVersions = lazyregexp.New(`^(?:[~^]?8(?:\.|$)|$)`)
	postcssNumbers  = lazyregexp.New(`^8\.(\d{1,5})\.(\d{1,5})`)
)

// postcssVersion is a version of PostCSS 8 where the file knows which one the project has:
// the second number times 1000, the third one and 1. The newest is 0.
type postcssVersion int

func parsePostCSSVersion(version string) postcssVersion {
	numbers := postcssNumbers.FindStringSubmatch(version)
	if numbers == nil {
		return 0
	}
	minor, _ := strconv.Atoi(numbers[1])
	patch, _ := strconv.Atoi(numbers[2])
	return postcssVersion(minor*1000 + patch + 1)
}

func (v postcssVersion) before(minor, patch int) bool { return v != 0 && int(v) <= minor*1000+patch }

// postcssBefore says whether the project has PostCSS for the file m, in a version before
// this one of PostCSS 8.
func (m *jsModule) postcssBefore(minor, patch int) bool {
	return m.postcssVersion().before(minor, patch)
}

func (m *jsModule) postcssVersion() postcssVersion {
	dir := filepath.Dir(m.path)
	v, known := m.run.postcssVersions[dir]
	if !known {
		v = parsePostCSSVersion(jsmodule.ReadFile(m.run.readFile).Version(dir, "postcss"))
		if m.run.postcssVersions == nil {
			m.run.postcssVersions = map[string]postcssVersion{}
		}
		m.run.postcssVersions[dir] = v
	}
	return v
}

// postcss finds the package for the file m. A project need not have it installed.
func (m *jsModule) postcss() (any, bool) {
	files, dir := jsmodule.ReadFile(m.run.readFile), filepath.Dir(m.path)
	if m.run.postcssFolders == nil {
		m.run.postcssFolders = map[string]bool{}
	}
	for _, dir := range []string{dir, files.Folder(dir, "tailwindcss")} {
		if folder := files.Folder(dir, "postcss"); dir != "" && folder != "" {
			m.run.postcssFolders[folder] = true
		}
	}
	return m.run.postcssModule(), postcssVersions.MatchString(files.Version(dir, "postcss"))
}

// cssClasses are the classes of the package for nodes, with the types that each has.
var cssClasses = map[string][]NodeType{"AtRule": {AtRuleNode}, "Comment": {CommentNode}, "Container": {RootNode, RuleNode, AtRuleNode},
	"Declaration": {DeclNode}, "Document": {}, "Node": {RootNode, RuleNode, AtRuleNode, DeclNode, CommentNode}, "Root": {RootNode}, "Rule": {RuleNode}}

// isCSS is v instanceof one of those classes.
func (m *jsModule) isCSS(at jsread.Stmt, v any, class string) bool {
	n := cssNodeOf(v)
	if n != nil && len(m.run.postcssFolders) > 1 {
		m.unsupported(at, "the instanceof operator with two copies of postcss")
	}
	return n != nil && slices.Contains(cssClasses[class], n.Type)
}

// cssClass is one of those classes as a value.
func cssClass(name string) *jsNative {
	return &jsNative{name: name, partly: true,
		call: func(c *jsCall) any {
			c.m.fail(c.at, "Class constructor %s cannot be invoked without 'new'", name)
			return nil
		},
		make: func(c *jsCall) any {
			types := cssClasses[name]
			if len(types) != 1 {
				c.m.unsupported(c.at, "new "+name+"()")
			}
			return cssNode(c.newCSS(cssTypes[types[0]], c.arg(0)))
		},
	}
}

// postcssModule is also the postcss of the plugin API.
func (r *jsRun) postcssModule() *jsNative {
	if r.postcss != nil {
		return r.postcss
	}
	postcss := &jsNative{name: "postcss", names: strictFunction, call: func(c *jsCall) any { return c.newProcessor(c.args...).host }}
	list := func(name string, split func(s string) []string) *jsNative {
		return &jsNative{name: name, partly: true, call: func(c *jsCall) any {
			s, ok := c.arg(0).(string)
			if !ok || strings.Contains(s, "/*") || strings.ContainsAny(s, "\r\f") { // versions differ
				c.m.unsupported(c.at, "postcss.list."+name+"() of this value")
			}
			c.m.grow(c.at, len(s), 32*len(s))
			out := &jsList{}
			for _, s := range split(s) {
				out.items = append(out.items, s)
			}
			return out
		}}
	}
	postcss.props = NewObj("plugin", notHere("postcss.plugin"), "stringify", notHere("postcss.stringify"),
		"parse", &jsNative{name: "parse", partly: true, call: func(c *jsCall) any {
			s, ok := c.arg(0).(string)
			if !ok {
				c.m.unsupported(c.at, "postcss.parse() of this value")
			}
			return cssNode(c.parseCSS(s))
		}},
		"fromJSON", notHere("postcss.fromJSON"),
		"list", NewObj("comma", list("comma", listComma), "space", list("space", listSpace), "split", notHere("postcss.list.split")))
	for _, kind := range [][2]string{{"comment", "comment"}, {"atRule", "atrule"}, {"decl", "decl"}, {"rule", "rule"}, {"root", "root"}} {
		postcss.props.Set(kind[0], &jsNative{name: kind[0], partly: true, call: func(c *jsCall) any { return cssNode(c.newCSS(kind[1], c.arg(0))) }})
	}
	for _, name := range strings.Fields("document CssSyntaxError Declaration Container Processor Document Comment Warning AtRule Result Input Rule Root Node") {
		if cssClasses[name] != nil {
			postcss.props.Set(name, cssClass(name))
		} else {
			postcss.props.Set(name, notHere("postcss."+name))
		}
	}
	postcss.props.Set("default", postcss)
	r.postcss = postcss
	return postcss
}
