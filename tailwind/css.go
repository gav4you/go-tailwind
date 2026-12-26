package tailwind

import (
	"maps"
	"slices"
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
	// ImportantSet says of a declaration without !important that PostCSS has
	// false for it and not undefined. cssnano takes that for a difference.
	ImportantSet bool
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

	// Object is for a package that gives plugins in another language access to
	// nodes: what stands for this node there. A clone doesn't have it. It is
	// given to the method CloneFor of the object, if there is one.
	Object any
	// loops are the positions of the loops over Nodes that are running (Each).
	loops []*int
	near  int // where Index found a child last
	// clean says that a run of PostCSS's plugins has seen the node as it is now: see markDirty.
	clean bool
	// overwrites says of a root that it is as in PostCSS before 8.5.19: what is put behind
	// the first node loses its own Before.
	overwrites bool

	ap     *apState // autoprefixer's per-node cache (node._autoprefixer*)
	src    *cssSource
	pos    int            // offset of a parsed node in src
	from   *Node          // the node of the input whose place it takes, if any
	cache  map[string]any // rawCache of a root or orphan: raws inferred by Format
	orphan bool           // postcss has no parent for it: see nestedClone
	// NoParams says of an at-rule that a config made that it has undefined for them.
	NoParams bool
	Parent   *Node

	tw *nodeMeta // tailwind bookkeeping (raws.tailwind)
	// While a variant changes its container, a rule has the selector that it
	// had before (raws.originalSelector), and the root a mark that rules do.
	originalSelector string
	neededBackup     bool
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
	n.markDirty()
	n.changed(len(n.Nodes)-len(nodes), 0, nodes)
	if n.Type == AtRuleNode {
		n.HasBody = true
	}
}

// Prepend adds children at the start (Container#prepend).
func (n *Node) Prepend(children ...*Node) {
	nodes := n.normalize(children, n.first(), true)
	n.Nodes = append(append([]*Node{}, nodes...), n.Nodes...)
	n.markDirty()
	n.changed(0, 0, nodes)
	n.moveLoops(-1, len(nodes))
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

// normalize is postcss 8.5.35 Container#normalize (and Root#normalize for
// a root): detach the nodes, give a node without a before raw the sample's
// (non-space characters removed), and at the root apply Root's rules.
func (n *Node) normalize(nodes []*Node, sample *Node, prepend bool) []*Node {
	var keep map[*Node]bool
	if n.Type == RootNode && !n.overwrites {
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
		if c.clean {
			c.markTreeDirty()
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

// RemoveChild is Container#removeChild.
func (n *Node) RemoveChild(c *Node) { n.removeChildRaw(c, false) }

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
	if i == 0 {
		n.Nodes = n.Nodes[1:] // fast when all are taken out, one after the other
	} else {
		n.Nodes = append(n.Nodes[:i], n.Nodes[i+1:]...)
	}
	n.markDirty()
	n.changed(i, 1, nil)
	n.moveLoops(i, -1)
	c.Parent = nil
}

// RemoveAll is Container#removeAll.
func (n *Node) RemoveAll() {
	for _, c := range n.Nodes {
		c.Parent, c.orphan = nil, false
	}
	n.Nodes = nil
	n.markDirty()
	if o, ok := n.Object.(childList); ok {
		o.replaced()
	}
}

// SetNodes is node.nodes = nodes. In PostCSS that changes nothing else: new nodes in the
// list have no parent, which makes them orphans here, and those that are not in it any
// more still have this one. It is false if that gives no tree.
func (n *Node) SetNodes(nodes []*Node) bool {
	in := map[*Node]bool{}
	for _, c := range nodes {
		if in[c] || c.Type == RootNode || c.Parent != nil && c.Parent != n || n.isIn(c) {
			return false
		}
		in[c] = true
	}
	for _, c := range n.Nodes {
		if c.orphan && !in[c] {
			c.Parent = nil
		}
	}
	for _, c := range nodes {
		if c.Parent == nil {
			c.Parent, c.orphan = n, true
		}
	}
	if o, ok := n.Object.(childList); ok {
		o.replaced()
	}
	n.Nodes, n.HasBody = nodes, n.Type == AtRuleNode
	return true
}

// SetParent is node.parent = parent, for one that has the node in its list, or for nil. It
// is false for any other.
func (n *Node) SetParent(parent *Node) bool {
	if parent != nil && parent != n.Parent {
		return false
	}
	n.orphan = parent == nil && n.Parent != nil
	return true
}

// isIn says whether n is the other node or somewhere in it.
func (n *Node) isIn(other *Node) bool {
	for ; n != nil; n = n.Parent {
		if n == other {
			return true
		}
	}
	return false
}

// markDirty is Node#markDirty: after a change PostCSS calls its plugins for the node once
// more, and for all that it is in.
func (n *Node) markDirty() {
	if n.clean {
		for ; n != nil; n = n.Up() {
			n.clean = false
		}
	}
}

// markTreeDirty has PostCSS call its plugins for the node and all in it.
func (n *Node) markTreeDirty() {
	n.clean = false
	for _, c := range n.Nodes {
		c.markTreeDirty()
	}
}

// childList is an Object that has the children of its node in a list of its own.
type childList interface {
	// changed is called after del of them left at i, and added came there.
	changed(i, del int, added []*Node)
	// replaced is called when the node gets a new list.
	replaced()
}

func (n *Node) changed(i, del int, added []*Node) {
	if o, ok := n.Object.(childList); ok {
		o.changed(i, del, added)
	}
}

// moveLoops moves the loops over n's children that are at position i or after
// it, because children were added or removed there.
func (n *Node) moveLoops(i, by int) {
	for _, at := range n.loops {
		if *at >= i {
			*at += by
		}
	}
}

// Each calls f for the children, with their positions, until it returns false
// (Container#each). Meanwhile f may add, remove and move children: the loop goes
// on with the one after the child it is at.
func (n *Node) Each(f func(c *Node, i int) bool) bool { return n.each(false, f) }

// each is Each. If the loop is early, it is at the next child already while f works on one.
// So it leaves out what f adds right after that, and it ends if f removes the one at hand and
// another one before the next.
func (n *Node) each(early bool, f func(c *Node, i int) bool) bool {
	at := new(int)
	n.loops = append(n.loops, at)
	defer func() { n.loops = slices.DeleteFunc(n.loops, func(p *int) bool { return p == at }) }()
	for *at >= 0 && *at < len(n.Nodes) {
		i := *at
		if early {
			*at++
		}
		if !f(n.Nodes[i], i) {
			return false
		}
		if !early {
			*at++
		}
	}
	return true
}

// Remove detaches the node from its parent. An orphan stays, as in postcss.
func (n *Node) Remove() {
	if n.Parent != nil && !n.orphan {
		n.Parent.RemoveChild(n)
	}
}

// Index returns the position of c among n's children, or -1. It is mostly asked
// for one child after the other, so it starts from the one that it found last.
func (n *Node) Index(c *Node) int {
	before := min(n.near, len(n.Nodes))
	for after := before; before > 0 || after < len(n.Nodes); after++ {
		if after < len(n.Nodes) && n.Nodes[after] == c {
			n.near = after
			return after
		}
		if before > 0 {
			if before--; n.Nodes[before] == c {
				n.near = before
				return before
			}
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
	n.Nodes = slices.Insert(n.Nodes, i+1, nodes...)
	n.markDirty()
	n.changed(i+1, 0, nodes)
	n.moveLoops(i+1, len(nodes))
}

// InsertFirst is Container#insertAfter with what is not a child: that puts the
// nodes at the start as they are.
func (n *Node) InsertFirst(nodes []*Node) {
	nodes = n.normalize(nodes, nil, false)
	n.Nodes = slices.Insert(n.Nodes, 0, nodes...)
	n.markDirty()
	n.changed(0, 0, nodes)
	n.moveLoops(0, len(nodes))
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
	n.Nodes = slices.Insert(n.Nodes, i, nodes...)
	n.markDirty()
	n.changed(i, 0, nodes)
	n.moveLoops(i, len(nodes))
}

// Clone deep-copies the node (without parent).
func (n *Node) Clone() *Node {
	c := new(Node)
	*c = *n
	c.Parent, c.Object, c.loops, c.cache, c.clean = nil, nil, nil, maps.Clone(n.cache), false
	if n.tw != nil {
		m := *n.tw
		c.tw = &m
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
	if o, ok := n.Object.(interface{ CloneFor(clone *Node) }); ok {
		o.CloneFor(c)
	}
	return c
}

// ClearRaws takes away what the node has in raws in PostCSS: the space around
// it, and what the build remembers about it.
func (n *Node) ClearRaws() {
	n.Before, n.BeforeSet, n.After, n.AfterSet = "", false, "", false
	n.Between, n.BetweenSet, n.RawText, n.RawOf = "", false, "", ""
	n.AfterName, n.AfterNameSet, n.Open, n.OpenSet = "", false, "", false
	n.Semi, n.SemiSet, n.OwnSemicolon = false, false, ""
	n.ImportantRaw, n.ImportantRawSet = "", false
	if n.Type == CommentNode {
		n.Text, n.NoRaws = jsTrim(n.Text), true
	}
	n.CopyMarks(&Node{})
}

// CopyMarks gives n what the build remembers about another node in its raws.
func (n *Node) CopyMarks(from *Node) {
	n.tw = nil
	if from.tw != nil {
		m := *from.tw
		n.tw = &m
	}
	n.originalSelector, n.neededBackup = from.originalSelector, from.neededBackup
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
func (n *Node) Selectors() []string { return n.selectors(0) }

// selectors is Selectors as the version of PostCSS has it.
func (n *Node) selectors(version postcssVersion) []string { return version.comma(n.Selector) }

// SetSelectors sets the selector to a list the way postcss does: with what the
// selector had between its first two, or else a comma and what the rule has
// between its selector and the brace.
func (n *Node) SetSelectors(sels []string) {
	sep := commaSepRe.FindString(n.Selector)
	if sep == "" { // also for a single one, because the root keeps the answer
		sep = "," + new(stringifier).rawStr(n, "between", "beforeOpen")
	}
	n.Selector = strings.Join(sels, sep)
}
