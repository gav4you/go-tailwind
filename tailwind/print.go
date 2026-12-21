package tailwind

import (
	"regexp"
	"strings"
)

// Format prints a root the way the Tailwind CLI writes it: postcss's
// stringifier after the CLI's formatNodes pass (2-space indent, a blank line
// between top-level nodes and between nodes inside at-rules, none inside rules).
// rootAfter is the root's trailing raw (the input file's trailing whitespace).
func Format(root *Node, rootAfter string) string {
	var b strings.Builder
	commentLeft, commentRight = inferCommentRaws(root)
	beforeOpen = inferBeforeOpen(root)
	rootSemi = inferSemicolon(root)
	rootColon = inferColon(root)
	printChildren(&b, root, 0, true)
	b.WriteString(rootAfter)
	return b.String()
}

func printChildren(b *strings.Builder, parent *Node, indent int, isRoot bool) {
	ind := strings.Repeat("  ", indent)
	last := len(parent.Nodes) - 1
	for last > 0 && parent.Nodes[last].Type == CommentNode {
		last--
	}
	semi := rootSemi
	if parent.SemiSet {
		semi = parent.Semi
	}
	for i, c := range parent.Nodes {
		if c.BeforeInfer && !(isRoot && i == 0) {
			b.WriteString(rawBeforeRule(parent))
		} else if c.BeforeSet {
			b.WriteString(c.Before)
		} else if !(isRoot && i == 0) {
			b.WriteString(formatBefore(parent, i, ind))
		}
		printNode(b, c, indent, i != last || semi)
	}
}

func printNode(b *strings.Builder, n *Node, indent int, semicolon bool) {
	switch n.Type {
	case CommentNode:
		b.WriteString("/*")
		if n.NoRaws {
			b.WriteString(commentLeft + n.Text + commentRight)
		} else {
			b.WriteString(n.Text)
		}
		b.WriteString("*/")
	case DeclNode:
		b.WriteString(n.Prop)
		if n.Between != "" {
			b.WriteString(n.Between)
		} else {
			b.WriteString(rootColon)
		}
		b.WriteString(n.Value)
		if n.Important {
			b.WriteString(" !important")
		}
		if semicolon {
			b.WriteByte(';')
		}
	case RuleNode:
		b.WriteString(n.Selector)
		b.WriteString(openRaw(n))
		b.WriteByte('{')
		printBlock(b, n, indent)
	case AtRuleNode:
		b.WriteByte('@')
		b.WriteString(n.Name)
		if n.AfterNameSet {
			b.WriteString(n.AfterName)
		} else if n.Params != "" {
			b.WriteByte(' ')
		}
		b.WriteString(n.Params)
		if !n.HasBody {
			b.WriteString(n.Open)
			if semicolon {
				b.WriteByte(';')
			}
			return
		}
		b.WriteString(openRaw(n))
		b.WriteByte('{')
		printBlock(b, n, indent)
	}
}

func printBlock(b *strings.Builder, n *Node, indent int) {
	printChildren(b, n, indent+1, false)
	b.WriteByte('\n')
	b.WriteString(strings.Repeat("  ", indent))
	b.WriteByte('}')
}

// formatBefore is the before raw the CLI's formatNodes (indentRecursive)
// gives the i-th child of parent at indentation ind.
func formatBefore(parent *Node, i int, ind string) string {
	if parent.Type != RuleNode && i > 0 {
		return "\n\n" + ind
	}
	return "\n" + ind
}

// freezeFormat stores formatNodes' before raws on every node, as they are
// when autoprefixer (which runs after formatNodes) reads and edits them.
func freezeFormat(root *Node) {
	var rec func(n *Node, indent int)
	rec = func(n *Node, indent int) {
		ind := strings.Repeat("  ", indent)
		for i, c := range n.Nodes {
			c.Before, c.BeforeSet = formatBefore(n, i, ind), true
			rec(c, indent+1)
		}
	}
	rec(root, 0)
	if len(root.Nodes) > 0 {
		root.Nodes[0].Before = ""
	}
}

// rootColon is postcss's rawColon: the first parsed declaration's between
// with everything but whitespace and ":" removed (default ": ").
var rootColon = ": "

func inferColon(root *Node) string {
	v := ": "
	root.Walk(func(n *Node) bool {
		if n.Type == DeclNode && n.Between != "" {
			v = strings.Map(func(r rune) rune {
				if r == ':' || r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' {
					return r
				}
				return -1
			}, n.Between)
			return false
		}
		return true
	})
	return v
}

// rootSemi is postcss's rawSemicolon: raws.semicolon of the first block
// whose last child is a declaration (default false).
var rootSemi bool

func inferSemicolon(root *Node) bool {
	v := false
	root.Walk(func(n *Node) bool {
		if len(n.Nodes) > 0 && n.Nodes[len(n.Nodes)-1].Type == DeclNode && n.SemiSet {
			v = n.Semi
			return false
		}
		return true
	})
	return v
}

// beforeOpen is postcss's rawBeforeOpen: the between raw of the first
// non-declaration node that has one (default " ").
var beforeOpen = " "

func inferBeforeOpen(root *Node) string {
	v := " "
	root.Walk(func(n *Node) bool {
		if (n.Type == RuleNode || n.Type == AtRuleNode) && n.OpenSet {
			v = n.Open
			return false
		}
		return true
	})
	return v
}

func openRaw(n *Node) string {
	if n.OpenSet {
		return n.Open
	}
	return beforeOpen
}

// Spacing for comments built in code, inferred like postcss's
// Stringifier.rawCommentLeft/rawCommentRight.
var commentLeft, commentRight = " ", " "

var trailingNonNewline = regexp.MustCompile(`[^\n]+$`)

func inferCommentRaws(root *Node) (string, string) {
	left, right := " ", " "
	foundL, foundR := false, false
	root.Walk(func(n *Node) bool {
		if n.Type != CommentNode || n.NoRaws {
			return true
		}
		t := n.Text
		var l, r string
		if strings.TrimSpace(t) == "" {
			l, r = t, ""
		} else {
			l = t[:len(t)-len(strings.TrimLeft(t, " \t\n\r\f"))]
			r = t[len(strings.TrimRight(t, " \t\n\r\f")):]
		}
		if !foundL {
			foundL, left = true, l
			if strings.Contains(left, "\n") {
				left = trailingNonNewline.ReplaceAllString(left, "")
			}
		}
		if !foundR {
			foundR, right = true, r
			if strings.Contains(right, "\n") {
				right = trailingNonNewline.ReplaceAllString(right, "")
			}
		}
		return !(foundL && foundR)
	})
	return left, right
}

// rawBeforeRule is postcss Stringifier#rawBeforeRule (default "\n").
func rawBeforeRule(root *Node) string {
	value, found := "", false
	var walk func(n *Node) bool
	walk = func(n *Node) bool {
		for _, c := range n.Nodes {
			hasNodes := c.Type == RuleNode || (c.Type == AtRuleNode && c.HasBody)
			if hasNodes && (c.Parent != root || root.Nodes[0] != c) && c.BeforeSet && !c.BeforeInfer {
				value, found = c.Before, true
				if i := strings.LastIndex(value, "\n"); i >= 0 {
					value = value[:i+1]
				}
				return true
			}
			if walk(c) {
				return true
			}
		}
		return false
	}
	walk(root)
	if !found {
		return "\n"
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(" \t\n\r\f\v", r) {
			return r
		}
		return -1
	}, value)
}
