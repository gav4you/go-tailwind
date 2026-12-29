package go4windjs

// Writing JavaScript for a config file, laid out the way Prettier does it and
// with the quotes, indentation and semicolons of the file.

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// What is written is a tree of these.
type (
	code string // as it is
	str  string // a string
	// pattern is a string with code in it: text and code by turns.
	pattern []string
	object  []property
	list    []any
	// inner is an object or a list without its brackets, in another one.
	inner struct{ of any }
	// arrow is a function that returns an expression: head is "(a) =>".
	arrow struct {
		head string
		body any
	}
	// function has statements; head is "(a) =>" or "function b(a)".
	function struct {
		head string
		body []any
	}
	call struct {
		fn   string
		args []any
	}
	choice struct{ test, yes, no any }
	// lookup is of[key] ?? other.
	lookup struct{ of, key, other any }
	// member is a property of an object, assign gives one a value, and remove deletes one.
	member struct {
		of   any
		name string
	}
	assign struct{ to, value any }
	// cast is a value that TypeScript doesn't check.
	cast   struct{ of any }
	remove struct{ of any }
	// commented has a comment on the line before.
	commented struct {
		comment string
		of      any
	}
	// noted is what does not do quite the same as before. now is for a note that depends on the
	// rest of the new config: what it says of all of that, or "". A minor one is no reason for a
	// plugin to stay, see inFull.
	noted struct {
		note  string
		of    any
		now   func(m *Migration) string
		minor bool
	}
	// document is a config file that has only the config.
	document struct {
		about      string // a comment
		esm, typed bool
		imports    string
		config     any
	}
)

// property is a property of an object. key is a str, a pattern or code, or nil for
// a value that is spread. With no code as its key, value is all of it.
type property struct{ key, value any }

const lineWidth = 80

// style is what a file looks like.
type style struct {
	quote  byte
	indent string
	semi   string // after a statement
}

var stringRe = regexp.MustCompile(`'(?:[^'\\\n]|\\.)*'|"(?:[^"\\\n]|\\.)*"`)

func styleOf(src string) style {
	s := style{quote: '\'', indent: "  "}
	double := 0
	for _, text := range stringRe.FindAllString(src, -1) {
		if text[0] == '"' {
			double++
		} else {
			double--
		}
	}
	if double > 0 {
		s.quote = '"'
	}
	if m := indented.FindStringSubmatch(src); m != nil {
		s.indent = m[1]
	}
	if strings.Contains(src, ";\n") || strings.Contains(src, ";\r\n") {
		s.semi = ";"
	}
	return s
}

// indented finds a line that is one level deeper than the one before.
var indented = regexp.MustCompile(`(?m)^\S.*[{\[(]\r?\n(\t| {2,8})\S`)

// text lays out x. indent is that of its line, col where it starts there.
func (s *style) text(x any, indent string, col int) string {
	if line, ok := s.short(x, lineWidth-col); ok && col+len(line) <= lineWidth {
		return line
	}
	deeper := indent + s.indent
	var b strings.Builder
	lines := func(items list, end string) {
		for _, v := range items {
			if c, ok := v.(commented); ok {
				b.WriteString(deeper + "// " + c.comment + "\n")
				v = c.of
			}
			b.WriteString(deeper + s.text(v, deeper, len(deeper)) + end + "\n")
		}
	}
	switch x := x.(type) {
	case object:
		b.WriteString("{\n")
		lines(x.items(), ",")
		b.WriteString(indent + "}")
	case list:
		b.WriteString("[\n")
		lines(x, ",")
		b.WriteString(indent + "]")
	case property:
		key := s.before(x)
		return key + s.text(x.value, indent, col+len(key))
	case inner:
		// The line starts with it, and a comma comes after it already.
		text := s.text(x.of, indent[:max(0, len(indent)-len(s.indent))], lineWidth)
		text = strings.TrimSpace(text[1 : len(text)-1])
		return strings.TrimSuffix(text, ",")
	case arrow:
		body, after := x.body, ""
		if c, ok := body.(cast); ok && !c.inBrackets() {
			body, after = c.of, " as any"
		}
		if _, ok := body.(object); ok {
			return x.head + " (" + s.text(body, indent, col+len(x.head)+2) + ")" + after
		}
		return x.head + " " + s.text(body, indent, col+len(x.head)+1) + after
	case function:
		b.WriteString(x.head + " {\n")
		lines(x.body, s.semi)
		b.WriteString(indent + "}")
	case call:
		last := len(x.args) - 1
		if head, ok := s.line(call{x.fn, x.args[:last]}); ok && opens(x.args[last]) && (last == 0 || !opens(x.args[last-1])) {
			head = strings.TrimSuffix(head, ")")
			if last > 0 {
				head += ", "
			}
			return head + s.text(x.args[last], indent, col+len(head)) + ")"
		}
		b.WriteString(x.fn + "(\n")
		lines(x.args, ",")
		b.WriteString(indent + ")")
	case choice:
		return s.text(x.test, indent, col) + "\n" + deeper + "? " + s.text(x.yes, deeper, len(deeper)+2) + "\n" + deeper + ": " + s.text(x.no, deeper, len(deeper)+2)
	case lookup:
		key, _ := s.line(x.key)
		text := "(" + s.text(x.of, indent, col+1) + ")[" + key + "] ?? "
		if _, ok := x.other.(choice); ok {
			return text + "(" + s.text(x.other, indent, lineWidth) + ")"
		}
		return text + s.text(x.other, indent, len(indent)+len(key)+8)
	case assign:
		to, _ := s.line(x.to)
		return to + " = " + s.text(x.value, indent, col+len(to)+3)
	case cast:
		if x.inBrackets() {
			return "(" + s.text(x.of, indent, col+1) + ") as any"
		}
		return s.text(x.of, indent, col) + " as any"
	case commented:
		text := s.text(x.of, indent, col)
		if col > len(indent) { // not the first on its line
			return text
		}
		return "// " + x.comment + "\n" + indent + text
	case noted:
		return s.text(x.of, indent, col)
	case document:
		return s.document(x)
	case code:
		return strings.ReplaceAll(string(x), "\n", "\n"+indent)
	default:
		line, _ := s.line(x)
		return line
	}
	return b.String()
}

// unnoted is what a note is about, and any other x itself.
func unnoted(x any) any {
	for {
		n, ok := x.(noted)
		if !ok {
			return x
		}
		x = n.of
	}
}

// inBrackets reports whether a cast needs brackets around what it is of.
func (x cast) inBrackets() bool {
	switch x := unnoted(x.of).(type) {
	case arrow, function, choice, lookup:
		return true
	case code:
		return !identifier.MatchString(string(x))
	}
	return false
}

// opens reports whether x starts with a bracket when it needs several lines.
func opens(x any) bool {
	switch x := x.(type) {
	case object:
		return len(x) > 0
	case list:
		return len(x) > 0
	case function, arrow:
		return true
	case cast:
		return opens(x.of)
	}
	return false
}

// before is what comes before the value of a property.
func (s *style) before(x property) string {
	switch key := x.key.(type) {
	case str:
		return s.key(string(key)) + ": "
	case pattern:
		return "[" + key.template() + "]: "
	case code:
		if key == "" {
			return ""
		}
		return string(key) + ": "
	}
	return "..."
}

func (x object) items() list {
	l := make(list, len(x))
	for i, p := range x {
		l[i] = p
		if c, ok := p.value.(commented); ok {
			l[i] = commented{c.comment, property{p.key, c.of}}
		}
	}
	return l
}

// line is x on one line. ok is false when it needs more.
func (s *style) line(x any) (line string, ok bool) { return s.short(x, math.MaxInt) }

// short is line for a text that is of use up to a length only. It can give up when
// there is more: a plugin with 100,000 classes is no line, and neither is its half.
func (s *style) short(x any, most int) (line string, ok bool) {
	join := func(items list) (string, bool) {
		var parts []string
		room := most
		for _, v := range items {
			part, ok := s.short(v, room)
			if room -= len(part); !ok || room < 0 {
				return "", false
			}
			parts = append(parts, part)
		}
		return strings.Join(parts, ", "), true
	}
	switch x := x.(type) {
	case code:
		return string(x), !strings.Contains(string(x), "\n")
	case str:
		return s.string(string(x)), true
	case pattern:
		return x.template(), true
	case object:
		in, ok := join(x.items())
		if len(x) == 0 {
			return "{}", true
		}
		return "{ " + in + " }", ok
	case list:
		in, ok := join(x)
		return "[" + in + "]", ok
	case property:
		in, ok := s.short(x.value, most)
		if !ok {
			return "", false
		}
		return s.before(x) + in, true
	case inner:
		if o, ok := x.of.(object); ok {
			return join(o.items())
		}
		return join(x.of.(list))
	case arrow:
		body, after := x.body, ""
		if c, ok := body.(cast); ok && !c.inBrackets() {
			body, after = c.of, " as any"
		}
		in, ok := s.short(body, most)
		switch body.(type) {
		case object, choice:
			in = "(" + in + ")"
		}
		return x.head + " " + in + after, ok
	case function:
		return x.head + " {}", len(x.body) == 0
	case call:
		in, ok := join(x.args)
		return x.fn + "(" + in + ")", ok
	case choice:
		_, ok := join(list{x.test, x.yes, x.no})
		test, _ := s.line(x.test)
		yes, _ := s.line(x.yes)
		no, _ := s.line(x.no)
		return test + " ? " + yes + " : " + no, ok
	case lookup:
		_, ok := join(list{x.of, x.key, x.other})
		of, _ := s.line(x.of)
		key, _ := s.line(x.key)
		other, _ := s.line(x.other)
		if _, ok := x.other.(choice); ok {
			other = "(" + other + ")"
		}
		return "(" + of + ")[" + key + "] ?? " + other, ok
	case member:
		of, ok := s.line(x.of)
		switch {
		case identifier.MatchString(x.name):
			return of + "." + x.name, ok
		case index.MatchString(x.name):
			return of + "[" + x.name + "]", ok
		}
		return of + "[" + s.string(x.name) + "]", ok
	case assign:
		to, _ := s.line(x.to)
		value, ok := s.line(x.value)
		return to + " = " + value, ok
	case remove:
		of, ok := s.line(x.of)
		return "delete " + of, ok
	case cast:
		of, ok := s.line(x.of)
		if x.inBrackets() {
			of = "(" + of + ")"
		}
		return of + " as any", ok
	case noted:
		return s.line(x.of)
	}
	return "", false
}

// document lays out a file.
func (s *style) document(x document) string {
	var top string
	if x.about != "" {
		top = x.about + "\n\n"
	}
	imports := x.imports
	if x.typed {
		imports = "import type { Config } from " + s.string("tailwindcss") + s.semi + "\n" + imports
	}
	if imports != "" {
		top += imports + "\n"
	}
	config := s.text(x.config, "", 20)
	if x.typed {
		return top + "export default " + config + " satisfies Config" + s.semi + "\n"
	}
	export := "module.exports = "
	if x.esm {
		export = "export default "
	}
	return top + "/** @type {import('tailwindcss').Config} */\n" + export + config + s.semi + "\n"
}

// each calls f with x and everything in it.
func each(x any, f func(x any)) {
	f(x)
	var in list
	switch x := x.(type) {
	case object:
		for _, p := range x {
			in = append(in, p.key, p.value)
		}
	case list:
		in = x
	case inner:
		in = list{x.of}
	case arrow:
		in = list{x.body}
	case function:
		in = x.body
	case call:
		in = x.args
	case choice:
		in = list{x.test, x.yes, x.no}
	case lookup:
		in = list{x.of, x.key, x.other}
	case member:
		in = list{x.of}
	case assign:
		in = list{x.to, x.value}
	case remove:
		in = list{x.of}
	case cast:
		in = list{x.of}
	case commented:
		in = list{x.of}
	case noted:
		in = list{x.of}
	case document:
		in = list{x.config}
	}
	for _, x := range in {
		each(x, f)
	}
}

// ---- words ----

var (
	identifier = regexp.MustCompile(`^[A-Za-z_$][\w$]*$`)
	number     = regexp.MustCompile(`^(0|[1-9]\d{0,14})(\.\d*[1-9])?$`)
)

// key writes the name of a property.
func (s *style) key(name string) string {
	switch {
	case name == "__proto__":
		return "['__proto__']"
	case identifier.MatchString(name) || number.MatchString(name):
		return name
	}
	return s.string(name)
}

// string writes a string.
func (s *style) string(v string) string {
	quote, other := s.quote, byte('"'+'\''-s.quote)
	if strings.Count(v, string(quote)) > strings.Count(v, string(other)) {
		quote = other
	}
	return string(quote) + escape(v, string(quote)) + string(quote)
}

func (p pattern) template() string {
	var b strings.Builder
	for i, part := range p {
		if i%2 == 1 {
			b.WriteString("${" + part + "}")
		} else {
			b.WriteString(strings.ReplaceAll(escape(part, "`"), "${", "\\${"))
		}
	}
	return "`" + b.String() + "`"
}

// escape writes the characters of a string in quotes.
func escape(v, quote string) string {
	var b strings.Builder
	for _, r := range v {
		switch {
		case r == '\\' || string(r) == quote:
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < ' ' || r == 0x7f || r == 0x2028 || r == 0x2029 || r == 0xfeff:
			b.WriteString(`\u` + strings.Repeat("0", 4-len(strconv.FormatInt(int64(r), 16))) + strconv.FormatInt(int64(r), 16))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
