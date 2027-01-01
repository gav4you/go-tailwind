package tailwind

// parseObjectStyles: postcss-js object parsing followed by postcss-nested
// (bubble: ['screen'], see nesting.go), as in tailwindcss src/util/parseObjectStyles.js.

import (
	"strings"

	"github.com/gav4you/go4wind/internal/jsstyle"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

var importantRe = lazyregexp.New(jsRe(`(?i)\s*!important\s*$`))

func jsDecl(parent *Node, name string, value any) {
	if value == nil {
		return
	}
	if b, ok := value.(bool); ok && !b {
		return
	}
	name = jsstyle.Property(name)
	var v string
	switch x := value.(type) {
	case float64:
		v = jsstyle.Number(name, x)
	case int:
		v = jsstyle.Number(name, float64(x))
	default:
		v = jsString(value)
	}
	if name == "css-float" {
		name = "float"
	}
	d := NewDecl(name, v)
	if _, isStr := value.(string); isStr && strings.Contains(v, "!") && importantRe.MatchString(v) {
		d.Value = importantRe.ReplaceAllString(v, "")
		d.Important = true
	}
	parent.Append(d)
}

var atNameRe = lazyregexp.New(jsRe(`^@([^\s]+)(\s+((?s:.*))\s*)?`))

func jsParse(obj *Obj, parent *Node) {
	for _, name := range obj.names {
		value := obj.lookup(name)
		if value == nil {
			continue
		}
		if strings.HasPrefix(name, "@") {
			parts := atNameRe.FindStringSubmatch(name)
			mk := func(v any) {
				n := &Node{Type: AtRuleNode, Name: parts[1], Params: parts[3]}
				if o, ok := v.(*Obj); ok {
					n.HasBody = true
					jsParse(o, n)
				}
				parent.Append(n)
			}
			if arr, ok := value.([]any); ok {
				for _, v := range arr {
					mk(v)
				}
			} else {
				mk(value)
			}
			continue
		}
		switch x := value.(type) {
		case []any:
			for _, v := range x {
				jsDecl(parent, name, v)
			}
		case *Obj:
			r := NewRule(name)
			jsParse(x, r)
			parent.Append(r)
		default:
			jsDecl(parent, name, value)
		}
	}
}

// parseObjectStyles converts style objects (or nodes) to CSS nodes.
func (v postcssVersion) parseObjectStyles(styles ...*Obj) []*Node {
	var out []*Node
	for _, s := range styles {
		root := &Node{Type: RootNode}
		jsParse(s, root)
		(&nesting{inPlugin: true, postcss: v}).run(root)
		out = append(out, root.Nodes...)
	}
	for _, n := range out {
		n.Parent = nil
	}
	return out
}

var commaSepRe = lazyregexp.New(jsRe(`,\s*`))
