package tailwind

// Port of postcss-value-parser (MIT, Bogdan Chadkin) parse.js + stringify.js,
// and postcss 8.5.35's list.js (MIT, Andrey Sitnik), also as it was before.
// Tailwind has a copy of the first, in src/value-parser, with one change.

import (
	"strings"
	"unicode/utf8"
)

// maxBrackets is how many brackets can be in each other where they are read as
// a tree. A Go program that runs out of stack ends, whatever it recovers from.
// The Tailwind CLI gives up at some hundred to some thousand brackets, and
// Tailwind's own classes need 13.
const maxBrackets = 1000

// tooManyBrackets stops with an error that has the start of the text.
func tooManyBrackets(text string) {
	end := 150
	for !utf8.RuneStart(text[end]) {
		end--
	}
	fail("Brackets are nested more than %d levels deep, in \"%s…\"", maxBrackets, text[:end])
}

type vpNode struct {
	typ      string // word, string, div, space, comment, function, unicode-range
	value    string
	before   string
	after    string
	quote    string
	unclosed bool
	nodes    []*vpNode
	hasNodes bool
}

func vpParse(input string) []*vpNode {
	return vpParseMath(input, func(function string) bool { return function == "calc" })
}

// vpParseMath is vpParse with other functions that have / and * as operators
// in them. In Tailwind's copy that is each one.
func vpParseMath(input string, isMath func(function string) bool) []*vpNode {
	var tokens []*vpNode
	value := input
	pos := 0
	max := len(value)
	at := func(i int) int {
		if i < 0 || i >= len(value) {
			return -1 // NaN in JS: compares false with everything
		}
		return int(value[i])
	}
	code := at(pos)
	root := &vpNode{}
	stack := []*vpNode{root}
	balanced := 0
	var parent *vpNode
	name, before, after := "", "", ""
	inMath := func() bool { return parent != nil && parent.typ == "function" && isMath(parent.value) }
	for pos < max {
		if code <= 32 && code >= 0 {
			next := pos
			for {
				next++
				code = at(next)
				if !(code <= 32 && code >= 0) {
					break
				}
			}
			token := value[pos:next]
			var prev *vpNode
			if len(tokens) > 0 {
				prev = tokens[len(tokens)-1]
			}
			if code == ')' && balanced > 0 {
				after = token
			} else if prev != nil && prev.typ == "div" {
				prev.after = token
			} else if code == ',' || code == ':' || (code == '/' && at(next+1) != '*' && (parent == nil || (parent.typ == "function" && !inMath()))) {
				before = token
			} else {
				tokens = append(tokens, &vpNode{typ: "space", value: token})
			}
			pos = next
		} else if code == '\'' || code == '"' {
			next := pos
			q := "'"
			if code == '"' {
				q = "\""
			}
			tok := &vpNode{typ: "string", quote: q}
			for {
				escape := false
				i := strings.Index(value[next+1:], q)
				if i >= 0 {
					next = next + 1 + i
					ep := next
					for ep-1 >= 0 && value[ep-1] == '\\' {
						ep--
						escape = !escape
					}
				} else {
					value += q
					next = len(value) - 1
					tok.unclosed = true
				}
				if !escape {
					break
				}
			}
			tok.value = value[pos+1 : next]
			tokens = append(tokens, tok)
			pos = next + 1
			code = at(pos)
		} else if code == '/' && at(pos+1) == '*' {
			next := strings.Index(value[pos:], "*/")
			tok := &vpNode{typ: "comment"}
			if next < 0 {
				tok.unclosed = true
				next = len(value)
			} else {
				next += pos
			}
			tok.value = value[min(pos+2, next):next] // of "/*/" too, which is closed here
			tokens = append(tokens, tok)
			pos = next + 2
			code = at(pos)
		} else if (code == '/' || code == '*') && inMath() {
			tokens = append(tokens, &vpNode{typ: "word", value: value[pos : pos+1]})
			pos++
			code = at(pos)
		} else if code == '/' || code == ',' || code == ':' {
			tokens = append(tokens, &vpNode{typ: "div", value: value[pos : pos+1], before: before})
			before = ""
			pos++
			code = at(pos)
		} else if code == '(' {
			next := pos
			for {
				next++
				code = at(next)
				if !(code <= 32 && code >= 0) {
					break
				}
			}
			openPos := pos
			tok := &vpNode{typ: "function", value: name, before: value[openPos+1 : next]}
			pos = next
			if name == "url" && code != '\'' && code != '"' {
				next--
				for {
					escape := false
					i := strings.Index(value[next+1:], ")")
					if i >= 0 {
						next = next + 1 + i
						ep := next
						for ep-1 >= 0 && value[ep-1] == '\\' {
							ep--
							escape = !escape
						}
					} else {
						value += ")"
						next = len(value) - 1
						tok.unclosed = true
					}
					if !escape {
						break
					}
				}
				ws := next
				for {
					ws--
					code = at(ws)
					if !(code <= 32 && code >= 0) {
						break
					}
				}
				tok.hasNodes = true
				if openPos < ws {
					if pos != ws+1 {
						tok.nodes = []*vpNode{{typ: "word", value: value[pos : ws+1]}}
					} else {
						tok.nodes = []*vpNode{}
					}
					if tok.unclosed && ws+1 != next {
						tok.after = ""
						tok.nodes = append(tok.nodes, &vpNode{typ: "space", value: value[ws+1 : next]})
					} else {
						tok.after = value[ws+1 : next]
					}
				} else {
					tok.after = ""
					tok.nodes = []*vpNode{}
				}
				pos = next + 1
				code = at(pos)
				tokens = append(tokens, tok)
			} else {
				balanced++
				tok.after = ""
				tok.hasNodes = true
				tokens = append(tokens, tok)
				// tokens of the parent are already stored; continue inside the function
				setNodes(stack[len(stack)-1], tokens)
				if stack = append(stack, tok); balanced > maxBrackets {
					tooManyBrackets(input)
				}
				tokens = nil
				parent = tok
			}
			name = ""
		} else if code == ')' && balanced > 0 {
			pos++
			code = at(pos)
			setNodes(parent, tokens)
			parent.after = after
			after = ""
			balanced--
			stack = stack[:len(stack)-1]
			parent = stack[balanced] // the root object (type "") at depth 0, not undefined
			tokens = stack[len(stack)-1].nodes
		} else {
			next := pos
			for {
				if code == '\\' {
					next++
				}
				next++
				code = at(next)
				if !(next < max && !((code <= 32 && code >= 0) || code == '\'' || code == '"' || code == ',' || code == ':' || code == '/' || code == '(' ||
					(code == '*' && inMath()) || (code == '/' && inMath()) || (code == ')' && balanced > 0))) {
					break
				}
			}
			if next > len(value) {
				next = len(value)
			}
			token := value[pos:next]
			if code == '(' {
				name = token
			} else if len(token) > 2 && (token[0] == 'u' || token[0] == 'U') && token[1] == '+' && isUnicodeRangeStr(token[2:]) {
				tokens = append(tokens, &vpNode{typ: "unicode-range", value: token})
			} else {
				tokens = append(tokens, &vpNode{typ: "word", value: token})
			}
			pos = next
		}
	}
	setNodes(stack[len(stack)-1], tokens)
	for i := len(stack) - 1; i > 0; i-- {
		stack[i].unclosed = true
	}
	return root.nodes
}

// setNodes stores the token list of a container (JS keeps a live array).
func setNodes(n *vpNode, tokens []*vpNode) {
	n.nodes = tokens
	if n.nodes == nil {
		n.nodes = []*vpNode{}
	}
}

func isUnicodeRangeStr(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' || c == '?' || c == '-') {
			return false
		}
	}
	return true
}

func vpStringifyNode(n *vpNode) string {
	switch n.typ {
	case "word", "space":
		return n.value
	case "string":
		if n.unclosed {
			return n.quote + n.value
		}
		return n.quote + n.value + n.quote
	case "comment":
		if n.unclosed {
			return "/*" + n.value
		}
		return "/*" + n.value + "*/"
	case "div":
		return n.before + n.value + n.after
	}
	if n.hasNodes || n.nodes != nil {
		buf := vpStringify(n.nodes)
		if n.typ != "function" {
			return buf
		}
		s := n.value + "(" + n.before + buf + n.after
		if !n.unclosed {
			s += ")"
		}
		return s
	}
	return n.value
}

func vpStringify(nodes []*vpNode) string {
	var b strings.Builder
	for _, n := range nodes {
		b.WriteString(vpStringifyNode(n))
	}
	return b.String()
}

// listSplit is postcss's list.split, as the version has it.
func listSplit(s string, seps string, last bool, version postcssVersion) []string {
	if !strings.ContainsAny(s, seps) && utf8.ValidString(s) {
		return version.listAdd(nil, s, last, true)
	}
	var out []string
	var cur strings.Builder
	split := false
	fn := 0
	inQuote := false
	var prevQuote rune
	escape := false
	comment := 0 // where the comment at hand ends
	for i, r := range s {
		if i < comment {
			cur.WriteRune(r)
			continue
		}
		if escape {
			escape = false
		} else if r == '\\' {
			escape = true
		} else if inQuote {
			if r == prevQuote {
				inQuote = false
			}
		} else if r == '"' || r == '\'' {
			inQuote = true
			prevQuote = r
		} else if strings.HasPrefix(s[i:], "/*") && !version.before(5, 29) {
			comment = len(s)
			if end := strings.Index(s[i+2:], "*/"); end >= 0 {
				comment = i + 2 + end + 2
			}
		} else if r == '(' {
			fn++
		} else if r == ')' {
			if fn > 0 {
				fn--
			}
		} else if fn == 0 {
			if strings.ContainsRune(seps, r) {
				split = true
			}
		}
		if split {
			out = version.listAdd(out, cur.String(), last, false)
			cur.Reset()
			split = false
		} else {
			cur.WriteRune(r)
		}
	}
	return version.listAdd(out, cur.String(), last, true)
}

// listAdd adds a part to a list as list.split does, which leaves some empty ones out. It is
// no function inside of listSplit, because CodeQL takes what such a one changes outside for
// a way from each caller of listSplit to all others, and runs out of memory then.
func (v postcssVersion) listAdd(list []string, part string, last, atEnd bool) []string {
	value := jsTrim(part)
	isLeftOut := value == "" && !last
	if v.before(5, 27) { // which leaves out what is between ",,"
		isLeftOut = part == "" && !(last && atEnd)
	}
	if isLeftOut {
		return list
	}
	return append(list, value)
}

// bundledPostCSS is the version of PostCSS that Tailwind's command has in one file with
// autoprefixer and cssnano.
var bundledPostCSS = parsePostCSSVersion("8.4.47")

// listComma and listSpace are postcss's list.comma and list.space for autoprefixer and
// cssnano.
func listComma(s string) []string { return bundledPostCSS.comma(s) }
func listSpace(s string) []string { return bundledPostCSS.space(s) }

// comma is list.comma of the version of PostCSS.
func (v postcssVersion) comma(s string) []string { return listSplit(s, ",", true, v) }

// space is list.space of the version of PostCSS.
func (v postcssVersion) space(s string) []string {
	if v.before(5, 35) {
		return listSplit(s, " \n\t", false, v)
	}
	return listSplit(s, " \n\t\r\f", false, v)
}
