package tailwind

import (
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Format prints a root the way postcss 8.5.26's Stringifier does (a port of
// lib/stringifier.js): own raws first, otherwise raws inferred from the rest
// of the tree, cached per root like root.rawCache. The Tailwind CLI's
// formatNodes pass (formatNodes below) is applied by [Build] before this in
// CLI mode; in PostCSS-plugin mode the parsed raws are printed as they are.
func Format(root *Node) string { return root.write(&stringifier{}) }

// PlacesAt returns where parts of the CSS that [Format] makes of root come from, for the
// bytes where they start, as "file:line:column". What comes from a class name, a plugin
// or Tailwind itself, and not from the project's CSS, has "".
func PlacesAt(root *Node, starts []int) []string {
	s := &stringifier{starts: map[int]*Node{}}
	root.write(s)
	places := make([]string, len(starts))
	// The last place in each file. Most come one after the other, so each part of a file
	// is read once, and not again for every place after it
	type position struct{ pos, line, column int }
	last := map[*cssSource]position{}
	for i, start := range starts {
		n := s.starts[start]
		if n != nil && n.from != nil {
			n = n.from
		}
		if n == nil || n.src == nil || n.Type == AtRuleNode && n.Name == "tailwind" {
			continue
		}
		at, ok := last[n.src]
		if !ok || n.pos < at.pos {
			at = position{0, 1, 1}
		}
		for _, r := range n.src.css[at.pos:n.pos] {
			at.column += utf16.RuneLen(r)
			if r == '\n' {
				at.line, at.column = at.line+1, 1
			}
		}
		at.pos = n.pos
		last[n.src] = at
		places[i] = n.src.name() + fmt.Sprintf(":%d:%d", at.line, at.column)
	}
	return places
}

// String returns the node as CSS, like PostCSS's toString(): without the space
// before it or a semicolon after it.
func (n *Node) String() string { return n.write(&stringifier{}) }

func (n *Node) write(s *stringifier) string {
	if n.Type == RootNode && n.HasBOM {
		s.b.WriteString("\ufeff")
	}
	s.stringify(n, false)
	return s.b.String()
}

// formatNodes is the Tailwind CLI's formatNodes (src/cli/build/plugin.js):
// indentRecursive then an empty before for the first node.
func formatNodes(root *Node) {
	var rec func(n *Node, indent int)
	rec = func(n *Node, indent int) {
		ind := strings.Repeat("  ", indent)
		for i, c := range n.Nodes {
			if !c.BeforeSet || strings.TrimSpace(c.Before) == "" || strings.Contains(c.Before, "\n") {
				pre := "\n"
				if n.Type != RuleNode && i > 0 {
					pre += "\n"
				}
				c.Before, c.BeforeSet = pre+ind, true
			}
			c.After, c.AfterSet = "\n"+ind, true
			rec(c, indent+1)
		}
	}
	rec(root, 0)
	if len(root.Nodes) > 0 {
		root.Nodes[0].Before, root.Nodes[0].BeforeSet = "", true
	}
}

var defaultRaw = map[string]any{
	"after": "\n", "beforeClose": "\n", "beforeComment": "\n", "beforeDecl": "\n",
	"beforeOpen": " ", "beforeRule": "\n", "colon": ": ", "commentLeft": " ",
	"commentRight": " ", "emptyBody": "", "indent": "    ", "semicolon": false,
}

var (
	styleTagRe    = lazyregexp.New(`(?i)(<)(/?style\b)`)
	commentOpenRe = lazyregexp.New(`(<)(!--)`)
	atNameEndRe   = lazyregexp.New(`[\t\n\f\r "#'()/;\[\\\]{}]`)
	trailingLine  = lazyregexp.New(`[^\n]+$`)
)

// escapeHTMLInCSS escapes "<style", "</style" and "<!--" (postcss 8.5).
func escapeHTMLInCSS(s string) string {
	if !strings.Contains(s, "<") {
		return s
	}
	s = styleTagRe.ReplaceAllString(s, `\3c $2`)
	return commentOpenRe.ReplaceAllString(s, `\3c $2`)
}

type stringifier struct {
	b      strings.Builder
	starts map[int]*Node // which node starts at a byte, or nil
	// proxied is for a node that is a proxy, as the plugins of PostCSS get them. PostCSS
	// compares it with the nodes themselves then, which it never is.
	proxied bool
	postcss postcssVersion
}

// up is the node's parent in postcss, which an orphan has none of.
func (n *Node) up() *Node {
	if n.orphan {
		return nil
	}
	return n.Parent
}

// top is Node#root.
func (n *Node) top() *Node {
	for p := n.up(); p != nil; p = n.up() {
		n = p
	}
	return n
}

// SettleOrphans gives the orphans in a tree, and what is in them, the raws that
// they are printed with. After that they can have a parent and stay as they are.
func (n *Node) SettleOrphans() {
	n.Walk(func(n *Node) bool {
		if n.orphan {
			(&stringifier{}).settle(n)
		}
		return true
	})
}

// settle asks for the raws in the order in which stringify does.
func (s *stringifier) settle(n *Node) {
	set := func(raw *string, is *bool, own, detect string) {
		if !*is {
			*raw, *is = s.rawStr(n, own, detect), true
		}
	}
	set(&n.Before, &n.BeforeSet, "before", "")
	switch {
	case n.Type == CommentNode && n.NoRaws:
		n.Text = s.rawStr(n, "left", "commentLeft") + n.Text + s.rawStr(n, "right", "commentRight")
		n.NoRaws = false
	case n.Type == DeclNode:
		set(&n.Between, &n.BetweenSet, "between", "colon")
	case hasNodes(n):
		set(&n.Open, &n.OpenSet, "between", "beforeOpen")
		detect := "emptyBody"
		if len(n.Nodes) > 0 {
			detect = ""
			if !n.SemiSet {
				n.Semi, _ = s.raw(n, "semicolon", "").(bool)
				n.SemiSet = true
			}
			for _, c := range n.Nodes {
				s.settle(c)
			}
		}
		set(&n.After, &n.AfterSet, "after", detect)
	}
	n.orphan = false
}

func hasNodes(n *Node) bool {
	return n.Type == RootNode || n.Type == RuleNode || (n.Type == AtRuleNode && n.HasBody)
}

// own returns a node's own raw (ok false = undefined).
func ownRaw(n *Node, own string) (any, bool) {
	switch own {
	case "before":
		return n.Before, n.BeforeSet
	case "after":
		return n.After, n.AfterSet
	case "between":
		if n.Type == DeclNode {
			return n.Between, n.BetweenSet
		}
		return n.Open, n.OpenSet
	case "semicolon":
		return n.Semi, n.SemiSet
	case "left", "right":
		if n.Type == CommentNode && !n.NoRaws {
			return "", true // parsed comments keep their spacing inside Text
		}
	}
	return nil, false
}

// raw is Stringifier#raw.
func (s *stringifier) raw(n *Node, own, detect string) any {
	if detect == "" {
		detect = own
	}
	if own != "" {
		if v, ok := ownRaw(n, own); ok {
			return v
		}
	}
	parent := n.up()
	if detect == "before" {
		if parent == nil || (parent.Type == RootNode && parent.first() == n && (!s.proxied || parent.hasProxy(0))) {
			return ""
		}
	}
	if parent == nil {
		return defaultRaw[detect]
	}
	root := n.top()
	if root.cache == nil {
		root.cache = map[string]any{}
	}
	if v, ok := root.cache[detect]; ok {
		return v
	}
	if detect == "before" || detect == "after" {
		return s.beforeAfter(n, detect)
	}
	var value any
	switch detect {
	case "beforeClose":
		value = rawBeforeClose(root)
	case "beforeComment":
		value = s.rawBeforeComment(root, n)
	case "beforeDecl":
		value = s.rawBeforeDecl(root, n)
	case "beforeOpen":
		value = rawBeforeOpen(root)
	case "beforeRule":
		value = s.rawBeforeRule(root)
	case "colon":
		value = rawColon(root)
	case "emptyBody":
		value = rawEmptyBody(root)
	case "indent":
		if !s.proxied {
			value = rawIndent(root)
		}
	case "semicolon":
		value = rawSemicolon(root)
	default: // commentLeft / commentRight: the first raws.left / raws.right
		root.Walk(func(i *Node) bool {
			if i.Type == CommentNode && !i.NoRaws {
				l, r := commentSides(i.Text)
				if own == "left" {
					value = l
				} else {
					value = r
				}
				return false
			}
			return true
		})
	}
	if value == nil {
		value = defaultRaw[detect]
	}
	root.cache[detect] = value
	return value
}

func (s *stringifier) rawStr(n *Node, own, detect string) string {
	v, _ := s.raw(n, own, detect).(string)
	return v
}

// commentSides is postcss's parse of a comment's raws.left/right.
func commentSides(t string) (string, string) {
	text := jsTrim(t)
	if text == "" {
		return t, ""
	}
	i := strings.Index(t, text)
	return t[:i], t[i+len(text):]
}

func (s *stringifier) beforeAfter(n *Node, detect string) string {
	var value string
	switch {
	case n.Type == DeclNode:
		value = s.rawStr(n, "", "beforeDecl")
	case n.Type == CommentNode:
		value = s.rawStr(n, "", "beforeComment")
	case detect == "before":
		value = s.rawStr(n, "", "beforeRule")
	default:
		value = s.rawStr(n, "", "beforeClose")
	}
	depth := 0
	for buf := n.up(); buf != nil && buf.Type != RootNode; buf = buf.up() {
		depth++
	}
	if strings.Contains(value, "\n") {
		if indent := s.rawStr(n, "", "indent"); indent != "" {
			value += strings.Repeat(indent, depth)
		}
	}
	return value
}

func lastLineCut(v string) string {
	if strings.Contains(v, "\n") {
		return trailingLine.ReplaceAllString(v, "")
	}
	return v
}

func rawBeforeClose(root *Node) any {
	var value any
	root.Walk(func(i *Node) bool {
		if hasNodes(i) && len(i.Nodes) > 0 && i.AfterSet {
			value = lastLineCut(i.After)
			return false
		}
		return true
	})
	if v, ok := value.(string); ok && v != "" {
		value = stripNonSpace(v)
	}
	return value
}

func (s *stringifier) rawBeforeComment(root, n *Node) any {
	var value any
	root.Walk(func(i *Node) bool {
		if i.Type == CommentNode && i.BeforeSet {
			value = lastLineCut(i.Before)
			return false
		}
		return true
	})
	if value == nil {
		return s.raw(n, "", "beforeDecl")
	}
	if v := value.(string); v != "" {
		value = stripNonSpace(v)
	}
	return value
}

func (s *stringifier) rawBeforeDecl(root, n *Node) any {
	var value any
	root.Walk(func(i *Node) bool {
		if i.Type == DeclNode && i.BeforeSet {
			value = lastLineCut(i.Before)
			return false
		}
		return true
	})
	if value == nil {
		return s.raw(n, "", "beforeRule")
	}
	if v := value.(string); v != "" {
		value = stripNonSpace(v)
	}
	return value
}

func rawBeforeOpen(root *Node) any {
	var value any
	root.Walk(func(i *Node) bool {
		if i.Type != DeclNode {
			if v, ok := ownRaw(i, "between"); ok {
				value = v
				return false
			}
		}
		return true
	})
	return value
}

func (s *stringifier) rawBeforeRule(root *Node) any {
	var value any
	root.Walk(func(i *Node) bool {
		if hasNodes(i) && (s.proxied || i.up() != root || root.first() != i) && i.BeforeSet {
			value = lastLineCut(i.Before)
			return false
		}
		return true
	})
	if v, ok := value.(string); ok && v != "" {
		value = stripNonSpace(v)
	}
	return value
}

func rawColon(root *Node) any {
	var value any
	root.Walk(func(i *Node) bool {
		if i.Type == DeclNode && i.BetweenSet {
			value = strings.Map(func(r rune) rune {
				if r == ':' || (r < 0x10000 && isJSSpace(uint16(r))) {
					return r
				}
				return -1
			}, i.Between)
			return false
		}
		return true
	})
	return value
}

func rawEmptyBody(root *Node) any {
	var value any
	root.Walk(func(i *Node) bool {
		if hasNodes(i) && len(i.Nodes) == 0 && i.AfterSet {
			value = i.After
			return false
		}
		return true
	})
	return value
}

func rawIndent(root *Node) any {
	var value any
	root.Walk(func(i *Node) bool {
		if p := i.up(); p != nil && p != root && p.up() == root && i.BeforeSet {
			parts := strings.Split(i.Before, "\n")
			value = stripNonSpace(parts[len(parts)-1])
			return false
		}
		return true
	})
	return value
}

func rawSemicolon(root *Node) any {
	var value any
	root.Walk(func(i *Node) bool {
		if hasNodes(i) && len(i.Nodes) > 0 && i.last().Type == DeclNode && i.SemiSet {
			value = i.Semi
			return false
		}
		return true
	})
	return value
}

// body is Stringifier#body with pushBody's semicolon rule.
func (s *stringifier) body(n *Node) {
	last := len(n.Nodes) - 1
	for last > 0 && n.Nodes[last].Type == CommentNode {
		last--
	}
	semicolon, _ := s.raw(n, "semicolon", "").(bool)
	proxied := s.proxied
	for i, c := range n.Nodes {
		s.proxied = proxied || n.hasProxy(i)
		semi := last != i || semicolon
		if !semi && i < len(n.Nodes)-1 {
			semi = c.Type == AtRuleNode && !c.HasBody && !s.postcss.before(5, 21) ||
				c.Type == DeclNode && strings.HasPrefix(c.Prop, "--") && !s.postcss.before(5, 22)
		}
		if before := s.rawStr(c, "before", ""); before != "" {
			s.b.WriteString(escapeHTMLInCSS(before))
		}
		s.stringify(c, semi)
	}
	s.proxied = proxied
}

func (s *stringifier) atruleStart(n *Node) string {
	name := "@" + n.Name
	params := ""
	if n.Params != "" {
		params = n.source(n.Params)
	}
	var afterName string
	if !n.AfterNameSet {
		if params != "" {
			afterName = " "
		}
	} else if n.AfterName == "" && params != "" && !atNameEndRe.MatchString(params[:1]) && !s.postcss.before(5, 20) {
		afterName = " "
	} else {
		afterName = n.AfterName
	}
	return name + afterName + params
}

func (s *stringifier) block(n *Node, start string) {
	between := s.rawStr(n, "between", "beforeOpen")
	s.b.WriteString(escapeHTMLInCSS(start+between) + "{")
	var after string
	if len(n.Nodes) > 0 {
		s.body(n)
		after = s.rawStr(n, "after", "")
	} else {
		after = s.rawStr(n, "after", "emptyBody")
	}
	if after != "" {
		s.b.WriteString(escapeHTMLInCSS(after))
	}
	s.b.WriteByte('}')
}

func (s *stringifier) stringify(n *Node, semicolon bool) {
	if s.starts != nil {
		s.starts[s.b.Len()] = n
	}
	switch n.Type {
	case RootNode: // in another one, as a plugin adds a stylesheet that it parsed
		s.body(n)
		if n.AfterSet {
			s.b.WriteString(escapeHTMLInCSS(n.After))
		}
	case CommentNode:
		text := n.Text
		if n.NoRaws {
			text = s.rawStr(n, "left", "commentLeft") + n.Text + s.rawStr(n, "right", "commentRight")
		}
		s.b.WriteString(escapeHTMLInCSS("/*" + text + "*/"))
	case DeclNode:
		str := n.Prop + s.rawStr(n, "between", "colon") + n.source(n.Value)
		if n.Important {
			if n.ImportantRawSet && n.ImportantRaw != "" {
				str += n.ImportantRaw
			} else {
				str += " !important"
			}
		}
		if semicolon {
			str += ";"
		}
		s.b.WriteString(escapeHTMLInCSS(str))
	case RuleNode:
		s.block(n, n.source(n.Selector))
		if n.OwnSemicolon != "" {
			s.b.WriteString(escapeHTMLInCSS(n.OwnSemicolon))
		}
	case AtRuleNode:
		start := s.atruleStart(n)
		if n.HasBody {
			s.block(n, start)
			return
		}
		end := ""
		if n.OpenSet {
			end = n.Open
		}
		if semicolon {
			end += ";"
		}
		s.b.WriteString(escapeHTMLInCSS(start + end))
	}
}
