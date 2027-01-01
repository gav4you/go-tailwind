package tailwind

// Port of postcss 8.5.35 (MIT) lib/tokenize.js and lib/parser.js, and of what they did
// in other ways before.

import (
	"cmp"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ParseCSS parses plain CSS into a root node, keeping the raws Tailwind's
// output depends on. It panics with a [*BuildError] where postcss throws a
// syntax error.
func ParseCSS(src string) *Node { return parseCSSFile(src, "") }

// parseCSSFile is ParseCSS for the stylesheet at path file (postcss's from).
func parseCSSFile(css, file string) *Node { return postcssVersion(0).parse(css, file) }

// parse is parseCSSFile as the version of postcss does it.
func (v postcssVersion) parse(css, file string) *Node {
	root := &Node{Type: RootNode}
	// postcss Input: a leading U+FEFF/U+FFFE is dropped and remembered;
	// the Stringifier puts U+FEFF back.
	for _, bom := range []string{"\ufeff", "\ufffe"} {
		if strings.HasPrefix(css, bom) {
			css, root.HasBOM = css[len(bom):], true
			break
		}
	}
	src := &cssSource{file: file, css: css, postcss: v}
	root.src = src
	p := &cssParser{t: cssTokenizer{src: src, css: css, badParen: -1}, current: root}
	p.parse()
	return root
}

// cssSource is the stylesheet a node was parsed from (postcss's Input).
type cssSource struct {
	file    string // absolute path, "" when unknown
	css     string
	input   bool // it is the input of the build, and not a file that it imports
	postcss postcssVersion
}

// name is the file as postcss's messages print it.
func (s *cssSource) name() string {
	return cmp.Or(s.file, "<css input>")
}

// at is the "file:line:column" of an offset, as postcss's messages print it.
func (s *cssSource) at(pos int) string {
	before := s.css[:pos]
	line := strings.LastIndexByte(before, '\n') + 1
	column := len(utf16Encode(before[line:])) + 1
	return fmt.Sprintf("%s:%d:%d", s.name(), strings.Count(before, "\n")+1, column)
}

// where is the "file:line:column" of the node, or else of the one whose place it
// takes.
func (n *Node) where() string {
	if n.src == nil && n.from != nil {
		n = n.from
	}
	if n.src == nil {
		return "<css input>"
	}
	return n.src.at(n.pos)
}

// fail stops with an error at the node, as postcss's node.error() does.
func (n *Node) fail(format string, a ...any) {
	reason := fmt.Sprintf(format, a...)
	panic(&BuildError{Msg: n.where() + ": " + reason, reason: reason, at: n})
}

// SourceOffset is the byte in the input stylesheet where the text begins that n
// comes from, or -1 if it comes from no place there. As in Tailwind's source maps, a
// rule that takes the place of a @tailwind or @apply rule comes from that rule, and
// one from a @layer comes from there.
func (n *Node) SourceOffset() int {
	if n.comesFromRoot() {
		return -1
	}
	if n.from != nil {
		n = n.from
	}
	if n.src == nil || !n.src.input {
		return -1
	}
	if n.Type == DeclNode && strings.IndexByte("*_", n.src.css[n.pos]) >= 0 {
		return n.pos + 1 // PostCSS counts it to the space in front
	}
	return n.pos
}

// comesFromRoot is for the rules of variants without `@tailwind variants`. They come
// from the stylesheet as a whole.
func (n *Node) comesFromRoot() bool { return n.from != nil && n.from.Type == RootNode }

// comeFrom notes that n and what is in it take the place of o.
func (n *Node) comeFrom(o *Node) {
	if o.from != nil {
		o = o.from
	}
	n.from = o
	for _, c := range n.Nodes {
		c.comeFrom(o)
	}
}

// takePlace is comeFrom for a copy of a generated node. What comes from a @layer
// for classes keeps its own place, also in a variant's rule (cloneNodes.js).
func (n *Node) takePlace(o *Node) {
	if n.tw != nil && n.tw.PreserveSource && n.src != nil {
		return
	}
	n.from = o
	for _, c := range n.Nodes {
		c.takePlace(o)
	}
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

// ---- lib/tokenize.js ----

// cssToken is a token. Its kind is 's' (space), 'w' (word), '"' (string),
// '/' (comment), '@' (at-word), 'b' (brackets: a "(...)" without quotes,
// parentheses, slashes or line breaks in it) or a control character itself.
type cssToken struct {
	kind byte
	text string
	pos  int
}

func (t cssToken) blank() bool { return t.kind == 's' || t.kind == '/' }

type cssTokenizer struct {
	src      *cssSource
	css      string
	pos      int
	returned []cssToken
	urls     []bool // before 8.5.33, for each word since the last "(" took one: is it url
	badParen int    // no "(" before this offset starts brackets
}

const (
	atWordEnd = "\t\n\f\r \"#'()/;[\\]{}"
	wordEnd   = "\t\n\f\r !\"#'():;@[\\]{}"
)

func (t *cssTokenizer) eof() bool { return len(t.returned) == 0 && t.pos >= len(t.css) }

func (t *cssTokenizer) back(tok cssToken) { t.returned = append(t.returned, tok) }

func (t *cssTokenizer) unclosed(what string) {
	fail("%s: Unclosed %s", t.src.at(t.pos), what)
}

// closing returns the offset after the next c that is not escaped.
func (t *cssTokenizer) closing(c byte, what string) int {
	for next := t.pos; ; {
		i := strings.IndexByte(t.css[next+1:], c)
		if i < 0 {
			t.unclosed(what)
		}
		next += 1 + i
		escaped := false
		for e := next; t.css[e-1] == '\\'; e-- {
			escaped = !escaped
		}
		if !escaped {
			return next + 1
		}
	}
}

// isURL reports whether the "(" at hand is the one of a url() without quotes, in which
// anything can stand up to the ")".
func (t *cssTokenizer) isURL() bool {
	before, after := t.css[:t.pos], t.css[t.pos+1:]
	if t.src.postcss.before(5, 33) {
		// The last word that no other "(" took is what counts, wherever it is.
		n := len(t.urls)
		if n == 0 {
			return false
		}
		url := t.urls[n-1]
		t.urls = t.urls[:n-1]
		return url && (after == "" || strings.IndexByte("'\" \n\t\f\r", after[0]) < 0)
	}
	name := len(before) - len("url")
	if name < 0 || !strings.EqualFold(before[name:], "url") || name > 0 && strings.IndexByte("\t\n\f\r \"'(),/:;[]{}", before[name-1]) < 0 {
		return false
	}
	after = strings.TrimLeft(after, "\t\n\f\r ")
	return after == "" || after[0] != '"' && after[0] != '\''
}

func (t *cssTokenizer) next() cssToken {
	if n := len(t.returned); n > 0 {
		tok := t.returned[n-1]
		t.returned = t.returned[:n-1]
		return tok
	}
	css, pos := t.css, t.pos
	kind, end := css[pos], pos+1
	switch kind {
	case ' ', '\n', '\t', '\r', '\f':
		kind = 's'
		for end < len(css) && isSpace(css[end]) {
			end++
		}
	case '[', ']', '{', '}', ':', ';', ')':
	case '(':
		if t.isURL() {
			kind, end = 'b', t.closing(')', "bracket")
		} else if pos > t.badParen {
			i := strings.IndexByte(css[end:], ')')
			switch {
			case i < 0:
				t.badParen = len(css)
			case strings.ContainsAny(css[end:end+i], "\r\n\"'(/\\"):
				t.badParen = end + i
			default:
				kind, end = 'b', end+i+1
			}
		}
	case '"', '\'':
		kind, end = '"', t.closing(kind, "string")
	case '@':
		for end < len(css) && strings.IndexByte(atWordEnd, css[end]) < 0 {
			end++
		}
	case '\\':
		kind = 'w'
		escape := true
		for end < len(css) && css[end] == '\\' {
			end++
			escape = !escape
		}
		if escape && end < len(css) && css[end] != '/' && !isSpace(css[end]) {
			_, size := utf8.DecodeRuneInString(css[end:])
			end += size
			if isHexByte(css[end-1]) {
				for end < len(css) && isHexByte(css[end]) {
					end++
				}
				switch isOld := t.src.postcss.before(5, 35); {
				case strings.HasPrefix(css[end:], "\r\n") && !isOld:
					end += 2
				case end < len(css) && isSpace(css[end]) && (css[end] == ' ' || !isOld):
					end++
				}
			}
		}
	default:
		if strings.HasPrefix(css[pos:], "/*") {
			i := strings.Index(css[pos+2:], "*/")
			if i < 0 {
				t.unclosed("comment")
			}
			end = pos + i + 4
			break
		}
		kind = 'w'
		for end < len(css) && strings.IndexByte(wordEnd, css[end]) < 0 && !strings.HasPrefix(css[end:], "/*") {
			end++
		}
		if t.src.postcss.before(5, 33) {
			t.urls = append(t.urls, css[pos:end] == "url")
		}
	}
	t.pos = end
	return cssToken{kind, css[pos:end], pos}
}

// ---- lib/parser.js ----

// maxBlocks is how many blocks can be in each other. The Tailwind CLI gives up
// between 2,000 and 3,000. It indents them, so what it writes grows with the square
// of their number.
const maxBlocks = 5_000

type cssParser struct {
	t         cssTokenizer
	current   *Node
	depth     int // the number of blocks around the next token
	spaces    string
	semicolon bool
	tokens    []cssToken // reused by other
}

func (p *cssParser) fail(pos int, format string, a ...any) {
	fail("%s: %s", p.t.src.at(pos), fmt.Sprintf(format, a...))
}

func (p *cssParser) unknownWord(tok cssToken) { p.fail(tok.pos, "Unknown word %s", tok.text) }

func (p *cssParser) parse() {
	for !p.t.eof() {
		switch tok := p.t.next(); tok.kind {
		case 's':
			p.spaces += tok.text
		case ';':
			p.freeSemicolon(tok)
		case '}':
			p.end(tok)
		case '/':
			p.init(&Node{Type: CommentNode, Text: tok.text[2 : len(tok.text)-2]}, tok)
		case '@':
			p.atRule(tok)
		case '{':
			n := &Node{Type: RuleNode, OpenSet: true}
			p.init(n, tok)
			p.open(n)
		default:
			p.other(tok)
		}
	}
	if p.current.Parent != nil {
		p.fail(p.current.pos, "Unclosed block")
	}
	p.close()
}

// init adds the node that starts with tok.
func (p *cssParser) init(n *Node, tok cssToken) {
	n.src, n.pos = p.t.src, tok.pos
	n.Before, n.BeforeSet = p.spaces, true
	p.spaces = ""
	n.Parent = p.current
	p.current.Nodes = append(p.current.Nodes, n)
	if n.Type != CommentNode {
		p.semicolon = false
	}
}

// open goes into the block of n.
func (p *cssParser) open(n *Node) {
	if p.depth++; p.depth > maxBlocks {
		p.fail(n.pos, "Too many nested blocks")
	}
	p.current = n
}

// close sets the raws at the end of the current block.
func (p *cssParser) close() {
	if len(p.current.Nodes) > 0 {
		p.current.Semi, p.current.SemiSet = p.semicolon, true
	}
	p.semicolon = false
	p.current.After, p.current.AfterSet = p.current.After+p.spaces, true
	p.spaces = ""
}

func (p *cssParser) end(tok cssToken) {
	p.close()
	if p.current.Parent == nil {
		p.fail(tok.pos, "Unexpected }")
	}
	p.current = p.current.Parent
	p.depth--
}

func (p *cssParser) freeSemicolon(tok cssToken) {
	p.spaces += tok.text
	if prev := p.current.last(); prev != nil && prev.Type == RuleNode && prev.OwnSemicolon == "" {
		prev.OwnSemicolon = p.spaces
		p.spaces = ""
	}
}

// closingBracket is the token that closes an opening one.
var closingBracket = map[byte]byte{'(': ')', '[': ']', '{': '}'}

func (p *cssParser) atRule(tok cssToken) {
	n := &Node{Type: AtRuleNode, Name: tok.text[1:], OpenSet: true, AfterNameSet: true}
	if n.Name == "" {
		p.fail(tok.pos, "At-rule without name")
	}
	p.init(n, tok)
	var params []cssToken
	var brackets []byte
	last := false
loop:
	for !p.t.eof() {
		tok = p.t.next()
		k := tok.kind
		if k == '(' || k == '[' || (k == '{' && len(brackets) > 0) {
			brackets = append(brackets, closingBracket[k])
		} else if b := len(brackets); b > 0 && k == brackets[b-1] {
			brackets = brackets[:b-1]
		}
		if len(brackets) == 0 {
			switch k {
			case ';':
				p.semicolon = true
				break loop
			case '{':
				n.HasBody = true
				break loop
			case '}':
				p.end(tok)
				break loop
			}
		}
		params = append(params, tok)
		last = p.t.eof()
	}
	params, n.Open = cutBlankEnd(params)
	if len(params) > 0 {
		start := 0
		for params[start].blank() {
			start++
		}
		n.AfterName = tokensText(params[:start])
		n.Params = p.raw(n, params[start:], false)
		if last {
			p.spaces, n.Open = n.Open, ""
		}
	}
	if n.HasBody {
		p.open(n)
	}
}

func (p *cssParser) other(tok cssToken) {
	custom := strings.HasPrefix(tok.text, "--")
	end, colon := false, false
	var bracket cssToken
	var brackets []byte
	tokens := p.tokens[:0]
	defer func() { p.tokens = tokens }()
loop:
	for {
		tokens = append(tokens, tok)
		k := tok.kind
		if k == '(' || k == '[' || (k == '{' && custom && colon) {
			if len(brackets) == 0 {
				bracket = tok
			}
			brackets = append(brackets, closingBracket[k])
		} else if b := len(brackets); b > 0 {
			if k == brackets[b-1] {
				brackets = brackets[:b-1]
			}
		} else {
			switch k {
			case ';':
				if colon {
					p.decl(tokens, custom)
					return
				}
				break loop
			case '{':
				p.rule(tokens)
				return
			case '}':
				p.t.back(tok)
				tokens = tokens[:len(tokens)-1]
				end = true
				break loop
			case ':':
				colon = true
			}
		}
		if p.t.eof() {
			break
		}
		tok = p.t.next()
	}
	end = end || p.t.eof()
	if len(brackets) > 0 {
		p.fail(bracket.pos, "Unclosed bracket")
	}
	if !end || !colon {
		p.unknownWord(tokens[0])
	}
	if !custom {
		for tokens[len(tokens)-1].blank() {
			p.t.back(tokens[len(tokens)-1])
			tokens = tokens[:len(tokens)-1]
		}
	}
	p.decl(tokens, custom)
}

func (p *cssParser) rule(tokens []cssToken) {
	n := &Node{Type: RuleNode, OpenSet: true}
	p.init(n, tokens[0])
	tokens, n.Open = cutBlankEnd(tokens[:len(tokens)-1])
	n.Selector = p.raw(n, tokens, false)
	p.open(n)
}

func (p *cssParser) decl(tokens []cssToken, custom bool) {
	n := &Node{Type: DeclNode}
	p.init(n, tokens[0])
	if last := len(tokens) - 1; tokens[last].kind == ';' {
		p.semicolon = true
		tokens = tokens[:last]
	}

	start := 0
	for ; tokens[start].kind != 'w'; start++ {
		if start == len(tokens)-1 {
			p.unknownWord(tokens[start])
		}
	}
	n.Before += tokensText(tokens[:start])
	n.pos = tokens[start].pos
	tokens = tokens[start:]

	i := 0
	for i < len(tokens) && tokens[i].kind != ':' && !tokens[i].blank() {
		i++
	}
	n.Prop = tokensText(tokens[:i])
	between := i
	for i < len(tokens) {
		tok := tokens[i]
		i++
		if tok.kind == ':' {
			break
		}
		if tok.kind == 'w' && strings.ContainsFunc(tok.text, func(r rune) bool { return r < 0x80 && isJSWord(uint16(r)) }) {
			p.unknownWord(tok)
		}
	}
	n.Between, n.BetweenSet = tokensText(tokens[between:i]), true
	if n.Prop[0] == '_' || n.Prop[0] == '*' {
		n.Before += n.Prop[:1]
		n.Prop = n.Prop[1:]
	}

	value := tokens[i:] // with the spaces before it
	i = 0
	for i < len(value) && value[i].blank() {
		i++
	}
	spaces := i
	tokens = value[spaces:]
	for i := len(tokens) - 1; i >= 0; i-- {
		tok := tokens[i]
		if strings.EqualFold(tok.text, "!important") {
			if tokens = p.important(n, tokens, i); n.ImportantRaw == " !important" {
				n.ImportantRaw, n.ImportantRawSet = "", false
			}
			break
		}
		if strings.EqualFold(tok.text, "important") && !p.t.src.postcss.before(5, 35) {
			bang := i - 1
			for bang >= 0 && tokens[bang].blank() {
				bang--
			}
			if bang >= 0 && tokens[bang].text == "!" {
				tokens = p.important(n, tokens, bang)
			}
			break
		} else if strings.EqualFold(tok.text, "important") {
			rest, raw := tokens, ""
			for j := i; j > 0; j-- {
				if strings.HasPrefix(jsTrim(raw), "!") && rest[j].kind != 's' {
					break
				}
				raw = rest[len(rest)-1].text + raw
				rest = rest[:len(rest)-1]
			}
			if strings.HasPrefix(jsTrim(raw), "!") {
				n.Important = true
				n.ImportantRaw, n.ImportantRawSet = raw, true
				tokens = rest
			}
		}
		if !tok.blank() {
			break
		}
	}

	value = value[:spaces+len(tokens)]
	for _, tok := range tokens {
		if !tok.blank() {
			n.Between += tokensText(value[:spaces])
			value = tokens
			break
		}
	}
	n.Value = p.raw(n, value, custom)
	if !custom && strings.Contains(n.Value, ":") {
		p.checkMissedSemicolon(tokens)
	}
}

// important makes n important. It takes the words for that, which begin at i, and the
// spaces before them off the end of tokens.
func (p *cssParser) important(n *Node, tokens []cssToken, i int) []cssToken {
	for i > 0 && tokens[i-1].kind == 's' {
		i--
	}
	n.Important = true
	n.ImportantRaw, n.ImportantRawSet = tokensText(tokens[i:]), true
	return tokens[:i]
}

func (p *cssParser) checkMissedSemicolon(tokens []cssToken) {
	depth, colon := 0, -1
	var prev *cssToken
	for i := range tokens {
		tok := &tokens[i]
		switch tok.kind {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth == 0 && tok.kind == ':' {
			if prev == nil {
				p.fail(tok.pos, "Double colon")
			}
			if prev.kind == 'w' && prev.text == "progid" {
				continue
			}
			colon = i
			break
		}
		prev = tok
	}
	if colon < 0 {
		return
	}
	var tok cssToken
	for j, found := colon-1, 0; j >= 0 && found < 2; j-- {
		tok = tokens[j]
		if tok.kind != 's' {
			found++
		}
	}
	if tok.kind == 'w' {
		tok.pos += len(tok.text)
	}
	p.fail(tok.pos, "Missed semicolon")
}

// raw returns the text of a selector, params or value without its comments,
// and keeps the source text in the node when that is different.
func (p *cssParser) raw(n *Node, tokens []cssToken, custom bool) string {
	clean := true
	var value []byte
	for i, tok := range tokens {
		last := i == len(tokens)-1
		if tok.kind == 's' && last && !custom {
			clean = false
			continue
		}
		if tok.kind == '/' && (i == 0 || tokens[i-1].kind == 's' || last || tokens[i+1].kind == 's' ||
			(len(value) > 0 && value[len(value)-1] == ',')) {
			clean = false
			continue
		}
		value = append(value, tok.text...)
	}
	if !clean {
		n.RawText, n.RawOf = tokensText(tokens), string(value)
	}
	return string(value)
}

// tokensText is the source text of consecutive tokens.
func tokensText(tokens []cssToken) string {
	var b strings.Builder
	for _, tok := range tokens {
		b.WriteString(tok.text)
	}
	return b.String()
}

// cutBlankEnd takes the spaces and comments off the end of tokens.
func cutBlankEnd(tokens []cssToken) ([]cssToken, string) {
	i := len(tokens)
	for i > 0 && tokens[i-1].blank() {
		i--
	}
	return tokens[:i], tokensText(tokens[i:])
}
