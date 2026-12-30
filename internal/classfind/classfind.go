// Package classfind finds the class names written in templates and source
// code, with their positions.
//
// It needs no parser per language. It looks for the places class names are
// written in, which look alike in templ, html/template, JSX, Vue, Svelte and
// plain Go or JavaScript: class attributes, calls to class helpers, and
// fields and variables named for classes. The strings there are read as lists
// of classes. Words that are only part of a class name, because the rest is
// filled in at run time ("bg-" + color, bg-{{ .Color }}), are left out.
package classfind

import (
	"path"
	"sort"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Kind is where a list of classes was found.
type Kind int

const (
	// Attr is a class attribute: class="...", className={...}, :class="...".
	Attr Kind = iota
	// Code is a class helper's argument, a field or variable named for classes,
	// or what follows the attribute's name: templ.KV("..."), clsx("..."),
	// Class: "...", baseClasses := "...", SetAttr("class", "...").
	Code
	// Text is any other quoted text of two words or more. It may well not be
	// about classes, so judge it by its words.
	Text
	// Loose are three single words or more, in quoted texts close to each
	// other: {"sm": "text-sm", "lg": "text-lg", ...}. They say even less than
	// Text.
	Loose
)

// Word is one class name as written in the source.
type Word struct {
	Text string
	Pos  int // byte offset
	When When
}

// When says when an element has a class that is in its code.
type When int

const (
	Always    When = iota
	Sometimes      // under a condition: templ.KV("flex", on), on ? "flex" : "grid"
	Unsure         // it is one to choose from, or goes to a function that can leave it out
)

// List is the words of one string or, when Loose, of several.
type List struct {
	Kind  Kind
	Words []Word
	// Built are the names in it that are put together at run time.
	Built []Built
	// Value is where the value starts that the list is in: that of an attribute,
	// a field or a variable. An element has the lists with the same one
	// together, as far as their words' When goes. It is 0 for any other text.
	Value int
}

func (l List) pos() int {
	switch {
	case len(l.Words) == 0:
		return l.Built[0].Pos
	case len(l.Built) == 0:
		return l.Words[0].Pos
	}
	return min(l.Words[0].Pos, l.Built[0].Pos)
}

// Find returns the lists of classes in src, in order. name is the file's
// name; its extension says how backquotes and Svelte's directives are read.
func Find(name, src string) []List { return FindAlso(name, src, Also{}) }

// Also has names that stand for classes in a project, besides those that Find knows.
type Also struct {
	// Functions reports whether a function takes classes, by its name as it is written:
	// styles or ui.styles.
	Functions func(name string) bool
	// Attributes reports whether an attribute does, such as enter-from.
	Attributes func(name string) bool
	// Values gets what stands where classes do without being a string, unless it is nil: the
	// sizes[size] of class={ "font-bold", sizes[size] }. [Project.Follow] goes on from there.
	Values *[]Value
}

// FindAlso is [Find] for a project with names of its own.
func FindAlso(name, src string, also Also) []List {
	ext := path.Ext(name)
	f := newFinder(ext, WithoutComments(src))
	if f.also = also; !f.goLike && !hasScript(ext) {
		f.also.Values = nil
	}
	f.attributes()
	f.named()
	f.calls()
	f.pairs()
	f.quoted()
	lists := *f.lists
	sort.SliceStable(lists, func(i, j int) bool { return lists[i].pos() < lists[j].pos() })
	return lists
}

func newFinder(ext, src string) *finder {
	left := 1<<20 + 8*len(src)
	return &finder{
		src:    src,
		goLike: ext == ".go" || ext == ".templ",
		svelte: ext == ".svelte",
		hashes: hashesRe.MatchString(ext),
		dots:   ext == ".php" || ext == ".phtml",
		binary: strings.Contains(src, Unknown),
		done:   make([]bool, len(src)),
		joined: map[int]bool{},
		lists:  &[]List{},
		left:   &left,
	}
}

// hashesRe matches the extensions of Elixir and Ruby, and of their templates.
var hashesRe = lazyregexp.New(`^\.(?:exs?|[hl]?eex|rb|erb|haml|slim)$`)

type finder struct {
	src    string
	goLike bool         // backquotes are raw strings, without ${...}
	svelte bool         // class:name={...} names a class
	hashes bool         // #{...} in a "..." is code, with strings of its own
	dots   bool         // a dot joins two strings, as in PHP
	code   bool         // strings hold JavaScript: ":class": "{ 'hidden': !open }"
	whole  bool         // src ends where the expression does, such as in :class="n > 0 ? ..."
	binary bool         // it is not a text: Unknown is in it
	value  int          // where the value starts that is being read
	when   When         // when an element has the string that is being read
	done   []bool       // bytes of the strings already read
	joined map[int]bool // strings that are joined to one before them, by their offsets
	quotes quotes       // for stringAt
	lists  *[]List
	left   *int // steps left, far more than any real file takes
	nested int  // how many brackets of code in strings closing is in
	also   Also
}

const (
	maxExpression = 1 << 16 // how long an expression can be
	maxFilledIn   = 1 << 12 // and a value filled in, such as {{ .Color }}
	maxNested     = 100     // and how deep code can be in strings: `${ `${ a }` }`
)

func (f *finder) add(kind Kind, words []Word, built []Built) {
	if len(words)+len(built) > 0 {
		*f.lists = append(*f.lists, List{kind, words, built, f.value})
	}
}

func (f *finder) mark(start, end int) {
	for i := start; i < end; i++ {
		f.done[i] = true
	}
}

// ---- comments ----

var htmlCommentRe = lazyregexp.New(`(?s)<!--.*?-->`)

// WithoutComments replaces comments with spaces: classes in them are not found,
// and every offset stays the same. A // or /* only starts a comment where one
// can be, at the start of a line or after a space or an opening bracket, not
// in https:// or "./**/*.go".
func WithoutComments(src string) string {
	b := []byte(src)
	blank := func(start, end int) {
		for i := start; i < end; i++ {
			if b[i] != '\n' && b[i] != '\r' {
				b[i] = ' '
			}
		}
	}
	for _, m := range htmlCommentRe.FindAllStringIndex(src, -1) {
		blank(m[0], m[1])
	}
	last := strings.LastIndex(src, "*/")
	for i := 0; i+1 < len(b); i++ {
		if b[i] != '/' || b[i+1] != '/' && (b[i+1] != '*' || i+2 > last) {
			continue
		}
		if i > 0 && strings.IndexByte(" \t\r\n{([,;", b[i-1]) < 0 {
			continue
		}
		end := len(b)
		if b[i+1] == '/' {
			if j := strings.IndexByte(src[i:], '\n'); j >= 0 {
				end = i + j
			}
		} else {
			end = i + 2 + strings.Index(src[i+2:], "*/") + 2
		}
		blank(i, end)
		i = end - 1
	}
	return string(b)
}

// ---- where classes are written ----

// nameRe matches a name that ends in class, classes, className, classNames,
// classList or cls, and the operator that gives it a value.
var nameRe = lazyregexp.New(`([\w$@:.\-\[]*)(?:[cC]lass(?:es|Names?|List|:list)?|CLASS(?:ES|_NAMES?)?|[cC]ls)["'\]]*\??[ \t]*(:=|\+=|=>|=|:)\s*`)

var directiveRe = lazyregexp.New(`^[^\s=>{"'/]+`)

// declareRe matches what comes before the name of a new variable.
var declareRe = lazyregexp.New(`\b(?:var|let|const)\s+$`)

// names returns the matches of nameRe. The expression takes long for a whole file, and a
// name is short. So this looks for the word first, and then the expression only gets what
// can be a part of the match.
func names(src string) (all [][]int) {
	words := [...]string{"lass", "LASS", "cls", "Cls"}
	next := [len(words)]int{-1, -1, -1, -1} // where each of them is
	for pos := 0; ; {
		word := len(src)
		for i := range words {
			if next[i] < pos {
				next[i] = len(src)
				if n := strings.Index(src[pos:], words[i]); n >= 0 {
					next[i] = pos + n
				}
			}
			word = min(word, next[i])
		}
		if word == len(src) {
			return all
		}
		start, end := word, word
		for start > pos && isInName(src[start-1]) {
			start--
		}
		for end < len(src) && isInName(src[end]) {
			end++
		}
		after := end
		for after < len(src) && strings.IndexByte("\"']? \t\n\f\r:=+>", src[after]) >= 0 {
			after++
		}
		pos = end
		if m := nameRe.FindStringSubmatchIndex(src[start:after]); m != nil {
			for i := range m {
				m[i] += start
			}
			all = append(all, m)
			pos = m[1]
		}
	}
}

// isInName reports whether the first part of nameRe matches c.
func isInName(c byte) bool {
	return isNameByte(c) && c < 0x80 || c == '-' || c == ':' || c == '.' || c == '@' || c == '['
}

// named reads the values of attributes, fields and variables named for classes.
func (f *finder) named() {
	defer func() { f.value, f.when = 0, Always }()
	variables := map[string]int{} // where the values start that they are declared with
	for _, m := range names(f.src) {
		before, op, p := f.src[m[2]:m[3]], f.src[m[4]:m[5]], m[1]
		if p >= len(f.src) || f.done[p] {
			continue
		}
		c := f.src[p]
		if op == "=" && (c == '=' || c == '>' || c == '~') || op == ":" && c == ':' {
			continue // a comparison, or Foo::bar
		}
		if before != "" && strings.HasPrefix(f.src[m[3]:], "cls") && before[len(before)-1] != '_' && isNameByte(before[len(before)-1]) {
			continue // acls
		}
		f.value, f.when = p, Always
		switch name := strings.TrimRight(f.src[m[2]:m[4]], " \t"); op {
		case ":=", "=":
			if delete(variables, name); op == ":=" || declareRe.MatchString(f.src[max(0, m[2]-10):m[2]]) {
				variables[name] = p
			}
		case "+=":
			f.when = Unsure
			if value, ok := variables[name]; ok && p < value+maxExpression && !strings.Contains(f.src[value:p], "\n}") {
				f.value, f.when = value, Sometimes
			}
		}
		touching := p == m[5]
		if f.svelte && op == ":" && touching && strings.HasSuffix(f.src[:m[4]], "class") {
			if d := directiveRe.FindString(f.src[p:]); d != "" {
				f.add(Attr, []Word{{d, p, Sometimes}}, nil)
			}
			continue
		}
		quote, start := f.openQuote(p)
		if op == "=>" && start == 0 {
			continue // JavaScript's class => ..., not PHP's 'class' => '...'
		}
		if op == ":" && !touching && !strings.Contains(f.src[m[5]:p], "\n") {
			if value := f.afterType(p); value > 0 {
				f.mark(p, value)
				f.expression(value, Code, nil)
				continue
			}
		}
		bound := isBound(before, f.src[m[3]:m[4]])
		attribute := op == "=" && touching && !isSpace(f.src[m[4]-1]) && !strings.HasSuffix(before, ".")
		if attribute && f.isLast(start) {
			continue
		}
		if attribute && start > 0 && quote != "`" {
			f.attribute(bound, p, quote, start)
			continue
		}
		f.code = bound && f.goLike
		if !attribute {
			f.expression(p, Code, nil)
		} else if start > 0 || c == '{' {
			f.expression(p, Attr, nil)
		}
		f.code = false
	}
}

// attributes reads the ones that only this project has classes in.
func (f *finder) attributes() {
	if f.also.Attributes == nil {
		return
	}
	for at := range len(f.src) {
		if f.src[at] != '=' {
			continue
		}
		p := f.skipSpace(at + 1)
		if p >= len(f.src) || f.done[p] {
			continue
		}
		quote, start := f.openQuote(p)
		if start == 0 && f.src[p] != '{' || f.isLast(start) {
			continue
		}
		const longest = 100
		name := strings.TrimRight(f.src[max(0, at-longest):at], " \t\r\n")
		i := strings.LastIndexAny(name, " \t\r\n<>\"'`=;,{}")
		if i < 0 || !isSpace(name[i]) {
			continue
		}
		isBound, ok := f.isAlsoAttribute(name[i+1:])
		if !ok {
			continue
		}
		f.value = p
		if start > 0 && quote != "`" {
			f.attribute(isBound, p, quote, start)
		} else {
			f.expression(p, Attr, nil)
		}
		f.value = 0
	}
}

// isAlsoAttribute reports whether an attribute is one of those. isBound says that its value is
// an expression, as with :enter-from and [ngLook].
func (f *finder) isAlsoAttribute(name string) (isBound, ok bool) {
	if name != "" && f.also.Attributes(name) {
		return false, true
	}
	if strings.HasPrefix(name, "[") {
		return true, len(name) > 2 && f.also.Attributes(strings.TrimSuffix(name[1:], "]"))
	}
	for {
		var found bool
		if _, name, found = strings.Cut(name, ":"); !found || name == "" {
			return false, false
		}
		if f.also.Attributes(name) {
			return true, true
		}
	}
}

// afterType returns where the value starts of a name that has a type, as in
// TypeScript: the {...} of "sizeClasses: Record<Size, string> = {...}". The
// type starts at p. The result is 0 when no value follows.
func (f *finder) afterType(p int) int {
	for i := p; i > -1 && i < len(f.src); {
		switch c := f.src[i]; {
		case c == '(' || c == '[' || c == '{' || c == '<' && i > p && isNameByte(f.src[i-1]):
			i = f.closing(i)
		case isQuote(c): // Exclude<Size, "sm">
			_, i = f.literal(i)
		case strings.HasPrefix(f.src[i:], "=>"): // (size: Size) => string
			i += 2
		case c == '=' && !strings.HasPrefix(f.src[i:], "=="):
			return f.skipSpace(i + 1)
		case isNameByte(c) || strings.IndexByte(" \t.|&>", c) >= 0:
			i++
		default:
			return 0
		}
	}
	return 0
}

// isBound reports whether an attribute holds JavaScript: :class, x-bind:class
// and v-bind:class, :popper-class, [class], [ngClass], [panelClass] and
// ng-class. before is its name up to the word class, and name the rest of it.
func isBound(before, name string) bool {
	for _, start := range [...]string{":", "v-bind:", "x-bind:"} {
		if strings.HasPrefix(before, start) {
			return true
		}
	}
	return strings.HasSuffix(before, ":") || strings.HasSuffix(before, "[") || strings.HasSuffix(before, "ng-") || before == "ng" ||
		strings.HasPrefix(before, "[") && strings.Contains(name, "]")
}

// openQuote returns the quote that opens a string at p and where the string's
// text starts, 0 when there is no string. The quote has a backslash when the
// string is itself in a string: "<p class=\"...\">".
func (f *finder) openQuote(p int) (string, int) {
	if p < len(f.src) && isQuote(f.src[p]) {
		return f.src[p : p+1], p + 1
	}
	if p+1 < len(f.src) && f.src[p] == '\\' && isQuote(f.src[p+1]) {
		return f.src[p : p+2], p + 2
	}
	return "", 0
}

// isLast reports whether the quote before start isn't the first one of a value, but the last one
// of a string, as in "?class=" + class. No class starts with what comes after such a string.
// UnoCSS has lists that start with :uno:, but there a letter follows.
func (f *finder) isLast(start int) bool {
	next := f.skipSpace(start)
	if start == 0 || next >= len(f.src) {
		return false
	}
	if f.src[next] == ':' {
		return next+1 < len(f.src) && !isNameByte(f.src[next+1])
	}
	return strings.IndexByte("+),;]}=|&?", f.src[next]) >= 0 || f.dots && f.src[next] == '.'
}

// stringAt returns the quote of the string that p is in, going by the text before it on its
// line, or 0: the ' of '<p class="flex '. A quote at p itself doesn't count.
func (f *finder) stringAt(p int) byte {
	q := &f.quotes
	if p < q.at || strings.Contains(f.src[q.at:p], "\n") {
		*q = quotes{at: strings.LastIndexByte(f.src[:p], '\n') + 1}
	}
	for ; q.at < p; q.at++ {
		switch c := f.src[q.at]; {
		case q.open == 0:
			if isQuote(c) && !f.isApostrophe(q.at) {
				q.open = c
			}
		case c == q.open:
			q.open = 0
		case c == '\\':
			q.at++
		}
	}
	if q.at > p || q.open == f.src[p] {
		return 0
	}
	return q.open
}

// quotes says which string is open at an offset, if any.
type quotes struct {
	at   int
	open byte
}

var (
	prefixRe   = lazyregexp.New(`(?:^|\W)(?i:[frbu]|[fb]r|r[fb])$`) // of a string in Python: f'...'
	genitiveRe = lazyregexp.New(`^'s\b`)
)

// isApostrophe reports whether the quote at p opens no string: that of Don't, 5" or
// {{ .Name }}'s.
func (f *finder) isApostrophe(p int) bool {
	if p > 0 && isNameByte(f.src[p-1]) {
		return !prefixRe.MatchString(f.src[max(0, p-3):p])
	}
	return genitiveRe.MatchString(f.src[p:min(len(f.src), p+3)]) && p > 0 && strings.IndexByte("}>)", f.src[p-1]) >= 0
}

// attribute reads a quoted attribute value: a list of classes or, when bound,
// an expression.
func (f *finder) attribute(bound bool, p int, quote string, start int) {
	around := byte(0) // the quote of the string that the attribute is in
	if len(quote) == 2 {
		around = quote[1]
	} else if !bound {
		around = f.stringAt(p)
	}
	end, cut := start, false
	for ; ; end++ {
		// a template action can have quotes of its own:
		// class="{{ if eq .Page "home" }}active{{ end }}"
		for end < len(f.src) {
			_, next := f.filledIn(end, true)
			if next == 0 {
				break
			}
			end = next
		}
		if end >= min(len(f.src), start+maxExpression) || *f.left <= 0 {
			return
		}
		if strings.HasPrefix(f.src[end:], quote) {
			break
		}
		// w.WriteString("<p class=\"flex "): the string that the attribute is
		// in ends before the attribute does
		c := f.src[end]
		if cut = c == around || f.goLike && !bound && c == '`'; cut {
			break
		}
		if c == '\\' && end+1 < len(f.src) && f.src[end+1] == around {
			end++
		}
	}
	value := strings.TrimSpace(f.src[start:end])
	object := strings.HasPrefix(value, "{") && !strings.HasPrefix(value, "{{") && !strings.HasPrefix(value, "{%")
	list := strings.HasPrefix(value, "['") || strings.HasPrefix(value, `["`)
	if !bound && !object && !list {
		if ps := f.glued(start, end, false, cut); !f.hasQuoted(ps) {
			f.add(Attr, f.words(ps, Attr), f.built(ps))
			f.mark(p, end)
			return
		}
	}
	f.script(start, end, Attr)
	f.mark(p, start)
}

// script reads JavaScript that is written in a string.
func (f *finder) script(start, end int, kind Kind) {
	inner := *f
	inner.src, inner.goLike, inner.code, inner.whole = f.src[:end], false, false, true
	inner.expression(start, kind, nil)
}

// calls reads the arguments of class helpers.
func (f *finder) calls() {
	for open := range len(f.src) {
		c := f.src[open]
		if c != '(' && c != '`' {
			continue
		}
		start := open
		for start > 0 && (isNameByte(f.src[start-1]) || f.src[start-1] == '.') {
			start--
		}
		switch name := f.src[start:open]; {
		case c == '`' && (name == "tw" || f.isAlso(name)): // tw`flex gap-2`
			f.expression(open, Code, nil)
		case c == '(' && (isClassFunc(name) || f.isAlso(name)):
			f.value = open + 1
			f.expression(open+1, Code, []frame{f.callFrame(name)})
			f.value = 0
		}
	}
}

// isAlso reports whether a function is one of those that only this project has.
func (f *finder) isAlso(name string) bool {
	return name != "" && f.also.Functions != nil && f.also.Functions(name)
}

// pairRe matches the rest of an attribute's name that is a string, up to the
// classes in the next one: SetAttr("class", "..."), html.Attribute{Key: "class",
// Val: "..."}, xml.Attr{Name: xml.Name{Local: "class"}, Value: "..."}.
var pairRe = lazyregexp.New("^(?:Name)?[\"'`]\\s*(?:\\}\\s*,\\s*Val(?:ue)?\\s*:|,(?:\\s*Val(?:ue)?\\s*:)?)\\s*")

// isSettingRe matches what is before the string "class" when it is no name of an attribute:
// darkMode: "class".
var isSettingRe = lazyregexp.New(`(?:^|[^\w$])[\w$]*[mM]ode["']?\s*:\s*$`)

// listCallRe matches what follows the name classList where Go calls one of its
// methods: el.Get("classList").Call("add", "...").
var listCallRe = lazyregexp.New(`^(?:"\))?\s*\.\s*Call\(\s*"(?:add|remove|toggle|replace|contains)"\s*,`)

// pairs reads the classes that follow the name of their attribute.
func (f *finder) pairs() {
	const name, list = "lass", "List"
	for at := 0; ; {
		i := strings.Index(f.src[at:], name)
		if i < 0 {
			return
		}
		at += i + len(name)
		rest := f.src[at:min(len(f.src), at+maxExpression)]
		if strings.HasPrefix(rest, list) {
			if m := listCallRe.FindStringIndex(rest[len(list):]); m != nil {
				f.expression(at+len(list)+m[1], Code, []frame{{classes: true}})
			}
		} else if start := at - len("class"); start > 0 && f.src[start] == 'c' && isQuote(f.src[start-1]) && !isSettingRe.MatchString(f.src[max(0, start-30):start-1]) {
			if m := pairRe.FindStringIndex(rest); m != nil && at+m[1] < len(f.src) && !f.done[at+m[1]] {
				f.expression(at+m[1], Code, nil)
			}
		}
	}
}

var classNameRe = lazyregexp.New(`(?:^c|C)lass(?:es|Names?)?$`)

// isClassFunc reports whether a function takes class names, going by its
// name: the helpers in common use in Go and JavaScript, and any function
// named for classes.
func isClassFunc(name string) bool {
	i := strings.LastIndexByte(name, '.')
	pkg := name[:max(i, 0)]
	pkg = pkg[strings.LastIndexByte(pkg, '.')+1:]
	switch name = name[i+1:]; name {
	case "clsx", "classnames", "cn", "Cn", "CN", "cx", "cva", "tv", "tw", "twMerge", "twJoin", "TwMerge", "TwJoin", "KV", "ClassIf", "ClassX":
		return true
	case "Merge", "Join":
		switch pkg {
		case "styles", "Styles", "merger", "Merger": // of go4windhttp and go4windmerge, as the documentation calls them
			return name == "Merge"
		}
		return strings.HasPrefix(pkg, "tw") || strings.HasPrefix(pkg, "tailwind")
	case "add", "remove", "toggle", "replace", "contains":
		return pkg == "classList"
	}
	return classNameRe.MatchString(name)
}

// ---- expressions ----

// frame is an open bracket in an expression, and what the strings directly
// inside it are.
type frame struct {
	inherit bool // what they are outside it
	classes bool // classes
	first   bool // this holds for the first argument only: templ.KV("flex", on)
	keys    bool // it holds for strings only, not for names: sizeClasses(size)
	when    When
	argument
}

// argument is what an expression says so far about when an element has the next
// string in it, up to the next comma.
type argument struct {
	questions int  // whose : is still to come
	chosen    bool // on ? "flex" : "grid", on && "flex"
	value     bool // {"sm": "text-sm"}
}

// after is called for each operator of the argument.
func (a *argument) after(op string) {
	switch op {
	case ",", ";":
		*a = argument{}
	case "?":
		a.questions++
		a.chosen = true
	case "&&", "||", "??":
		a.chosen = true
	case ":":
		if a.questions--; a.questions < 0 {
			a.questions, a.value = 0, true
		}
	}
}

func (a argument) when() When {
	switch {
	case a.value:
		return Unsure
	case a.chosen:
		return Sometimes
	}
	return Always
}

func (f *finder) callFrame(name string) frame {
	if f.isAlso(name) && !isClassFunc(name) {
		return frame{classes: true, when: Unsure} // it can merge them
	}
	last := name[strings.LastIndexByte(name, '.')+1:]
	if isClassFunc(name) {
		fr := frame{classes: true, first: last == "KV", keys: returnsClasses(name)}
		switch last {
		case "KV", "ClassIf":
			fr.when = Sometimes
		case "clsx", "classnames", "classNames", "twJoin", "TwJoin", "Join", "Class", "SafeClass":
		default:
			if name != "templ.Classes" {
				fr.when = Unsure // it can merge them
			}
		}
		return fr
	}
	switch last {
	case "Sprintf":
		return frame{inherit: true, first: true}
	case "append", "Sprint", "Join", "TrimSpace", "String", "join", "trim", "filter", "concat":
		return frame{inherit: true}
	case "Merge": // app.css.Merge, of go4windmerge
		return frame{inherit: true, when: Unsure}
	case "if": // Elixir's if(on, do: "flex", else: "grid")
		return frame{inherit: f.hashes}
	case "If", "IfElse", "Ternary", "TwIf", "TwIfElse":
		return frame{inherit: true, when: Sometimes}
	}
	return frame{}
}

func holdsClasses(frames []frame) bool {
	for i := len(frames) - 1; i >= 0; i-- {
		if !frames[i].inherit {
			return frames[i].classes
		}
	}
	return true
}

// variantNamesRe matches the parts of a cva or tv call that name variants.
var variantNamesRe = lazyregexp.New(`(?:defaultVariants|compoundVariants)["']?\s*:\s*$`)

// searchRe matches what follows a list that a value is looked up in:
// ["primary", "danger"].includes(variant).
var searchRe = lazyregexp.New(`^\s*\.(?:includes|indexOf|some|every)\(`)

// expression reads the strings that stand for classes in the Go or JavaScript
// expression at p. It passes over strings that are compared with something,
// are an index or the name of a string, or go to a function that is not a
// class helper. With frames, p is inside those brackets and the expression
// ends with them.
func (f *finder) expression(p int, kind Kind, frames []frame) {
	src := f.src[:min(len(f.src), p+maxExpression)]
	depth := len(frames)
	var outer argument
	operand := false // the last token was a value
	last := ""       // the last name or operator, or "string"
	spaced := false  // the last string ended in a space
	for ; p < len(src) && *f.left > 0; *f.left-- {
		c := src[p]
		if isSpace(c) {
			p++
			continue
		}
		if _, start := f.openQuote(p); start > 0 {
			end, next := f.literal(p)
			if next < 0 || operand && len(frames) == 0 {
				return
			}
			after := f.operator(next)
			named := (last == "{" || last == ",") && after == ":" && f.stringAfter(next, ':') > 0
			compared := isComparison(last) || last == "case" || isComparison(after)
			if !named && !compared && holdsClasses(frames) && !f.done[p] {
				when := f.when
				f.when = max(when, outer.when())
				for _, fr := range frames {
					f.when = max(f.when, fr.when, fr.argument.when())
				}
				if (last == "{" || last == ",") && after == ":" { // {"flex": on}
					f.when = max(f.when, Sometimes)
				}
				ps := f.glued(start, end, f.isJoin(last) && !spaced, f.isJoin(after) && f.gluedAfter(next))
				if f.code || f.hasQuoted(ps) {
					f.script(start, end, kind)
				} else {
					f.add(kind, f.words(ps, kind), f.chain(p, last == "+"))
				}
				f.when = when
				f.mark(p, next)
			}
			spaced = endsInSpace(f.src[start:end])
			p, operand, last = next, true, "string"
			continue
		}
		if isNameByte(c) || c == '.' && p+1 < len(src) && isNameByte(src[p+1]) {
			if operand && len(frames) == 0 && c != '.' && last != "]" {
				return // the next attribute or statement
			}
			q := p + 1
			for q < len(src) && (isNameByte(src[q]) || src[q] == '.' && !strings.HasPrefix(src[q:], "...")) {
				q++
			}
			if f.also.Values != nil && kind < Text && !operand && holdsClasses(frames) {
				f.note(p, q, last, spaced, frames)
			}
			last = strings.TrimPrefix(src[p:q], ".")
			operand = last != "return" && last != "case"
			p = q
			continue
		}
		op := f.operator(p)
		if op == "" {
			op = src[p : p+1]
		}
		switch op {
		case "(":
			fr := frame{inherit: true}
			if operand {
				fr = f.callFrame(last)
			}
			frames, operand = append(frames, fr), false
		case "[":
			index := operand && last != "map" && !isSpace(src[p-1]) // colors["red"]
			tested := searchRe.MatchString(f.src[max(f.closing(p), 0):])
			frames, operand = append(frames, frame{inherit: !index && !tested}), false
		case "{":
			if operand && len(frames) == 0 && isSpace(src[p-1]) {
				return // a block
			}
			fr := frame{inherit: last != ":" || !variantNamesRe.MatchString(src[max(p-40, 0):p])}
			if last == "=>" || last == ")" || operand && isSpace(src[p-1]) { // the body of a function
				fr.when = Unsure
			}
			frames, operand = append(frames, fr), false
		case ")", "]", "}":
			if len(frames) == 0 {
				return
			}
			frames, operand = frames[:len(frames)-1], true
			if len(frames) < depth || len(frames) == 0 && op == "}" {
				return
			}
		case ",", ";":
			if len(frames) == 0 {
				return
			}
			fr := &frames[len(frames)-1]
			if fr.after(op); fr.first {
				*fr = frame{}
			}
			operand = false
		default:
			if len(frames) > 0 {
				frames[len(frames)-1].after(op)
			} else {
				switch op {
				case "<", ">", "</", "/>", "=", "<>":
					if !f.whole && !f.isJoin(op) {
						return // the end of a tag
					}
				}
				if outer.after(op); outer.value {
					return
				}
			}
			operand = false
		}
		last = op
		p += len(op)
	}
}

var operators = [...]string{"===", "!==", "...", "==", "!=", "=~", "<=", ">=", "&&", "||", "??", "=>", ":=", "+=", "</", "/>", "<>",
	"(", ")", "[", "]", "{", "}", ",", ";", "+", "<", ">", "?", ":", "=", "~", "."}

// operator returns the operator or bracket at p, after any spaces.
func (f *finder) operator(p int) string {
	p = f.skipSpace(p)
	for _, op := range operators {
		if strings.HasPrefix(f.src[p:], op) {
			return op
		}
	}
	return ""
}

// isJoin reports whether an operator joins two strings. Most languages have a + for that,
// Twig and Jinja have a ~, Elixir has <> and PHP a dot.
func (f *finder) isJoin(op string) bool {
	return op == "+" || op == "~" || op == "<>" && f.hashes || op == "." && f.dots
}

func isComparison(op string) bool {
	switch op {
	case "==", "!=", "===", "!==", "=~", "<=", ">=":
		return true
	}
	return false
}

// stringAfter returns where the text starts of the string that follows the
// operator c after p, 0 when something else follows.
func (f *finder) stringAfter(p int, c byte) int {
	p = f.skipSpace(p)
	if p >= len(f.src) || f.src[p] != c {
		return 0
	}
	_, start := f.openQuote(f.skipSpace(p + 1))
	return start
}

// gluedAfter reports whether the string that ended at p is joined, by the
// operator after it, to something with no space in between: "bg-" + color,
// and not "flex" + (on ? " p-2" : "").
func (f *finder) gluedAfter(p int) bool {
	next := f.skipSpace(f.skipSpace(p) + len(f.operator(p)))
	end := next + 1
	if next < len(f.src) && f.src[next] == '(' {
		end = f.closing(next)
	}
	spaced := false
	for next < end {
		_, start := f.openQuote(next)
		if start == 0 {
			next++
			continue
		}
		stop, after := f.literal(next)
		if after < 0 || stop > start && !startsWithSpace(f.src[start:stop]) {
			return true
		}
		spaced = spaced || stop > start
		next = after
	}
	return !spaced
}

// gluedBefore is gluedAfter for the string that starts at p and the operator
// before it.
func (f *finder) gluedBefore(p int) bool {
	before := strings.TrimRight(f.src[:p], " \t\r\n")
	n := 1
	if strings.HasSuffix(before, "<>") {
		n = 2
	}
	if n > len(before) || !f.isJoin(before[len(before)-n:]) || strings.HasSuffix(before, "=~") {
		return false
	}
	before = strings.TrimRight(before[:len(before)-n], " \t\r\n")
	return before == "" || !isQuote(before[len(before)-1]) || !endsInSpace(before[:len(before)-1])
}

// literal returns where the text of the string at p ends, and where the
// source goes on after it: -1 when the string does not end.
func (f *finder) literal(p int) (end, next int) {
	quote, i := f.openQuote(p)
	for i < len(f.src) && i < p+maxExpression {
		switch {
		case strings.HasPrefix(f.src[i:], quote):
			return i, i + len(quote)
		case quote == "`" && f.goLike:
		case quote == "`" && strings.HasPrefix(f.src[i:], "${"):
			if i = f.closing(i + 1); i < 0 {
				return -1, -1
			}
			continue
		case f.isCode(i, quote[0]):
			if end := f.closing(i + 1); end > 0 {
				i = end
				continue
			}
		case f.src[i] == '\\':
			i++
		case f.src[i] == '\n' && quote != "`":
			return -1, -1
		}
		i++
	}
	*f.left -= (i - p) / 16
	return -1, -1
}

// closing returns the offset after the bracket that closes the {, [ or ( at p,
// or -1.
func (f *finder) closing(p int) int { return f.closingWithin(p, maxFilledIn) }

// closingWithin is closing for brackets that are at most size bytes long.
func (f *finder) closingWithin(p, size int) int {
	end := f.src[p] + 2 // } and ]
	if f.src[p] == '(' {
		end = ')'
	}
	if f.nested == maxNested {
		return -1
	}
	f.nested++
	defer func() { f.nested-- }()
	depth, i := 0, p
	for ; i < len(f.src) && i < p+size && *f.left > 0; i++ {
		switch f.src[i] {
		case f.src[p]:
			depth++
		case end:
			if depth--; depth == 0 {
				return i + 1
			}
		case '"', '\'', '`':
			if _, next := f.literal(i); next > 0 {
				i = next - 1
			} else if f.src[i] == '`' {
				return -1
			}
		case '\\':
			i++
		}
	}
	*f.left -= (i - p) / 16
	return -1
}

func (f *finder) skipSpace(p int) int {
	for p < len(f.src) && isSpace(f.src[p]) {
		p++
	}
	return p
}

// ---- any other quoted text ----

// isCode reports whether there is code at p in a string with these quotes, that has strings of
// its own: `a ${on ? `b` : "c"}`, or "a #{if on, do: "b"}" in Elixir.
func (f *finder) isCode(p int, quote byte) bool {
	if !strings.HasPrefix(f.src[p+1:], "{") {
		return false
	}
	return f.src[p] == '$' && quote == '`' && !f.goLike || f.src[p] == '#' && quote == '"' && f.hashes
}

// eachString calls use with where each string from start to end begins and ends, without its
// quotes. In a "..." or '...' a backslash can come before anything but a new line, and only
// the ones in backquotes go on there. Those in the code of a string come after it. depth is
// how many strings the text is in.
func (f *finder) eachString(start, end int, quote byte, depth int, use func(start, end int)) {
	const deepest = 3
	open := -1        // or where the text starts that is being read
	var code [][2]int // where there is some in it
	for i := start; i < end; i++ {
		switch c := f.src[i]; {
		case open < 0:
			n := strings.IndexByte(f.src[i:end], quote)
			if n < 0 {
				return
			}
			i += n
			open, code = i+1, nil
		case c == quote:
			use(open, i)
			open = -1
			for _, in := range code {
				f.eachString(in[0], in[1], quote, depth+1, use)
			}
		case depth < deepest && f.isCode(i, quote):
			if after := f.closing(i + 1); after > 0 && after <= end {
				code = append(code, [2]int{i + 2, after - 1})
				i = after - 1
			}
		case quote == '`':
		case c == '\n':
			open = -1
		case c == '\\':
			if i++; i < end && f.src[i] == '\n' {
				open = -1
			}
		}
	}
}

// quoted reads the strings that nothing above did.
func (f *finder) quoted() {
	var single []Word
	for _, quote := range []byte("\"'`") {
		f.eachString(0, len(f.src), quote, 0, func(start, end int) {
			text := f.src[start:end]
			if !strings.Contains(text, "-") || f.read(start-1, end+1) {
				return
			}
			ps := f.glued(start, end, f.gluedBefore(start-1), f.isJoin(f.operator(end+1)) && f.gluedAfter(end+1))
			if len(strings.Fields(text)) > 1 {
				f.add(Text, f.words(ps, Text), nil)
				return
			}
			one := *f
			one.lists = &[]List{}
			single = append(single, one.words(ps, Loose)...)
			for _, list := range *one.lists {
				single = append(single, list.Words...)
			}
		})
	}
	sort.Slice(single, func(i, j int) bool { return single[i].Pos < single[j].Pos })
	first := 0
	for i := range single {
		if i+1 < len(single) && strings.Count(f.src[single[i].Pos:single[i+1].Pos], "\n") <= 2 {
			continue
		}
		if words := single[first : i+1]; len(words) > 2 {
			f.add(Loose, words, nil)
		}
		first = i + 1
	}
}

func (f *finder) read(start, end int) bool {
	for _, d := range f.done[start:end] {
		if d {
			return true
		}
	}
	return false
}

func isQuote(c byte) bool { return c == '"' || c == '\'' || c == '`' }

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

func isNameByte(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func startsWithSpace(s string) bool {
	return s != "" && isSpace(s[0]) || strings.HasPrefix(s, `\n`) || strings.HasPrefix(s, `\t`)
}

func endsInSpace(s string) bool {
	return s != "" && isSpace(s[len(s)-1]) || strings.HasSuffix(s, `\n`) || strings.HasSuffix(s, `\t`)
}
