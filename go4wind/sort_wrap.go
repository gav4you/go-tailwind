package go4wind

import (
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file breaks long lists of class names into lines, for the option Wrap. The names with
// the same variants begin a new line, and the quote at the end has its own:
//
//	<div class="
//	  flex items-center
//	  hover:p-4
//	">
//
// This is what the rule enforce-consistent-line-wrapping of eslint-plugin-better-tailwindcss
// does with preferSingleLine, so a front end can have the same form. In templ the attribute gets
// a line of its own too. "templ fmt" would do that next, and the names would not be below it.

// tabWidth is how many characters a tab counts.
const tabWidth = 4

// hasTags has the files with tags that can go over several lines. In others, such as Pug and
// YAML, the end of a line says something.
var hasTags = map[string]bool{
	".templ": true, ".go": true, ".html": true, ".htm": true, ".xsl": true, ".vue": true, ".svelte": true, ".astro": true,
	".js": true, ".mjs": true, ".cjs": true, ".jsx": true, ".ts": true, ".mts": true, ".cts": true, ".tsx": true,
	".gohtml": true, ".tmpl": true, ".gotmpl": true, ".tpl": true, ".template": true, ".jet": true, ".vugu": true,
	".hbs": true, ".handlebars": true, ".mustache": true, ".django": true, ".pongo2": true, ".njk": true, ".twig": true, ".liquid": true,
}

// wrapper goes through the lists of a file from the top to the bottom.
type wrapper struct {
	src       string
	most      int // characters in a line
	hasTags   bool
	isTempl   bool
	isGo      bool
	names     map[int]bool // where a class name starts
	prefix    string       // of Tailwind 4, with the separator
	separator string       // between a variant and what it is for
	newline   string
	level     string // the space for one level
	spaces    string // the same below a line that starts with spaces

	pos   int  // how far it is in src
	line  line // the one that it is in, up to there, with what is changed
	value int  // where the last class attribute has ended

	start, end int // of the line in src that isInString was asked about last
}

// line is the start of a line.
type line struct {
	indent  string // the space that it starts with
	width   int    // how many characters there are
	hasText bool   // there is more than space
}

func (s *Sorter) wrapper(name, src string) *wrapper {
	ext := path.Ext(name)
	w := &wrapper{
		src: src, most: s.Wrap, names: map[int]bool{}, separator: ":", newline: "\n",
		hasTags: hasTags[ext] && !filekind.IsTest(name), // a test can say what a page has to look like
		isTempl: ext == ".templ", isGo: ext == ".templ" || ext == ".go",
	}
	if strings.Contains(src, "\r\n") {
		w.newline = "\r\n"
	}
	if s.b.version == 3 {
		w.separator = s.b.cfg.Separator
	} else if prefix := s.b.compiled().Prefix(); prefix != "" {
		w.prefix = prefix + ":"
	}
	return w
}

// findLevels finds out which space the file has for one level. The lines in the lists don't
// count, since they are the ones to change.
func (w *wrapper) findLevels(lists []sorting) {
	const most = 8
	var tabs, last, pos int
	var steps [most + 1]int
	for line := range strings.Lines(w.src) {
		text := strings.TrimLeft(line, " \t\r\n")
		first := pos + len(line) - len(text)
		pos += len(line)
		for len(lists) > 0 && w.endOf(lists[0]) < first {
			lists = lists[1:]
		}
		if text == "" || len(lists) > 0 && lists[0].start <= first {
			continue
		}
		if line[0] == '\t' {
			tabs++
			continue
		}
		n := len(line) - len(strings.TrimLeft(line, " "))
		if n > last+1 && n <= last+most {
			steps[n-last]++
		}
		last = n
	}
	best := 2
	for n := range steps {
		if steps[n] > steps[best] {
			best = n
		}
	}
	w.spaces = strings.Repeat(" ", best)
	if w.level = w.spaces; tabs > steps[best] || steps[best] == 0 && w.isGo {
		w.level = "\t"
	}
}

// endOf returns where a list ends, with the quote after it.
func (w *wrapper) endOf(l sorting) int {
	if l.value > 0 {
		if _, end := valueAt(w.src, l.value); end > 0 {
			return end
		}
	}
	return l.end
}

// below returns the space for a line that is one level below another one.
func (w *wrapper) below(indent string) string {
	switch {
	case indent == "":
		return w.level
	case strings.HasSuffix(indent, "\t"):
		return indent + "\t"
	}
	return indent + w.spaces
}

func widthOf(text string) int {
	return utf8.RuneCountInString(text) + (tabWidth-1)*strings.Count(text, "\t")
}

// lineAt returns the line at a place that is still to come.
func (w *wrapper) lineAt(pos int) line { return w.line.with(w.src[w.pos:pos]) }

// with returns the line that a text ends in which comes next.
func (l line) with(text string) line {
	if i := strings.LastIndexByte(text, '\n'); i >= 0 {
		text, l = text[i+1:], line{}
	}
	l.width += widthOf(text)
	if !l.hasText {
		rest := strings.TrimLeft(text, " \t")
		l.indent += text[:len(text)-len(rest)]
		l.hasText = rest != ""
	}
	return l
}

// replace goes on to the end of a part of the file that gets another text.
func (w *wrapper) replace(start, end int, text string) {
	w.line = w.lineAt(start).with(text)
	w.pos = end
}

// wrap puts the lists of the file into lines. The lists of one attribute become one.
func (w *wrapper) wrap(lists []sorting) (all []sorting) {
	w.findLevels(lists)
	for len(lists) > 0 {
		n := 1
		for n < len(lists) && lists[0].value > 0 && lists[n].value == lists[0].value {
			n++
		}
		some := lists[:n]
		lists = lists[n:]
		if some[0].isApplied {
			w.applied(&some[0])
		} else if l, ok := w.attribute(some); ok {
			some = []sorting{l}
		} else if some = slices.DeleteFunc(some, func(l sorting) bool { return l.onlyLines }); len(some) == 0 {
			continue
		}
		for _, l := range some {
			if l.space.end > 0 {
				w.replace(l.space.start, l.space.end, l.space.text)
			}
			w.replace(l.start, l.end, l.text)
		}
		all = append(all, some...)
	}
	return all
}

var attributeRe = lazyregexp.New(`\s(?i:class|classname)=$`)

// attribute returns the one list for an attribute, in lines. lists are those in it. It is not ok
// for an attribute that has to stay on its line, and for one with something that is neither a
// class name nor in {{ }}.
func (w *wrapper) attribute(lists []sorting) (l sorting, ok bool) {
	value := lists[0].value
	if value == 0 || !w.hasTags {
		return l, false
	}
	const longest = len(" className=")
	from := max(0, value-longest)
	found := attributeRe.FindStringIndex(w.src[from:value])
	if found == nil {
		return l, false
	}
	name := from + found[0] + 1
	l = lists[0]
	if l.start, l.end = valueAt(w.src, value); l.end == 0 {
		return l, false
	}
	tag, element, _ := tagAt(w.src, value)
	if element == "" || w.isInString(tag) {
		return l, false
	}
	w.value = l.end + 1
	old, ok := listParts(w.src[l.start:l.end])
	if !ok {
		return l, false
	}
	for _, p := range old {
		if !strings.Contains(p.Text, "{{") && !w.names[l.start+p.Pos] {
			return l, false
		}
	}
	var b strings.Builder
	l.names, l.sorted, l.onlyLines = nil, nil, true
	pos := l.start
	for _, part := range lists {
		b.WriteString(w.src[pos:max(pos, part.start)])
		b.WriteString(part.text)
		pos = part.end
		l.names, l.sorted = append(l.names, part.names...), append(l.sorted, part.sorted...)
		l.onlyLines = l.onlyLines && part.onlyLines
	}
	b.WriteString(w.src[pos:max(pos, l.end)])
	now, ok := listParts(b.String())
	if !ok {
		return l, false
	}
	l.old, l.now, l.ordered = inOneLine(old), inOneLine(now), b.String()

	line := w.lineAt(name)
	around := widthOf(w.src[name:l.start]) + 1 // with the quote at the end
	l.text, l.lines = w.lines(now, line.width+around, line.indent)
	if l.onlyLines && l.lines == 1 && !strings.Contains(w.src[l.start:l.end], "\n") {
		return l, false
	}
	if l.lines > 1 && w.isTempl && line.hasText {
		indent := line.indent
		before := w.src[tag:name]
		if i := strings.LastIndexByte(before, '\n'); i >= 0 {
			before = before[i+1:]
		} else {
			indent = w.below(indent)
		}
		for range strings.Count(before, "{") - strings.Count(before, "}") { // <p if on { class="flex" }>
			indent = w.below(indent)
		}
		start := len(strings.TrimRight(w.src[:name], " \t"))
		l.space = newSpace{start, name, w.newline + indent}
		l.text, l.lines = w.lines(now, widthOf(indent)+around, indent)
	}
	return l, true
}

// applied puts the list of an @apply into lines, if the @apply is the first thing on its line,
// and nothing else is in it.
func (w *wrapper) applied(l *sorting) {
	const rule = "@apply"
	start := strings.LastIndex(w.src[:l.start], rule) + len(rule)
	rest := strings.TrimLeft(w.src[l.end:], " \t\r\n")
	if strings.TrimSpace(w.src[start:l.start]) != "" || !strings.HasPrefix(rest, ";") {
		return
	}
	line := w.lineAt(start)
	if w.lineAt(start - len(rule)).hasText {
		return
	}
	l.start, l.end = start, len(w.src)-len(rest)
	var names []classfind.Word
	for _, name := range l.sorted {
		names = append(names, classfind.Word{Text: name})
	}
	if l.text, l.lines = w.lines(names, line.width+len(" "), line.indent); l.lines == 1 {
		l.text = " " + l.text
	}
}

func inOneLine(names []classfind.Word) string {
	var b strings.Builder
	for i, name := range names {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(name.Text)
	}
	return b.String()
}

// lines returns the text of a list, and how many lines it takes. That is one if there is room
// for it next to so many characters. Otherwise the names are on lines below the one that starts
// with this space.
func (w *wrapper) lines(all []classfind.Word, around int, indent string) (text string, n int) {
	if text = inOneLine(all); len(all) < 2 || around+widthOf(text) <= w.most {
		return text, 1
	}
	below := w.below(indent)
	var b strings.Builder
	width, last := 0, ""
	for i, one := range all {
		group := w.groupOf(one.Text)
		if group == "{{" {
			group += strconv.Itoa(i) // each has a line of its own
		}
		if more := widthOf(one.Text); i > 0 && group == last && width+1+more <= w.most {
			b.WriteString(" " + one.Text)
			width += 1 + more
		} else {
			b.WriteString(w.newline + below + one.Text)
			width = widthOf(below) + more
			n++
		}
		last = group
	}
	b.WriteString(w.newline + indent)
	return b.String(), n + 2
}

// groupOf returns the variants of a class name, or {{ for something that a template fills in.
func (w *wrapper) groupOf(name string) string {
	if strings.HasPrefix(name, "{{") {
		return "{{"
	}
	name, _, _ = strings.Cut(strings.TrimPrefix(name, w.prefix), "{{")
	depth, end := 0, 0
	for i := 0; i < len(name); i++ {
		switch name[i] {
		case '\\':
			i++
		case '[', '(':
			depth++
		case ']', ')':
			depth--
		default:
			if depth == 0 && strings.HasPrefix(name[i:], w.separator) {
				end = i
			}
		}
	}
	return name[:end]
}

// isInString reports whether a tag can be in a text of code that has to stay on its line, such
// as "<p class='flex'>". It goes by the quotes before it on its line, so it can also be that a
// text of the page has one, as in 5" wide.
func (w *wrapper) isInString(tag int) bool {
	const longest = 2000 // nobody writes such lines
	src := w.src
	if tag >= w.end {
		w.start, w.end = strings.LastIndexByte(src[:tag], '\n')+1, len(src)
		if i := strings.IndexByte(src[tag:], '\n'); i >= 0 {
			w.end = tag + i
		}
	}
	start := w.start
	if w.end-start > longest || strings.HasSuffix(strings.TrimRight(src[:start], "\r\n"), `\`) {
		return true
	}
	var open byte
	if w.value > start {
		start = w.value
	} else {
		open = valueOver(src, start)
	}
	for i := start; i < tag; i++ {
		switch c := src[i]; {
		case c == '\\':
			i++
		case c == '`' && open != 0:
			return true // it can be the end of `"`
		case c == open:
			open = 0
		case open == 0 && (c == '"' || c == '\'' && !isApostrophe(src, i)):
			if isInRegexp(src, i) {
				return true
			}
			open = c
		}
	}
	return open != 0
}

// isInRegexp reports whether a quote can be in a regular expression of JavaScript, as in /"/g
// and /['"]/.
func isInRegexp(src string, pos int) bool {
	if pos == 0 || pos+1 == len(src) {
		return false
	}
	before, after := src[pos-1], src[pos+1]
	return before == '/' || (before == '[' || before == '^') && (after == ']' || after != src[pos] && (after == '"' || after == '\''))
}

// valueOver returns the quote of an attribute that goes over the end of a line, or 0.
func valueOver(src string, line int) (quote byte) {
	tag, element, _ := tagAt(src, line)
	if element == "" {
		return 0
	}
	for _, c := range []byte(src[tag:line]) {
		switch {
		case c == quote:
			quote = 0
		case quote == 0 && (c == '"' || c == '\''):
			quote = c
		}
	}
	return quote
}

// isApostrophe reports whether the ' at pos is in a word, as in "don't".
func isApostrophe(src string, pos int) bool {
	before, _ := utf8.DecodeLastRuneInString(src[:pos])
	after, _ := utf8.DecodeRuneInString(src[pos+1:])
	return unicode.IsLetter(before) && unicode.IsLetter(after)
}

// valueAt returns where the text of an attribute's value starts and ends: the one of "…", '…' or,
// in JavaScript, {`…`}. end is 0 for any other value.
func valueAt(src string, pos int) (start, end int) {
	start = pos + 1
	quote := src[pos]
	if quote == '{' {
		start = len(src) - len(strings.TrimLeft(src[start:], " \t\r\n")) + 1
		if start > len(src) || src[start-1] != '`' {
			return 0, 0
		}
		quote = '`'
	}
	if quote != '"' && quote != '\'' && quote != '`' {
		return 0, 0
	}
	for i := start; i < len(src); i++ {
		switch {
		case src[i] == quote:
			if quote == '`' && !strings.HasPrefix(strings.TrimLeft(src[i+1:], " \t\r\n"), "}") {
				return 0, 0
			}
			return start, i
		case quote == '`' && (src[i] == '\\' || strings.HasPrefix(src[i:], "${")):
			return 0, 0
		case strings.HasPrefix(src[i:], "{{"): // it can have such a quote in it
			n := strings.Index(src[i:], "}}")
			if n < 0 {
				return 0, 0
			}
			i += n + 1
		}
	}
	return 0, 0
}

// blockRe matches the start or the end of a block: {{ if .On }}, {{#if on}}, {{ end }}, {{/if}}.
var blockRe = lazyregexp.New(`^\{\{[-~]?\s*(?:(#|\^\s*\w|(?:if|range|with|block|define)\b)|(?:/|end\b))`)

// listParts splits an attribute's value where there is space, but not in what a template fills
// in: {{ .Color }} and {{ if .IsOpen }}flex p-4{{ end }} are one part each. It is not ok if a
// block doesn't end there, or if somebody has put one on lines.
func listParts(value string) (all []classfind.Word, ok bool) {
	depth, start := 0, -1
	for i := 0; i < len(value); i++ {
		switch {
		case strings.HasPrefix(value[i:], "{{"):
			if start < 0 {
				start = i
			}
			if m := blockRe.FindStringSubmatchIndex(value[i:]); m != nil && m[2] >= 0 {
				depth++
			} else if m != nil {
				depth--
			}
			n := strings.Index(value[i:], "}}")
			if n < 0 || depth < 0 {
				return nil, false
			}
			i += n + 1
		case !isSpaceRune(rune(value[i])):
			if start < 0 {
				start = i
			}
		case depth > 0 && value[i] == '\n':
			return nil, false
		case depth == 0 && start >= 0:
			all = append(all, classfind.Word{Text: value[start:i], Pos: start})
			start = -1
		}
	}
	if start >= 0 {
		all = append(all, classfind.Word{Text: value[start:], Pos: start})
	}
	return all, depth == 0
}
