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
		if !(isRoot && i == 0) {
			b.WriteByte('\n')
			if parent.Type != RuleNode && i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(ind)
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
