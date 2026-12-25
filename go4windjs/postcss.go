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
	e *engine
	n *tailwind.Node
	// nodes is the list of its nodes, always the same one, once something has asked for it.
	nodes *cssList
}

// nodeObject is the object for n, always the same one for a node.
func (e *engine) nodeObject(n *tailwind.Node) goja.Value {
	if n == nil {
		return goja.Undefined()
	}
	if o, ok := n.Object.(*goja.Object); ok {
		return o
	}
	o := e.vm.NewDynamicObject(&cssObject{e: e, n: n})
	_ = o.SetPrototype(e.nodeClasses()[n.Type].Get("prototype").(*goja.Object))
	n.Object = o
	return o
}

// nodeClasses are the classes of nodes: postcss.Rule and so on.
func (e *engine) nodeClasses() map[tailwind.NodeType]*goja.Object {
	if e.nodes != nil {
		return e.nodes
	}
	e.nodes = map[tailwind.NodeType]*goja.Object{}
	node := e.vm.NewObject()
	e.functions(node, nodeMethods(e))
	container := e.vm.CreateObject(node)
	e.functions(container, containerMethods(e))
	for _, t := range nodeTypes {
		proto := e.vm.CreateObject(node)
		if hasChildren(&tailwind.Node{Type: t.typ}) {
			proto = e.vm.CreateObject(container)
		}
		class := e.vm.ToValue(func(c goja.ConstructorCall) *goja.Object {
			props, _ := c.Argument(0).(*goja.Object)
			return e.nodeObject(e.newNode(t.name, props)).(*goja.Object)
		}).(*goja.Object)
		_ = class.DefineDataProperty("name", e.vm.ToValue(t.class), goja.FLAG_FALSE, goja.FLAG_TRUE, goja.FLAG_FALSE)
		set(class, "prototype", proto)
		e.hide(proto, "constructor", class)
		e.nodes[t.typ] = class
	}
	return e.nodes
}

// cssList is the property nodes. As in PostCSS the list changes with the node, also while a
// loop goes over it. Only the methods of the node can change it here.
type cssList struct {
	e     *engine
	n     *tailwind.Node   // nil when the node has another list now
	items []*tailwind.Node // what the node had in this one then
	array *goja.Object
}

func (e *engine) nodeList(n *tailwind.Node) goja.Value {
	o := e.nodeObject(n).(*goja.Object).Export().(*cssObject)
	if o.nodes == nil {
		o.nodes = &cssList{e: e, n: n}
		o.nodes.array = e.vm.NewDynamicArray(o.nodes)
	}
	return o.nodes.array
}

// newList gives a node another list of nodes.
func (e *engine) newList(n *tailwind.Node, nodes []*tailwind.Node) {
	if o, ok := n.Object.(*goja.Object); ok {
		if o := o.Export().(*cssObject); o.nodes != nil {
			o.nodes.items, o.nodes.n, o.nodes = n.Nodes, nil, nil
		}
	}
	n.Nodes = nodes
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
	l.e.throw("the list of a CSS node's nodes can't be changed in go4wind's JavaScript engine, except with the methods of the node")
	return false
}

func (l *cssList) SetLen(n int) bool { return n == l.Len() || l.Set(n, nil) }

func (o *cssObject) Keys() []string {
	keys := []string{"raws", "type"}
	switch o.n.Type {
	case tailwind.RuleNode:
		keys = append(keys, "selector")
	case tailwind.AtRuleNode:
		keys = append(keys, "name", "params")
	case tailwind.DeclNode:
		keys = append(keys, "prop", "value")
		if o.n.Important {
			keys = append(keys, "important")
		}
	case tailwind.CommentNode:
		keys = append(keys, "text")
	}
	if o.Has("nodes") {
		keys = append(keys, "nodes")
	}
	return append(keys, "parent")
}

func (o *cssObject) Has(key string) bool {
	v := o.Get(key)
	return v != nil && !goja.IsUndefined(v)
}

func (o *cssObject) Get(key string) goja.Value {
	e, n := o.e, o.n
	js := e.vm.ToValue
	switch key {
	case "type":
		return js(typeOf(n.Type).name)
	case "parent":
		return e.nodeObject(n.Parent)
	case "raws":
		return e.vm.NewDynamicObject(&cssRaws{e, n})
	case "source":
		return goja.Undefined()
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
			if !n.Important {
				return nil
			}
			return js(true)
		case "variable":
			return js(strings.HasPrefix(n.Prop, "--") || strings.HasPrefix(n.Prop, "$"))
		}
		return nil
	case tailwind.CommentNode:
		if key == "text" {
			return js(strings.TrimSpace(n.Text))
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
	case "source":
		return true // it is only for source maps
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
			n.Params = v.String()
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
			n.Important = v.ToBoolean()
			return true
		}
	case tailwind.CommentNode:
		if key == "text" {
			left, _, right := (&cssRaws{e, n}).around()
			n.Text = left + v.String() + right
			return true
		}
	}
	if list, ok := v.(*goja.Object); ok && key == "nodes" && hasChildren(n) && list.ClassName() == "Array" {
		if v.StrictEquals(e.nodeList(n)) {
			return true
		}
		// The list takes the place of the old one as it is.
		children := e.cssNodes(list)
		for _, c := range n.Nodes {
			c.Parent = nil
		}
		e.newList(n, children)
		n.HasBody = n.Type == tailwind.AtRuleNode
		for _, c := range children {
			c.Parent = n
		}
		return true
	}
	e.throw("a CSS node's %q can't be set in go4wind's JavaScript engine", key)
	return false
}

func (o *cssObject) Delete(key string) bool {
	switch {
	case key == "important":
		o.n.Important = false
	case key != "source" && o.Has(key):
		o.e.throw("a CSS node's %q can't be deleted in go4wind's JavaScript engine", key)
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
	return slices.DeleteFunc([]string{"before", "between", "afterName", "semicolon", "after", "important", "left", "right"}, func(k string) bool { return !r.Has(k) })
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
		if s, set := r.text(key); s != nil && *set {
			return js(*s)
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
		}
	}
	return true // others have no meaning for the build
}

func (r *cssRaws) Has(key string) bool { return r.Get(key) != nil }

func (r *cssRaws) Delete(key string) bool { return r.Set(key, goja.Undefined()) }

// setRaws gives a node all raws of an object: of another node, or a plain one.
func (e *engine) setRaws(n *tailwind.Node, v goja.Value) {
	n.ClearRaws()
	raws, ok := v.(*goja.Object)
	if !ok {
		return
	}
	if raws.ExportType() == reflect.TypeFor[*cssRaws]() {
		n.CopyMarks(raws.Export().(*cssRaws).n)
	} else {
		e.copyMarks(n, raws)
	}
	own := &cssRaws{e, n}
	for _, k := range raws.Keys() {
		own.Set(k, raws.Get(k))
	}
}

// ---- conversion ----

// ownNode is the node that an object stands for, or nil.
func ownNode(o *goja.Object) *tailwind.Node {
	if o.ExportType() == reflect.TypeFor[*cssObject]() {
		return o.Export().(*cssObject).n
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

// assign sets the properties of o on a node. The children that it gives are
// added; those that have a parent are copied.
func (e *engine) assign(n *tailwind.Node, o *goja.Object) {
	target := &cssObject{e: e, n: n}
	for _, k := range o.Keys() {
		switch v := o.Get(k); {
		case k == "type" || k == "parent" || k == "raws" || isNullish(v):
		case k == "nodes":
			n.HasBody = n.Type == tailwind.AtRuleNode
			e.vm.ForOf(v, func(v goja.Value) bool {
				nodes := e.cssNodes(v)
				if len(nodes) == 1 && nodes[0].Parent != nil {
					nodes[0] = nodes[0].Clone()
				}
				n.Append(nodes...)
				return true
			})
		default:
			target.Set(k, v)
		}
	}
	if v := o.Get("raws"); !isNullish(v) {
		e.setRaws(n, v)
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
			out = append(out, e.cssNodes(o.GetIdx(i))...)
		}
		return out
	}
	if e.isForeign(o) {
		// It would stay with the plugin as another node than the one here.
		e.throw("a node of the package postcss can't be added to one of go4wind's: install postcss for the project")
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
	if o, ok := c.This.(*goja.Object); ok {
		if n := ownNode(o); n != nil {
			return n
		}
	}
	e.throw("this method is only for CSS nodes")
	return nil
}

// thisChild is this for a method that needs the parent of the node.
func (e *engine) thisChild(c goja.FunctionCall) *tailwind.Node {
	n := e.this(c)
	if n.Parent == nil {
		panic(e.vm.NewTypeError("the CSS node has no parent"))
	}
	return n
}

func nodeMethods(e *engine) map[string]func(c goja.FunctionCall) goja.Value {
	sibling := func(step int) func(c goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			if n.Parent == nil {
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
			target := &cssObject{e: e, n: n}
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
			for n.Parent != nil {
				n = n.Parent
			}
			return e.nodeObject(n)
		},
		"remove": func(c goja.FunctionCall) goja.Value {
			e.this(c).Remove()
			return c.This
		},
		"replaceWith": func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			if n.Parent == nil {
				return c.This
			}
			mark, passed := n, false
			for _, a := range c.Arguments {
				switch nodes := e.cssNodes(a); {
				case len(nodes) == 1 && nodes[0] == n:
					passed = true
				case !passed:
					n.Parent.InsertBefore(mark, nodes...)
				case len(nodes) > 0:
					n.Parent.InsertAfter(mark, nodes...)
					mark = nodes[len(nodes)-1]
				}
			}
			if !passed {
				n.Remove()
			}
			return c.This
		},
		"before": func(c goja.FunctionCall) goja.Value {
			n := e.thisChild(c)
			n.Parent.InsertBefore(n, e.cssNodes(c.Argument(0))...)
			return c.This
		},
		"after": func(c goja.FunctionCall) goja.Value {
			n := e.thisChild(c)
			n.Parent.InsertAfter(n, e.cssNodes(c.Argument(0))...)
			return c.This
		},
		"clone": func(c goja.FunctionCall) goja.Value { return e.nodeObject(clone(c)) },
		"cloneBefore": func(c goja.FunctionCall) goja.Value {
			n, copied := e.thisChild(c), clone(c)
			n.Parent.InsertBefore(n, copied)
			return e.nodeObject(copied)
		},
		"cloneAfter": func(c goja.FunctionCall) goja.Value {
			n, copied := e.thisChild(c), clone(c)
			n.Parent.InsertAfter(n, copied)
			return e.nodeObject(copied)
		},
		"assign": func(c goja.FunctionCall) goja.Value {
			if o, ok := c.Argument(0).(*goja.Object); ok {
				target := &cssObject{e: e, n: e.this(c)}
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
	from, o := &cssObject{e: e, n: n}, e.vm.NewObject()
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
	callback := func(v goja.Value) func(n *tailwind.Node, i int) bool {
		f, ok := goja.AssertFunction(v)
		if !ok {
			panic(e.vm.NewTypeError("callback is not a function"))
		}
		return func(n *tailwind.Node, i int) bool {
			v := e.call(f, e.nodeObject(n), e.vm.ToValue(i))
			return !v.StrictEquals(e.vm.ToValue(false))
		}
	}
	// result is what each and walk return.
	result := func(all bool) goja.Value {
		if !all {
			return e.vm.ToValue(false)
		}
		return goja.Undefined()
	}
	// walk is a method that visits the nodes of a type below this one, with a
	// filter for what name() returns.
	walk := func(typ tailwind.NodeType, name func(n *tailwind.Node) string) func(c goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			fn := c.Argument(0)
			wanted := func(string) bool { return true }
			if len(c.Arguments) > 1 {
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
					s := c.Argument(0).String()
					wanted = func(x string) bool { return x == s }
				}
			}
			call := callback(fn)
			return result(walkNodes(e.this(c), func(n *tailwind.Node, i int) bool {
				return n.Type != typ || !wanted(name(n)) || call(n, i)
			}))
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
				method(n, e.cssNodes(a)...)
			}
			return c.This
		}
	}
	child := func(n *tailwind.Node, v goja.Value) *tailwind.Node {
		if goja.IsNumber(v) {
			if i := v.ToInteger(); i >= 0 && i < int64(len(n.Nodes)) {
				return n.Nodes[i]
			}
			return nil
		}
		if o, ok := v.(*goja.Object); ok {
			return e.cssNode(o)
		}
		return nil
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
		"append":       add((*tailwind.Node).Append, false),
		"prepend":      add((*tailwind.Node).Prepend, true),
		"each":         func(c goja.FunctionCall) goja.Value { return result(e.this(c).Each(callback(c.Argument(0)))) },
		"walk":         func(c goja.FunctionCall) goja.Value { return result(walkNodes(e.this(c), callback(c.Argument(0)))) },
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
			return e.vm.ToValue(e.this(c).Index(child(e.this(c), c.Argument(0))))
		},
		"insertBefore": func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			n.InsertBefore(child(n, c.Argument(0)), e.cssNodes(c.Argument(1))...)
			return c.This
		},
		"insertAfter": func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			n.InsertAfter(child(n, c.Argument(0)), e.cssNodes(c.Argument(1))...)
			return c.This
		},
		"push": func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			for _, x := range e.cssNodes(c.Argument(0)) {
				x.Parent = n
				n.Nodes = append(n.Nodes, x)
			}
			return c.This
		},
		"removeChild": func(c goja.FunctionCall) goja.Value {
			if x := child(e.this(c), c.Argument(0)); x != nil {
				x.Remove()
			}
			return c.This
		},
		"removeAll": func(c goja.FunctionCall) goja.Value {
			n := e.this(c)
			for _, x := range n.Nodes {
				x.Parent = nil
			}
			e.newList(n, nil)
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
		e.throw("running PostCSS needs the package postcss: install it for this project")
		return nil
	})
	split := func(separators string) func(c goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			return e.toJS(splitCSS(c.Argument(0).String(), separators, separators == ","))
		}
	}
	list := e.vm.NewObject()
	e.functions(list, map[string]func(c goja.FunctionCall) goja.Value{"comma": split(","), "space": split(" \n\t")})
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
	set(o, "default", o)
	return o
}

// splitCSS is postcss.list.split: it splits outside of quotes and parentheses.
func splitCSS(s, separators string, last bool) []string {
	out := []string{}
	current := ""
	depth := 0
	var quote rune
	escaped := false
	for _, c := range s {
		split := false
		switch {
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
		case c == '(':
			depth++
		case c == ')':
			depth = max(depth-1, 0)
		case depth == 0:
			split = strings.ContainsRune(separators, c)
		}
		if split {
			if current != "" {
				out = append(out, strings.TrimSpace(current))
			}
			current = ""
		} else {
			current += string(c)
		}
	}
	if last || current != "" {
		out = append(out, strings.TrimSpace(current))
	}
	return out
}
