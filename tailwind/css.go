package tailwind

import (
	"strings"
)

// NodeKind is the kind of a CSS AST node (a minimal postcss-like tree).
type NodeKind int

const (
	KindComment NodeKind = iota
	KindDecl
	KindRule
	KindAtRule
)

// Node is a CSS AST node.
type Node struct {
	Kind     NodeKind
	Text     string // comment text (without /* */), rule selector, at-rule params
	Name     string // declaration property or at-rule name
	Value    string // declaration value
	Children []*Node
	HasBody  bool // at-rule with { }
}

// ParseCSS parses CSS into a tree. It is lenient and only understands what Tailwind needs.
func ParseCSS(src string) []*Node {
	p := &parser{s: src}
	return p.parseBlock(false)
}

type parser struct {
	s string
	i int
}

func (p *parser) skipSpace() {
	for p.i < len(p.s) && strings.IndexByte(" \t\r\n", p.s[p.i]) >= 0 {
		p.i++
	}
}

// readUntil reads up to (not including) one of the stop bytes at nesting depth 0,
// skipping strings, comments and parens.
func (p *parser) readUntil(stops string) string {
	start := p.i
	depth := 0
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == '"' || c == '\'':
			q := c
			p.i++
			for p.i < len(p.s) && p.s[p.i] != q {
				if p.s[p.i] == '\\' {
					p.i++
				}
				p.i++
			}
		case c == '/' && p.i+1 < len(p.s) && p.s[p.i+1] == '*':
			end := strings.Index(p.s[p.i+2:], "*/")
			if end < 0 {
				p.i = len(p.s)
				return p.s[start:]
			}
			p.i += end + 3
		case c == '(':
			depth++
		case c == ')':
			depth--
		case depth <= 0 && strings.IndexByte(stops, c) >= 0:
			return strings.TrimSpace(p.s[start:p.i])
		}
		p.i++
	}
	return strings.TrimSpace(p.s[start:])
}

func (p *parser) parseBlock(inner bool) []*Node {
	var out []*Node
	for {
		p.skipSpace()
		if p.i >= len(p.s) {
			return out
		}
		c := p.s[p.i]
		if c == '}' {
			if inner {
				p.i++
				return out
			}
			p.i++
			continue
		}
		if c == '/' && strings.HasPrefix(p.s[p.i:], "/*") {
			end := strings.Index(p.s[p.i+2:], "*/")
			var text string
			if end < 0 {
				text = p.s[p.i+2:]
				p.i = len(p.s)
			} else {
				text = p.s[p.i+2 : p.i+2+end]
				p.i += end + 4
			}
			out = append(out, &Node{Kind: KindComment, Text: text})
			continue
		}
		if c == '@' {
			p.i++
			name := p.readUntil(" \t\r\n;{")
			params := p.readUntil(";{")
			n := &Node{Kind: KindAtRule, Name: name, Text: params}
			if p.i < len(p.s) && p.s[p.i] == '{' {
				p.i++
				n.HasBody = true
				n.Children = p.parseBlock(true)
			} else if p.i < len(p.s) {
				p.i++
			}
			out = append(out, n)
			continue
		}
		head := p.readUntil(";{}")
		if p.i < len(p.s) && p.s[p.i] == '{' {
			p.i++
			out = append(out, &Node{Kind: KindRule, Text: head, Children: p.parseBlock(true), HasBody: true})
			continue
		}
		if p.i < len(p.s) && p.s[p.i] == ';' {
			p.i++
		}
		if k := strings.IndexByte(head, ':'); k > 0 {
			out = append(out, &Node{Kind: KindDecl, Name: strings.TrimSpace(head[:k]), Value: strings.TrimSpace(head[k+1:])})
		}
	}
}

// Print serialises nodes the way Tailwind's CLI output looks (2-space indent,
// blank line between rules, no raws kept).
func Print(nodes []*Node) string {
	var b strings.Builder
	printNodes(&b, nodes, 0)
	return b.String()
}

func printNodes(b *strings.Builder, nodes []*Node, depth int) {
	ind := strings.Repeat("  ", depth)
	for i, n := range nodes {
		if i > 0 {
			if depth == 0 || n.Kind == KindRule || n.Kind == KindAtRule || nodes[i-1].Kind == KindRule || nodes[i-1].Kind == KindAtRule {
				if depth == 0 || n.Kind != KindDecl {
					b.WriteString("\n")
				}
			}
		}
		switch n.Kind {
		case KindComment:
			b.WriteString(ind + "/*" + n.Text + "*/\n")
		case KindDecl:
			b.WriteString(ind + n.Name + ": " + n.Value + ";\n")
		case KindRule, KindAtRule:
			head := n.Text
			if n.Kind == KindAtRule {
				head = "@" + n.Name
				if n.Text != "" {
					head += " " + n.Text
				}
			}
			if !n.HasBody {
				b.WriteString(ind + head + ";\n")
				continue
			}
			b.WriteString(ind + strings.ReplaceAll(head, ",\n", ",\n"+ind) + " {\n")
			printNodes(b, n.Children, depth+1)
			b.WriteString(ind + "}\n")
		}
	}
}
