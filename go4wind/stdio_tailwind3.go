package go4wind

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gav4you/go4wind/tailwind"
)

// postcssNode is a node of a stylesheet for Tailwind 3 as PostCSS has it after npm's
// plugin. The plugins that come next see more of it than its text. cssnano for
// example keeps two declarations that differ only in their raws, and Tailwind gives
// none to those that it makes.
type postcssNode struct {
	Type      string      `json:"type"` // the function of PostCSS that makes one
	Selector  *string     `json:"selector,omitempty"`
	Name      string      `json:"name,omitempty"`
	Params    *string     `json:"params,omitempty"`
	Prop      string      `json:"prop,omitempty"`
	Value     *string     `json:"value,omitempty"`
	Important *bool       `json:"important,omitempty"`
	Text      *string     `json:"text,omitempty"`
	Raws      postcssRaws `json:"raws"`
	Source    int         `json:"source"` // tailwind.Node.SourceOffset
	// Orphan is for one without a parent: a plugin of the config has put it into a list
	// by hand, or it comes from @apply. PostCSS prints it without looking at the others.
	Orphan bool          `json:"orphan,omitempty"`
	Nodes  []postcssNode `json:"nodes,omitzero"`
}

// postcssRaws is the text around the parts of a node, as far as PostCSS knows it. It
// prints the others like those of other nodes.
type postcssRaws struct {
	Before       *string  `json:"before,omitempty"`
	Between      *string  `json:"between,omitempty"`
	After        *string  `json:"after,omitempty"`
	AfterName    *string  `json:"afterName,omitempty"`
	Semicolon    *bool    `json:"semicolon,omitempty"`
	OwnSemicolon string   `json:"ownSemicolon,omitempty"`
	Important    *string  `json:"important,omitempty"`
	Left         *string  `json:"left,omitempty"`
	Right        *string  `json:"right,omitempty"`
	Selector     *rawText `json:"selector,omitempty"`
	Params       *rawText `json:"params,omitempty"`
	Value        *rawText `json:"value,omitempty"`
}

// rawText is a text with comments in it, and the value without them.
type rawText struct {
	Raw   string `json:"raw"`
	Value string `json:"value"`
}

// asPostCSS returns a stylesheet as JSON for the plugin.
func asPostCSS(root *tailwind.Node) json.RawMessage {
	b, err := json.Marshal(newPostCSSNode(root))
	if err != nil {
		panic(err) // it has only texts and numbers
	}
	return b
}

func newPostCSSNode(n *tailwind.Node) postcssNode {
	p := postcssNode{Source: n.SourceOffset(), Orphan: n.Up() == nil && n.Type != tailwind.RootNode}
	raws := &p.Raws
	raws.Before = known(&n.Before, n.BeforeSet)
	raws.Between = known(&n.Open, n.OpenSet)
	raws.After = known(&n.After, n.AfterSet)
	raws.Semicolon = known(&n.Semi, n.SemiSet)
	var written *rawText
	if n.RawText != "" {
		written = &rawText{Raw: n.RawText, Value: n.RawOf}
	}
	switch n.Type {
	case tailwind.RootNode:
		p.Type = "root"
	case tailwind.RuleNode:
		p.Type, p.Selector = "rule", &n.Selector
		raws.Selector, raws.OwnSemicolon = written, n.OwnSemicolon
	case tailwind.AtRuleNode:
		p.Type, p.Name, p.Params = "atRule", n.Name, &n.Params
		raws.Params, raws.AfterName = written, known(&n.AfterName, n.AfterNameSet)
	case tailwind.DeclNode:
		p.Type, p.Prop, p.Value = "decl", n.Prop, &n.Value
		p.Important = known(&n.Important, n.Important || n.ImportantSet)
		raws.Value, raws.Between = written, known(&n.Between, n.BetweenSet)
		raws.Important = known(&n.ImportantRaw, n.ImportantRawSet)
	case tailwind.CommentNode:
		text := strings.TrimSpace(n.Text)
		p.Type, p.Text = "comment", &text
		if n.NoRaws {
			p.Text = &n.Text
		} else {
			left, right, _ := strings.Cut(n.Text, text)
			if text == "" { // PostCSS has all of the space on the left then
				left, right = right, left
			}
			raws.Left, raws.Right = &left, &right
		}
	}
	if n.HasBody || n.Type == tailwind.RootNode || n.Type == tailwind.RuleNode {
		p.Nodes = make([]postcssNode, len(n.Nodes))
		for i, c := range n.Nodes {
			p.Nodes[i] = newPostCSSNode(c)
		}
	}
	return p
}

var nestSteps = map[string]tailwind.NestStep{
	"all":    tailwind.NestAll,
	"before": tailwind.NestBefore,
	"after":  tailwind.NestAfter,
}

// nest answers a request with Nesting.
func nest(req stdioRequest, a *stdioAnswer) error {
	step, ok := nestSteps[req.Nesting]
	if !ok {
		return fmt.Errorf("there is no step %q of nesting", req.Nesting)
	}
	root, err := tailwind.Nest(req.CSS, tailwind.NestOptions{From: req.From, PostCSSVersion: req.PostCSS, Step: step})
	if err != nil {
		return err
	}
	if root.String() == req.CSS {
		a.Unchanged = true
		return nil
	}
	a.Root = asPostCSS(root)
	return nil
}

func known[T any](v *T, is bool) *T {
	if !is {
		return nil
	}
	return v
}
