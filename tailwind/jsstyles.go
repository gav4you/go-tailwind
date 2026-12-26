package tailwind

import (
	"math"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/jsstyle"
)

// This file has the package postcss-js, which makes nodes of PostCSS of styles that are
// objects, and the other way round. A plugin of a project can have a stylesheet with it:
//
//	const css = fs.readFileSync(path.join(__dirname, 'card.css'), 'utf8')
//	addComponents(postcssJs.objectify(postcss.parse(css)))
//
// It is version 4.1. A project that has the package installed gets that one.

func (r *jsRun) postcssJS() *Obj {
	parse := &jsNative{name: "parse", partly: true, call: func(c *jsCall) any {
		root := &Node{Type: RootNode}
		c.parseStyles(c.arg(0), root)
		return cssNode(root)
	}}
	return ownObj("objectify", &jsNative{name: "objectify", partly: true, call: func(c *jsCall) any {
		if o := c.arg(1); !isNullish(o) && truthy(c.m.property(o, "stringifyImportant", c.at)) {
			c.m.unsupported(c.at, "the option stringifyImportant of postcss-js")
		}
		return c.objectify(c.cssNode(c.arg(0)))
	}}, "parse", parse, "async", notHere("postcss-js.async"), "sync", &jsNative{name: "sync", partly: true, call: func(c *jsCall) any {
		p := c.newProcessor(c.arg(0))
		return &jsNative{name: "a function of postcss-js", partly: true, call: func(c *jsCall) any {
			r := (&jsCall{name: "process", m: c.m, at: c.at, args: []any{c.arg(0), ownObj("parser", parse)}}).process(p)
			r.sync(c.m, c.at)
			return c.objectify(r.root)
		}}
	}})
}

// parseStyles puts the nodes for styles into n.
func (c *jsCall) parseStyles(styles any, n *Node) {
	if isNullish(styles) {
		return
	}
	o, ok := styles.(*Obj)
	if !ok {
		c.m.unsupported(c.at, "styles that are not a plain object")
	}
	c.m.run.enter(c.m, c.at)
	defer func() { c.m.run.level-- }()
	add := func(child *Node) {
		c.m.grow(c.at, 0, 256)
		child.Parent = n
		n.Nodes = append(n.Nodes, child)
	}
	for _, k := range c.m.enumerable(c.at, o) {
		name := k.(string)
		value := c.m.property(o, name, c.at)
		if isNullish(value) {
			continue
		}
		list, isList := listOf(value)
		switch {
		case strings.HasPrefix(name, "@"):
			if !isList {
				list = []any{value}
			}
			end := strings.IndexFunc(name, isSpaceRune)
			if end < 0 {
				end = len(name)
			}
			if end == 1 {
				c.m.unsupported(c.at, "an at-rule without a name")
			}
			for _, v := range list {
				at := &Node{Type: AtRuleNode, Name: name[1:end], Params: strings.TrimLeftFunc(name[end:], isSpaceRune)}
				add(at)
				if at.HasBody = jsTypeof(v) == "object"; at.HasBody {
					c.parseStyles(v, at)
				}
			}
		case isList:
			for _, v := range list {
				if d := c.styleDecl(name, v); d != nil {
					add(d)
				}
			}
		case jsTypeof(value) == "object":
			rule := &Node{Type: RuleNode, Selector: name}
			add(rule)
			c.parseStyles(value, rule)
		default:
			if d := c.styleDecl(name, value); d != nil {
				add(d)
			}
		}
	}
}

// styleDecl is the declaration for a property of styles, or nil if its value says that
// there is none.
func (c *jsCall) styleDecl(name string, v any) *Node {
	switch {
	case v == false || v == jsread.Null{}:
		return nil
	case v == nil:
		c.m.unsupported(c.at, "undefined as the value of a declaration")
	}
	if !strings.HasPrefix(name, "--") {
		name = c.m.lower(c.at, jsstyle.Dashify(name))
	}
	number, isNumber := v.(float64)
	value := c.m.str(c.at, v)
	if isNumber && number != 0 && !jsstyle.Unitless(name) {
		value += "px"
	}
	if name == "css-float" {
		name = "float"
	}
	d := NewDecl(name, value)
	const important = "!important"
	value = strings.TrimRightFunc(value, isSpaceRune)
	if end := len(value) - len(important); end >= 0 && strings.EqualFold(value[end:], important) {
		if !isText(v) {
			c.m.fail(c.at, "a declaration has a value that is not a text")
		}
		d.Value, d.Important = strings.TrimRightFunc(value[:end], isSpaceRune), true
	}
	return d
}

// objectify makes an object of what is in n.
func (c *jsCall) objectify(n *Node) *Obj {
	if n.Type == DeclNode || n.Type == CommentNode {
		c.m.fail(c.at, "%s() of a node that can't have others", c.name)
	}
	c.m.run.enter(c.m, c.at)
	defer func() { c.m.run.level-- }()
	out := ownObj()
	add := func(name string, v any) {
		switch old := out.lookup(name).(type) {
		case nil:
			out.set(name, v)
		case *jsList:
			old.items = append(old.items, v)
		default:
			out.set(name, &jsList{items: []any{old, v}})
		}
	}
	for _, n := range n.Nodes {
		c.m.grow(c.at, 0, 256)
		name, value := "", any(nil)
		switch n.Type {
		case AtRuleNode:
			if name = "@" + n.Name; n.Params != "" {
				name += " " + n.Params
			}
			if value = true; n.HasBody {
				value = c.objectify(n)
			}
		case RuleNode:
			name = n.Selector
			body := c.objectify(n)
			switch old := out.lookup(name).(type) {
			case nil:
				value = body
			case *Obj:
				for k, v := range body.All() {
					old.set(k, v)
				}
				continue
			default:
				c.m.unsupported(c.at, "a selector that is also the name of a declaration")
			}
		case DeclNode:
			name, value = n.Prop, n.Value
			if parent := n.Up(); !strings.HasPrefix(name, "--") && (parent == nil || parent.Selector != ":export") {
				name = c.camelCase(name)
			}
			if !strings.Contains(name, "-") && jsstyle.Unitless(jsstyle.Dashify(name)) && !math.IsNaN(jsmath.Number(n.Value)) {
				value = jsmath.ParseFloat(n.Value)
			}
			if n.Important {
				value = jsToString(value) + " !important"
			}
		default:
			continue
		}
		if slices.Contains(objectMethods, name) {
			c.m.unsupported(c.at, "styles with the name "+name)
		}
		add(name, value)
	}
	return out
}

// camelCase is the package camelcase-css.
func (c *jsCall) camelCase(name string) string {
	name = c.m.lower(c.at, name)
	if name == "float" {
		return "cssFloat"
	}
	if strings.HasPrefix(name, "-ms-") {
		name = name[1:]
	}
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		switch next := name[min(i+1, len(name)-1)]; {
		case name[i] != '-':
			b.WriteByte(name[i])
		case i == len(name)-1:
		case next == '_' || next >= '0' && next <= '9':
		case next >= 'a' && next <= 'z':
			b.WriteByte(next - 'a' + 'A')
			i++
		default:
			b.WriteByte('-')
		}
	}
	return b.String()
}
