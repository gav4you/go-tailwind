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

// Node is a CSS node, with the raws postcss keeps on it.
type Node struct {
	Type      NodeType
	Selector  string // rule
	Name      string // at-rule name
	Params    string // at-rule params
	Prop      string // declaration
	Value     string
	Important bool
	// Between is a parsed declaration's raws.between (the text from the prop
	// to the value); generated ones (BetweenSet false) take it from the root.
	Between    string
	BetweenSet bool
	Text       string // comment text, raw between /* and */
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
	// Before is postcss's raws.before (BeforeSet false = undefined: the
	// printer infers it like postcss's Stringifier). The parser sets it on
	// every node; tree edits follow Container#normalize and Root#normalize.
	Before    string
	BeforeSet bool
	// After is raws.after of a rule, at-rule or root (text before "}").
	After    string
	AfterSet bool
	// ImportantRaw is raws.important (set when it is not " !important").
	ImportantRaw    string
	ImportantRawSet bool
	// HasBOM is a parsed root's source.input.hasBOM.
	HasBOM bool
	// OwnSemicolon is a rule's raws.ownSemicolon (a free ";" after it).
	OwnSemicolon string
	// RawText is the source text of the selector, params or value when the
	// parser took comments or a last space out of it (raws.selector,
	// raws.params, raws.value). It is printed while the text is still RawOf.
	RawText, RawOf string

	ap     *apState // autoprefixer's per-node cache (node._autoprefixer*)
	src    *cssSource
	pos    int            // offset of a parsed node in src
	cache  map[string]any // rawCache of a root or orphan: raws inferred by Format
	orphan bool           // postcss has no parent for it: see nestedClone
	Parent *Node

	TW *nodeMeta // tailwind bookkeeping (raws.tailwind)
}

// source is text as the source has it, comments included (rawValue).
func (n *Node) source(text string) string {
	if n.RawText != "" && n.RawOf == text {
		return n.RawText
	}
	return text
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

// Append adds children (postcss Container#append; several children are
// normalized together, like append(array)).
func (n *Node) Append(children ...*Node) {
	nodes := n.normalize(children, n.last(), false)
	n.Nodes = append(n.Nodes, nodes...)
	if n.Type == AtRuleNode {
		n.HasBody = true
	}
}

// Prepend adds children at the start (Container#prepend).
func (n *Node) Prepend(children ...*Node) {
	nodes := n.normalize(children, n.first(), true)
	n.Nodes = append(append([]*Node{}, nodes...), n.Nodes...)
	if n.Type == AtRuleNode {
		n.HasBody = true
	}
}

func (n *Node) first() *Node {
	if len(n.Nodes) == 0 {
		return nil
	}
	return n.Nodes[0]
}

func (n *Node) last() *Node {
	if len(n.Nodes) == 0 {
		return nil
	}
	return n.Nodes[len(n.Nodes)-1]
}

// normalize is postcss 8.5.26 Container#normalize (and Root#normalize for
// a root): detach the nodes, give a node without a before raw the sample's
// (non-space characters removed), and at the root apply Root's rules.
func (n *Node) normalize(nodes []*Node, sample *Node, prepend bool) []*Node {
	var keep map[*Node]bool
	if n.Type == RootNode {
		keep = map[*Node]bool{}
		for _, c := range nodes {
			if c.Parent == nil && c.BeforeSet {
				keep[c] = true
			}
		}
	}
	array := len(nodes) > 1
	for _, c := range nodes {
		if c.Parent != nil {
			c.Parent.removeChildRaw(c, array)
		}
		if n.Type != RootNode && !c.BeforeSet && sample != nil && sample.BeforeSet {
			c.Before, c.BeforeSet = stripNonSpace(sample.Before), true
		}
		c.Parent, c.orphan = n, false
	}
	if n.Type == RootNode && sample != nil {
		if prepend {
			if len(n.Nodes) > 1 {
				sample.Before, sample.BeforeSet = n.Nodes[1].Before, n.Nodes[1].BeforeSet
			} else {
				sample.Before, sample.BeforeSet = "", false
			}
		} else if n.first() != sample {
			for _, c := range nodes {
				if !keep[c] {
					c.Before, c.BeforeSet = sample.Before, sample.BeforeSet
				}
			}
		}
	}
	return nodes
}

// stripNonSpace is JS s.replace(/\S/g, "").
func stripNonSpace(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x10000 && isJSSpace(uint16(r)) {
			return r
		}
		return -1
	}, s)
}

func (n *Node) removeChild(c *Node) { n.removeChildRaw(c, false) }

// removeChildRaw is Container#removeChild; at the root, removing the first
// node hands its before raw to the next one unless ignore is set.
func (n *Node) removeChildRaw(c *Node, ignore bool) {
	i := n.Index(c)
	if i < 0 {
		return
	}
	if n.Type == RootNode && !ignore && i == 0 && len(n.Nodes) > 1 {
		n.Nodes[1].Before, n.Nodes[1].BeforeSet = c.Before, c.BeforeSet
	}
	n.Nodes = append(n.Nodes[:i], n.Nodes[i+1:]...)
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

// InsertAfter inserts nodes after the child ref (Container#insertAfter).
func (n *Node) InsertAfter(ref *Node, nodes ...*Node) {
	if n.Index(ref) < 0 {
		n.Append(nodes...)
		return
	}
	nodes = n.normalize(nodes, ref, false)
	i := n.Index(ref)
	rest := append([]*Node{}, n.Nodes[i+1:]...)
	n.Nodes = append(append(n.Nodes[:i+1], nodes...), rest...)
}

// InsertBefore inserts nodes before the child ref (Container#insertBefore).
func (n *Node) InsertBefore(ref *Node, nodes ...*Node) {
	i := n.Index(ref)
	if i < 0 {
		n.Append(nodes...)
		return
	}
	nodes = n.normalize(nodes, ref, i == 0)
	i = n.Index(ref)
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
