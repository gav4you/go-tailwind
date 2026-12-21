package tailwind

import (
	"strings"
)

// ParseCSS parses plain CSS (no nesting syntax beyond what postcss accepts)
// into a root node, keeping the raws Tailwind's output depends on.
func ParseCSS(src string) *Node {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	root := &Node{Type: RootNode}
	// postcss Input: a leading U+FEFF/U+FFFE is dropped and remembered;
	// postcss 8.5.26's Stringifier#root prints U+FEFF again.
	for _, bom := range []string{"\ufeff", "\ufffe"} {
		if strings.HasPrefix(src, bom) {
			src, root.HasBOM = src[len(bom):], true
			break
		}
	}
	p := &cssParser{s: src}
	p.parseInto(root, false)
	return root
}

type cssParser struct {
	s string
	i int
}

func (p *cssParser) skipSpace() {
	for p.i < len(p.s) && isSpace(p.s[p.i]) {
		p.i++
	}
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

// scan reads until one of stops at depth 0 (outside strings, parens, brackets
// and comments) and returns the raw text.
func (p *cssParser) scan(stops string) string {
	start := p.i
	depth := 0
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == '\\':
			p.i += 2
			continue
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
			p.i += end + 4
			continue
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case depth <= 0 && strings.IndexByte(stops, c) >= 0:
			return p.s[start:p.i]
		}
		p.i++
	}
	return p.s[start:]
}

// parseInto parses children into parent, recording postcss's raws: the
// whitespace (and free semicolons) before each node, the text before "}"
// (after), raws.semicolon, and a rule's ownSemicolon.
func (p *cssParser) parseInto(parent *Node, inner bool) {
	semi := false
	spaces := ""
	add := func(n *Node) {
		n.Before, n.BeforeSet = spaces, true
		spaces = ""
		parent.Append(n)
	}
	end := func() {
		if len(parent.Nodes) > 0 {
			parent.Semi, parent.SemiSet = semi, true
		}
		parent.After, parent.AfterSet = parent.After+spaces, true
	}
	for {
		ws := p.i
		p.skipSpace()
		spaces += p.s[ws:p.i]
		if p.i >= len(p.s) {
			end()
			return
		}
		c := p.s[p.i]
		if c == '}' {
			p.i++
			if inner {
				end()
				return
			}
			spaces += "}"
			continue
		}
		if c == ';' {
			// postcss freeSemicolon
			p.i++
			spaces += ";"
			if prev := parent.last(); prev != nil && prev.Type == RuleNode && prev.OwnSemicolon == "" {
				prev.OwnSemicolon = spaces
				spaces = ""
			}
			continue
		}
		if strings.HasPrefix(p.s[p.i:], "/*") {
			end := strings.Index(p.s[p.i+2:], "*/")
			var text string
			if end < 0 {
				text = p.s[p.i+2:]
				p.i = len(p.s)
			} else {
				text = p.s[p.i+2 : p.i+2+end]
				p.i += end + 4
			}
			add(&Node{Type: CommentNode, Text: text})
			continue
		}
		if c == '@' {
			p.i++
			ns := p.i
			for p.i < len(p.s) && !strings.ContainsRune("\t\n\f\r \"#'()/;[\\]{}", rune(p.s[p.i])) {
				p.i++
			}
			name := p.s[ns:p.i]
			raw := p.scan(";{}")
			params := strings.TrimSpace(raw)
			n := &Node{Type: AtRuleNode, Name: name, Params: params, OpenSet: true}
			// postcss: between = spacesAndCommentsFromEnd(params), so with no
			// params all of the whitespace is the between raw.
			n.Open = raw[len(strings.TrimRight(raw, " \t\n\r\f")):]
			if lead := raw[:len(raw)-len(strings.TrimLeft(raw, " \t\n\r\f"))]; params != "" && lead != " " {
				n.AfterName = lead
				n.AfterNameSet = true
			}
			add(n)
			semi = false
			if p.i < len(p.s) && p.s[p.i] == '{' {
				p.i++
				n.HasBody = true
				p.parseInto(n, true)
			} else if p.i < len(p.s) && p.s[p.i] == ';' {
				p.i++
				semi = true
			}
			continue
		}
		head := p.scan(";{}")
		if p.i < len(p.s) && p.s[p.i] == '{' {
			p.i++
			r := &Node{Type: RuleNode, Selector: strings.TrimSpace(head), OpenSet: true,
				Open: head[len(strings.TrimRight(head, " \t\n\r\f")):]}
			add(r)
			semi = false
			p.parseInto(r, true)
			continue
		}
		hasSemi := false
		if p.i < len(p.s) && p.s[p.i] == ';' {
			p.i++
			hasSemi = true
		}
		if d := parseDecl(head); d != nil {
			add(d)
			semi = hasSemi
			if !hasSemi {
				// postcss gives the spaces before "}" to the block's after raw
				spaces = head[len(strings.TrimRight(head, " \t\n\r\f")):]
			}
		}
	}
}

// parseDecl parses "prop : value !important".
func parseDecl(raw string) *Node {
	raw = strings.TrimSpace(raw)
	k := strings.IndexByte(raw, ':')
	if k <= 0 {
		return nil
	}
	prop := strings.TrimRight(raw[:k], " \t\n\r\f")
	rest := raw[k+1:]
	val := strings.TrimLeft(rest, " \t\n\r\f")
	between := raw[len(prop) : len(raw)-len(val)]
	d := &Node{Type: DeclNode, Prop: prop}
	d.Between = between
	val = strings.TrimRight(val, " \t\n\r\f")
	if i := strings.LastIndexByte(val, '!'); i >= 0 && strings.EqualFold(strings.TrimSpace(val[i+1:]), "important") {
		d.Important = true
		v := strings.TrimRight(val[:i], " \t\n\r\f")
		if r := val[len(v):]; r != " !important" {
			d.ImportantRaw, d.ImportantRawSet = r, true
		}
		val = v
	}
	d.Value = val
	return d
}
