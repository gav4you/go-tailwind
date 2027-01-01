package go4windjs

// CSS nodes for plugins: objects for the build's own nodes, and the module
// postcss, for projects that don't have the package postcss installed. Both
// follow PostCSS 8's API as far as plugins use it. See installed.go for
// projects that do have the package.

import (
	"reflect"
	"slices"
	"strings"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/tailwind"
)

// nodeType is a type of node as JavaScript has it: its name, and the names of
// its class and of the function that makes one.
type nodeType struct {
	name, class, function string
	typ                   tailwind.NodeType
}

var nodeTypes = []nodeType{
	{"root", "Root", "root", tailwind.RootNode},
	{"rule", "Rule", "rule", tailwind.RuleNode},
	{"atrule", "AtRule", "atRule", tailwind.AtRuleNode},
	{"decl", "Declaration", "decl", tailwind.DeclNode},
	{"comment", "Comment", "comment", tailwind.CommentNode},
}

func typeOf(typ tailwind.NodeType) nodeType {
	return nodeTypes[slices.IndexFunc(nodeTypes, func(t nodeType) bool { return t.typ == typ })]
}

func hasChildren(n *tailwind.Node) bool {
	return n.Type != tailwind.DeclNode && n.Type != tailwind.CommentNode
}

// cssObject is a node as JavaScript sees it. Its methods are on the prototype
// of its class.
type cssObject struct {
	e      *engine
	n      *tailwind.Node
	object *goja.Object // nil until something asks for it
	// nodes is the list of its nodes, always the same one, once something has asked for it.
	nodes *cssList
	// others are the properties that a plugin has set for itself, such as a mark for what it
	// has seen, and otherRaws those in raws. The build has no use for them. They are nil
	// without any.
	others, otherRaws *goja.Object
}

// nodeObject is the object for n, always the same one for a node.
func (e *engine) nodeObject(n *tailwind.Node) goja.Value {
	if n == nil {
		return goja.Undefined()
	}
	if o, ok := n.Object.(*goja.Object); ok {
		return o // see container
	}
	o := e.cssObjectOf(n)
	if o.object == nil {
		o.object = e.vm.NewDynamicObject(o)
		_ = o.object.SetPrototype(e.nodeClasses()[n.Type].Get("prototype").(*goja.Object))
	}
	return o.object
}

func (e *engine) cssObjectOf(n *tailwind.Node) *cssObject {
	o, ok := n.Object.(*cssObject)
	if !ok {
		o = &cssObject{e: e, n: n}
		n.Object = o
	}
	return o
}

// CloneFor gives a clone of the node what a plugin has set on this one. As in PostCSS that
// leaves out what has a symbol for a name. An object there is the same one in both, where
// PostCSS copies it.
func (o *cssObject) CloneFor(n *tailwind.Node) {
	if o.others != nil || o.otherRaws != nil {
		c := o.e.cssObjectOf(n)
		c.others, c.otherRaws = o.e.others(o.others), o.e.others(o.otherRaws)
	}
}

// others makes an object for the properties that a plugin sets, with those of another one.
func (e *engine) others(from *goja.Object) *goja.Object {
	o := e.vm.CreateObject(nil)
	if from != nil {
		for _, k := range from.Keys() {
			set(o, k, from.Get(k))
		}
	}
	return o
}

// keep sets such a property.
func (e *engine) keep(others **goja.Object, key string, v goja.Value) {
	if *others == nil {
		*others = e.others(nil)
	}
	set(*others, key, v)
}

// symbolKeys is what the classes of nodes inherit from. It keeps the properties with a
// symbol for a name, which a dynamic object can't have itself.
func (e *engine) symbolKeys() *goja.Object {
	return e.vm.ToValue(e.vm.NewProxy(e.vm.NewObject(), &goja.ProxyTrapConfig{
		GetSym: func(target *goja.Object, key *goja.Symbol, receiver goja.Value) goja.Value {
			if o := cssObjectIn(receiver); o != nil && o.others != nil {
				if v := o.others.GetSymbol(key); v != nil {
					return v
				}
			}
			return target.GetSymbol(key)
		},
		SetSym: func(_ *goja.Object, key *goja.Symbol, v, receiver goja.Value) bool {
			o := cssObjectIn(receiver)
			if o == nil {
				return false
			}
			if o.others == nil {
				o.others = e.others(nil)
			}
			return o.others.SetSymbol(key, v) == nil
		},
	})).(*goja.Object)
}

// nodeClasses are the classes of nodes: postcss.Rule and so on.
func (e *engine) nodeClasses() map[tailwind.NodeType]*goja.Object {
	if e.nodes != nil {
		return e.nodes
	}
	e.nodes = map[tailwind.NodeType]*goja.Object{}
	class := func(name string, proto *goja.Object, construct func(props *goja.Object) *tailwind.Node) *goja.Object {
		class := e.vm.ToValue(func(c goja.ConstructorCall) *goja.Object {
			props, _ := c.Argument(0).(*goja.Object)
			return e.nodeObject(construct(props)).(*goja.Object)
		}).(*goja.Object)
		_ = class.DefineDataProperty("name", e.vm.ToValue(name), goja.FLAG_FALSE, goja.FLAG_TRUE, goja.FLAG_FALSE)
		set(class, "prototype", proto)
		e.hide(proto, "constructor", class)
		return class
	}
	// The classes that the others have in common are there for instanceof.
	base := func(name string, proto *goja.Object, methods map[string]func(c goja.FunctionCall) goja.Value) *goja.Object {
		e.functions(proto, methods)
		return class(name, proto, func(*goja.Object) *tailwind.Node {
			e.throw("new postcss.%s() %s", name, needsPostCSS)
			return nil
		})
	}
	node := e.vm.CreateObject(e.symbolKeys())
	e.nodeClass = base("Node", node, nodeMethods(e))
	container := e.vm.CreateObject(node)
	e.containerClass = base("Container", container, containerMethods(e))
	for _, t := range nodeTypes {
		proto := node
		if hasChildren(&tailwind.Node{Type: t.typ}) {
			proto = container
		}
		e.nodes[t.typ] = class(t.class, e.vm.CreateObject(proto), func(props *goja.Object) *tailwind.Node { return e.newNode(t.name, props) })
	}
	return e.nodes
}

// needsPostCSS ends the message for what only the package can do.
const needsPostCSS = "doesn't work in go4wind's JavaScript engine: install the package postcss for this project"

// cssList is the property nodes. As in PostCSS the list changes with the node, also while a
// loop goes over it. Only the methods of the node can change it here.
type cssList struct {
	e     *engine
	n     *tailwind.Node   // nil when the node has another list now
	items []*tailwind.Node // what the node had in this one then
	array *goja.Object
}

func (e *engine) nodeList(n *tailwind.Node) goja.Value {
	o := e.cssObjectOf(n)
	if o.nodes == nil {
		o.nodes = &cssList{e: e, n: n}
		o.nodes.array = e.vm.NewDynamicArray(o.nodes)
	}
	return o.nodes.array
}

// leaveList leaves the list of a node's nodes to the plugin. The node gets another one.
func (e *engine) leaveList(n *tailwind.Node) {
	if o, ok := n.Object.(*cssObject); ok && o.nodes != nil {
		o.nodes.items, o.nodes.n, o.nodes = n.Nodes, nil, nil
	}
}

func (l *cssList) list() []*tailwind.Node {
	if l.n == nil {
		return l.items
	}
	return l.n.Nodes
}

func (l *cssList) Len() int { return len(l.list()) }

func (l *cssList) Get(i int) goja.Value {
	if list := l.list(); i >= 0 && i < len(list) {
		return l.e.nodeObject(list[i])
	}
	return nil
}

func (l *cssList) Set(int, goja.Value) bool {
	l.e.throw("changing the list of a CSS node's nodes without a method of the node " + needsPostCSS)
	return false
}

func (l *cssList) SetLen(n int) bool { return n == l.Len() || l.Set(n, nil) }

func (o *cssObject) Keys() []string {
	keys := []string{"raws", "type"}
	switch o.n.Type {
	case tailwind.RuleNode:
		keys = append(keys, "selector")
	case tailwind.AtRuleNode:
		keys = append(keys, "name")
		if !o.n.NoParams {
			keys = append(keys, "params")
		}
	case tailwind.DeclNode:
		keys = append(keys, "prop", "value")
		if o.n.Important || o.n.ImportantSet {
			keys = append(keys, "important")
		}
	case tailwind.CommentNode:
		keys = append(keys, "text")
	}
	if o.Has("nodes") {
		keys = append(keys, "nodes")
	}
	if o.others != nil {
		keys = append(keys, o.others.Keys()...)
	}
	return append(keys, "parent")
}

func (o *cssObject) Has(key string) bool {
	if key == "nodes" {
		return hasChildren(o.n) && (o.n.Type != tailwind.AtRuleNode || o.n.HasBody)
	}
	v := o.known(key)
	return v != nil && !goja.IsUndefined(v) || o.others != nil && o.others.Get(key) != nil
}

func (o *cssObject) Get(key string) goja.Value {
	if v := o.known(key); v != nil || o.others == nil {
		return v
	}
	return o.others.Get(key)
}

// known is a property that a node of this type has.
func (o *cssObject) known(key string) goja.Value {
	e, n := o.e, o.n
	js := e.vm.ToValue
	switch key {
	case "type":
		return js(typeOf(n.Type).name)
	case "parent":
		return e.nodeObject(n.Up())
	case "raws":
		return e.vm.NewDynamicObject(&cssRaws{e, n})
	case "proxyOf":
		return e.nodeObject(n)
	}
	switch n.Type {
	case tailwind.RuleNode:
		switch key {
		case "selector":
			return js(n.Selector)
		case "selectors":
			return e.toJS(n.Selectors())
		}
	case tailwind.AtRuleNode:
		switch key {
		case "name":
			return js(n.Name)
		case "params":
			if n.NoParams {
				return nil
			}
			return js(n.Params)
		}
		if !n.HasBody {
			return nil
		}
	case tailwind.DeclNode:
		switch key {
		case "prop":
			return js(n.Prop)
		case "value":
			return js(n.Value)
		case "important":
			if !n.Important && !n.ImportantSet {
				return nil
			}
			return js(n.Important)
		case "variable":
			return js(strings.HasPrefix(n.Prop, "--") || strings.HasPrefix(n.Prop, "$"))
		}
		return nil
	case tailwind.CommentNode:
		if key == "text" {
			_, text, _ := (&cssRaws{e, n}).around()
			return js(text)
		}
		return nil
	}
	switch key {
	case "nodes":
		return e.nodeList(n)
	case "first", "last":
		if len(n.Nodes) == 0 {
			return goja.Undefined()
		}
		if key == "first" {
			return e.nodeObject(n.Nodes[0])
		}
		return e.nodeObject(n.Nodes[len(n.Nodes)-1])
	}
	return nil
}

func (o *cssObject) Set(key string, v goja.Value) bool {
	e, n := o.e, o.n
	switch key {
	case "raws":
		e.setRaws(n, v)
		return true
	case "parent":
		if parent := ownNode(v); (parent != nil || isNullish(v)) && n.SetParent(parent) {
			return true
		}
	}
	switch n.Type {
	case tailwind.RuleNode:
		switch key {
		case "selector":
			n.Selector = v.String()
			return true
		case "selectors":
			var list []string
			e.vm.ForOf(v, func(v goja.Value) bool { list = append(list, v.String()); return true })
			n.SetSelectors(list)
			return true
		}
	case tailwind.AtRuleNode:
		switch key {
		case "name":
			n.Name = v.String()
			return true
		case "params":
			n.Params, n.NoParams = "", goja.IsUndefined(v)
			if !n.NoParams {
				n.Params = v.String()
			}
			return true
		}
	case tailwind.DeclNode:
		switch key {
		case "prop":
			n.Prop = v.String()
			return true
		case "value":
			n.Value = v.String()
			return true
		case "important":
			n.Important, n.ImportantSet = v.ToBoolean(), !goja.IsUndefined(v)
			return true
		}
	case tailwind.CommentNode:
		if key == "text" {
			left, _, right := (&cssRaws{e, n}).around()
			n.Text = left + v.String() + right
			return true
		}
	}
	isList := key == "nodes" && hasChildren(n)
	if isList && (o.nodes != nil && v == o.nodes.array || e.setNodes(n, v)) {
		return true
	}
	if isList || o.known(key) != nil {
		e.throw("this value for the %q of a CSS node %s", key, needsPostCSS)
	}
	e.keep(&o.others, key, v)
	return true
}

// setNodes is node.nodes = v for another list than the node has. It is false if that can't
// be done here.
func (e *engine) setNodes(n *tailwind.Node, v goja.Value) bool {
	list, ok := v.(*goja.Object)
	if !ok || list.ClassName() != "Array" {
		return false
	}
	var nodes []*tailwind.Node
	for i := range list.Get("length").ToInteger() {
		c := ownNode(list.GetIdx(i))
		if c == nil {
			return false
		}
		nodes = append(nodes, c)
	}
	before := n.Nodes
	if !n.SetNodes(nodes) {
		return false
	}
	nodes, n.Nodes = n.Nodes, before
	e.leaveList(n)
	n.Nodes = nodes
	return true
}

func (o *cssObject) Delete(key string) bool {
	switch {
	case key == "important" && o.n.Type == tailwind.DeclNode:
		o.n.Important, o.n.ImportantSet = false, false
	case o.known(key) != nil:
		o.e.throw("deleting the %q of a CSS node %s", key, needsPostCSS)
	case o.others != nil:
		_ = o.others.Delete(key)
	}
	return true
}

// ---- raws ----

// cssRaws are the raws of a node: the space around it.
type cssRaws struct {
	e *engine
	n *tailwind.Node
}

func (r *cssRaws) Keys() []string {
	keys := slices.DeleteFunc([]string{"before", "between", "afterName", "semicolon", "after", "important", "left", "right"}, func(k string) bool { return !r.Has(k) })
	if others := r.others(); others != nil {
		keys = append(keys, others.Keys()...)
	}
	return keys
}

// others are the properties that a plugin has set for itself, or nil.
func (r *cssRaws) others() *goja.Object {
	if o, ok := r.n.Object.(*cssObject); ok {
		return o.otherRaws
	}
	return nil
}

func (r *cssRaws) text(key string) (s *string, set *bool) {
	switch key {
	case "before":
		return &r.n.Before, &r.n.BeforeSet
	case "after":
		return &r.n.After, &r.n.AfterSet
	case "afterName":
		return &r.n.AfterName, &r.n.AfterNameSet
	case "between":
		if r.n.Type == tailwind.DeclNode {
			return &r.n.Between, &r.n.BetweenSet
		}
		return &r.n.Open, &r.n.OpenSet
	case "important":
		return &r.n.ImportantRaw, &r.n.ImportantRawSet
	}
	return nil, nil
}

// around is the space inside of a comment, before and after its text.
func (r *cssRaws) around() (left, text, right string) {
	if r.n.NoRaws {
		return "", r.n.Text, ""
	}
	text = strings.TrimSpace(r.n.Text)
	i := strings.Index(r.n.Text, text)
	if text == "" {
		i = len(r.n.Text)
	}
	return r.n.Text[:i], text, r.n.Text[i+len(text):]
}

func (r *cssRaws) Get(key string) goja.Value {
	js := r.e.vm.ToValue
	switch key {
	case "semicolon":
		if r.n.SemiSet {
			return js(r.n.Semi)
		}
	case "left", "right":
		if r.n.Type == tailwind.CommentNode && !r.n.NoRaws {
			left, _, right := r.around()
			if key == "left" {
				return js(left)
			}
			return js(right)
		}
	default:
		if s, set := r.text(key); s != nil {
			if *set {
				return js(*s)
			}
		} else if others := r.others(); others != nil {
			return others.Get(key)
		}
	}
	return nil
}

func (r *cssRaws) Set(key string, v goja.Value) bool {
	switch key {
	case "semicolon":
		r.n.Semi, r.n.SemiSet = isTrue(v), !isNullish(v)
	case "left", "right":
		if r.n.Type == tailwind.CommentNode && !isNullish(v) {
			left, text, right := r.around()
			if key == "left" {
				left = v.String()
			} else {
				right = v.String()
			}
			r.n.Text, r.n.NoRaws = left+text+right, false
		}
	default:
		if s, set := r.text(key); s != nil {
			*s, *set = "", !isNullish(v)
			if *set {
				*s = v.String()
			}
		} else {
			r.e.keep(&r.e.cssObjectOf(r.n).otherRaws, key, v)
		}
	}
	return true
}

func (r *cssRaws) Has(key string) bool { return r.Get(key) != nil }

func (r *cssRaws) Delete(key string) bool {
	if others := r.others(); others != nil {
		_ = others.Delete(key)
	}
	return !r.Has(key) || r.Set(key, goja.Undefined())
}

// setRaws gives a node all raws of an object: of another node, or a plain one.
func (e *engine) setRaws(n *tailwind.Node, v goja.Value) {
	raws, ok := v.(*goja.Object)
	from := n
	if own := ok && raws.ExportType() == reflect.TypeFor[*cssRaws](); own {
		if from = raws.Export().(*cssRaws).n; from == n {
			return
		}
	}
	n.ClearRaws()
	e.cssObjectOf(n).otherRaws = nil
	switch {
	case !ok:
		return
	case from != n:
		n.CopyMarks(from)
	default:
		e.copyMarks(n, raws)
	}
	own := &cssRaws{e, n}
	for _, k := range raws.Keys() {
		if k != "tailwind" { // see copyMarks
			own.Set(k, raws.Get(k))
		}
	}
}

// ---- conversion ----

// cssObjectIn is the node that a value is, or nil.
func cssObjectIn(v goja.Value) *cssObject {
	if o, ok := v.(*goja.Object); ok && o.ExportType() == reflect.TypeFor[*cssObject]() {
		return o.Export().(*cssObject)
	}
	return nil
}

// ownNode is that node of the build, or nil.
func ownNode(v goja.Value) *tailwind.Node {
	if o := cssObjectIn(v); o != nil {
		return o.n
	}
	return nil
}

// cssNode is the node that an object is, or nil. A node of the package postcss
// is copied.
func (e *engine) cssNode(o *goja.Object) *tailwind.Node {
	if e.isForeign(o) {
		return e.foreignNode(o)
	}
	return ownNode(o)
}

// newNode makes a node of a type with the properties of an object, as the
// constructors of PostCSS do.
func (e *engine) newNode(typ string, o *goja.Object) *tailwind.Node {
	n := &tailwind.Node{NoRaws: typ == "comment"}
	i := slices.IndexFunc(nodeTypes, func(t nodeType) bool { return t.name == typ })
	if i < 0 {
		e.throw("unknown type of CSS node: %s", typ)
	}
	n.Type = nodeTypes[i].typ
	if o != nil {
		e.assign(n, o)
	}
	return n
}

// assign sets the properties of o on a new node. The children that it gives are
// added; those that have a parent are copied.
func (e *engine) assign(n *tailwind.Node, o *goja.Object) {
	target := e.cssObjectOf(n)
	for _, k := range o.Keys() {
		switch v := o.Get(k); {
		case k == "type" || k == "parent" || k == "raws" || isNullish(v):
		case k == "nodes":
			n.HasBody = n.Type == tailwind.AtRuleNode
			e.vm.ForOf(v, func(v goja.Value) bool {
				if own := ownNode(v); own != nil && own.Up() != nil {
					v = e.nodeObject(own.Clone())
				}
				n.Append(e.nodesFor(n, nil, v)...)
				return true
			})
		default:
			target.Set(k, v)
		}
	}
	if v := o.Get("raws"); !isNullish(v) {
		e.setRaws(n, v)
	}
	n.NoParams = n.Type == tailwind.AtRuleNode && isNullish(o.Get("params"))
}

// nodesFor are the nodes that a value stands for that a method of n is called with, to put
// them into n. If they go before a node, that is next.
func (e *engine) nodesFor(n, next *tailwind.Node, v goja.Value) []*tailwind.Node {
	nodes := e.cssNodes(v)
	for _, x := range nodes {
		e.mustHave(x.Up(), x)
		broken := x == next || x.Type == tailwind.RootNode
		for p := n; p != nil; p = p.Parent {
			broken = broken || p == x
		}
		// PostCSS does not take an orphan out of where it is.
		if broken || x.Up() == nil && x.Parent != nil {
			e.throw("putting this CSS node there " + needsPostCSS)
		}
	}
	return nodes
}

// mustHave stops with PostCSS's error when a node isn't in its parent any more, because a
// plugin has replaced the list.
func (e *engine) mustHave(parent, n *tailwind.Node) {
	if parent != nil && parent.Index(n) < 0 {
		panic(e.vm.NewTypeError("the CSS node is not in its parent any more"))
	}
}

// cssNodes are the nodes that a value given to append() and the like means:
// CSS as text, a node, the properties of one, or a list.
func (e *engine) cssNodes(v goja.Value) []*tailwind.Node {
	if isNullish(v) {
		return nil
	}
	o, ok := v.(*goja.Object)
	if !ok {
		nodes := slices.Clone(tailwind.ParseCSS(v.String()).Nodes)
		for _, n := range nodes {
			// Each becomes the first of the text's root when it leaves it.
			n.Before, n.BeforeSet = nodes[0].Before, nodes[0].BeforeSet
		}
		return nodes
	}
	if o.ClassName() == "Array" {
		var out []*tailwind.Node
		for i := range o.Get("length").ToInteger() {
			if x := ownNode(o.GetIdx(i)); x != nil {
				out = append(out, x) // also a root
			} else {
				out = append(out, e.cssNodes(o.GetIdx(i))...)
			}
		}
		return out
	}
	if e.isForeign(o) {
		// It would stay with the plugin as another node than the one here.
		e.throw("adding a node of another package postcss to a CSS node " + needsPostCSS)
	}
	n := e.cssNode(o)
	if n == nil {
		for _, kind := range [][2]string{{"type", ""}, {"prop", "decl"}, {"selector", "rule"}, {"selectors", "rule"}, {"name", "atrule"}, {"text", "comment"}} {
			if v := o.Get(kind[0]); !isNullish(v) {
				typ := kind[1]
				if typ == "" {
					typ = v.String()
				}
				if typ == "decl" && isNullish(o.Get("value")) {
					e.throw("Value field is missed in node creation")
				}
				n = e.newNode(typ, o)
				break
			}
		}
	}
	if n == nil {
		e.throw("Unknown node type in node creation")
	}
	if n.Type == tailwind.RootNode {
		return slices.Clone(n.Nodes)
	}
	return []*tailwind.Node{n}
}

// ---- methods ----

func (e *engine) this(c goja.FunctionCall) *tailwind.Node {
	n := ownNode(c.This)
	if n == nil {
		e.throw("this method is only for CSS nodes")
	}
	return n
}

// parentOf is the parent of this, for a method that needs it.
func (e *engine) parentOf(c goja.FunctionCall) (n, parent *tailwind.Node) {
	if n = e.this(c); n.Up() == nil {
		panic(e.vm.NewTypeError("the CSS node has no parent"))
	}
	if n.Parent.Index(n) < 0 {
		e.throw("putting something next to a CSS node that is not in its parent any more " + needsPostCSS)
	}
	return n, n.Parent
}

func nodeMethods(e *engine) map[string]func(c goja.FunctionCall) goja.Value {
	sibling := func(step int) func(c goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			if n.Up() == nil {
				return goja.Undefined()
			}
			i := n.Parent.Index(n) + step
			if i < 0 || i >= len(n.Parent.Nodes) {
				return goja.Undefined()
			}
			return e.nodeObject(n.Parent.Nodes[i])
		}
	}
	clone := func(c goja.FunctionCall) *tailwind.Node {
		n := e.this(c).Clone()
		if o, ok := c.Argument(0).(*goja.Object); ok {
			target := e.cssObjectOf(n)
			for _, k := range o.Keys() {
				if k != "type" && k != "parent" {
					target.Set(k, o.Get(k))
				}
			}
		}
		return n
	}
	return map[string]func(c goja.FunctionCall) goja.Value{
		"toString": func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(e.this(c).String()) },
		"toJSON":   func(c goja.FunctionCall) goja.Value { return e.nodeJSON(e.this(c)) },
		"next":     sibling(1),
		"prev":     sibling(-1),
		"root": func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			for n.Up() != nil {
				n = n.Parent
			}
			return e.nodeObject(n)
		},
		"remove": func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			e.mustHave(n.Up(), n)
			n.Remove()
			return c.This
		},
		"replaceWith": func(c goja.FunctionCall) goja.Value {
			if e.this(c).Up() == nil {
				return c.This
			}
			n, parent := e.parentOf(c)
			after, passed := goja.Value(c.This), false
			for _, a := range c.Arguments {
				if a.StrictEquals(c.This) {
					passed = true
					continue
				}
				if !passed {
					parent.InsertBefore(n, e.nodesFor(parent, n, a)...)
					continue
				}
				nodes := e.nodesFor(parent, nil, a)
				// The next one comes after this argument. PostCSS puts it at the start if that is
				// styles or a list and not a node.
				if isNullish(after) {
					panic(e.vm.NewTypeError("replaceWith() with something after undefined"))
				}
				if ref := ownNode(after); ref != nil && ref.Type != tailwind.RootNode {
					parent.InsertAfter(ref, nodes...)
				} else {
					parent.InsertFirst(nodes)
				}
				after = a
			}
			if !passed {
				n.Remove()
			}
			return c.This
		},
		"before": func(c goja.FunctionCall) goja.Value {
			n, parent := e.parentOf(c)
			parent.InsertBefore(n, e.nodesFor(parent, n, c.Argument(0))...)
			return c.This
		},
		"after": func(c goja.FunctionCall) goja.Value {
			n, parent := e.parentOf(c)
			parent.InsertAfter(n, e.nodesFor(parent, nil, c.Argument(0))...)
			return c.This
		},
		"clone": func(c goja.FunctionCall) goja.Value { return e.nodeObject(clone(c)) },
		"cloneBefore": func(c goja.FunctionCall) goja.Value {
			n, parent := e.parentOf(c)
			copied := clone(c)
			parent.InsertBefore(n, copied)
			return e.nodeObject(copied)
		},
		"cloneAfter": func(c goja.FunctionCall) goja.Value {
			n, parent := e.parentOf(c)
			copied := clone(c)
			parent.InsertAfter(n, copied)
			return e.nodeObject(copied)
		},
		"assign": func(c goja.FunctionCall) goja.Value {
			if o, ok := c.Argument(0).(*goja.Object); ok {
				target := e.cssObjectOf(e.this(c))
				for _, k := range o.Keys() {
					target.Set(k, o.Get(k))
				}
			}
			return c.This
		},
		"cleanRaws": func(c goja.FunctionCall) goja.Value {
			e.cleanRaws(e.this(c), isTrue(c.Argument(0)))
			return goja.Undefined()
		},
		"error": func(c goja.FunctionCall) goja.Value {
			return e.newError(c.Argument(0).String())
		},
	}
}

func (e *engine) cleanRaws(n *tailwind.Node, keepBetween bool) {
	raws := &cssRaws{e, n}
	raws.Delete("before")
	raws.Delete("after")
	if !keepBetween {
		raws.Delete("between")
	}
	for _, c := range n.Nodes {
		e.cleanRaws(c, keepBetween)
	}
}

// nodeJSON is a node as a plain object, without its parent.
func (e *engine) nodeJSON(n *tailwind.Node) goja.Value {
	from, o := e.cssObjectOf(n), e.vm.NewObject()
	for _, k := range from.Keys() {
		switch k {
		case "parent":
		case "raws":
			own, raws := &cssRaws{e, n}, e.vm.NewObject()
			for _, k := range own.Keys() {
				set(raws, k, own.Get(k))
			}
			set(o, k, raws)
		case "nodes":
			list := make([]any, len(n.Nodes))
			for i, c := range n.Nodes {
				list[i] = e.nodeJSON(c)
			}
			set(o, k, e.vm.NewArray(list...))
		default:
			set(o, k, from.Get(k))
		}
	}
	return o
}

func containerMethods(e *engine) map[string]func(c goja.FunctionCall) goja.Value {
	stop := e.vm.ToValue(false)
	callback := func(v goja.Value) func(n *tailwind.Node, i int) goja.Value {
		f, ok := goja.AssertFunction(v)
		if !ok {
			panic(e.vm.NewTypeError("callback is not a function"))
		}
		return func(n *tailwind.Node, i int) goja.Value { return e.call(f, e.nodeObject(n), e.vm.ToValue(i)) }
	}
	walkAll := func(n *tailwind.Node, f func(n *tailwind.Node, i int) goja.Value) goja.Value {
		if !walkNodes(n, func(n *tailwind.Node, i int) bool { return !f(n, i).StrictEquals(stop) }) {
			return stop
		}
		return goja.Undefined()
	}
	// walk is a method that visits the nodes of a type below this one, with a
	// filter for what name() returns.
	walk := func(typ tailwind.NodeType, name func(n *tailwind.Node) string) func(c goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			fn := c.Argument(0)
			wanted := func(string) bool { return true }
			if isTrue(c.Argument(1)) {
				fn = c.Argument(1)
				if o, ok := c.Argument(0).(*goja.Object); ok && o.ClassName() == "RegExp" {
					test, _ := goja.AssertFunction(o.Get("test"))
					wanted = func(s string) bool {
						v, err := test(o, e.vm.ToValue(s))
						if err != nil {
							panic(err)
						}
						return v.ToBoolean()
					}
				} else {
					wanted = func(s string) bool { return c.Argument(0).StrictEquals(e.vm.ToValue(s)) }
				}
			}
			call := callback(fn)
			return walkAll(e.this(c), func(n *tailwind.Node, i int) goja.Value {
				if n.Type != typ || !wanted(name(n)) {
					return goja.Undefined()
				}
				return call(n, i)
			})
		}
	}
	add := func(method func(n *tailwind.Node, children ...*tailwind.Node), reverse bool) func(c goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			args := slices.Clone(c.Arguments)
			if reverse {
				slices.Reverse(args)
			}
			for _, a := range args {
				method(n, e.nodesFor(n, nil, a)...)
			}
			n.HasBody = n.Type == tailwind.AtRuleNode
			return c.This
		}
	}
	index := func(n *tailwind.Node, v goja.Value) int {
		if goja.IsNumber(v) {
			return int(v.ToInteger())
		}
		if isNullish(v) {
			panic(e.vm.NewTypeError("Cannot read properties of %s (reading 'proxyOf')", v))
		}
		return n.Index(ownNode(v))
	}
	// next is the node of n that a value stands for, to put others next to it.
	next := func(n *tailwind.Node, v goja.Value) *tailwind.Node {
		i := index(n, v)
		if i < 0 || i >= len(n.Nodes) {
			e.throw("putting something next to a CSS node that is not there " + needsPostCSS)
		}
		return n.Nodes[i]
	}
	// list is a method of the list of children.
	list := func(name string) func(c goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			f, _ := goja.AssertFunction(e.vm.NewArray().Get(name))
			v, err := f(e.nodeList(e.this(c)), c.Arguments...)
			if err != nil {
				panic(err)
			}
			return v
		}
	}
	return map[string]func(c goja.FunctionCall) goja.Value{
		"append":  add((*tailwind.Node).Append, false),
		"prepend": add((*tailwind.Node).Prepend, true),
		"insertAfter": func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			n.InsertAfter(next(n, c.Argument(0)), e.nodesFor(n, nil, c.Argument(1))...)
			return c.This
		},
		"insertBefore": func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			ref := next(n, c.Argument(0))
			n.InsertBefore(ref, e.nodesFor(n, ref, c.Argument(1))...)
			return c.This
		},
		"each": func(c goja.FunctionCall) (last goja.Value) {
			last = goja.Undefined()
			call := callback(c.Argument(0))
			e.this(c).Each(func(n *tailwind.Node, i int) bool {
				last = call(n, i)
				return !last.StrictEquals(stop)
			})
			return last
		},
		"walk":         func(c goja.FunctionCall) goja.Value { return walkAll(e.this(c), callback(c.Argument(0))) },
		"walkRules":    walk(tailwind.RuleNode, func(n *tailwind.Node) string { return n.Selector }),
		"walkAtRules":  walk(tailwind.AtRuleNode, func(n *tailwind.Node) string { return n.Name }),
		"walkDecls":    walk(tailwind.DeclNode, func(n *tailwind.Node) string { return n.Prop }),
		"walkComments": walk(tailwind.CommentNode, func(*tailwind.Node) string { return "" }),
		"every":        list("every"),
		"some":         list("some"),
		"index": func(c goja.FunctionCall) goja.Value {
			if goja.IsNumber(c.Argument(0)) {
				return c.Argument(0)
			}
			return e.vm.ToValue(index(e.this(c), c.Argument(0)))
		},
		"push": func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			for _, x := range e.nodesFor(n, nil, c.Argument(0)) {
				if x.Parent != nil {
					e.throw("push() of a CSS node that is in another one " + needsPostCSS)
				}
				x.Parent = n
				n.Nodes = append(n.Nodes, x)
			}
			return c.This
		},
		"removeChild": func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			i := index(n, c.Argument(0))
			if i < 0 || i >= len(n.Nodes) {
				panic(e.vm.NewTypeError("the CSS node has no such child"))
			}
			n.RemoveChild(n.Nodes[i])
			return c.This
		},
		"removeAll": func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			e.leaveList(n)
			n.RemoveAll()
			return c.This
		},
	}
}

// walkNodes is Container#walk: Each for the whole tree below n.
func walkNodes(n *tailwind.Node, f func(c *tailwind.Node, i int) bool) bool {
	return n.Each(func(c *tailwind.Node, i int) bool { return f(c, i) && walkNodes(c, f) })
}

// ---- the module ----

// newPostCSS is require('postcss') where the package is not installed, and the
// postcss of the plugin API.
func (e *engine) newPostCSS() goja.Value {
	o := e.function("postcss", func(goja.FunctionCall) goja.Value {
		e.throw("running PostCSS " + needsPostCSS)
		return nil
	})
	split := func(separators string) func(c goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			return e.toJS(splitCSS(c.Argument(0).String(), separators, separators == ","))
		}
	}
	list := e.vm.NewObject()
	e.functions(list, map[string]func(c goja.FunctionCall) goja.Value{"comma": split(","), "space": split(" \n\t\r\f")})
	set(o, "list", list)
	e.functions(o, map[string]func(c goja.FunctionCall) goja.Value{
		"parse": func(c goja.FunctionCall) goja.Value {
			return e.nodeObject(tailwind.ParseCSS(c.Argument(0).String()))
		},
	})
	for _, t := range nodeTypes {
		class := e.nodeClasses()[t.typ]
		set(o, t.class, class)
		set(o, t.function, e.function(t.function, func(c goja.FunctionCall) goja.Value {
			n, err := e.vm.New(class, c.Argument(0))
			if err != nil {
				panic(err)
			}
			return n
		}))
	}
	set(o, "Node", e.nodeClass)
	set(o, "Container", e.containerClass)
	set(o, "default", o)
	return o
}

// splitCSS is postcss.list.split: it splits outside of quotes, parentheses and comments.
func splitCSS(s, separators string, last bool) []string {
	out := []string{}
	current := ""
	add := func() {
		if value := strings.TrimSpace(current); last || value != "" {
			out = append(out, value)
		}
		current = ""
	}
	depth := 0
	var quote rune
	escaped := false
	comment := 0 // where the comment at hand ends
	for i, c := range s {
		split := false
		switch {
		case i < comment:
		case escaped:
			escaped = false
		case c == '\\':
			escaped = true
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case strings.HasPrefix(s[i:], "/*"):
			comment = len(s)
			if end := strings.Index(s[i+2:], "*/"); end >= 0 {
				comment = i + 2 + end + 2
			}
		case c == '(':
			depth++
		case c == ')':
			depth = max(depth-1, 0)
		case depth == 0:
			split = strings.ContainsRune(separators, c)
		}
		if split {
			add()
		} else {
			current += string(c)
		}
	}
	add()
	return out
}
