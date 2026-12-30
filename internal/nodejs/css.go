package nodejs

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/tailwind"
)

// cssNode is a node of PostCSS with the properties that it has there. What is undefined is nil.
type cssNode struct {
	Type      string     `json:"type"`
	Selector  *string    `json:"selector,omitempty"`
	Name      *string    `json:"name,omitempty"`
	Params    *string    `json:"params,omitempty"`
	Prop      *string    `json:"prop,omitempty"`
	Value     *string    `json:"value,omitempty"`
	Important *bool      `json:"important,omitempty"`
	Text      *string    `json:"text,omitempty"`
	Raws      cssRaws    `json:"raws"`
	Nodes     []*cssNode `json:"nodes,omitempty"`
	HasNodes  bool       `json:"hasNodes,omitempty"` // it has a list of them, which can be empty
	// Source is the place that it comes from, for the plugins around Tailwind: the number of an
	// [Input], and an offset in that.
	Source *[2]int `json:"source,omitempty"`
}

// cssRaws is the space around the parts of a node, as it is in the source. PostCSS makes up what
// is undefined.
type cssRaws struct {
	Before       *string  `json:"before,omitempty"`
	Between      *string  `json:"between,omitempty"`
	AfterName    *string  `json:"afterName,omitempty"`
	Semicolon    *bool    `json:"semicolon,omitempty"`
	After        *string  `json:"after,omitempty"`
	Important    *string  `json:"important,omitempty"`
	Left         *string  `json:"left,omitempty"`
	Right        *string  `json:"right,omitempty"`
	OwnSemicolon *string  `json:"ownSemicolon,omitempty"`
	Selector     *rawText `json:"selector,omitempty"`
	Params       *rawText `json:"params,omitempty"`
	Value        *rawText `json:"value,omitempty"`

	// Tailwind has notes of Tailwind on a node, which a clone gets too. Here that is which node
	// of Go it was.
	Tailwind *struct {
		Node int `json:"node"`
	} `json:"tailwind,omitempty"`
}

// rawText is a selector, params or a value with the comments that PostCSS took out of it.
type rawText struct {
	Value string `json:"value"`
	Raw   string `json:"raw"`
}

var nodeTypes = map[tailwind.NodeType]string{
	tailwind.RootNode: "root", tailwind.RuleNode: "rule", tailwind.AtRuleNode: "atrule", tailwind.DeclNode: "decl", tailwind.CommentNode: "comment",
}

func optional[T any](v T, set bool) *T {
	if !set {
		return nil
	}
	return &v
}

// cssToJS converts a node with all that is in it.
func (l *Link) cssToJS(n *tailwind.Node) *cssNode {
	return nodeToJS(n, func(n *tailwind.Node, out *cssNode) {
		l.nodes = append(l.nodes, n)
		out.Raws.Tailwind = &struct {
			Node int `json:"node"`
		}{len(l.nodes) - 1}
	})
}

// nodeToJS converts a node. It calls add for each.
func nodeToJS(n *tailwind.Node, add func(n *tailwind.Node, out *cssNode)) *cssNode {
	out := &cssNode{Type: nodeTypes[n.Type]}
	r := &out.Raws
	add(n, out)
	r.Before = optional(n.Before, n.BeforeSet)
	r.Between = optional(n.Open, n.OpenSet)
	r.After = optional(n.After, n.AfterSet)
	r.AfterName = optional(n.AfterName, n.AfterNameSet)
	r.Semicolon = optional(n.Semi, n.SemiSet)
	r.OwnSemicolon = optional(n.OwnSemicolon, n.OwnSemicolon != "")
	raw := func(text string) *rawText {
		return optional(rawText{text, n.RawText}, n.RawText != "" && n.RawOf == text)
	}
	switch n.Type {
	case tailwind.RuleNode:
		out.Selector, r.Selector = &n.Selector, raw(n.Selector)
	case tailwind.AtRuleNode:
		out.Name, out.Params, r.Params = &n.Name, optional(n.Params, !n.NoParams), raw(n.Params)
	case tailwind.DeclNode:
		out.Prop, out.Value, r.Value = &n.Prop, &n.Value, raw(n.Value)
		out.Important = optional(n.Important, n.Important || n.ImportantSet)
		r.Important = optional(n.ImportantRaw, n.ImportantRawSet)
		r.Between = optional(n.Between, n.BetweenSet)
	case tailwind.CommentNode:
		text := strings.TrimSpace(n.Text)
		if out.Text = &text; !n.NoRaws {
			left, right, _ := strings.Cut(n.Text, text)
			r.Left, r.Right = &left, &right
		}
	}
	out.HasNodes = n.Type == tailwind.RootNode || n.Type == tailwind.RuleNode || n.Type == tailwind.AtRuleNode && n.HasBody
	for _, child := range n.Nodes {
		out.Nodes = append(out.Nodes, nodeToJS(child, add))
	}
	return out
}

// css converts a node that JavaScript has made or changed. v is one that came as JSON.
func (l *Link) css(v any) *tailwind.Node {
	text, err := json.Marshal(v)
	var n cssNode
	if err == nil {
		err = json.Unmarshal(text, &n)
	}
	if err != nil {
		fail("a node of PostCSS has a property of another type: %v", err)
	}
	return nodeToGo(&n, func(n *cssNode, out *tailwind.Node) {
		if mark := n.Raws.Tailwind; mark != nil && mark.Node < len(l.nodes) {
			out.CopyMarks(l.nodes[mark.Node])
		}
	})
}

func value[T any](v *T) (value T, set bool) {
	if v != nil {
		value = *v
	}
	return value, v != nil
}

// nodeToGo converts a node from JavaScript. It calls add for each.
func nodeToGo(n *cssNode, add func(n *cssNode, out *tailwind.Node)) *tailwind.Node {
	out := &tailwind.Node{}
	for typ, name := range nodeTypes {
		if name == n.Type {
			out.Type = typ
		}
	}
	r := n.Raws
	out.Before, out.BeforeSet = value(r.Before)
	out.After, out.AfterSet = value(r.After)
	out.AfterName, out.AfterNameSet = value(r.AfterName)
	out.Semi, out.SemiSet = value(r.Semicolon)
	out.OwnSemicolon, _ = value(r.OwnSemicolon)
	raw := func(text string, t *rawText) {
		if t != nil && t.Value == text {
			out.RawText, out.RawOf = t.Raw, text
		}
	}
	switch out.Type {
	case tailwind.RuleNode, tailwind.AtRuleNode:
		out.Selector, _ = value(n.Selector)
		out.Name, _ = value(n.Name)
		params, hasParams := value(n.Params)
		out.Params, out.NoParams = params, out.Type == tailwind.AtRuleNode && !hasParams
		out.Open, out.OpenSet = value(r.Between)
		out.HasBody = out.Type == tailwind.AtRuleNode && n.HasNodes
		raw(out.Selector, r.Selector)
		raw(out.Params, r.Params)
	case tailwind.DeclNode:
		out.Prop, _ = value(n.Prop)
		out.Value, _ = value(n.Value)
		out.Important, out.ImportantSet = value(n.Important)
		out.Between, out.BetweenSet = value(r.Between)
		out.ImportantRaw, out.ImportantRawSet = value(r.Important)
		raw(out.Value, r.Value)
	case tailwind.CommentNode:
		out.Text, _ = value(n.Text)
		if out.NoRaws = r.Left == nil && r.Right == nil; !out.NoRaws {
			left, _ := value(r.Left)
			right, _ := value(r.Right)
			out.Text = left + out.Text + right
		}
	}
	add(n, out)
	for _, child := range n.Nodes {
		c := nodeToGo(child, add)
		c.Parent = out
		out.Nodes = append(out.Nodes, c)
	}
	return out
}

// replaceRules gives a container the rules that a variant has made of its own.
func replaceRules(container, changed *tailwind.Node) {
	nodes := slices.Clone(changed.Nodes)
	container.RemoveAll()
	for _, n := range nodes { // as they are, while Append would give them the space of others
		n.Parent = container
	}
	container.Nodes = nodes
}
