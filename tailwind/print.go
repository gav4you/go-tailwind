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
	printChildren(&b, root, 0, true)
	b.WriteString(rootAfter)
	return b.String()
}

func printChildren(b *strings.Builder, parent *Node, indent int, isRoot bool) {
	ind := strings.Repeat("  ", indent)
	for i, c := range parent.Nodes {
		if !(isRoot && i == 0) {
			b.WriteByte('\n')
			if parent.Type != RuleNode && i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(ind)
		}
		printNode(b, c, indent)
	}
}

func printNode(b *strings.Builder, n *Node, indent int) {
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
			b.WriteString(": ")
		}
		b.WriteString(n.Value)
		if n.Important {
			b.WriteString(" !important")
		}
		b.WriteByte(';')
	case RuleNode:
		b.WriteString(n.Selector)
		b.WriteString(" {")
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
			b.WriteByte(';')
			return
		}
		b.WriteString(" {")
		printBlock(b, n, indent)
	}
}

func printBlock(b *strings.Builder, n *Node, indent int) {
	printChildren(b, n, indent+1, false)
	b.WriteByte('\n')
	b.WriteString(strings.Repeat("  ", indent))
	b.WriteByte('}')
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
