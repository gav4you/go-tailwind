package tailwind

// parseObjectStyles: postcss-js object parsing followed by postcss-nested
// (bubble: ['screen']), as in tailwindcss src/util/parseObjectStyles.js.

import (
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

var unitless = map[string]bool{
	"box-flex": true, "box-flex-group": true, "column-count": true, "flex": true, "flex-grow": true,
	"flex-positive": true, "flex-shrink": true, "flex-negative": true, "font-weight": true,
	"line-clamp": true, "line-height": true, "opacity": true, "order": true, "orphans": true,
	"tab-size": true, "widows": true, "z-index": true, "zoom": true, "fill-opacity": true,
	"stroke-dashoffset": true, "stroke-opacity": true, "stroke-width": true,
}

func dashify(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			b.WriteByte('-')
			b.WriteByte(c + 32)
		} else {
			b.WriteByte(c)
		}
	}
	out := b.String()
	if strings.HasPrefix(out, "ms-") {
		out = "-" + out
	}
	return out
}

var importantRe = lazyregexp.New(jsRe(`(?i)\s*!important\s*$`))

func jsDecl(parent *Node, name string, value any) {
	if value == nil {
		return
	}
	if b, ok := value.(bool); ok && !b {
		return
	}
	if !strings.HasPrefix(name, "--") {
		name = dashify(name)
	}
	var v string
	switch x := value.(type) {
	case float64:
		if x == 0 || unitless[name] {
			v = jsmath.Format(x)
		} else {
			v = jsmath.Format(x) + "px"
		}
	case int:
		f := float64(x)
		if f == 0 || unitless[name] {
			v = jsmath.Format(f)
		} else {
			v = jsmath.Format(f) + "px"
		}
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
func parseObjectStyles(styles ...*Obj) []*Node {
	var out []*Node
	for _, s := range styles {
		root := &Node{Type: RootNode}
		jsParse(s, root)
		nestRoot(root)
		out = append(out, root.Nodes...)
	}
	for _, n := range out {
		n.Parent = nil
	}
	return out
}

// ---- postcss-nested ----

var nestedBubble = map[string]bool{"media": true, "supports": true, "layer": true, "container": true, "starting-style": true, "screen": true}
var nestedUnwrap = map[string]bool{"document": true, "font-face": true, "keyframes": true, "-webkit-keyframes": true, "-moz-keyframes": true}

func nestRoot(container *Node) {
	for i := 0; i < len(container.Nodes); i++ {
		n := container.Nodes[i]
		switch n.Type {
		case RuleNode:
			nestRule(n)
			// the rule may have been removed; re-find position
			if i < len(container.Nodes) && container.Nodes[i] != n {
				i--
			}
		case AtRuleNode:
			nestRoot(n)
		}
	}
}

func nestRule(rule *Node) {
	parent := rule.Parent
	unwrapped := false
	after := rule
	copyDecls := false
	var decls []*Node
	for _, child := range append([]*Node{}, rule.Nodes...) {
		switch child.Type {
		case RuleNode:
			if len(decls) > 0 {
				after = pickDeclarations(rule.Selector, decls, after)
				decls = nil
			}
			copyDecls = true
			unwrapped = true
			child.Selector = joinSelectors(child.Selector, mergeSelectors(rule, child))
			after = breakOut(child, after)
		case AtRuleNode:
			if len(decls) > 0 {
				after = pickDeclarations(rule.Selector, decls, after)
				decls = nil
			}
			if nestedBubble[child.Name] {
				copyDecls = true
				unwrapped = true
				atruleChilds(rule, child, true)
				after = breakOut(child, after)
			} else if nestedUnwrap[child.Name] {
				copyDecls = true
				unwrapped = true
				atruleChilds(rule, child, false)
				after = breakOut(child, after)
			} else if copyDecls {
				decls = append(decls, child)
			}
		case DeclNode:
			if copyDecls {
				decls = append(decls, child)
			}
		}
	}
	if len(decls) > 0 {
		pickDeclarations(rule.Selector, decls, after)
	}
	if unwrapped {
		// postcss-nested: rule.raws.semicolon = true (visible when the
		// stylesheet's own raws infer no semicolon, e.g. compressed input).
		rule.Semi, rule.SemiSet = true, true
		if len(rule.Nodes) == 0 && parent != nil {
			rule.Remove()
		}
	}
}

func pickDeclarations(selector string, decls []*Node, after *Node) *Node {
	r := NewRule(selector)
	for _, d := range decls {
		d.Remove()
		r.Append(d)
	}
	after.Parent.InsertAfter(after, r)
	return r
}

func breakOut(child, after *Node) *Node {
	// move preceding comments too
	var comments []*Node
	if p := child.Parent; p != nil {
		i := p.Index(child)
		for j := i - 1; j >= 0 && p.Nodes[j].Type == CommentNode; j-- {
			comments = append(comments, p.Nodes[j])
		}
	}
	after.Parent.InsertAfter(after, child)
	for _, c := range comments {
		after.Parent.InsertAfter(after, c)
	}
	return child
}

func atruleChilds(rule, atrule *Node, bubbling bool) {
	var children []*Node
	for _, child := range append([]*Node{}, atrule.Nodes...) {
		switch {
		case child.Type == RuleNode && bubbling:
			child.Selector = joinSelectors(child.Selector, mergeSelectors(rule, child))
		case child.Type == AtRuleNode && child.HasBody:
			if nestedBubble[child.Name] {
				atruleChilds(rule, child, bubbling)
			} else {
				children = append(children, child)
			}
		default:
			children = append(children, child)
		}
	}
	if bubbling && len(children) > 0 {
		clone := NewRule(rule.Selector)
		for _, c := range children {
			c.Remove()
			clone.Append(c)
		}
		atrule.Prepend(clone)
	}
}

// checkNested stops if one of the selectors of n has a mistake.
func (n *Node) checkNested(selector string) {
	if mistake := selectorMistake(selector); mistake != "" {
		if strings.Contains(selector, ":") {
			mistake = "Missed semicolon"
		}
		n.fail("%s", mistake)
	}
}

// mergeSelectors combines parent and child selectors like SCSS.
func mergeSelectors(parent, child *Node) []string {
	var merged []string
	for _, ps := range parent.Selectors() {
		parent.checkNested(ps)
		for _, cs := range child.Selectors() {
			if cs == "" {
				continue
			}
			s, ok := mergePlain(ps, cs)
			if !ok {
				child.checkNested(cs)
				s = mergeParsed(ps, cs)
			}
			merged = append(merged, s)
		}
	}
	return merged
}

func mergeParsed(parent, child string) string {
	sel := parseValidSelector(child).sels[0]
	if !interpolateAmp(sel, parent) {
		return parent + " " + sel.String()
	}
	return sel.String()
}

// mergePlain is mergeParsed for selectors that have only names, classes, ids and
// pseudo-classes without an argument, as most have. It is not ok for others.
func mergePlain(parent, child string) (merged string, ok bool) {
	child, nesting := strings.CutPrefix(child, "&")
	if !plainCompound(child) {
		return "", false
	}
	if !nesting {
		return parent + " " + child, true
	}
	return parent + child, plainCompound(parent)
}

func interpolateAmp(sel *selSel, parent string) bool {
	replaced := false
	for _, n := range append([]*selNode{}, sel.nodes...) {
		if n.kind == selNesting {
			// postcss-nested replaces the nesting node with a clone of the parent
			// selector; the nesting node's own whitespace is dropped.
			pn := parseValidSelector(parent).sels[0]
			n.replaceWith(pn.nodes...)
			replaced = true
			continue
		}
		for _, a := range n.args {
			if interpolateAmp(a, parent) {
				replaced = true
			}
		}
	}
	return replaced
}

// joinSelectors implements the postcss Rule#selectors setter separator logic.
func joinSelectors(existing string, sels []string) string {
	sep := ", "
	if m := commaSepRe.FindString(existing); m != "" {
		sep = m
	}
	return strings.Join(sels, sep)
}

var commaSepRe = lazyregexp.New(jsRe(`,\s*`))
