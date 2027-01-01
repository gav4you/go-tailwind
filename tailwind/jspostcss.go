package tailwind

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file has how PostCSS runs its plugins. Configs and plugins do that on styles that
// they read, or that are objects, then with the package postcss-js:
//
//	const prefixed = postcssJs.sync(prefixer({ prefix: 'dui-' }))
//	addComponents(prefixed(components))
//
// What a plugin does at once is here. Promises, source maps and other syntaxes need an
// engine.

type (
	// cssProcessor is what postcss(...plugins) gives.
	cssProcessor struct {
		plugins *jsList
		host    *jsHost
	}
	// cssResult is what a processor makes of styles. The plugins run when something asks
	// for that.
	cssResult struct {
		by       *cssProcessor
		opts     any
		plugins  []any
		root     *Node
		text     *string // the styles that PostCSS leaves as they are, without plugins
		messages *jsList
		css      string // once it is written

		last          any       // the plugin that ran last
		mistake       *posError // what every use of the result throws
		done, written bool
		listeners     map[string][]cssListener

		lazy    *jsHost // for the caller of process()
		host    *jsHost // for the plugins
		helpers *jsHost
	}
	// cssLazy is the result as process() gives it: with the styles that are to come.
	cssLazy struct{ *cssResult }
	// cssListener is a function that a plugin has for the nodes of some type.
	cssListener struct{ plugin, f any }
)

// newProcessor is postcss(...plugins).
func (c *jsCall) newProcessor(plugins ...any) *cssProcessor {
	if len(plugins) == 1 {
		if list, ok := listOf(plugins[0]); ok {
			plugins = list
		}
	}
	p := &cssProcessor{plugins: &jsList{}}
	p.host = &jsHost{name: "a processor of PostCSS", node: p, methods: func(name string) func(c *jsCall) any {
		switch name {
		case "process":
			return func(c *jsCall) any { return c.process(p).lazy }
		case "use":
			return func(c *jsCall) any {
				p.plugins = &jsList{items: append(slices.Clone(p.plugins.items), c.cssPlugins(c.args[:min(len(c.args), 1)])...)}
				return p.host
			}
		}
		return nil
	}}
	p.plugins.items = c.cssPlugins(plugins)
	return p
}

func (p *cssProcessor) get(_ *jsModule, _ jsread.Stmt, name string) (any, bool) {
	if name == "plugins" {
		return p.plugins, true
	}
	return nil, name == "postcss" // which plugins can have
}

func (p *cssProcessor) set(m *jsModule, at jsread.Stmt, _ string, _ any) {
	m.unsupported(at, "this change to a processor of PostCSS")
}

func (p *cssProcessor) print(*jsModule, jsread.Stmt) string { return "[object Object]" }

// cssPlugins are the plugins that a processor gets, some of which are functions that make
// one, or processors.
func (c *jsCall) cssPlugins(values []any) (plugins []any) {
	for _, v := range values {
		if isNullish(v) {
			c.m.fail(c.at, "%s is not a plugin of PostCSS", jsToString(v))
		}
		if p := c.m.property(v, "postcss", c.at); p == true {
			v = c.m.call(c.at, v, nil)
		} else if truthy(p) {
			v = p
		}
		if jsTypeof(v) == "object" && !isNullish(v) {
			if more, ok := listOf(c.m.property(v, "plugins", c.at)); ok {
				plugins = append(plugins, more...)
				continue
			}
			if truthy(c.m.property(v, "postcssPlugin", c.at)) {
				plugins = append(plugins, v)
				continue
			}
		} else if isFunction(v) {
			plugins = append(plugins, v)
			continue
		}
		c.m.fail(c.at, "this value is not a plugin of PostCSS")
	}
	return plugins
}

// process is .process(styles, options) of a processor.
func (c *jsCall) process(p *cssProcessor) *cssResult {
	css, opts := c.arg(0), c.arg(1)
	if c.m.postcssBefore(4, 19) {
		c.m.unsupported(c.at, "process() of PostCSS before version 8.4.19")
	}
	if opts == nil {
		opts = ownObj()
	}
	if _, ok := opts.(*Obj); !ok {
		c.m.unsupported(c.at, "process() with these options")
	}
	for _, name := range []string{"map", "syntax", "stringifier"} {
		if v := c.m.property(opts, name, c.at); v != nil {
			c.m.unsupported(c.at, "the option "+name+" of PostCSS")
		}
	}
	parser := c.m.property(opts, "parser", c.at)
	r := &cssResult{by: p, opts: opts, plugins: slices.Clone(p.plugins.items), messages: &jsList{}}
	r.lazy = &jsHost{name: "a result of PostCSS", node: &cssLazy{r}, methods: r.lazyMethod}
	r.host = &jsHost{name: "a result of PostCSS", node: r, methods: r.method}
	r.helpers = c.m.run.cssHelpers(r.host)
	if len(p.plugins.items) == 0 && !truthy(parser) {
		text := c.stylesOf(css)
		r.text = &text
		return r
	}
	c.readFor(r, css, parser)
	for i, plugin := range r.plugins {
		if isFunction(plugin) {
			continue
		}
		prepare := c.m.property(plugin, "prepare", c.at)
		if !truthy(prepare) {
			continue
		}
		prepared := ownObj()
		add := func(name string, v any) { c.m.assign(c.at, prepared, name, v, 0) }
		c.m.copyEach(c.at, plugin, add)
		c.m.copyEach(c.at, c.m.callWith(c.at, prepare, plugin, []any{r.host}), add)
		r.plugins[i] = prepared
	}
	return r
}

// readFor sets the styles that the plugins of r get: what css is, or what the parser makes of
// it.
func (c *jsCall) readFor(r *cssResult, css, parser any) {
	other := resultOf(css)
	if other != nil && other.text != nil && other.lazy == css {
		other = nil // PostCSS takes its text
	}
	switch n := cssNodeOf(css); {
	case n != nil && n.Type == RootNode:
		if cssOf(n).host != css {
			c.m.unsupported(c.at, "process() of this value")
		}
		r.root = n
	case other != nil:
		other.sync(c.m, c.at)
		root, _ := other.get(c.m, c.at, "root")
		r.root = cssNodeOf(root)
		if other.lazy == css { // PostCSS also asks for its source map, which writes it
			other.write(c.m, c.at)
		}
	default:
		r.mistake = c.m.run.catch(func() {
			if !truthy(parser) {
				r.root = c.parseCSS(c.stylesOf(css))
				return
			}
			if o, ok := parser.(*Obj); ok {
				parser = c.m.property(o, "parse", c.at)
			}
			if !isFunction(parser) {
				c.m.unsupported(c.at, "this parser for PostCSS")
			}
			root := c.m.call(c.at, parser, []any{css, r.opts})
			if r.root = cssNodeOf(root); r.root == nil || r.root.Type != RootNode || cssOf(r.root).host != root || r.root.clean {
				c.m.unsupported(c.at, "this result of a parser for PostCSS")
			}
		})
		return
	}
	c.m.grow(c.at, 0, 16)
	r.root.markTreeDirty()
}

// stylesOf is the text of styles for process().
func (c *jsCall) stylesOf(v any) string {
	if isNullish(v) {
		c.m.fail(c.at, "process() of %s", jsToString(v))
	}
	return c.m.str(c.at, v)
}

// resultOf is the result of PostCSS that v is, or nil.
func resultOf(v any) *cssResult {
	if h, ok := v.(*jsHost); ok {
		switch x := h.node.(type) {
		case *cssLazy:
			return x.cssResult
		case *cssResult:
			return x
		}
	}
	return nil
}

// cssHelpers is what PostCSS gives a plugin besides the node: its own functions and the
// result.
func (r *jsRun) cssHelpers(result *jsHost) *jsHost {
	postcss := r.postcssModule()
	props := NewObj()
	for name, v := range postcss.props.All() {
		props.Set(name, v)
	}
	props.Set("postcss", postcss)
	props.Set("result", result)
	return &jsHost{name: "the helpers of PostCSS", props: props}
}

// ---- running the plugins ----

// sync runs the plugins if they did not run yet.
func (r *cssResult) sync(m *jsModule, at jsread.Stmt) {
	if r.mistake != nil {
		panic(r.mistake)
	}
	if r.done {
		return
	}
	r.done = true
	if r.text != nil {
		return
	}
	for _, plugin := range r.plugins {
		var result any
		if isFunction(plugin) {
			result = r.run(m, at, plugin, plugin, nil, r.root, r.host)
		} else if once := m.property(plugin, "Once", at); truthy(once) {
			result = r.run(m, at, plugin, once, plugin, r.root, r.helpers)
		}
		r.noPromise(m, at, result)
	}
	r.listen(m, at)
	if len(r.listeners) == 0 {
		return
	}
	root := r.root
	for !root.clean {
		root.clean = true
		r.walk(m, at, root)
	}
	r.visit(m, at, "OnceExit", root, cssNode(root))
}

// run calls the function f of a plugin for the node n.
func (r *cssResult) run(m *jsModule, at jsread.Stmt, plugin, f, this any, n *Node, more any) (result any) {
	r.last = plugin
	mistake := m.run.catch(func() { result = m.callWith(at, f, this, []any{cssNode(n), more}) })
	if mistake != nil {
		r.mistake = mistake
		panic(mistake)
	}
	return result
}

// noPromise stops if a function of a plugin gave a promise: what a promise does comes too
// late for sync().
func (r *cssResult) noPromise(m *jsModule, at jsread.Stmt, v any) {
	promised := false
	switch x := v.(type) {
	case jsread.Null:
		m.fail(at, "a function of a plugin of PostCSS that gives null")
	case *Obj:
		promised = isFunction(m.property(x, "then", at))
	case *jsHost:
		_, isLazy := x.node.(*cssLazy)
		promised = isLazy || x.name == promiseName
	}
	if promised {
		m.fail(at, "plugins of PostCSS that take their time only work with .then()")
	}
}

// cssEvents are the names of the functions that PostCSS knows, apart from those for the
// ends, such as RuleExit.
var cssEvents = strings.Fields("AtRule Comment Declaration Document Once Root Rule")

// listen finds the functions that the plugins have for nodes.
func (r *cssResult) listen(m *jsModule, at jsread.Stmt) {
	r.listeners = map[string][]cssListener{}
	add := func(plugin any, event string, f any) {
		r.listeners[event] = append(r.listeners[event], cssListener{plugin, f})
	}
	for _, plugin := range r.plugins {
		if isFunction(plugin) {
			continue
		}
		for _, name := range m.enumerable(at, plugin) {
			event := name.(string)
			f := m.property(plugin, event, at)
			switch {
			case event == "Once" || event == "postcssPlugin" || event == "prepare":
			case event[:min(1, len(event))] >= "A" && event[:min(1, len(event))] <= "Z" && !slices.Contains(cssEvents, strings.TrimSuffix(event, "Exit")):
				m.fail(at, "PostCSS has no event %s", event)
			case isFunction(f):
				add(plugin, event, f)
			case jsTypeof(f) == "object" && !isNullish(f):
				for _, name := range m.enumerable(at, f) {
					f := m.property(f, name.(string), at)
					if name == "*" {
						add(plugin, event, f)
					} else {
						add(plugin, event+"-"+m.lower(at, name.(string)), f)
					}
				}
			}
		}
	}
}

// walk calls the functions for n and all in it that PostCSS did not see yet, or that a
// function changed since.
func (r *cssResult) walk(m *jsModule, at jsread.Stmt, n *Node) {
	m.grow(at, 0, 64)
	event, key := map[NodeType]string{AtRuleNode: "AtRule", CommentNode: "Comment", DeclNode: "Declaration", RootNode: "Root", RuleNode: "Rule"}[n.Type], ""
	switch n.Type {
	case AtRuleNode:
		key = m.lower(at, n.Name)
	case DeclNode:
		key = m.lower(at, n.Prop)
	}
	visit := func(event string) (gone bool) {
		return r.visit(m, at, event, n, cssProxyOf(n)) || key != "" && r.visit(m, at, event+"-"+key, n, cssProxyOf(n))
	}
	if visit(event) {
		return
	}
	// From 8.5.17 to 8.5.24, PostCSS sees a node that is added right after the one at hand
	// only when it goes over the styles again.
	version := m.postcssVersion()
	n.each(version.before(5, 25) && !version.before(5, 17), func(n *Node, _ int) bool {
		if !n.clean {
			n.clean = true
			r.walk(m, at, n)
		}
		return true
	})
	visit(event + "Exit")
}

// visit calls the functions for one event, and says whether they took the node out.
func (r *cssResult) visit(m *jsModule, at jsread.Stmt, event string, n *Node, node any) (gone bool) {
	for _, l := range r.listeners[event] {
		r.last = l.plugin
		var result any
		if mistake := m.run.catch(func() { result = m.call(at, l.f, []any{node, r.helpers}) }); mistake != nil {
			if o, ok := mistake.value.(*Obj); ok {
				o.Set("postcssNode", cssNode(n))
			}
			r.mistake = mistake
			panic(mistake)
		}
		if n.Type != RootNode && n.Up() == nil {
			return true
		}
		r.noPromise(m, at, result)
	}
	return false
}

// ---- what comes out ----

func (r *cssResult) write(m *jsModule, at jsread.Stmt) string {
	if r.mistake != nil {
		panic(r.mistake)
	}
	if !r.written {
		r.written = true
		if r.text != nil {
			r.css = *r.text
			if !m.postcssBefore(5, 35) {
				r.css = escapeHTMLInCSS(r.css)
			}
			r.css = m.styles(at, r.css)
		} else {
			r.sync(m, at)
			r.css = cssOf(r.root).print(m, at)
		}
	}
	return r.css
}

func (x *cssLazy) get(m *jsModule, at jsread.Stmt, name string) (any, bool) {
	switch r := x.cssResult; name {
	case "content", "css":
		return r.write(m, at), true
	case "map":
		r.write(m, at)
		return nil, true
	case "messages":
		if r.text != nil {
			return &jsList{}, true
		}
		r.sync(m, at)
		return r.messages, true
	case "root":
		r.sync(m, at)
		return r.get(m, at, name)
	case "opts", "processor":
		return r.get(m, at, name)
	}
	return nil, false
}

func (r *cssResult) get(m *jsModule, at jsread.Stmt, name string) (any, bool) {
	switch name {
	case "content", "css":
		return r.css, true
	case "lastPlugin":
		return r.last, true
	case "map":
		return nil, true
	case "messages":
		return r.messages, true
	case "opts":
		return r.opts, true
	case "processor":
		return r.by.host, true
	case "root":
		if r.root == nil && r.text == nil { // the styles are not valid
			return nil, true
		}
		if r.root == nil { // without plugins PostCSS only reads the styles for that
			r.root = (&jsCall{name: "process", m: m, at: at}).parseCSS(*r.text)
		}
		return cssNode(r.root), true
	}
	return nil, false
}

func (r *cssResult) set(m *jsModule, at jsread.Stmt, name string, v any) {
	n := cssNodeOf(v)
	if name != "root" || n == nil || n.Type != RootNode || cssOf(n).host != v {
		m.unsupported(at, "this change to a result of PostCSS")
	}
	r.root = n
}

func (x *cssLazy) set(m *jsModule, at jsread.Stmt, _ string, _ any) {
	m.unsupported(at, "this change to a result of PostCSS")
}

func (r *cssResult) print(*jsModule, jsread.Stmt) string    { return r.css }
func (x *cssLazy) print(m *jsModule, at jsread.Stmt) string { return x.write(m, at) }

func (r *cssResult) lazyMethod(name string) func(c *jsCall) any {
	switch name {
	case "sync":
		return func(c *jsCall) any { r.sync(c.m, c.at); return r.host }
	case "toString":
		return func(c *jsCall) any { return r.write(c.m, c.at) }
	case "warnings":
		return func(c *jsCall) any { r.sync(c.m, c.at); return r.warnings(c) }
	}
	return nil
}

func (r *cssResult) method(name string) func(c *jsCall) any {
	switch name {
	case "toString":
		return func(*jsCall) any { return r.css }
	case "warn":
		return r.warn
	case "warnings":
		return func(c *jsCall) any { return r.warnings(c) }
	}
	return nil
}

func (r *cssResult) warnings(c *jsCall) *jsList {
	list := &jsList{}
	for _, v := range r.messages.items {
		if c.m.property(v, "type", c.at) == "warning" {
			list.items = append(list.items, v)
		}
	}
	return list
}

// warn is result.warn(text, options). With a node among the options, String(warning) also
// tells its place, which is not known here.
func (r *cssResult) warn(c *jsCall) any {
	opts := ownObj()
	if v := c.arg(1); v != nil {
		if o, ok := v.(*Obj); ok {
			opts = o
		} else {
			c.m.unsupported(c.at, "warn() with these options")
		}
	}
	if !truthy(c.m.property(opts, "plugin", c.at)) && !isNullish(r.last) {
		if name := c.m.property(r.last, "postcssPlugin", c.at); truthy(name) {
			c.m.setProperty(c.at, opts, "plugin", name, true)
		}
	}
	props := NewObj("type", "warning", "text", c.arg(0), "plugin", nil)
	for _, name := range c.m.enumerable(c.at, opts) {
		props.Set(name.(string), c.m.property(opts, name.(string), c.at))
	}
	warning := &jsHost{name: "a warning of PostCSS", props: props}
	if text, ok := props.lookup("text").(string); ok && !truthy(props.lookup("node")) {
		if plugin := props.lookup("plugin"); truthy(plugin) {
			text = c.m.str(c.at, plugin) + ": " + text
		}
		warning.text = &text
		warning.methods = func(name string) func(c *jsCall) any {
			if name != "toString" {
				return nil
			}
			return func(*jsCall) any { return text }
		}
	}
	r.messages.items = append(r.messages.items, warning)
	return warning
}

// ---- proxies ----

// cssProxy is a node as PostCSS gives it to the functions for a type of nodes: a proxy that
// sees what they change, after which they are called again. It is another value than the
// node itself, which is what the properties of other nodes give.
type cssProxy struct{ *jsCSS }

// cssProxyOf is the proxy of a node, always the same one.
func cssProxyOf(n *Node) *jsHost {
	x := cssOf(n)
	if x.proxy == nil {
		x.proxy = &jsHost{name: x.host.name, methods: x.host.methods, node: &cssProxy{x}}
	}
	return x.proxy
}

func isCSSProxy(v any) bool {
	h, ok := v.(*jsHost)
	if ok {
		_, ok = h.node.(*cssProxy)
	}
	return ok
}

// hasProxy says whether a plugin has put the proxy of a node into the list of n, at i.
func (n *Node) hasProxy(i int) bool {
	x, ok := n.Object.(*jsCSS)
	return ok && x.proxies && isCSSProxy(x.nodes.items[i])
}

func (x *cssProxy) get(m *jsModule, at jsread.Stmt, name string) (any, bool) {
	if hasNodes(x.n) && len(x.n.Nodes) > 0 {
		switch name {
		case "first":
			return cssProxyOf(x.n.first()), true
		case "last":
			return cssProxyOf(x.n.last()), true
		}
	}
	if name == "nodes" && hasNodes(x.n) {
		m.grow(at, 0, 64*len(x.n.Nodes))
		list := &jsList{} // changing it changes nothing
		for _, n := range x.n.Nodes {
			list.items = append(list.items, cssProxyOf(n))
		}
		return list, true
	}
	v, ok := x.jsCSS.get(m, at, name)
	if ok && strings.HasPrefix(name, "walk") && !x.isLeaf() && truthy(v) {
		m.unsupported(at, "."+name+" of a CSS node") // a proxy takes each such name for a method
	}
	return v, ok
}

// isLeaf says that others are never in such a node. An at-rule without a block is no leaf.
func (x *jsCSS) isLeaf() bool { return x.n.Type == DeclNode || x.n.Type == CommentNode }

func (x *cssProxy) print(m *jsModule, at jsread.Stmt) string {
	return m.styles(at, x.n.write(&stringifier{proxied: true, postcss: m.postcssVersion()}))
}

// Of some properties a proxy sees the change, so that PostCSS visits the node again.
var (
	seenOfContainers = strings.Fields("name params selector")
	seenOfOthers     = strings.Fields("important name params prop text value")
)

func (x *cssProxy) set(m *jsModule, at jsread.Stmt, name string, v any) {
	old, _ := x.jsCSS.get(m, at, name)
	x.jsCSS.set(m, at, name, v)
	seen := seenOfContainers
	if x.isLeaf() {
		seen = seenOfOthers
	}
	if slices.Contains(seen, name) && old != v {
		x.n.markDirty()
	}
}

// given is what a function gets for a node from a method: a proxy if the method is one of a
// proxy.
func (c *jsCall) given(n *Node) any {
	if isCSSProxy(c.this) {
		return cssProxyOf(n)
	}
	return cssNode(n)
}

// ---- texts ----

var (
	// unsafeStyles is what PostCSS writes with "\3c " in place of "<" since version 8.5.10. Up
	// to 8.5.28 it does that in some places only.
	unsafeStyles = lazyregexp.New(`(?i)(?:<|\\3c )(?:/?style\b|!--)`)
	// PostCSS takes out what styles say about a source map.
	sourceMapName = lazyregexp.New(`(?i)sourceMappingURL`)
)

// styles are styles as PostCSS writes them.
func (m *jsModule) styles(at jsread.Stmt, s string) string {
	if sourceMapName.MatchString(s) || m.postcssBefore(5, 29) && unsafeStyles.MatchString(s) {
		m.unsupported(at, "the text of these styles")
	}
	m.grow(at, len(s), 32*len(s))
	return s
}
