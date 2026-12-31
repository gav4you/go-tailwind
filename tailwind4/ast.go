package tailwind4

import (
	"slices"
	"strings"
)

// Port of ast.ts: the CSS tree and its printer. The steps between the two are
// in optimize_ast.go and nesting.go.

type nodeKind uint8

const (
	ruleNode nodeKind = iota
	atRuleNode
	declarationNode
	commentNode
	// contextNode marks its children with values the compiler needs later. It
	// prints as its children.
	contextNode
	// atRootNode moves its children to the top level of the stylesheet.
	atRootNode
)

// node is one node of the CSS tree. Its kind says which fields it uses.
type node struct {
	kind      nodeKind
	important bool // declaration

	selector string // rule
	name     string // at-rule, with its @
	params   string // at-rule

	property string // declaration
	value    string // declaration, comment

	context *contextValues // context; a pointer, because hardly any node has them
	nodes   []*node        // rule, at-rule, context, at-root

	src *Place // where it comes from, nil when that is not known
}

// contextValues are the values a context node gives its children.
type contextValues struct {
	base       string // directory that relative paths start from
	hasBase    bool
	sourceBase string // directory that `source(…)` starts from
	hasSource  bool
	reference  bool   // imported with `@reference`: not printed
	theme      bool   // theme variables
	source     string // who wrote the nodes: "variant" or "user"

	// Set while the tree is optimized, not by context nodes.
	keyframes        bool
	supportsColorMix bool
}

// with returns the values, overridden by those an inner context sets.
func (c contextValues) with(inner contextValues) contextValues {
	if inner.hasBase {
		c.base, c.hasBase = inner.base, true
	}
	if inner.hasSource {
		c.sourceBase, c.hasSource = inner.sourceBase, true
	}
	c.reference = c.reference || inner.reference
	c.theme = c.theme || inner.theme
	if inner.source != "" {
		c.source = inner.source
	}
	return c
}

func (n *node) children() *[]*node {
	if n.kind == declarationNode || n.kind == commentNode {
		return nil
	}
	return &n.nodes
}

func styleRule(selector string, nodes ...*node) *node {
	return &node{kind: ruleNode, selector: selector, nodes: nodes}
}

func atRule(name, params string, nodes ...*node) *node {
	return &node{kind: atRuleNode, name: name, params: params, nodes: nodes}
}

// rule is an at-rule when the selector starts with @, a style rule otherwise.
func (f fixes) rule(selector string, nodes ...*node) *node {
	if strings.HasPrefix(selector, "@") {
		return f.parseAtRule(selector, nodes...)
	}
	return styleRule(selector, nodes...)
}

func decl(property, value string) *node {
	return &node{kind: declarationNode, property: property, value: value}
}

func comment(value string) *node {
	return &node{kind: commentNode, value: value}
}

func context(values contextValues, nodes ...*node) *node {
	return &node{kind: contextNode, context: &values, nodes: nodes}
}

func atRoot(nodes ...*node) *node {
	return &node{kind: atRootNode, nodes: nodes}
}

// clone copies a node and everything in it.
func (n *node) clone() *node {
	c := *n
	c.nodes = cloneNodes(n.nodes)
	return &c
}

func cloneNodes(nodes []*node) []*node {
	if nodes == nil {
		return nil
	}
	out := make([]*node, len(nodes))
	for i, n := range nodes {
		out[i] = n.clone()
	}
	return out
}

// become turns a node into another one. It keeps its place, unless the other one
// has a place too.
func (n *node) become(other *node) {
	src := n.src
	*n = *other
	if n.src == nil {
		n.src = src
	}
}

// shared returns a list of children for one more parent. Appending to it does
// not reach the other parents.
func shared(nodes []*node) []*node { return slices.Clip(nodes) }

// cssContext is the merged context of the node a walk is at.
func cssContext(at *visit[*node]) contextValues {
	var values contextValues
	for _, frame := range at.stack[1:] {
		if frame.parent.kind == contextNode {
			values = values.with(*frame.parent.context)
		}
	}
	return values
}

// cssParent is the parent of the node a walk is at, ignoring context nodes:
// nil at the top level of the stylesheet.
func cssParent(at *visit[*node]) *node {
	for i := len(at.stack) - 1; i > 0; i-- {
		if parent := at.stack[i].parent; parent.kind != contextNode {
			return parent
		}
	}
	return nil
}

// toCSS prints a tree.
func toCSS(ast []*node) string {
	var p printer
	p.print(ast)
	return p.String()
}

// printer writes a tree as CSS.
type printer struct {
	strings.Builder
	depth int
	most  int64 // how long the CSS can get, when it is not 0

	// places are where the nodes are in the CSS, in bytes. It is nil when nobody
	// asks for them. A node that is there twice has the last place, like in
	// Tailwind.
	places map[*node][2]int
}

func (p *printer) indent() {
	for range p.depth {
		p.WriteString("  ")
	}
}

// print writes nodes. Context and at-root nodes print nothing: optimizeAST has
// replaced them by then.
func (p *printer) print(nodes []*node) {
	for _, n := range nodes {
		if n.kind == contextNode || n.kind == atRootNode {
			continue
		}
		p.indent()
		start := p.Len()
		if p.most > 0 && int64(start) > p.most {
			throw(tooLarge)
		}
		// At-rules without children print as `@layer base, utilities;`
		isBlock := n.kind == ruleNode || n.kind == atRuleNode && len(n.nodes) > 0

		switch n.kind {
		case declarationNode:
			p.WriteString(n.property)
			p.WriteString(": ")
			p.WriteString(n.value)
			if n.important {
				p.WriteString(" !important")
			}
		case commentNode:
			p.WriteString("/*")
			p.WriteString(n.value)
			p.WriteString("*/")
		case ruleNode:
			p.WriteString(n.selector)
			p.WriteByte(' ')
		case atRuleNode:
			p.WriteString(n.name)
			p.WriteByte(' ')
			p.WriteString(n.params)
			if isBlock && n.params != "" {
				p.WriteByte(' ')
			}
		}
		if p.places != nil {
			p.places[n] = [2]int{start, p.Len()}
		}

		switch {
		case isBlock:
			p.WriteString("{\n")
			p.depth++
			p.print(n.nodes)
			p.depth--
			p.indent()
			p.WriteString("}\n")
		case n.kind == commentNode:
			p.WriteByte('\n')
		default:
			p.WriteString(";\n")
		}
	}
}
