package tailwind

// npm's tailwindcss/nesting, which takes rules out of rules before Tailwind 3
// reads the stylesheet: with postcss-nested 6.2.0, or with another plugin.

import (
	"cmp"
	"encoding/json"
	"regexp"
	"strings"
)

// NestStep is a part of what [Nest] does.
type NestStep int

const (
	NestAll NestStep = iota
	// NestBefore and NestAfter are for a build that has another plugin than postcss-nested
	// for the rules, which runs between the two. That needn't know Tailwind's own at-rules:
	// the first makes a media query of `@screen md`, and a declaration of @apply, and the
	// second makes @apply of that again.
	NestBefore
	NestAfter
)

// NestOptions are the options of [Nest].
type NestOptions struct {
	From           string // the path of the stylesheet, for errors
	PostCSSVersion string // as in [Options]
	Step           NestStep
}

// Nest reads a stylesheet and changes it as the plugin tailwindcss/nesting does that comes
// with Tailwind 3: rules inside of rules become rules of their own, for browsers and plugins
// that don't know nesting. As that, it also knows the @at-root of Sass.
//
//	.card { color: red; &:hover { color: blue } }
//
// becomes
//
//	.card { color: red; } .card:hover { color: blue }
//
// The error is a [*BuildError] for a selector that can't be read.
func Nest(css string, o NestOptions) (root *Node, err error) {
	defer catchBuildError(&err)
	postcss := parsePostCSSVersion(o.PostCSSVersion)
	root = postcss.parse(css, o.From)
	root.src.input = true
	root.overwrites = postcss.before(5, 19)
	if o.Step != NestAfter {
		beforeNesting(root)
	}
	if o.Step == NestAll {
		(&nesting{postcss: postcss}).run(root)
	}
	if o.Step != NestBefore {
		afterNesting(root)
	}
	return root, nil
}

func beforeNesting(root *Node) {
	root.walkLive(func(n *Node) bool {
		switch {
		case n.Type != AtRuleNode:
		case n.Name == "screen":
			n.Name, n.Params = "media", "screen("+n.Params+")"
		case n.Name == "apply":
			n.replaceAt(NewDecl("__apply", n.Params))
		}
		return true
	})
}

func afterNesting(root *Node) {
	root.walkLive(func(n *Node) bool {
		before, wasRead := strings.CutSuffix(n.Before, "_") // where PostCSS puts it, as a hack for browsers
		if wasRead = wasRead && n.Prop == "_apply"; n.Type == DeclNode && (wasRead || n.Prop == "__apply") {
			n.Before = before
			params := n.Value
			if n.Important {
				params += cmp.Or(n.ImportantRaw, " !important")
			}
			n.replaceAt(&Node{Type: AtRuleNode, Name: "apply", Params: params})
		}
		return true
	})
}

// replaceAt puts another node in the place of n, also in the source.
func (n *Node) replaceAt(by *Node) {
	by.src, by.pos, by.from = n.src, n.pos, n.from
	n.Parent.InsertBefore(n, by)
	n.Remove()
}

// nesting is postcss-nested.
type nesting struct {
	// inPlugin says that the rules come from a plugin of Tailwind 3, which has `@screen`
	// change places with a rule too.
	inPlugin bool
	atRoot   map[*Node]atRootRule // the rules with @at-root
	postcss  postcssVersion
}

func (n *nesting) run(root *Node) {
	n.once(root)
	root.markTreeDirty()
	for !root.clean {
		n.walk(root)
	}
}

// atRootRule is what an @at-root rule asks for.
type atRootRule struct {
	escapes func(name string) bool // whether it leaves an at-rule, or nil for `@at-root .a`
	merge   bool                   // whether its rules get the selector of the rule around it
}

const atRootName = "at-root"

// These are the at-rules that change places with a rule around them, which stays around
// their declarations.
func (n *nesting) bubbles(name string) bool {
	switch name {
	case "media", "supports", "layer", "container", "starting-style":
		return true
	case "screen":
		return n.inPlugin
	}
	return false
}

// These are the ones that only leave it.
func unwraps(name string) bool {
	switch name {
	case "document", "font-face", "keyframes", "-webkit-keyframes", "-moz-keyframes":
		return true
	}
	return false
}

// once is the function Once.
func (n *nesting) once(root *Node) {
	root.walkLive(func(rule *Node) bool {
		if rule.Type != AtRuleNode || rule.Name != atRootName {
			return true
		}
		escapes, selector, merge := readAtRoot(rule)
		if selector != "" {
			block := NewRule(selector)
			for _, c := range rule.Nodes {
				block.Append(c.Clone())
			}
			rule.RemoveAll()
			rule.Append(block)
		}
		if escapes != nil {
			merge = !escapes("all")
		}
		if n.atRoot == nil {
			n.atRoot = map[*Node]atRootRule{}
		}
		n.atRoot[rule] = atRootRule{escapes, merge}
		return true
	})
}

var (
	inBracesRe = regexp.MustCompile(`^\((.*)\)$`)
	withRe     = regexp.MustCompile(`^(with(?:out)?):(.+)$`)
)

// readAtRoot is parseRootRuleParams.
func readAtRoot(rule *Node) (escapes func(string) bool, selector string, merge bool) {
	params := jsTrim(rule.Params)
	block := inBracesRe.FindStringSubmatch(params)
	if block == nil {
		return nil, params, false
	}
	bits := withRe.FindStringSubmatch(block[1])
	if bits == nil {
		quoted, _ := json.Marshal(rule.Params)
		rule.fail("Unknown @%s parameter %s", rule.Name, quoted)
	}
	allow := bits[1] == "with"
	rules := map[string]bool{}
	for _, name := range strings.Fields(bits[2]) {
		rules[name] = true
	}
	switch {
	case allow && rules["all"]:
		return nil, "", true
	case rules["all"]:
		return func(string) bool { return true }, "", false
	case allow:
		return func(name string) bool { return name != "all" && !rules[name] }, "", false
	}
	return func(name string) bool { return rules[name] }, "", false
}

// walk is how PostCSS calls the plugin: for each node that is not clean.
func (n *nesting) walk(node *Node) {
	node.clean = true
	if node.Type == RuleNode {
		if n.rule(node); node.Parent == nil {
			return
		}
	}
	node.Each(func(c *Node, _ int) bool {
		if !c.clean {
			n.walk(c)
		}
		return true
	})
	if node.Type == RootNode && len(n.atRoot) > 0 {
		node.walkLive(func(c *Node) bool {
			if c.Type == AtRuleNode && c.Name == atRootName {
				n.unwrapAtRoot(c)
			}
			return true
		})
		clear(n.atRoot)
	}
}

// rule is the function Rule.
func (n *nesting) rule(rule *Node) {
	unwrapped, copies := false, false
	after := rule
	var declarations []*Node
	pick := func() {
		if len(declarations) == 0 {
			return
		}
		parent := NewRule(rule.Selector)
		parent.Append(declarations...)
		after.Parent.InsertAfter(after, parent)
		after, declarations = parent, nil
	}
	rule.Each(func(child *Node, _ int) bool {
		switch {
		case child.Type == RuleNode:
			pick()
			copies, unwrapped = true, true
			child.SetSelectors(n.postcss.mergeSelectors(rule, child))
			after = breakOut(child, after)
		case child.Type == AtRuleNode:
			pick()
			switch {
			case child.Name == atRootName:
				unwrapped = true
				how, ok := n.atRoot[child]
				n.children(rule, child, true, how.merge || !ok)
				after = breakOut(child, after)
			case n.bubbles(child.Name):
				copies, unwrapped = true, true
				n.children(rule, child, true, true)
				after = breakOut(child, after)
			case unwraps(child.Name):
				copies, unwrapped = true, true
				n.children(rule, child, false, false)
				after = breakOut(child, after)
			case copies:
				declarations = append(declarations, child)
			}
		case child.Type == DeclNode && copies:
			declarations = append(declarations, child)
		}
		return true
	})
	pick()
	if unwrapped {
		rule.Semi, rule.SemiSet = true, true
		if len(rule.Nodes) == 0 {
			rule.Remove()
		}
	}
}

// children is atruleChilds: it gives the rules in an at-rule the selector of the rule around
// that, and puts such a rule around its declarations.
func (n *nesting) children(rule, atRule *Node, bubbling, merge bool) {
	how, isAtRoot := n.atRoot[atRule]
	var children []*Node
	atRule.Each(func(child *Node, _ int) bool {
		switch {
		case child.Type == RuleNode && bubbling:
			if merge {
				child.SetSelectors(n.postcss.mergeSelectors(rule, child))
			}
		case child.Type == AtRuleNode && child.HasBody:
			if n.bubbles(child.Name) {
				n.children(rule, child, merge, merge)
			} else if how.merge || !isAtRoot {
				children = append(children, child)
			}
		default:
			children = append(children, child)
		}
		return true
	})
	if bubbling && len(children) > 0 {
		around := rule.cloneEmpty()
		for _, child := range children {
			around.Append(child)
		}
		atRule.Prepend(around)
	}
}

// cloneEmpty is node.clone({ nodes: [] }).
func (n *Node) cloneEmpty() *Node {
	nodes := n.Nodes
	n.Nodes = nil
	c := n.Clone()
	n.Nodes = nodes
	return c
}

// breakOut moves a child, and the comments in front of it, behind the node after.
func breakOut(child, after *Node) *Node {
	prev := child.previous()
	after.Parent.InsertAfter(after, child)
	for prev != nil && prev.Type == CommentNode {
		next := prev.previous()
		after.Parent.InsertAfter(after, prev)
		prev = next
	}
	return child
}

func (n *Node) previous() *Node {
	if i := n.Parent.Index(n); i > 0 {
		return n.Parent.Nodes[i-1]
	}
	return nil
}

// mergeSelectors returns the selectors of a rule inside of another one.
func (v postcssVersion) mergeSelectors(parent, child *Node) []string {
	merged := []string{}
	for _, outer := range parent.selectors(v) {
		parent.checkNested(outer)
		var around *selSel
		for _, inner := range child.selectors(v) {
			if inner == "" {
				continue
			}
			if s, ok := mergePlain(outer, inner); ok {
				merged = append(merged, s)
				continue
			}
			child.checkNested(inner)
			if around == nil {
				around = parseValidSelector(outer).sels[0]
			}
			merged = append(merged, mergeParsed(around, inner))
		}
	}
	return merged
}

func mergeParsed(parent *selSel, child string) string {
	sel := parseValidSelector(child).sels[0]
	if !sel.putParent(parent) {
		return parent.String() + " " + sel.String()
	}
	return sel.String()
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

// mergePlain merges two selectors that have only names, classes, ids and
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

// putParent puts the selector of the rule around it in the place of each "&", and says
// whether there is one.
func (s *selSel) putParent(parent *selSel) bool {
	replaced := false
	for i, n := range s.nodes {
		if n.kind == selNesting {
			s.nodes[i] = &selNode{kind: selGroup, args: []*selSel{parent}}
			replaced = true
			continue
		}
		for _, arg := range n.args {
			if arg.putParent(parent) {
				replaced = true
			}
		}
	}
	return replaced
}

// unwrapAtRoot takes away an @at-root rule: what is in it leaves the at-rules around it that
// it names.
func (n *nesting) unwrapAtRoot(rule *Node) {
	nodes := append([]*Node{}, rule.Nodes...)
	escapes := n.atRoot[rule].escapes
	defer rule.Remove()
	if escapes == nil {
		rule.Parent.InsertAfter(rule, nodes...)
		return
	}
	var lineage []*Node // the at-rules around it, the nearest first
	for p := rule.Parent; p != nil && p.Type == AtRuleNode; p = p.Parent {
		lineage = append(lineage, p)
	}
	var top, leaf, outer, clone *Node // outer has copies of the at-rules that it stays in, and leaf is the inmost
	topAt := -1
	for i, parent := range lineage {
		if escapes(parent.Name) {
			top, topAt, outer = parent, i, clone
			continue
		}
		inner := clone
		if clone = parent.cloneEmpty(); inner != nil {
			clone.Append(inner)
		}
		if leaf == nil {
			leaf = clone
		}
	}
	switch {
	case top == nil:
		rule.Parent.InsertAfter(rule, nodes...)
		return
	case outer == nil:
		top.Parent.InsertAfter(top, nodes...)
	default:
		leaf.Append(nodes...)
		top.Parent.InsertAfter(top, outer)
	}
	if rule.Parent.last() == rule {
		return
	}
	// What comes behind it goes into copies of all of them, so that the order stays.
	var rest *Node
	inner := rule
	for _, parent := range lineage[:topAt+1] {
		copied := parent.cloneEmpty()
		if rest != nil {
			copied.Append(rest)
		}
		rest = copied
		rest.Append(append([]*Node{}, parent.Nodes[parent.Index(inner)+1:]...)...)
		inner = parent
	}
	before := top
	if outer != nil {
		before = outer
	} else if len(nodes) > 0 {
		before = nodes[len(nodes)-1]
	}
	before.Parent.InsertAfter(before, rest)
}
