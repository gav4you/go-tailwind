package gotwjs

// CSS nodes for plugins: the objects of the build's own nodes, which a variant
// function gets as `container`, and the module postcss for projects that don't
// have the real one. Both follow PostCSS 8's API as far as plugins use it. The
// nodes of the real postcss package are converted when a plugin hands them over.

import (
	"reflect"
	"slices"
	"strings"

	"github.com/dop251/goja"

	"github.com/gav4you/go-tailwind/tailwind"
)

var nodeTypes = map[tailwind.NodeType]string{
	tailwind.RootNode: "root", tailwind.RuleNode: "rule", tailwind.AtRuleNode: "atrule",
	tailwind.DeclNode: "decl", tailwind.CommentNode: "comment",
}

// cssObject is a node as JavaScript sees it. Its methods are on a prototype
// that all nodes of the engine share.
type cssObject struct {
	e *engine
	n *tailwind.Node
}

// nodePrototypes are the prototypes of nodes without and with children.
type nodePrototypes struct{ node, container *goja.Object }

// nodeObject is the object for n. Two objects for one node are not the same
// object for JavaScript, but they do the same.
func (e *engine) nodeObject(n *tailwind.Node) goja.Value {
	if n == nil {
		return goja.Undefined()
	}
	if e.nodes.node == nil {
		e.nodes.node = e.vm.NewObject()
		e.functions(e.nodes.node, nodeMethods(e))
		e.nodes.container = e.vm.CreateObject(e.nodes.node)
		e.functions(e.nodes.container, containerMethods(e))
	}
	o := e.vm.NewDynamicObject(&cssObject{e, n})
	proto := e.nodes.node
	if n.Type != tailwind.DeclNode && n.Type != tailwind.CommentNode {
		proto = e.nodes.container
	}
	_ = o.SetPrototype(proto)
	return o
}

func (e *engine) nodeList(nodes []*tailwind.Node) goja.Value {
	items := make([]any, len(nodes))
	for i, n := range nodes {
		items[i] = e.nodeObject(n)
	}
	list := e.vm.NewArray(items...)
	// Changing the list would not change the node.
	freeze, _ := goja.AssertFunction(e.vm.Get("Object").(*goja.Object).Get("freeze"))
	return e.call(freeze, list)
}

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
		return js(nodeTypes[n.Type])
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
		return e.nodeList(n.Nodes)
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
			n.Text = strings.Replace(n.Text, strings.TrimSpace(n.Text), v.String(), 1)
			return true
		}
	}
	if key == "nodes" && n.Type != tailwind.DeclNode && n.Type != tailwind.CommentNode {
		children := e.cssNodes(v)
		for len(n.Nodes) > 0 {
			n.Nodes[0].Remove()
		}
		n.Append(children...)
		return true
	}
	e.throw("a CSS node's %q can't be set in go-tailwind's JavaScript engine", key)
	return false
}

func (o *cssObject) Delete(key string) bool {
	if key == "important" {
		o.n.Important = false
		return true
	}
	if o.Has(key) {
		o.e.throw("a CSS node's %q can't be deleted in go-tailwind's JavaScript engine", key)
	}
	return true
}

// cssRaws are the raws of a node: the space around it.
type cssRaws struct {
	e *engine
	n *tailwind.Node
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
			isSet := r.n.Between != ""
			return &r.n.Between, &isSet
		}
		return &r.n.Open, &r.n.OpenSet
	case "important":
		return &r.n.ImportantRaw, &r.n.ImportantRawSet
	}
	return nil, nil
}

func (r *cssRaws) Get(key string) goja.Value {
	if key == "semicolon" && r.n.SemiSet {
		return r.e.vm.ToValue(r.n.Semi)
	}
	if s, set := r.text(key); s != nil && *set {
		return r.e.vm.ToValue(*s)
	}
	return nil
}

func (r *cssRaws) Set(key string, v goja.Value) bool {
	if key == "semicolon" {
		r.n.Semi, r.n.SemiSet = v.ToBoolean(), true
	} else if s, set := r.text(key); s != nil {
		if isNullish(v) {
			*s, *set = "", false
		} else {
			*s, *set = v.String(), true
		}
	}
	return true // others have no meaning for the build
}

func (r *cssRaws) Has(key string) bool { return r.Get(key) != nil }

func (r *cssRaws) Delete(key string) bool { return r.Set(key, goja.Undefined()) }

func (r *cssRaws) Keys() []string {
	return slices.DeleteFunc([]string{"before", "between", "afterName", "semicolon", "after", "important"}, func(k string) bool { return !r.Has(k) })
}

// ---- conversion ----

// cssNode returns the node that an object is, or nil when it is none.
func (e *engine) cssNode(o *goja.Object) *tailwind.Node {
	if o.ExportType() == reflect.TypeFor[*cssObject]() {
		return o.Export().(*cssObject).n
	}
	if o.ClassName() != "Object" {
		return nil
	}
	if t := o.Get("type"); t == nil || !goja.IsString(t) || !isFunction(o.Get("cleanRaws")) {
		return nil
	}
	return e.foreignNode(o)
}

// foreignNode copies a node of the real postcss package.
func (e *engine) foreignNode(o *goja.Object) *tailwind.Node {
	n := e.newNode(o.Get("type").String(), o)
	if raws, ok := o.Get("raws").(*goja.Object); ok {
		if n.Type == tailwind.CommentNode {
			left, right := raws.Get("left"), raws.Get("right")
			if left != nil && right != nil {
				n.Text, n.NoRaws = left.String()+n.Text+right.String(), false
			}
		}
		own := &cssRaws{e, n}
		for _, k := range []string{"before", "between", "afterName", "semicolon", "after", "important"} {
			if v := raws.Get(k); !isNullish(v) {
				own.Set(k, v)
			}
		}
	}
	return n
}

// newNode makes a node of a type with the properties of an object, as the
// constructors of PostCSS do.
func (e *engine) newNode(typ string, o *goja.Object) *tailwind.Node {
	text := func(key string) string {
		if o == nil {
			return ""
		}
		if v := o.Get(key); !isNullish(v) {
			return v.String()
		}
		return ""
	}
	n := &tailwind.Node{}
	switch typ {
	case "root", "document":
		n.Type = tailwind.RootNode
	case "rule":
		n.Type, n.Selector = tailwind.RuleNode, text("selector")
		if o != nil && n.Selector == "" && !isNullish(o.Get("selectors")) {
			var list []string
			e.vm.ForOf(o.Get("selectors"), func(v goja.Value) bool { list = append(list, v.String()); return true })
			n.Selector = strings.Join(list, ", ")
		}
	case "atrule":
		n.Type, n.Name, n.Params = tailwind.AtRuleNode, text("name"), text("params")
	case "decl":
		n.Type, n.Prop, n.Value = tailwind.DeclNode, text("prop"), text("value")
		if o != nil {
			v := o.Get("important")
			n.Important = v != nil && v.ToBoolean()
		}
		return n
	case "comment":
		n.Type, n.Text, n.NoRaws = tailwind.CommentNode, text("text"), true
		return n
	default:
		e.throw("unknown type of CSS node: %s", typ)
	}
	if o != nil {
		if v := o.Get("nodes"); !isNullish(v) {
			n.HasBody = n.Type == tailwind.AtRuleNode
			n.Append(e.cssNodes(v)...)
		}
	}
	return n
}

// cssNodes are the nodes that a value given to append() and the like means:
// CSS as text, a node, the properties of one, or a list.
func (e *engine) cssNodes(v goja.Value) []*tailwind.Node {
	if isNullish(v) {
		return nil
	}
	o, ok := v.(*goja.Object)
	if !ok {
		return slices.Clone(tailwind.ParseCSS(v.String()).Nodes)
	}
	if o.ClassName() == "Array" {
		var out []*tailwind.Node
		for i := range o.Get("length").ToInteger() {
			out = append(out, e.cssNodes(o.GetIdx(i))...)
		}
		return out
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
		if n := e.cssNode(o); n != nil {
			return n
		}
	}
	e.throw("this method is only for CSS nodes")
	return nil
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
	all := func(args []goja.Value) (out []*tailwind.Node) {
		for _, a := range args {
			out = append(out, e.cssNodes(a)...)
		}
		return out
	}
	clone := func(c goja.FunctionCall) *tailwind.Node {
		n := e.this(c).Clone()
		if o, ok := c.Argument(0).(*goja.Object); ok {
			e.assign(n, o)
		}
		return n
	}
	return map[string]func(c goja.FunctionCall) goja.Value{
		"toString": func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(e.this(c).String()) },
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
			if n.Parent != nil {
				var nodes []*tailwind.Node
				for _, x := range all(c.Arguments) {
					if x != n {
						nodes = append(nodes, x)
					}
				}
				n.Parent.InsertBefore(n, nodes...)
				n.Remove()
			}
			return c.This
		},
		"before": func(c goja.FunctionCall) goja.Value {
			if n := e.this(c); n.Parent != nil {
				n.Parent.InsertBefore(n, all(c.Arguments)...)
			}
			return c.This
		},
		"after": func(c goja.FunctionCall) goja.Value {
			if n := e.this(c); n.Parent != nil {
				n.Parent.InsertAfter(n, all(c.Arguments)...)
			}
			return c.This
		},
		"clone": func(c goja.FunctionCall) goja.Value { return e.nodeObject(clone(c)) },
		"cloneBefore": func(c goja.FunctionCall) goja.Value {
			n, copied := e.this(c), clone(c)
			if n.Parent != nil {
				n.Parent.InsertBefore(n, copied)
			}
			return e.nodeObject(copied)
		},
		"cloneAfter": func(c goja.FunctionCall) goja.Value {
			n, copied := e.this(c), clone(c)
			if n.Parent != nil {
				n.Parent.InsertAfter(n, copied)
			}
			return e.nodeObject(copied)
		},
		"assign": func(c goja.FunctionCall) goja.Value {
			if o, ok := c.Argument(0).(*goja.Object); ok {
				e.assign(e.this(c), o)
			}
			return c.This
		},
		"error": func(c goja.FunctionCall) goja.Value {
			return e.newError(c.Argument(0).String())
		},
	}
}

// assign sets the properties of o on a node.
func (e *engine) assign(n *tailwind.Node, o *goja.Object) {
	target := &cssObject{e, n}
	for _, k := range o.Keys() {
		if k != "type" && k != "parent" && k != "source" && k != "raws" {
			target.Set(k, o.Get(k))
		}
	}
	if raws, ok := o.Get("raws").(*goja.Object); ok {
		own := &cssRaws{e, n}
		for _, k := range raws.Keys() {
			own.Set(k, raws.Get(k))
		}
	}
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
			if !walkNodes(e.this(c), func(n *tailwind.Node, i int) bool {
				return n.Type != typ || !wanted(name(n)) || call(n, i)
			}) {
				return e.vm.ToValue(false)
			}
			return goja.Undefined()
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
				if nodes := e.cssNodes(a); len(nodes) > 0 {
					method(n, nodes...)
				}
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
	return map[string]func(c goja.FunctionCall) goja.Value{
		"append":  add((*tailwind.Node).Append, false),
		"push":    add((*tailwind.Node).Append, false),
		"prepend": add((*tailwind.Node).Prepend, true),
		"each": func(c goja.FunctionCall) goja.Value {
			if !eachNode(e.this(c), callback(c.Argument(0))) {
				return e.vm.ToValue(false)
			}
			return goja.Undefined()
		},
		"walk": func(c goja.FunctionCall) goja.Value {
			if !walkNodes(e.this(c), callback(c.Argument(0))) {
				return e.vm.ToValue(false)
			}
			return goja.Undefined()
		},
		"walkRules":    walk(tailwind.RuleNode, func(n *tailwind.Node) string { return n.Selector }),
		"walkAtRules":  walk(tailwind.AtRuleNode, func(n *tailwind.Node) string { return n.Name }),
		"walkDecls":    walk(tailwind.DeclNode, func(n *tailwind.Node) string { return n.Prop }),
		"walkComments": walk(tailwind.CommentNode, func(*tailwind.Node) string { return "" }),
		"every": func(c goja.FunctionCall) goja.Value {
			every, _ := goja.AssertFunction(e.vm.NewArray().Get("every"))
			v, err := every((&cssObject{e, e.this(c)}).Get("nodes"), c.Arguments...)
			if err != nil {
				panic(err)
			}
			return v
		},
		"some": func(c goja.FunctionCall) goja.Value {
			some, _ := goja.AssertFunction(e.vm.NewArray().Get("some"))
			v, err := some((&cssObject{e, e.this(c)}).Get("nodes"), c.Arguments...)
			if err != nil {
				panic(err)
			}
			return v
		},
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
			n.Nodes = nil
			return c.This
		},
	}
}

// eachNode is Container#each: f may change the list meanwhile. It returns
// false when f stopped it.
func eachNode(n *tailwind.Node, f func(c *tailwind.Node, i int) bool) bool {
	for i := 0; i < len(n.Nodes); {
		c := n.Nodes[i]
		var next *tailwind.Node
		if i+1 < len(n.Nodes) {
			next = n.Nodes[i+1]
		}
		if !f(c, i) {
			return false
		}
		if at := n.Index(c); at >= 0 {
			i = at + 1
		} else if next == nil {
			break
		} else if i = n.Index(next); i < 0 {
			break
		}
	}
	return true
}

// walkNodes is Container#walk.
func walkNodes(n *tailwind.Node, f func(c *tailwind.Node, i int) bool) bool {
	return eachNode(n, func(c *tailwind.Node, i int) bool { return f(c, i) && walkNodes(c, f) })
}

// ---- the module ----

// postcss is require('postcss') where the package is not installed, and the
// postcss of the plugin API.
func (e *engine) postcss() goja.Value {
	const name = "postcss (built in)"
	if b, ok := e.builtins[name]; ok {
		return b.exports
	}
	o := e.function("postcss", func(goja.FunctionCall) goja.Value {
		e.throw("running PostCSS needs the package postcss: install it for this project")
		return nil
	})
	constructor := func(typ string) func(c goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			props, _ := c.Argument(0).(*goja.Object)
			return e.nodeObject(e.newNode(typ, props))
		}
	}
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
		"root": constructor("root"), "rule": constructor("rule"), "atRule": constructor("atrule"),
		"decl": constructor("decl"), "comment": constructor("comment"),
	})
	set(o, "default", o)
	e.builtins[name] = &builtin{o}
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
