package upgrade

import (
	"math"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/prettiercss"
	"github.com/gav4you/go4wind/tailwind"
)

// Port of codemods/css/sort-buckets.ts and format-nodes.ts: the parts of a changed
// stylesheet come in the order in which Tailwind 4 has them, and what is new gets formatted.
// CSS of the project itself stays as it is.

// bucketOrder are the parts of a stylesheet.
var bucketOrder = []string{
	"import",
	"config", "plugin", "source", "custom-variant", "theme",
	"compatibility", // what keeps the look of version 3
	"utility",
	"user",
}

// bucket is a part of a stylesheet. Its name is behind `@tw-bucket`.
type bucket struct {
	name string
	node *tailwind.Node
	// nodes are those in the bucket. Some of them are still in the stylesheet at the same
	// time, as in the tool, which only puts them into the list.
	nodes []*tailwind.Node
}

// arrange brings a stylesheet that was changed in order.
func (s *sheet) arrange(o options) error {
	s.sortBuckets()
	return s.format(o)
}

func (s *sheet) sortBuckets() {
	root := s.root
	var buckets []*bucket // those that are in the stylesheet already come first
	each(root, "tw-bucket", func(n *tailwind.Node) {
		buckets = append(buckets, &bucket{n.Params, n, slices.Clone(n.Nodes)})
	})
	last := "user"
	put := func(name string, nodes ...*tailwind.Node) {
		for _, b := range slices.Backward(buckets) {
			if b.name == name {
				b.nodes = append(b.nodes, nodes...)
				return
			}
		}
		n := tailwind.NewAtRule("tw-bucket", name)
		root.Append(n)
		buckets = append(buckets, &bucket{name, n, nodes})
	}

	lines := lineCounter{}
	var comments []*tailwind.Node // for the next bucket
	root.Each(func(n *tailwind.Node, _ int) bool {
		name := "user"
		switch {
		case isAtRule(n, "tw-bucket"):
			return true
		case n.Type == tailwind.CommentNode:
			// It belongs to the node that is nearer to it
			if len(comments) == 0 && lines.between(before(n), n) < lines.between(n, after(n)) {
				put(last, n)
			} else {
				comments = append(comments, n)
			}
			return true
		case n.Type == tailwind.AtRuleNode:
			switch n.Name {
			case "config", "plugin", "source", "theme", "utility", "custom-variant":
				name = n.Name
			case "import", "charset", "tailwind":
				name = "import"
			case "layer":
				if !n.HasBody {
					name = "import"
				}
			}
		}
		last = name
		put(name, append(comments, n)...)
		comments = nil
		return true
	})
	if len(comments) > 0 {
		put(last, comments...)
	}

	// Put those with the same name together
	var sorted []*bucket
	var moved []*tailwind.Node
	for _, b := range buckets {
		at := slices.IndexFunc(sorted, func(other *bucket) bool { return other.name == b.name })
		if at < 0 {
			sorted = append(sorted, b)
			continue
		}
		first := sorted[at]
		for _, n := range b.nodes {
			if n.Parent != nil {
				n.Parent.RemoveChild(n)
			}
			if len(first.nodes) > 0 && !n.BeforeSet {
				if sample := first.nodes[len(first.nodes)-1]; sample.BeforeSet {
					n.Before, n.BeforeSet = strings.Map(onlySpace, sample.Before), true
				}
			}
			first.nodes = append(first.nodes, n)
			moved = append(moved, n)
		}
	}
	slices.SortStableFunc(sorted, func(a, z *bucket) int {
		return slices.Index(bucketOrder, a.name) - slices.Index(bucketOrder, z.name)
	})

	root.RemoveAll()
	nodes := make([]*tailwind.Node, len(sorted))
	for i, b := range sorted {
		b.node.SetNodes(b.nodes)
		nodes[i] = b.node
	}
	for _, n := range moved {
		n.SetParent(n.Parent)
	}
	root.Append(nodes...)
}

func onlySpace(r rune) rune {
	if trim(string(r)) == "" {
		return r
	}
	return -1
}

// lineCounter tells how far nodes are from each other. It keeps where the lines begin.
type lineCounter map[string][]int

func (l lineCounter) line(css string, at int) int {
	starts, ok := l[css]
	if !ok {
		for i := 0; i < len(css); i++ {
			if css[i] == '\n' {
				starts = append(starts, i+1)
			}
		}
		l[css] = starts
	}
	line, found := slices.BinarySearch(starts, at)
	if found {
		line++
	}
	return line
}

// between returns the lines from the end of a node to the start of the next one. Nodes that
// don't come from a file are far away.
func (l lineCounter) between(n, next *tailwind.Node) float64 {
	if n == nil || next == nil {
		return math.Inf(1)
	}
	css, _, end := n.Source()
	css2, start, end2 := next.Source()
	if end == 0 || end2 == 0 {
		return math.Inf(1)
	}
	return math.Abs(float64(l.line(css, end-1) - l.line(css2, start)))
}

// format writes the buckets one after the other, with a blank line between them.
func (s *sheet) format(o options) error {
	format := prettiercss.Format
	if o.asTheTool {
		format = prettiercss.Exact
	}
	var pretty, buckets []*tailwind.Node
	walk(s.root, func(n *tailwind.Node) bool {
		if n.Type == tailwind.AtRuleNode {
			n.Semi, n.SemiSet = true, true // all declarations end with a semicolon
		}
		if isAtRule(n, "tw-bucket") {
			buckets = append(buckets, n)
		} else if marksOf(n).pretty {
			n.SetParent(n.Parent)
			pretty = append(pretty, n)
		}
		return true
	})
	for _, n := range slices.Backward(pretty) {
		text, err := format(n.String())
		if err != nil {
			if o.asTheTool {
				return err
			}
			continue // Prettier can't read some CSS that browsers can
		}
		replace(n, tailwind.ParseCSS(n.Before+trim(text)).Nodes...)
	}

	var texts []string
	for _, b := range buckets {
		text := trim(b.String())
		// The tool writes `@tw-bucket` into the stylesheet if its first rule has the brace on
		// a line of its own
		if open := strings.IndexByte(text, '{'); !o.asTheTool || !strings.Contains(text[:open], "\n") {
			text = text[open+1 : strings.LastIndexByte(text, '}')]
		}
		if b.Params != "user" {
			formatted, err := format(text)
			if err == nil {
				text = formatted
			} else if o.asTheTool {
				return err
			}
		}
		if text = trim(text); text != "" {
			texts = append(texts, text)
		}
	}
	s.root.RemoveAll()
	s.root.Append(slices.Clone(tailwind.ParseCSS(strings.Join(texts, "\n\n")).Nodes)...)
	return nil
}
