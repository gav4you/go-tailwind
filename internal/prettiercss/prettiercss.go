// Package prettiercss formats CSS as Prettier 3.9.6 does, 80 characters wide and with
// single quotes. Tailwind's upgrade tool does that with the CSS that it writes itself.
//
// It is a port of src/language-css and src/document of Prettier, and of the parsers that
// Prettier uses: postcss-values-parser 2.0.1, postcss-selector-parser 2.2.3 and
// postcss-media-query-parser 0.2.3. What only SCSS, Less, CSS in other files and front
// matter need is not here.
package prettiercss

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
)

// Format is prettier.format(css, { parser: 'css', singleQuote: true }). It returns an
// error where Prettier does.
//
// In two cases it does better. Prettier breaks some comments in values, as in
// "@import /* a */;", which it makes "@import  /* a *;". And it never comes back from some
// wrong selectors, which stay as they are here.
func Format(css string) (string, error) { return format(css, false) }

// Exact is Format, but it breaks the comments that Prettier breaks, so that both can be
// compared.
func Exact(css string) (string, error) { return format(css, true) }

func format(css string, exact bool) (formatted string, err error) {
	css, hasBOM := strings.CutPrefix(css, "\ufeff")
	css = strings.ReplaceAll(strings.ReplaceAll(css, "\r\n", "\n"), "\r", "\n")
	if trim(css) == "" {
		return "", nil
	}
	if strings.HasPrefix(css, "---") || strings.HasPrefix(css, "+++") {
		return "", errors.New("front matter is not supported")
	}
	defer func() {
		switch e := recover().(type) {
		case nil:
		case *tailwind.BuildError:
			formatted, err = "", e
		case syntaxError:
			formatted, err = "", errors.New(string(e))
		case printError:
			formatted, err = "", errors.New(string(e))
		default:
			panic(e)
		}
	}()
	p := &printer{css: css, exact: exact}
	root := tailwind.ParseCSS(css)
	d := list{p.printNodes(root.Nodes, place{})}
	if after := trim(root.After); after != "" {
		if after = trim(strings.TrimPrefix(after, ";")); after != "" {
			d = append(d, " "+after)
		}
	}
	if len(root.Nodes) > 0 {
		d = append(d, hardline)
	}
	formatted = printDoc(d)
	if hasBOM {
		formatted = "\ufeff" + formatted
	}
	return formatted, nil
}

// syntaxError is what Prettier finds when it reads a stylesheet, and printError what it
// finds when it writes it.
type syntaxError string
type printError string

// printer prints the nodes of a stylesheet. Port of parser-postcss.js and of the parts of
// printer-postcss.js that are for them.
type printer struct {
	css     string
	exact   bool // with the mistakes of Prettier
	ignored bool // the node is behind "prettier-ignore", so it is only read
}

// place is what a node is in.
type place struct {
	atRule         *tailwind.Node // the nearest at-rule
	customSelector string         // its name, if it is @custom-selector
	prop           string         // the name of the nearest declaration
	isExport       bool           // in ":import" or ":export" of CSS modules
}

func (at place) inAtRule(names ...string) bool {
	return at.atRule != nil && slices.Contains(names, strings.ToLower(at.atRule.Name))
}

func span(n *tailwind.Node) (start, end int) {
	_, start, end = n.Source()
	if end == 0 && n.Type == tailwind.AtRuleNode {
		end = start + 1 + len(n.Name) + len(n.AfterName) + len(paramsOf(n))
	}
	if n.OwnSemicolon != "" {
		end += len(n.OwnSemicolon) - 1 // so did PostCSS until 8.5.26
	}
	return start, end
}

func isIgnore(n *tailwind.Node) bool {
	return n.Type == tailwind.CommentNode && trim(n.Text) == "prettier-ignore"
}

// printNodes is printSequence.
func (p *printer) printNodes(nodes []*tailwind.Node, at place) list {
	var parts list
	for i, n := range nodes {
		start, end := span(n)
		end = min(end, len(p.css))
		if i > 0 && isIgnore(nodes[i-1]) {
			before := p.ignored
			p.ignored = true
			p.printNode(n, at) // for the errors
			p.ignored = before
			parts = append(parts, p.css[start:end])
		} else {
			parts = append(parts, p.printNode(n, at))
		}
		if i == len(nodes)-1 {
			break
		}
		next := nodes[i+1]
		nextStart, _ := span(next)
		if next.Type == tailwind.CommentNode && !hasNewlineBefore(p.css, nextStart) ||
			next.Type == tailwind.AtRuleNode && next.Name == "else" && n.Type != tailwind.CommentNode {
			parts = append(parts, " ")
			continue
		}
		parts = append(parts, hardline)
		if isNextLineEmpty(p.css, end) {
			parts = append(parts, hardline)
		}
	}
	return parts
}

// raw is the text of a selector, value or parameters with the comments in it.
func raw(n *tailwind.Node, text string) string { return cmp.Or(n.RawText, text) }

// paramsOf is all that is between the name and the block, trimmed.
func paramsOf(n *tailwind.Node) string {
	params := raw(n, n.Params)
	if trim(n.AfterName) != "" {
		params = n.AfterName + params
	}
	if trim(n.Open) != "" {
		params += n.Open
	}
	return trim(params)
}

func (p *printer) printNode(n *tailwind.Node, at place) doc {
	switch n.Type {
	case tailwind.CommentNode:
		start, end := span(n)
		return p.css[start:end]
	case tailwind.RuleNode:
		return p.printRule(n, at)
	case tailwind.DeclNode:
		return p.printDecl(n, at)
	default:
		return p.printAtRule(n, at)
	}
}

func (p *printer) printRule(n *tailwind.Node, at place) doc {
	text := raw(n, n.Selector)
	if trim(n.Open) != "" {
		text += n.Open
	}
	if trim(text) == "" && !p.ignored {
		panic(printError("a rule without a selector"))
	}
	var head doc
	space := doc(" ")
	if s := parseSelector(text); s.kind == unknownSelector {
		head = trim(text)
		if lastLineHasInlineComment(s.text) {
			space = line
		}
	} else {
		head = p.printSelector(s, at)
	}
	at.isExport = at.isExport || strings.HasPrefix(text, ":import") || strings.HasPrefix(text, ":export")
	return list{head, space, p.printBlock(n.Nodes, at, hardline)}
}

func (p *printer) printBlock(nodes []*tailwind.Node, at place, line doc) doc {
	d := list{"{"}
	if len(nodes) > 0 {
		d = append(d, indent(list{line, p.printNodes(nodes, at)}))
	}
	return append(d, line, "}")
}

var (
	defaultRe     = lazyregexp.New(`([\s\v\x{feff}\pZ]*)(!default)[^\n\r\x{2028}\x{2029}]*$`)
	globalRe      = lazyregexp.New(`([\s\v\x{feff}\pZ]*)(!global)[^\n\r\x{2028}\x{2029}]*$`)
	importantRe   = lazyregexp.New(`(?i)[\s\v\x{feff}\pZ]*![\s\v\x{feff}\pZ]*important`)
	onlySpacesRe  = lazyregexp.New(`^ *$`)
	emptyParensRe = lazyregexp.New(`^\([\s\v\x{feff}\pZ]*\)$`)
	customNameRe  = lazyregexp.New(`:--[^\s\v\x{feff}\pZ]+[\s\v\x{feff}\pZ]+`)
	afterNameRe   = lazyregexp.New(`^[\s\v\x{feff}\pZ]*:?[\s\v\x{feff}\pZ]*`)
	importLikeRe  = lazyregexp.New(`^([^"'\s\v\x{feff}\pZ(]+)([\s\v\x{feff}\pZ]+)\(`)
	restRe        = lazyregexp.New(`(\$[^\s\v\x{feff}\pZ]+?)([\s\v\x{feff}\pZ]+)?\.{3}`)
	atRootRe      = lazyregexp.New(`^\([\s\v\x{feff}\pZ]*(?:without|with)[\s\v\x{feff}\pZ]*:(?s:.+)\)$`)
)

func replaceFirst(re *lazyregexp.Regexp, s, text string) string {
	if m := re.FindStringIndex(s); m != nil {
		return s[:m[0]] + text + s[m[1]:]
	}
	return s
}

func (p *printer) printDecl(n *tailwind.Node, at place) doc {
	start, end := span(n)
	at.prop = n.Prop
	between := trim(n.Between)
	prop := n.Prop
	if !at.isExport {
		prop = lower(prop)
	}

	text := raw(n, n.Value)
	flags := ""
	var value doc
	breaks := false
	switch {
	case strings.HasPrefix(n.Prop, "--") && strings.HasPrefix(n.Value, "{"):
		value = p.printBlockValue(n, at, start, end)
	case trim(text) == "":
		value = n.Value
	default:
		flag := func(re *lazyregexp.Regexp, name string) {
			m := re.FindStringIndex(text)
			if m == nil {
				return
			}
			cut := text[m[0]:]
			text = text[:m[0]]
			if trim(cut) == name {
				flags += " " + name
			} else {
				flags += replaceFirst(lazyregexp.New(`(?i)[\s\v\x{feff}\pZ]*`+name), cut, " "+name)
			}
		}
		flag(defaultRe, "!default")
		flag(globalRe, "!global")
		if strings.HasPrefix(text, "progid:") {
			value = n.Value
			break
		}
		v := &valuePrinter{in: p, at: at, offset: start + len(n.Prop) + len(n.Between), css: text, isDecl: true}
		if !strings.HasPrefix(p.css[start:], n.Prop) { // the first character of "*zoom" is in n.Before
			v.offset++
			v.shift = 1
		}
		value, breaks = v.printRoot()
		if strings.ToLower(n.Prop) == "composes" {
			value = removeLines(value)
		}
	}
	space := doc(" ")
	if s, ok := value.(string); ok && onlySpacesRe.MatchString(s) {
		space = ""
	}
	if between != ":" && lastLineHasInlineComment(between) && !breaks {
		value = indent(list{hardline, dedent(value)})
	}
	comment := ""
	if strings.HasPrefix(between, "//") {
		comment = " "
	}
	important := ""
	if n.ImportantRaw != "" {
		important = replaceFirst(importantRe, n.ImportantRaw, " !important")
	} else if n.Important {
		important = " !important"
	}
	before := strings.Map(func(r rune) rune {
		if r == ';' || trim(string(r)) == "" {
			return -1
		}
		return r
	}, n.Before)
	return list{before, prop, comment, between, space, value, important, flags, ";"}
}

// printBlockValue prints a custom property with a block for its value, as in "--x: {a: b}".
func (p *printer) printBlockValue(n *tailwind.Node, at place, start, end int) doc {
	if strings.HasSuffix(trimRight(n.Value), "}") {
		if d := p.printAsRule(n, at, start, end); d != nil {
			return d
		}
	}
	if n.RawText == "" {
		panic(syntaxError(fmt.Sprintf("the value of %s has a block in it, and more", n.Prop)))
	}
	return n.RawText
}

// printAsRule reads a custom property as a rule, at the place where it is. It returns nil if
// it isn't one.
func (p *printer) printAsRule(n *tailwind.Node, at place, start, end int) (d doc) {
	defer func() {
		switch e := recover().(type) {
		case nil, *tailwind.BuildError, syntaxError:
		default:
			panic(e)
		}
	}()
	var css strings.Builder
	for i := range start {
		if p.css[i] == '\n' {
			css.WriteByte('\n')
		} else {
			css.WriteByte(' ')
		}
	}
	css.WriteString(strings.Repeat("a", len(n.Prop)) + p.css[start+len(n.Prop):end])
	root := tailwind.ParseCSS(css.String())
	if len(root.Nodes) != 1 || root.Nodes[0].Type != tailwind.RuleNode {
		return nil
	}
	return p.printBlock(root.Nodes[0].Nodes, at, hardline)
}

// printRoot prints the whole value. It says whether each part of it has a line of its own.
func (p *valuePrinter) printRoot() (doc, bool) {
	root, err := parseValue(p.css)
	if err == errValue {
		return p.css, false
	} else if err != nil {
		panic(syntaxError(err.Error()))
	}
	return p.print(root, nil), p.breaksList(root.group)
}

func (p *printer) printAtRule(n *tailwind.Node, at place) doc {
	start, _ := span(n)
	inner := at
	inner.atRule, inner.customSelector = n, ""

	params := paramsOf(n)
	name := n.Name
	isCall := emptyParensRe.MatchString(params)
	if !isCall && !strings.HasSuffix(name, ":") {
		name = lower(name)
	}
	head := list{"@", name}
	space := doc(" ") // before the block
	isImport := false
	printValue := func(params string) doc {
		behind := n.AfterName + raw(n, n.Params) + n.Open
		space := behind[:len(behind)-len(trimLeft(behind))]
		v := &valuePrinter{in: p, at: inner, css: params, offset: start + 1 + len(n.Name) + len(space)}
		v.shift = utf8.RuneCountInString(space) - len(afterNameRe.FindString(n.AfterName))
		d, _ := v.printRoot()
		if s, ok := d.(string); ok && n.Name == "import" && strings.HasSuffix(s, ";") {
			isImport = true
		}
		return d
	}
	printSelector := func(css string) {
		s := parseSelector(css)
		if s.kind == unknownSelector && lastLineHasInlineComment(s.text) {
			space = line
		}
		head = append(head, indent(list{" ", p.printSelector(s, inner)}))
	}
	low := strings.ToLower(n.Name)
	switch {
	case n.Name == "custom-selector":
		m := customNameRe.FindString(n.Params)
		if m == "" {
			panic(syntaxError("@custom-selector without a selector"))
		}
		inner.customSelector = trim(m)
		printSelector(trim(n.Params[len(inner.customSelector):]))
	case params == "":
		if n.Params != "" {
			head = append(head, " ", n.Params)
		}
		if n.Name == "else" {
			head = append(head, " ")
		}
	case n.Name == "warn" || n.Name == "error":
		if !isCall {
			head = append(head, " ")
		}
		head = append(head, params)
	case n.Name == "extend" || n.Name == "nest" || n.Name == "at-root" && !atRootRe.MatchString(params):
		printSelector(params)
	case low == "import" || low == "use" || low == "forward" || n.Name == "at-root":
		if !isCall {
			head = append(head, " ")
		}
		head = append(head, printValue(params))
	case slices.Contains([]string{"namespace", "supports", "if", "else", "for", "each", "while", "debug", "mixin", "include",
		"function", "return", "define-mixin", "add-mixin"}, n.Name):
		if m := restRe.FindStringSubmatchIndex(params); m != nil {
			spaces := ""
			if m[4] >= 0 {
				spaces = params[m[4]:m[5]]
			}
			params = params[:m[3]] + "..." + spaces + params[m[1]:]
		}
		if !strings.HasPrefix(params, "if") {
			params = importLikeRe.ReplaceAllString(params, "$1($2")
		}
		head = append(head, group(list{" ", printValue(params)}))
	default:
		if !isCall {
			head = append(head, " ")
		}
		if low == "media" || low == "custom-media" {
			if strings.Contains(params, "#{") {
				params = n.Params // without the comments
			} else if queries, err := parseMedia(params); err == nil {
				head = append(head, printMedia(queries))
				break
			}
		}
		if lastLineHasInlineComment(params) {
			space = line
		}
		head = append(head, params)
	}
	if n.HasBody {
		return append(head, space, p.printBlock(n.Nodes, inner, softline))
	}
	if isImport {
		return head
	}
	return append(head, ";")
}
