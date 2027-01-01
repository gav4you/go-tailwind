package scanner

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file is a port of the "pre-processors" of Tailwind's scanner
// (crates/oxide/src/extractor/pre_processors). In some languages class names
// are written in a way that the search in candidate.go does not see, such as
// `.flex.p-4` in Pug. For these the text is changed first, mostly by putting
// spaces where a class name starts or ends. The length of the text stays the
// same.

// preprocess returns the text in which to look for class names, for a file
// with the given extension. It leaves the text given as it is.
func preprocess(text []byte, extension string) []byte {
	switch extension {
	case "clj", "cljs", "cljc":
		return clojure(text)
	case "heex", "eex", "ex", "exs":
		return elixir(text)
	case "cshtml", "razor":
		return razor(text)
	case "haml":
		return haml(text)
	case "json", "jsonl", "ndjson":
		return json(text)
	case "md", "mdx":
		return markdown(text)
	case "pug":
		return pug(text)
	case "rb", "erb":
		return ruby(text)
	case "slim", "slang":
		return slim(text)
	case "svelte":
		return classDirectives(text)
	case "rs":
		return rust(text)
	case "tt", "tt2", "tx":
		return templateToolkit(text)
	case "twig":
		return twig(text)
	case "vue":
		return vue(text)
	}
	return text
}

// clojure keeps the text of strings and keywords, such as `:div.flex.p-4`, and
// drops everything else.
func clojure(text []byte) []byte {
	in := bytes.ReplaceAll(text, []byte(":class"), []byte("      "))
	out := bytes.Clone(in)

	// Goes to the end of a string, and drops its quotes.
	skipString := func(pos int) int {
		out[pos] = ' '
		pos = endOfString(in, pos)
		if pos < len(in) {
			out[pos] = ' '
		}
		return pos
	}

	for pos := 0; pos < len(in); pos++ {
		switch c, next := in[pos], at(in, pos+1); {
		case c == '"':
			pos = skipString(pos)

		case c == ';' && next == ';':
			// A comment.
			for ; pos < len(in) && in[pos] != '\n'; pos++ {
				out[pos] = ' '
			}

		case c == ':':
			// A keyword.
			out[pos] = ' '
			for pos++; pos < len(in); pos++ {
				c := in[pos]
				if c == '.' {
					// The dot of a number, as in `gap-1.5`, is kept.
					if !isDigit(in[pos-1]) || !isDigit(at(in, pos+1)) {
						out[pos] = ' '
					}
				} else if !isClojureKeyword(c) {
					out[pos] = ' '
					break
				}
			}

		case c == '\'' && (next == '[' || next == '('):
			// A quoted list or vector.
			closing := byte(']')
			if next == '(' {
				closing = ')'
			}
			out[pos] = ' '
			out[pos+1] = ' '
			for pos += 2; pos < len(in); pos++ {
				if in[pos] == closing {
					out[pos] = ' '
					break
				}
				if in[pos] == '"' {
					pos = skipString(pos)
				}
			}

		case c == '\'' && !isSpace(next):
			// A quoted symbol, such as `'bg-white`.
			out[pos] = ' '
			for pos++; pos < len(in); pos++ {
				if !isClojureKeyword(in[pos]) {
					out[pos] = ' '
					break
				}
			}

		default:
			out[pos] = ' '
		}
	}
	return out
}

// isClojureKeyword reports whether a character of a keyword can be part of a
// class name.
func isClojureKeyword(c byte) bool {
	return isAlphanumeric(c) || strings.IndexByte("!#%*+-./:_", c) >= 0
}

// elixir takes the brackets off sigils with text, such as `~w[flex p-4]`.
func elixir(text []byte) []byte {
	out := bytes.Clone(text)
	var open brackets
	for pos := 0; pos < len(text); {
		if text[pos] != '~' || !strings.ContainsRune("cCsSwW", rune(at(text, pos+1))) {
			pos++
			continue
		}
		pos += 2
		if c := at(text, pos); c != '(' && c != '[' && c != '{' {
			continue
		}
		out[pos] = ' '
		open.push(text[pos])
		for pos < len(text) {
			pos++
			c := at(text, pos)
			if c == '\\' {
				pos += 2
			} else if c == '(' || c == '[' || c == '{' {
				open.push(c)
			} else if (c == ')' || c == ']' || c == '}') && !open.empty() {
				open.pop(c)
				if open.empty() {
					out[pos] = ' '
					break
				}
			}
		}
	}
	return out
}

// razor turns `@@` into `@`, which is how `@` is written in Razor.
func razor(text []byte) []byte {
	out := bytes.ReplaceAll(text, []byte("@@"), []byte(" @"))
	return bytes.ReplaceAll(out, []byte(`@("@")`), []byte("     @"))
}

// json drops the brackets outside of strings, because `["flex"]` looks like an
// arbitrary property otherwise.
func json(text []byte) []byte {
	out := bytes.Clone(text)
	for pos := 0; pos < len(text); pos++ {
		switch text[pos] {
		case '"':
			pos = endOfString(text, pos)
		case '[', '{', ']', '}':
			out[pos] = ' '
		}
	}
	return out
}

// markdown splits the classes in directives, such as `{.flex.p-4}`.
func markdown(text []byte) []byte {
	out := bytes.Clone(text)
	inDirective := false
	open := 0
	for pos, c := range text {
		switch {
		case !inDirective:
			if c == '{' {
				out[pos] = ' '
				inDirective = true
			}
		case c == '(' || c == '[' || c == '{' || c == '<':
			open++
		case (c == ')' || c == ']' || c == '}' || c == '>') && open > 0:
			open--
		case c == '}':
			out[pos] = ' '
			inDirective = false
		case c == '.' && open == 0:
			out[pos] = ' '
		}
	}
	return out
}

// classDirectives splits the name of a class from a directive, such as
// `class:flex` in Svelte.
func classDirectives(text []byte) []byte {
	directive := []byte(" class ")
	out := bytes.ReplaceAll(text, []byte(" class:"), directive)
	out = bytes.ReplaceAll(out, []byte("\tclass:"), directive)
	return bytes.ReplaceAll(out, []byte("\nclass:"), directive)
}

// rust handles the class directives of Leptos and the templates of Maud, such
// as `p.flex[condition]`.
func rust(text []byte) []byte {
	in := classDirectives(text)
	if !bytes.Contains(in, []byte("html!")) {
		return in
	}
	out := bytes.Clone(in)
	var open brackets
	for pos := 0; pos < len(in); pos++ {
		switch c := in[pos]; {
		case c == '\\':
			pos++
		case c == '"':
			out[pos] = ' '
			pos = endOfString(in, pos)
			if pos < len(in) {
				out[pos] = ' '
			}
		case c == '.' && open.empty():
			if isClassDot(in, pos) {
				out[pos] = ' '
			}
		case c == '[':
			open.push(c)
			// After a dash it is part of a class name, as in `text-[red]`.
			if at(in, pos-1) != '-' {
				out[pos] = ' '
			}
		case c == ']' && !open.empty():
			open.pop(c)
		}
	}
	return out
}

// templateToolkit drops the brackets of `[%` and `%]`.
func templateToolkit(text []byte) []byte {
	out := bytes.Clone(text)
	for pos, c := range text {
		switch next := at(text, pos+1); {
		case c == '[' && next == '%':
			out[pos] = ' '
		case c == '%' && next == ']':
			out[pos+1] = ' '
		}
	}
	return out
}

// twig drops the parentheses of `addClass(…)` and `removeClass(…)`.
func twig(text []byte) []byte {
	out := bytes.Clone(text)
	open := 0
	for pos, c := range text {
		switch {
		case c == '(' && open > 0:
			open++
		case c == '(':
			before := text[:pos]
			if bytes.HasSuffix(before, []byte("addClass")) || bytes.HasSuffix(before, []byte("removeClass")) {
				out[pos] = ' '
				open++
			}
		case c == ')' && open > 0:
			open--
			if open == 0 {
				out[pos] = ' '
			}
		}
	}
	return out
}

var vueTemplate = lazyregexp.New(`<template lang=['"]([^"']*)['"]>`)

// vue changes a template in another language, such as
// `<template lang="pug">`, in the way of that language.
func vue(text []byte) []byte {
	if !utf8.Valid(text) {
		return text
	}
	tag := vueTemplate.FindSubmatchIndex(text)
	if tag == nil {
		return text
	}
	language, body := string(text[tag[2]:tag[3]]), text[tag[1]:]
	end := bytes.LastIndex(body, []byte("</template>"))
	if end < 0 {
		return text
	}
	body = body[:end]
	return bytes.ReplaceAll(text, body, preprocess(body, language))
}

// Pug

// pug splits the classes of a tag, such as `a.flex.p-4(href="#")`.
func pug(text []byte) []byte {
	out := bytes.Clone(text)
	var open brackets

	// Whether the first open bracket is the one of an attribute list.
	inAttributes := false

	// Whether only spaces were read of the line.
	atLineStart := true

	// Whether the text is in the tag of a line, before any space. Only there
	// an attribute list can start: `a.flex(href="#") call(`.
	inTag := false

	// Whether the text is in the spaces after a colon, where another tag
	// follows, as in `li: a(href="#")`.
	afterColon := false

	// The quote of the string in an attribute list, and where it starts.
	// Brackets in strings are not counted.
	quote, quoteStart := byte(0), 0

	// Whether quotes are plain text up to the end of the line, because a
	// string that starts in it does not end.
	quotesAreText := false

	for pos := 0; pos < len(text); pos++ {
		c := text[pos]

		if quote != 0 {
			switch {
			case c == '\\':
				pos++
			case c == quote:
				quote = 0
			case quote != '`' && (c == '\n' || pos+1 == len(text)):
				// Only a template string can go on in the next line, so this
				// quote did not start a string. Read the line again.
				quote = 0
				quotesAreText = true
				pos = quoteStart
			}
			continue
		}

		if atLineStart && c != ' ' && c != '\t' && c != '\r' && c != '\n' {
			atLineStart = false
			// Other characters start a line of text, a comment or code.
			inTag = isAlpha(c) || c == '.' || c == '#' || c == '+'
		}

		switch {
		case c == '\n' && !inAttributes:
			// Only an attribute list can go on in the next line.
			open = brackets{}
			atLineStart = true
			inTag = false
			afterColon = false

		case isQuote(c) && inAttributes && !quotesAreText:
			quote, quoteStart = c, pos

		case (c == ' ' || c == '\t') && open.empty() && !afterColon:
			inTag = false

		case c == ':' && open.empty():
			afterColon = true

		case c == '.':
			if !open.empty() {
				// Tailwind goes on without the lines below here.
				continue
			}
			if isClassDot(text, pos) {
				out[pos] = ' '
			}

		case c == '(' && open.empty() && at(text, pos-1) != '-' && at(text, pos-1) != '/':
			// The start of the attributes, and not `bg-(--my-color)`.
			out[pos] = ' '
			open.push(c)
			inAttributes = inTag

		case c == '(' || c == '[' || c == '{':
			open.push(c)

		case (c == ')' || c == ']' || c == '}') && !open.empty():
			open.pop(c)
			if open.empty() {
				inAttributes = false
			}
		}

		if c != ' ' && c != '\t' && c != ':' {
			afterColon = false
		}
		if c == '\n' {
			quotesAreText = false
		}
	}
	return out
}

// Slim

// slim splits the classes of a tag, such as `a.flex.p-4[href="#"]`.
func slim(text []byte) []byte {
	out := bytes.Clone(text)
	var open brackets
	for pos := 0; pos < len(text); pos++ {
		switch c, prev := text[pos], at(text, pos-1); {
		case c == '.' && open.empty():
			if isClassDot(text, pos) {
				out[pos] = ' '
			}

		case isWordList(text, pos):
			pos = wordList(text, out, pos)

		case c == '[' && open.empty() && isAlphanumeric(prev),
			c == '(' && open.empty() && prev != '-' && prev != '/':
			// The start of the attributes, and not `bg-[red]`.
			out[pos] = ' '
			open.push(c)

		case c == '(' || c == '[' || c == '{':
			open.push(c)

		case (c == ')' || c == ']' || c == '}') && !open.empty():
			open.pop(c)
		}
	}
	return out
}

// Haml

// haml splits the classes of a tag, such as `%a.flex.p-4{ href: "#" }`, and
// reads lines of Ruby as Ruby.
func haml(text []byte) []byte {
	out := bytes.Clone(text)
	var open brackets
	lineStart := 0 // The position of the last newline.

	for pos := 0; pos < len(text); pos++ {
		c, next := text[pos], at(text, pos+1)

		// Whether this is the first character of the line.
		first := func() bool {
			return len(bytes.TrimLeft(text[lineStart:pos], " \t\n\r\f")) == 0
		}

		switch {
		case c == '\\':
			pos++

		case c == '\n':
			lineStart = pos

		case (c == '-' && next == '#' || c == '/') && first():
			// A comment.
			pos, lineStart = hamlBlock(text, pos, lineStart)

		case (c == '-' || c == '=' || c == '~') && first():
			// A line of Ruby.
			start := pos + 1
			pos = hamlRuby(text, pos)
			lineStart = pos
			copy(out[start:pos], ruby(text[start:pos]))

		case c == '.':
			if open.empty() && isClassDot(text, pos) {
				out[pos] = ' '
			}

		case isWordList(text, pos):
			pos = wordList(text, out, pos)

		case (c == '#' || c == '=') && open.empty():
			out[pos] = ' '

		case c == '(' || c == '[' || c == '{':
			if open.empty() {
				out[pos] = ' '
			}
			open.push(c)

		case (c == ')' || c == ']' || c == '}') && !open.empty():
			open.pop(c)
			if open.empty() {
				out[pos] = ' '
			}
		}
	}
	return out
}

// hamlRuby goes past a line of Ruby at pos, and the lines on which it goes on. It
// returns the end of the last one.
func hamlRuby(text []byte, pos int) int {
	level := pos - (bytes.LastIndexByte(text[:pos], '\n') + 1)
	continues := false
	for {
		line := pos
		if n := bytes.IndexByte(text[pos:], '\n'); n >= 0 {
			pos += n
		} else {
			pos = len(text)
		}
		continues = rubyContinues(text[line:pos], continues)
		if !continues || pos == len(text) {
			return pos
		}

		// What looks like a line of Haml further left is one, such as a tag after the
		// text `- Apples,` in `:markdown`.
		next := pos + 1
		for next < len(text) && (text[next] == ' ' || text[next] == '\t') {
			next++
		}
		if next-pos-1 < level {
			switch at(text, next) {
			case '%', '.', '#', '-', '=', '~', '/', ':':
				return pos
			}
		}
		pos++
	}
}

// rubyContinues reports whether a line of Ruby goes on in the next one, because it ends
// with a comma. The characters `?,` and `?\,` are none. After an empty line it is as it
// was before.
func rubyContinues(line []byte, before bool) bool {
	line = bytes.TrimRight(line, " \t\n\r\f")
	n := len(line)
	switch {
	case n == 0:
		return before
	case line[n-1] != ',':
		return false
	case n > 1 && line[n-2] == '?':
		// But a method can have the name `x?`
		return n > 2 && (line[n-3] == '_' || isLower(line[n-3]) || isUpper(line[n-3]) || isDigit(line[n-3]))
	}
	return !bytes.HasSuffix(line, []byte(`?\,`))
}

// hamlBlock goes past a comment at pos, and the lines that belong to it. It returns
// the position after it and that of the last newline.
func hamlBlock(text []byte, pos, lineStart int) (end, newline int) {
	level := max(pos-lineStart-1, 0)
	newline = lineStart

	for pos < len(text) && text[pos] != '\n' {
		pos++
	}

lines:
	for pos < len(text) {
		switch c := text[pos]; {
		case c == '\\':
			pos += 2
			continue

		case c == '\n':
			newline = pos

		case isSpace(c):
			for pos < len(text) && isSpace(text[pos]) {
				if text[pos] == '\n' {
					newline = pos
				}
				pos++
			}
			if max(pos-newline-1, 0) < level {
				break lines
			}

		default:
			break lines
		}
		pos++
	}

	if newline == lineStart {
		// No newline was found.
		return pos, pos
	}
	return newline, newline
}

// Ruby

// In Rust, \s stands for all the spaces of Unicode.
const unicodeSpace = `[\t\n\v\f\r \x{85}\x{A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}]`

var (
	templateStart = lazyregexp.New(`(?m)` + unicodeSpace + `*([a-z0-9_-]+)_template` + unicodeSpace + `*<<[-~]?([A-Z]+)$`)
	templateEnd   = lazyregexp.New(`(?m)^` + unicodeSpace + `*([A-Z]+)`)
)

// ruby drops comments and the brackets of lists of words, such as
// `%w[flex p-4]`, and changes the templates of ViewComponent, such as
// `erb_template <<~ERB`, in the way of their language.
func ruby(text []byte) []byte {
	out := bytes.Clone(text)

	if bytes.Contains(text, []byte("_template")) && utf8.Valid(text) {
		ends := templateEnd.FindAllSubmatchIndex(text, -1)
		for _, start := range templateStart.FindAllSubmatchIndex(text, -1) {
			language, name := string(text[start[2]:start[3]]), text[start[4]:start[5]]
			for _, end := range ends {
				if end[0] >= start[1] && bytes.Equal(text[end[2]:end[3]], name) {
					copy(out[start[1]:end[0]], preprocess(text[start[1]:end[0]], language))
					break
				}
			}
		}
	}

	for pos := 0; pos < len(text); {
		c, prev, next := text[pos], at(text, pos-1), at(text, pos+1)

		if c == '"' || c == '\'' {
			pos = endOfString(text, pos) + 1
			continue
		}

		// A comment, and not `#{…}`, nor the locals in `<%# locals: … %>`.
		if c == '#' && prev != '%' && next != '{' {
			for ; pos < len(text) && text[pos] != '\n'; pos++ {
				out[pos] = ' '
			}
			pos++
			continue
		}

		// After a value, a percent sign is the operator.
		if c != '%' || next != 'w' && next != 'W' && next != 'p' || endsRubyValue(prev) {
			pos++
			continue
		}
		pos += 2

		var closing byte
		switch c := at(text, pos); {
		case c == '[':
			closing = ']'
		case c == '(':
			closing = ')'
		case c == '{':
			closing = '}'
		case c == '<':
			closing = '>'
		case c == ' ':
			closing = '\n'
		case isPunctuation(c):
			closing = c
		default:
			pos++
			continue
		}
		out[pos] = ' '

		var open brackets
	words:
		for pos++; pos < len(text); pos++ {
			switch c := text[pos]; {
			case c == '\\' && closing != '\\':
				// The space after a backslash is part of the word.
				if at(text, pos+1) == ' ' {
					out[pos] = ' '
				}
				pos++
			case c == '[' || c == '(' || c == '{' || c == '<' && closing == '>':
				open.push(c)
			case (c == ']' || c == ')' || c == '}' || c == '>' && closing == '>') && !open.empty():
				if !open.pop(c) {
					pos++
				}
			case c == closing:
				if closing != '\n' {
					out[pos] = ' '
				}
				break words
			}
		}
	}
	return out
}

// endsRubyValue reports whether a value can end with a character. A percent
// sign after a value does not start a list of words.
func endsRubyValue(c byte) bool {
	return isAlphanumeric(c) || c == '_' || c == ')' || c == ']' || c == '}'
}

// isWordList reports whether a list of words, such as `%w[flex p-4]`, starts
// at pos in a Haml or Slim template.
func isWordList(in []byte, pos int) bool {
	next := at(in, pos+1)
	return in[pos] == '%' && (next == 'w' || next == 'W') && !endsRubyValue(at(in, pos-1))
}

// wordList drops the brackets of a list of words in a Haml or Slim template.
// It returns the position of the end.
func wordList(in, out []byte, pos int) int {
	opening := at(in, pos+2)
	closing := opening
	switch {
	case opening == '[':
		closing = ']'
	case opening == '(':
		closing = ')'
	case opening == '{':
		closing = '}'
	case opening == '<':
		closing = '>'
	case !isPunctuation(opening):
		return pos
	}
	out[pos], out[pos+1], out[pos+2] = ' ', ' ', ' '

	depth := 1
	for pos += 3; pos < len(in); pos++ {
		switch c := in[pos]; {
		case c == '\\' && closing != '\\':
			// The space after a backslash is part of the word.
			if at(in, pos+1) == ' ' {
				out[pos] = ' '
			}
			pos++
		case c == opening && opening != closing:
			depth++
		case c == closing:
			depth--
			if depth == 0 {
				out[pos] = ' '
				return pos
			}
		}
	}
	return pos
}

// isClassDot reports whether the dot at pos stands before a class, as in
// `.flex.p-4`. It does not when it is the dot of a number, as in `p-2.5`. But
// in `bg-red-500.2xl:flex` it stands before a variant that starts with a digit.
func isClassDot(in []byte, pos int) bool {
	if !isDigit(at(in, pos-1)) || !isDigit(at(in, pos+1)) {
		return true
	}
	end := pos + 1
	for end < len(in) && !isSpace(in[end]) {
		end++
	}
	_, ok := variant(string(in[pos+1:end]), 0, nil)
	return ok
}

// endOfString returns the position of the quote that ends the string at pos,
// or a position after the text when there is none.
func endOfString(in []byte, pos int) int {
	quote := in[pos]
	for pos++; pos < len(in) && in[pos] != quote; pos++ {
		if in[pos] == '\\' {
			pos++
		}
	}
	return pos
}

func isPunctuation(c byte) bool {
	return '!' <= c && c <= '~' && !isAlphanumeric(c)
}
