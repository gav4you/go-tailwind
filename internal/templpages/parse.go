package templpages

import (
	"go/parser"
	"strings"
)

// This file reads the components in a file of templ.

// node is a part of a component.
type node struct {
	kind       kind
	start, end int // in the file, without what is in it
	name       string
	code       code // the Go in it
	attrs      []attr
	nodes      []node
	branches   []branch
}

type kind int

const (
	aText       kind = iota
	anElement        // <button>
	aValue           // { name }
	someCode         // {{ name := "Ada" }}
	aView            // @button.Button(props) { ... }
	theChildren      // { children... }
	anIf             // and a switch
	aFor
)

// code is Go in a file of templ.
type code struct {
	text string
	at   int // where it starts
	file *file
}

// branch is a part of an if or a switch.
type branch struct {
	code   code // the condition, or what a case is for
	isElse bool
	nodes  []node
	attrs  []attr // in a tag
}

// attr is an attribute, or what can add some to a tag.
type attr struct {
	name       string // "" for { attrs... }
	start, end int
	code       code     // name={ code }
	isIf       bool     // name?={ code }
	branches   []branch // if isOpen { class="w-64" }
}

// reader reads a file of templ. It panics with a badTempl when it can't.
type reader struct {
	file *file
	src  string
	pos  int
}

type badTempl struct{}

func (r *reader) fail() { panic(badTempl{}) }

// component reads one: templ Card(title string) { ... }.
func (r *reader) component() (sign code, body []node, ok bool) {
	defer func() {
		if err := recover(); err != nil && err != (badTempl{}) {
			panic(err)
		}
	}()
	sign, isView := r.head("templ ")
	if !isView {
		return sign, nil, false
	}
	body = r.nodes(false)
	r.want("}")
	return sign, body, true
}

func (r *reader) has(text string) bool { return strings.HasPrefix(r.src[r.pos:], text) }

func (r *reader) want(text string) {
	if !r.has(text) {
		r.fail()
	}
	r.pos += len(text)
}

func (r *reader) skip(chars string) {
	for r.pos < len(r.src) && strings.IndexByte(chars, r.src[r.pos]) >= 0 {
		r.pos++
	}
}

const space = " \t\r\n"

// gap moves behind space and comments.
func (r *reader) gap() {
	for {
		r.skip(space)
		end := comment(r.src, r.pos)
		if r.has("<!--") {
			if n := strings.Index(r.src[r.pos:], "-->"); n > 0 {
				end = r.pos + n + len("-->")
			}
		}
		if end == r.pos {
			return
		}
		r.pos = end
	}
}

// comment returns the end of the comment of Go at a place, or that place if there is none.
func comment(src string, pos int) int {
	end, rest := "\n", src[pos:]
	switch {
	case strings.HasPrefix(rest, "/*"):
		end = "*/"
	case !strings.HasPrefix(rest, "//"):
		return pos
	}
	if n := strings.Index(rest[2:], end); n >= 0 {
		return pos + 2 + n + len(end)
	}
	return len(src)
}

// nodes reads up to a closing bracket or an end tag, and in a switch up to the next case.
func (r *reader) nodes(inSwitch bool) (all []node) {
	for {
		r.gap()
		start := r.pos
		switch {
		case r.pos == len(r.src):
			r.fail()
		case r.has("}") || inSwitch && (r.has("case ") || r.has("default:")):
			return all
		case r.has("</"):
			name := r.name(r.pos + 2)
			if !voids[name] {
				return all
			}
			r.pos += len("</") + len(name)
			r.want(">")
		case r.has("<!"):
			r.until(">")
			all = append(all, node{kind: aText, start: start, end: r.pos})
		case r.has("<") && r.name(r.pos+1) != "":
			all = append(all, r.element())
		case r.has("{{"):
			end := r.closing(r.pos)
			all = append(all, node{kind: someCode, start: start, end: end, code: r.code(start+2, end-2)})
			r.pos = end
		case r.has("{"):
			end := r.closing(r.pos)
			c, kind := r.code(start+1, end-1), aValue
			if text, ok := strings.CutPrefix(c.text, "!"); ok { // {! card() }, as it was
				c, kind = r.code(end-1-len(text), end-1), aView
			}
			if c.text == "children..." {
				kind = theChildren
			}
			all = append(all, node{kind: kind, start: start, end: end, code: c})
			r.pos = end
		case r.has("@"):
			all = append(all, r.view())
		case r.has("if ") || r.has("for ") || r.has("switch "):
			if n, ok := r.statement(); ok {
				all = append(all, n)
				continue
			}
			all = append(all, r.text())
		default:
			all = append(all, r.text())
		}
	}
}

// text reads up to what isn't text.
func (r *reader) text() node {
	start := r.pos
	for r.pos++; r.pos < len(r.src) && strings.IndexByte("<{}\n", r.src[r.pos]) < 0; r.pos++ {
		if r.has("@") && strings.IndexByte(space, r.src[r.pos-1]) >= 0 && r.pos+1 < len(r.src) && isName(r.src[r.pos+1]) {
			break
		}
	}
	return node{kind: aText, start: start, end: r.pos}
}

// statement reads an if, a for or a switch. A text can start with these words as well.
func (r *reader) statement() (n node, ok bool) {
	n.start = r.pos
	switch {
	case r.has("if "):
		n.kind = anIf
		ok = r.ifs(func(b branch) {
			b.nodes = r.nodes(false)
			n.branches = append(n.branches, b)
		})
	case r.has("for "):
		n.kind = aFor
		if n.code, ok = r.head("for "); ok {
			n.nodes = r.nodes(false)
			r.want("}")
		}
	default:
		n.kind, n.name = anIf, "switch"
		if n.code, ok = r.head("switch "); ok {
			n.branches = r.cases()
			r.want("}")
		}
	}
	n.end = r.pos
	return n, ok
}

func (r *reader) cases() (all []branch) {
	for r.gap(); !r.has("}"); r.gap() {
		b := branch{isElse: r.has("default:")}
		if b.isElse {
			r.pos += len("default:")
		} else {
			r.want("case ")
			start := r.pos
			for r.pos < len(r.src) && r.src[r.pos] != ':' {
				r.pos = r.next(r.pos)
			}
			b.code = r.code(start, r.pos)
			r.want(":")
		}
		b.nodes = r.nodes(true)
		all = append(all, b)
	}
	return all
}

// ifs reads an if with all that belongs to it. read gets each branch and reads what is in it.
func (r *reader) ifs(read func(branch)) bool {
	c, ok := r.head("if ")
	if !ok {
		return false
	}
	read(branch{code: c})
	for {
		r.want("}")
		end := r.pos
		if r.gap(); !r.has("else") {
			r.pos = end
			return true
		}
		r.pos += len("else")
		if r.skip(space); r.has("{") {
			r.pos++
			read(branch{isElse: true})
			r.want("}")
			return true
		}
		if c, ok = r.head("if "); !ok {
			r.fail()
		}
		read(branch{code: c})
	}
}

// head reads a word and the code between it and the bracket of the block.
func (r *reader) head(word string) (c code, ok bool) {
	if !r.has(word) {
		return c, false
	}
	start := r.pos + len(word)
	pos := start
	for pos < len(r.src) && (r.src[pos] != '{' || isLiteral(r.src, pos)) {
		pos = r.next(pos)
	}
	if pos == len(r.src) {
		return c, false
	}
	c = r.code(start, pos)
	if word != "templ " && strings.ContainsAny(c.text, "<\n") && !isGo(word+c.text+"{}") { // for <b>free</b>
		return c, false
	}
	r.pos = pos + 1
	return c, true
}

func isGo(statement string) bool {
	x, err := parser.ParseExpr("func() {\n" + statement + "\n}")
	return x != nil && err == nil
}

// isLiteral reports whether the bracket at a place belongs to a value, as the first one in
// "for _, tag := range []string{"Go", "templ"} {". There Go wants round brackets around a
// value with nothing but a name in front of its bracket.
func isLiteral(src string, pos int) bool {
	wordAt := func(end int) (start int) {
		for start = end; start > 0 && (isName(src[start-1]) || src[start-1] == '.'); start-- {
		}
		return start
	}
	before := len(strings.TrimRight(src[:pos], " \t"))
	if word := src[wordAt(before):before]; word == "struct" || word == "interface" {
		return true
	}
	start := wordAt(pos)
	before = len(strings.TrimRight(src[:start], "*")) // []*Item{
	switch src[max(before-1, 0)] {
	case ']':
		return start < pos && src[start] != '.'
	case '}': // []struct{ name string }{
		return start == pos
	}
	return false
}

func (r *reader) view() node {
	n := node{kind: aView, start: r.pos}
	r.pos++
	at := r.pos
	for r.pos < len(r.src) {
		c := r.src[r.pos]
		if isName(c) || c == '&' && r.pos == at {
			r.pos++
			continue
		}
		if c == '.' { // a call can go on in the next line, and a sentence can end behind it
			name := len(r.src) - len(strings.TrimLeft(r.src[r.pos+1:], space))
			end := name
			for end < len(r.src) && isName(r.src[end]) {
				end++
			}
			if end == name || name > r.pos+1 && !strings.HasPrefix(r.src[end:], "(") {
				break
			}
			r.pos = end
			continue
		}
		if strings.IndexByte("([{", c) < 0 || r.pos == at && c != '(' || c == '{' && r.src[r.pos-1] == ')' {
			break // Card(title){ has something in it, and Card{title} is a value
		}
		r.pos = r.closing(r.pos)
	}
	if n.code = r.code(at, r.pos); n.code.text == "" {
		r.fail()
	}
	n.end = r.pos
	if r.skip(" \t"); !r.has("{") {
		r.pos = n.end
		return n
	}
	r.pos++
	n.name = "{"
	n.nodes = r.nodes(false)
	r.want("}")
	return n
}

var voids = func() map[string]bool {
	all := map[string]bool{}
	for _, tag := range strings.Fields("area base br col command embed hr img input keygen link meta param source track wbr") {
		all[tag] = true
	}
	return all
}()

func (r *reader) element() node {
	n := node{kind: anElement, start: r.pos, name: r.name(r.pos + 1)}
	r.pos += 1 + len(n.name)
	n.end = r.pos
	n.attrs = r.attrs()
	if r.has("/>") {
		r.pos += len("/>")
		return n
	}
	r.want(">")
	switch name := strings.ToLower(n.name); {
	case voids[name]:
		return n
	case name == "script" || name == "style":
		for {
			r.until("</")
			if end := r.pos + len(name); end <= len(r.src) && strings.EqualFold(r.src[r.pos:end], name) {
				r.until(">")
				return n
			}
		}
	}
	n.nodes = r.nodes(false)
	r.want("</" + n.name)
	r.skip(space)
	r.want(">")
	return n
}

// attrs reads the attributes in a tag, or those between the brackets of an if in one.
func (r *reader) attrs() (all []attr) {
	for {
		r.gap()
		a := attr{start: r.pos}
		switch {
		case r.pos == len(r.src):
			r.fail()
		case r.has(">") || r.has("/>") || r.has("}"):
			return all
		case r.has("if "):
			if !r.ifs(func(b branch) {
				b.attrs = r.attrs()
				a.branches = append(a.branches, b)
			}) {
				r.fail()
			}
		case r.has("{"):
			end := r.closing(r.pos)
			a.code = r.code(r.pos+1, end-1)
			if r.pos = end; r.has("=") || r.has("?=") { // { "data-" + name }={ value }
				a.name = "?"
				r.pos += strings.IndexByte(r.src[r.pos:], '=') + 1
				r.value(&a)
			}
		default:
			for r.pos < len(r.src) && strings.IndexByte(space+"=>\"'{}", r.src[r.pos]) < 0 && !r.has("?=") && !r.has("/>") {
				r.pos++
			}
			if a.name = r.src[a.start:r.pos]; a.name == "" {
				r.fail()
			}
			if a.isIf = r.has("?="); a.isIf {
				r.pos++
			}
			end := r.pos
			if r.skip(space); r.has("=") {
				r.pos++
				r.skip(space)
				r.value(&a)
			} else {
				r.pos = end
			}
		}
		a.end = r.pos
		all = append(all, a)
	}
}

func (r *reader) value(a *attr) {
	switch start := r.pos; {
	case r.has("{"):
		r.pos = r.closing(start)
		a.code = r.code(start+1, r.pos-1)
	case r.has(`"`) || r.has("'"):
		r.pos++
		r.until(r.src[start : start+1])
	default:
		for r.pos < len(r.src) && strings.IndexByte(space+">", r.src[r.pos]) < 0 {
			r.pos++
		}
	}
}

// until moves behind the next text.
func (r *reader) until(text string) {
	n := strings.Index(r.src[r.pos:], text)
	if n < 0 {
		r.fail()
	}
	r.pos += n + len(text)
}

func isName(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c >= 0x80
}

// name returns the name of the tag at pos.
func (r *reader) name(pos int) string {
	start := pos
	if start == len(r.src) || !isName(r.src[start]) {
		return ""
	}
	for pos < len(r.src) && (isName(r.src[pos]) || strings.IndexByte("-:.", r.src[pos]) >= 0) {
		pos++
	}
	return r.src[start:pos]
}

// code returns the Go between two places, without the space around it.
func (r *reader) code(start, end int) code {
	text := r.src[start:max(start, end)]
	if strings.Contains(text, "//") || strings.Contains(text, "/*") {
		text = withoutComments(text)
	}
	left := strings.TrimLeft(text, space)
	return code{strings.TrimRight(left, space), start + len(text) - len(left), r.file}
}

// withoutComments returns code of Go with spaces in place of its comments. The ends of the
// lines stay, because they end statements.
func withoutComments(src string) string {
	b := []byte(src)
	for i := 0; i < len(src); i = wordEnd(src, i) {
		for at := i; at < comment(src, i); at++ {
			if b[at] != '\n' {
				b[at] = ' '
			}
		}
	}
	return string(b)
}

// wordEnd returns the end of the string or the comment at a place, or the next place if
// there is something else.
func wordEnd(src string, pos int) int {
	switch c := src[pos]; c {
	case '/':
		return max(comment(src, pos), pos+1)
	case '"', '\'', '`':
		for i := pos + 1; i < len(src); i++ {
			switch {
			case src[i] == c:
				return i + 1
			case src[i] == '\\' && c != '`':
				i++
			case src[i] == '\n' && c != '`':
				return i
			}
		}
		return len(src)
	}
	return pos + 1
}

// next returns the place behind the token at pos. For a bracket that is the place behind
// the one that closes it.
func (r *reader) next(pos int) int {
	if strings.IndexByte("([{", r.src[pos]) >= 0 {
		return r.closing(pos)
	}
	return wordEnd(r.src, pos)
}

// behind is next for the place where the reader is. An open bracket is passed over.
func (r *reader) behind() (end int) {
	start := r.pos
	defer func() {
		if recover() != nil {
			end = start + 1
		}
	}()
	return r.next(start)
}

// closing returns the place behind the bracket that closes the one at pos.
func (r *reader) closing(pos int) int {
	for i := pos + 1; i < len(r.src); {
		if strings.IndexByte(")]}", r.src[i]) >= 0 {
			return i + 1
		}
		i = r.next(i)
	}
	r.pos = pos
	r.fail()
	return 0
}

// asGo returns the code of some nodes as Go has it, without all that is no code.
func asGo(all []node) string {
	b := &strings.Builder{}
	asGoIn(b, all)
	return b.String()
}

func asGoIn(b *strings.Builder, all []node) {
	for _, n := range all {
		switch n.kind {
		case aFor:
			b.WriteString("for " + n.code.text + " {\n")
			asGoIn(b, n.nodes)
			b.WriteString("}\n")
			continue
		case anIf:
			if n.name == "" {
				ifAsGo(b, n.branches, func(one branch) { asGoIn(b, one.nodes) })
				continue
			}
			b.WriteString("switch " + n.code.text + " {\n")
			for _, one := range n.branches {
				if one.isElse {
					b.WriteString("default:\n")
				} else {
					b.WriteString("case " + one.code.text + ":\n")
				}
				asGoIn(b, one.nodes)
			}
			b.WriteString("}\n")
			continue
		case aView:
			b.WriteString(n.code.text + "\n{\n") // what is in the brackets is a block of its own
			asGoIn(b, n.nodes)
			b.WriteString("}\n")
			continue
		case someCode:
			b.WriteString(n.code.text + "\n")
		case aValue:
			valuesAsGo(b, n.code)
		}
		attrsAsGo(b, n.attrs)
		asGoIn(b, n.nodes)
	}
}

func attrsAsGo(b *strings.Builder, all []attr) {
	for _, a := range all {
		if a.branches != nil {
			ifAsGo(b, a.branches, func(one branch) { attrsAsGo(b, one.attrs) })
		} else {
			valuesAsGo(b, a.code)
		}
	}
}

// valuesAsGo writes what is in { name }, class={ "p-4", class } or { attrs... }.
func valuesAsGo(b *strings.Builder, c code) {
	if text := strings.TrimRight(strings.TrimSuffix(c.text, "..."), space+","); text != "" {
		b.WriteString("[]any{" + text + ",\n}\n")
	}
}

// ifAsGo writes an if. inside writes what is in one of its branches.
func ifAsGo(b *strings.Builder, all []branch, inside func(branch)) {
	for i, one := range all {
		if i > 0 {
			b.WriteString("} else ")
		}
		if !one.isElse {
			b.WriteString("if " + one.code.text + " ")
		}
		b.WriteString("{\n")
		inside(one)
	}
	b.WriteString("}\n")
}
