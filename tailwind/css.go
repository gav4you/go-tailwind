package tailwind

import (
	"strings"
)

// NodeType is the kind of a CSS node (a small postcss-like tree).
type NodeType int

const (
	RootNode NodeType = iota
	RuleNode
	AtRuleNode
	DeclNode
	CommentNode
)

// Node is a CSS node. Only the raws Tailwind's CLI output depends on are kept.
type Node struct {
	Type      NodeType
	Selector  string // rule
	Name      string // at-rule name
	Params    string // at-rule params
	Prop      string // declaration
	Value     string
	Important bool
	Between   string // declaration raw between prop and value; "" (generated) means inferred from the root
	Text      string // comment text, raw between /* and */
	// NoRaws marks a comment built in code (postcss infers its spacing
	// from the first parsed comment of the root).
	NoRaws  bool
	Nodes   []*Node
	HasBody bool // at-rule with a { } block
	// AfterName is the raw text between an at-rule's name and params, used
	// only when AfterNameSet (default: one space when there are params).
	AfterName    string
	AfterNameSet bool
	// Open is a parsed rule's or at-rule's raw text before "{" (or before ";"
	// for an at-rule without a body); generated nodes (OpenSet false) take
	// it from the root like postcss's rawBeforeOpen.
	Open    string
	OpenSet bool
	// Semi is postcss's raws.semicolon (a ";" after the last child), known
	// for parsed blocks with children (SemiSet); others infer it from the root.
	Semi    bool
	SemiSet bool
	// Before is the raw text before the node once frozen by freezeFormat
	// (the CLI's formatNodes result that autoprefixer then edits).
	Before    string
	BeforeSet bool
	// BeforeInfer marks a before raw that postcss deleted (Root#normalize on
	// prepend); the printer infers it the way postcss's stringifier does.
	BeforeInfer bool

	ap     *apState // autoprefixer's per-node cache (node._autoprefixer*)
	Parent *Node

	TW *nodeMeta // tailwind bookkeeping (raws.tailwind)
}

type nodeMeta struct {
	Candidate      string
	ClassCandidate string
	ParentLayer    string
	Layer          string
	PreserveSource bool
}

// NewRule creates a rule with the given selector.
func NewRule(sel string, children ...*Node) *Node {
	n := &Node{Type: RuleNode, Selector: sel}
	n.Append(children...)
	return n
}

// NewAtRule creates an at-rule with a body.
func NewAtRule(name, params string, children ...*Node) *Node {
	n := &Node{Type: AtRuleNode, Name: name, Params: params, HasBody: true}
	n.Append(children...)
	return n
}

// NewDecl creates a declaration.
func NewDecl(prop, value string) *Node {
	return &Node{Type: DeclNode, Prop: prop, Value: value}
}

// Append adds children.
func (n *Node) Append(children ...*Node) {
	for _, c := range children {
		if c.Parent != nil && c.Parent != n {
			c.Parent.removeChild(c)
		}
		c.Parent = n
		n.Nodes = append(n.Nodes, c)
	}
	if n.Type == AtRuleNode {
		n.HasBody = true
	}
}

// Prepend adds children at the start.
func (n *Node) Prepend(children ...*Node) {
	for _, c := range children {
		c.Parent = n
	}
	n.Nodes = append(append([]*Node{}, children...), n.Nodes...)
}

func (n *Node) removeChild(c *Node) {
	for i, x := range n.Nodes {
		if x == c {
			n.Nodes = append(n.Nodes[:i], n.Nodes[i+1:]...)
			break
		}
	}
	c.Parent = nil
}

// Remove detaches the node from its parent.
func (n *Node) Remove() {
	if n.Parent != nil {
		n.Parent.removeChild(n)
	}
}

// Index returns the position of c among n's children, or -1.
func (n *Node) Index(c *Node) int {
	for i, x := range n.Nodes {
		if x == c {
			return i
		}
	}
	return -1
}

// InsertAfter inserts nodes after the child ref.
func (n *Node) InsertAfter(ref *Node, nodes ...*Node) {
	i := n.Index(ref)
	if i < 0 {
		n.Append(nodes...)
		return
	}
	for _, c := range nodes {
		if c.Parent != nil {
			c.Parent.removeChild(c)
		}
		c.Parent = n
	}
	i = n.Index(ref)
	rest := append([]*Node{}, n.Nodes[i+1:]...)
	n.Nodes = append(append(n.Nodes[:i+1], nodes...), rest...)
}

// InsertBefore inserts nodes before the child ref.
func (n *Node) InsertBefore(ref *Node, nodes ...*Node) {
	for _, c := range nodes {
		if c.Parent != nil {
			c.Parent.removeChild(c)
		}
		c.Parent = n
	}
	i := n.Index(ref)
	if i < 0 {
		n.Nodes = append(n.Nodes, nodes...)
		return
	}
	rest := append([]*Node{}, n.Nodes[i:]...)
	n.Nodes = append(append(n.Nodes[:i], nodes...), rest...)
}

// Clone deep-copies the node (without parent).
func (n *Node) Clone() *Node {
	c := new(Node)
	*c = *n
	c.Parent = nil
	if n.TW != nil {
		m := *n.TW
		c.TW = &m
	}
	if n.ap != nil {
		c.ap = n.ap.clone()
	}
	c.Nodes = make([]*Node, 0, len(n.Nodes))
	for _, ch := range n.Nodes {
		cc := ch.Clone()
		cc.Parent = c
		c.Nodes = append(c.Nodes, cc)
	}
	return c
}

// Walk visits all descendants depth first. Returning false stops the walk.
func (n *Node) Walk(fn func(*Node) bool) bool {
	for _, c := range append([]*Node{}, n.Nodes...) {
		if !fn(c) {
			return false
		}
		if len(c.Nodes) > 0 {
			if !c.Walk(fn) {
				return false
			}
		}
	}
	return true
}

// WalkRules visits all rules.
func (n *Node) WalkRules(fn func(*Node)) {
	n.Walk(func(x *Node) bool {
		if x.Type == RuleNode {
			fn(x)
		}
		return true
	})
}

// WalkDecls visits all declarations.
func (n *Node) WalkDecls(fn func(*Node)) {
	n.Walk(func(x *Node) bool {
		if x.Type == DeclNode {
			fn(x)
		}
		return true
	})
}

// WalkAtRules visits all at-rules.
func (n *Node) WalkAtRules(fn func(*Node)) {
	n.Walk(func(x *Node) bool {
		if x.Type == AtRuleNode {
			fn(x)
		}
		return true
	})
}

// Selectors splits a rule selector at top-level commas (like postcss rule.selectors).
func (n *Node) Selectors() []string {
	return splitSelectorList(n.Selector)
}

// SetSelectors joins selectors the way postcss does (", ").
func (n *Node) SetSelectors(sels []string) {
	n.Selector = strings.Join(sels, ", ")
}

// splitSelectorList splits on commas outside of brackets, parens and strings,
// trimming each part (postcss list.comma).
func splitSelectorList(s string) []string {
	var out []string
	depth := 0
	var quote byte
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\\':
			i++
		case '"', '\'':
			quote = c
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	out = append(out, strings.TrimSpace(s[start:]))
	return out
}
