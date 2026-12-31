package classfind

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Project is the code of a project, to look up in it what the values are that
// class names are put together with.
type Project struct {
	files   []*source
	named   map[string][]mention // by name and the bracket after it
	exports map[string][]*source // see allExports
}

// source is a file. Its comments are blanked, which leaves the offsets as they
// are.
type source struct {
	finder
	name, folder string
	raw          string // the file as it is; what follows is there once it is read
	isRead       bool
	tops         []int                    // where the declarations at the top level start
	imports      map[string]string        // of a Go file: the folder of a package, by its name here
	packages     []string                 // and the paths of all
	names        map[string][]declaration // in JavaScript, once declared needs them
	others       map[string]imported      // the names in there from other files, once imported needs them
	set          map[place][]set          // where a declaration sets a name, once sets needs it
}

var packagesRe = lazyregexp.New(`(?m)^[ \t]*(?:import[ \t]+)?(?:(\w+)[ \t]+)?"([^"\n]+)"[ \t]*\r?$`)

// Add adds a file, unless it is not in UTF-8. Its name has forward slashes.
func (pr *Project) Add(name, src string) {
	if utf8.ValidString(src) {
		ext := path.Ext(name)
		pr.files = append(pr.files, &source{name: name, folder: path.Dir(name), raw: src, finder: finder{goLike: ext == ".go" || ext == ".templ"}})
		pr.named, pr.exports = map[string][]mention{}, nil
	}
}

func (s *source) read() *source {
	if s.isRead {
		return s
	}
	s.isRead = true
	left := 1<<20 + 8*len(s.raw)
	s.src, s.left = WithoutComments(s.raw), &left
	switch path.Ext(s.name) {
	case ".go", ".templ":
		s.tops = lineStarts(s.src, "func", "templ", "css", "script", "var", "const", "type")
	case ".js", ".mjs", ".cjs", ".jsx", ".ts", ".mts", ".cts", ".tsx":
		s.tops = lineStarts(s.src, "export", "default", "async", "function", "class", "const", "let", "var")
	} // the others are templates, or components with a script in them
	if s.goLike {
		s.imports = map[string]string{}
		head := len(s.src)
		if len(s.tops) > 0 {
			head = s.tops[0]
		}
		for _, m := range packagesRe.FindAllStringSubmatch(s.src[:head], -1) {
			folder := path.Base(m[2])
			if m[1] == "" {
				m[1] = folder
			}
			s.imports[m[1]] = folder
			s.packages = append(s.packages, m[2])
		}
	}
	return s
}

// has reports whether a file has a text in it, and reads the file if so.
func (s *source) has(text string) bool {
	return strings.Contains(s.raw, text) && strings.Contains(s.read().src, text)
}

// lineStarts returns the offsets of the lines that start with one of the words.
func lineStarts(src string, words ...string) (out []int) {
	for start := 0; ; {
		end := start
		for end < len(src) && isNameByte(src[end]) {
			end++
		}
		if slices.Contains(words, src[start:end]) {
			out = append(out, start)
		}
		n := strings.IndexByte(src[end:], '\n')
		if n < 0 {
			return out
		}
		start = end + n + 1
	}
}

// Values returns the strings that a value in a file can be, as far as the code
// says so plainly. A name is followed to where the function sets it, to the
// arguments in the calls of the function or templ component, or to a constant;
// a field to the structs that have it, colors[kind] to all that is in the map,
// and a call to what the function returns.
//
// all is false when the value can be something else as well. A string that the
// function compares the value with is always left out: it may do something else
// for it than to put a name together.
func (pr *Project) Values(file string, v Value) (values []string, all bool) {
	i := slices.IndexFunc(pr.files, func(s *source) bool { return s.name == file })
	if i < 0 || v.End == 0 || v.End > len(pr.files[i].raw) {
		return nil, false
	}
	l := lookup{Project: pr, known: map[place]answer{}, left: maxSteps}
	found, all := l.value(pr.files[i].read(), v.Start, v.End, nil)
	for _, lit := range found {
		if text := lit.text(); lit.kind == objectPart {
			all = false
		} else if !slices.Contains(values, text) {
			values = append(values, text)
		}
	}
	return values, all && l.left > 0
}

// Imports reports whether a Go file or templ component imports the package in a
// folder, going by the end of its path.
func (pr *Project) Imports(folder string) bool {
	return slices.ContainsFunc(pr.files, func(s *source) bool {
		return s.goLike && s.has("/"+folder+`"`) && slices.ContainsFunc(s.packages, func(p string) bool { return strings.HasSuffix(p, "/"+folder) })
	})
}

var buildRe = lazyregexp.New(`(?m)^//go:generate[ \t].*\bbuild[ \t](.*)$`)

// Builds reports whether go generate builds the package in a folder, as Go Web
// does with the code of a page:
//
//	//go:generate go tool goweb build --out static ./page
//
// The folder is in the form of the names that Add gets.
func (pr *Project) Builds(folder string) bool {
	return slices.ContainsFunc(pr.files, func(s *source) bool {
		if path.Ext(s.name) != ".go" || !strings.Contains(s.raw, "//go:generate") {
			return false
		}
		for _, m := range buildRe.FindAllStringSubmatch(s.raw, -1) {
			for _, arg := range strings.Fields(m[1]) {
				if !strings.HasPrefix(arg, ".") {
					continue // an option, or a package elsewhere
				}
				arg, isAll := strings.CutSuffix(arg, "/...")
				if arg = path.Join(s.folder, arg); arg == folder || isAll && strings.HasPrefix(folder, strings.TrimSuffix(arg, "/")+"/") {
					return true
				}
			}
		}
		return false
	})
}

// Named returns the names of files in the strings of those of the files that ask
// is true for, outside comments: toast.js of "/js/toast.js?v=1", and toast of
// "./toast" but not of "toast".
func (pr *Project) Named(ask func(file string) bool) map[string]bool {
	names := map[string]bool{}
	for _, s := range pr.files {
		if !ask(s.name) {
			continue
		}
		for _, text := range strings.FieldsFunc(s.read().src, func(r rune) bool { return r <= ' ' || strings.ContainsRune("\"'`", r) }) {
			folder := strings.LastIndexByte(text, '/')
			if name := text[folder+1:]; folder >= 0 || strings.Contains(name, ".") {
				if i := strings.IndexAny(name, "?#"); i > 0 && strings.Contains(name[:i], ".") {
					name = name[:i]
				}
				names[name] = true
			}
		}
	}
	return names
}

// ---- operands ----

type partKind int

const (
	textPart   partKind = iota // "red", without the quotes
	numberPart                 // 5
	objectPart                 // the {...} of map[string]string{...} and Props{...} and, in JavaScript, [...]
	namePart                   // color
	fieldPart                  // .Color
	indexPart                  // [kind]
	argsPart                   // (a, b)
	otherPart                  // any other expression, such as on && "red"
)

// part is a part of an operand: ui.Color(kind) is a name, a field and args.
type part struct {
	kind       partKind
	start, end int
}

func (s *source) text(p part) string { return s.src[p.start:p.end] }

// literal is a text, a number or an object.
type literal struct {
	*source
	part
}

func (l literal) text() string { return l.source.text(l.part) }

var (
	numberRe = lazyregexp.New(`^\d+(?:\.\d+)?`)
	objectRe = lazyregexp.New(`^(?:map\[\w+(?:\.\w+)?\]|\[(?:\d*|\.\.\.)\])*\*?(?:\w+(?:\.\w+)?)?\{`)
	endRe    = lazyregexp.New(`^[ \t]*(?:$|[,;)}\]:\r\n{]|[%?]>|-?%}|-}})`)
	choiceRe = lazyregexp.New("^[^\"'`?{},;\n]*(?:(?:\"[^\"\\\\\n]*\"|'[^'\\\\\n]*')[^\"'`?{},;\n]*)?\\?\\s*(\"[^\"\\\\\n]*\"|'[^'\\\\\n]*')\\s*:\\s*(\"[^\"\\\\\n]*\"|'[^'\\\\\n]*')")
)

// operands returns the parts of the operand at p, or of both in
// on ? "red" : "blue". It returns nil when there is more to the expression.
// end is where that ends, 0 when it is not known.
func (s *source) operands(p, end int) [][]part {
	brackets := 0
	for p = s.skipSpace(p); p < len(s.src) && strings.IndexByte("&*(", s.src[p]) >= 0; p = s.skipSpace(p + 1) {
		if s.src[p] == '(' {
			brackets++
		}
	}
	const longest = 1 << 10 // of on ? "red" : "blue"
	var out [][]part
	if m := choiceRe.FindStringSubmatchIndex(s.src[p:min(len(s.src), p+longest)]); m != nil && !s.goLike && !isOpen(s.src[p:p+m[2]]) {
		out = [][]part{{{textPart, p + m[2] + 1, p + m[3] - 1}}, {{textPart, p + m[4] + 1, p + m[5] - 1}}}
		p += m[1]
	} else {
		var parts []part
		if parts, p = s.operand(p); parts == nil {
			return nil
		}
		out = [][]part{parts}
	}
	for ; brackets > 0; brackets-- {
		if p = s.skipSpace(p); p >= len(s.src) || s.src[p] != ')' {
			return nil
		}
		p++
	}
	if p != end && !endRe.MatchString(s.src[p:]) {
		return nil
	}
	return out
}

// isOpen reports whether a bracket in a piece of code closes after it: pick(on ? "red" : "blue").
func isOpen(code string) bool { return strings.Count(code, "(") > strings.Count(code, ")") }

// operand returns the parts of one operand and where it ends.
func (s *source) operand(p int) (parts []part, end int) {
	if p >= len(s.src) {
		return nil, p
	}
	add := func(kind partKind, start, end, next int) {
		parts, p = append(parts, part{kind, start, end}), next
	}
	rest := s.src[p:min(len(s.src), p+200)]
	open := ""
	if s.goLike {
		open = objectRe.FindString(rest)
	} else if rest[0] == '{' || rest[0] == '[' {
		open = rest[:1]
	}
	if _, start := s.openQuote(p); start > 0 {
		end, next := s.literal(p)
		if next < 0 || strings.Contains(s.src[start:end], `\`) || !s.goLike && strings.Contains(s.src[start:end], "${") {
			return nil, p
		}
		add(textPart, start, end, next)
	} else if open != "" {
		start := p + len(open) - 1
		if strings.HasSuffix(open, "struct{") {
			if start = s.closing(start); start < 0 || start >= len(s.src) || s.src[start] != '{' {
				return nil, p
			}
		}
		end := s.closingWithin(start, maxExpression)
		if end < 0 {
			return nil, p
		}
		add(objectPart, start, end, end)
	} else if m := numberRe.FindString(rest); m != "" {
		add(numberPart, p, p+len(m), p+len(m))
	} else if end := s.nameEnd(p); end > p {
		add(namePart, p, end, end)
	} else {
		return nil, p
	}
	for p < len(s.src) {
		switch {
		case s.src[p] == '.' || strings.HasPrefix(s.src[p:], "?."):
			start := p + strings.IndexByte(s.src[p:], '.') + 1
			end := s.nameEnd(start)
			if end == start {
				return nil, p
			}
			add(fieldPart, start, end, end)
		case s.src[p] == '[' || s.src[p] == '(':
			kind := indexPart
			if s.src[p] == '(' {
				kind = argsPart
			}
			end := s.closing(p)
			if end < 0 {
				return nil, p
			}
			add(kind, p, end, end)
		default:
			return parts, p
		}
	}
	return parts, p
}

func (s *source) nameEnd(p int) int {
	for p < len(s.src) && isNameByte(s.src[p]) {
		p++
	}
	return p
}

// element is an element of an object.
type element struct {
	key string // Color of Color: "red", red of "red": 1
	pos int    // where the value is
}

// openKeyRe matches the start of a key in brackets: {Small, Red}: in Go, and [Size.Small]: in
// JavaScript.
var openKeyRe = lazyregexp.New(`^(?:(?:\w+(?:\.\w+)?)?\{|\[)`)

var keyRe = lazyregexp.New(`^(?:[\w$.]+|"[^"\\\n]*"|'[^'\\\n]*')\s*:\s*`)

func (l literal) elements() (list []element, ok bool) {
	for p := l.start + 1; ; {
		if p = l.skipSpace(p); p >= l.end-1 {
			return list, true
		}
		end := l.argument(p)
		if end < 0 {
			return nil, false
		}
		e := element{pos: p}
		if m := keyRe.FindString(l.src[p:end]); m != "" {
			e = element{unquoted(strings.TrimRight(m, ": \t\r\n")), p + len(m)}
		} else if m := openKeyRe.FindString(l.src[p:end]); m != "" && (m == "[") != l.goLike {
			if next := l.closingWithin(p+len(m)-1, maxExpression); next > 0 && next < end {
				if next = l.skipSpace(next); next < end && l.src[next] == ':' {
					e = element{l.src[p:next], l.skipSpace(next + 1)}
				}
			}
		}
		list = append(list, e)
		if p = end; l.src[p] == ',' {
			p++
		}
	}
}

func unquoted(s string) string { return strings.Trim(s, `"'`) }

// ---- functions ----

// function is a function or templ component in Go code.
type function struct {
	*source
	start, body, end   int
	receiver, typ, own string // b, Badge and Color of func (b Badge) Color(...)
	params             []string
}

var headerRe = lazyregexp.New(`^(?:func|templ)\s+(?:\(\s*(?:(\w+)\s+)?\*?(\w+)(?:\[[^\]]*\])?\s*\)\s*)?(\w+)\(`)

// around returns the declaration at the top level that p is in, or the whole of
// a file that has none.
func (s *source) around(p int) (start, end int) {
	i, found := slices.BinarySearch(s.tops, p)
	if found {
		i++
	}
	if end = len(s.src); i < len(s.tops) {
		end = s.tops[i]
	}
	if i > 0 {
		start = s.tops[i-1]
	}
	return start, end
}

// function returns the function whose declaration starts at start, if one does.
func (s *source) function(start int) (fn function, ok bool) {
	m := headerRe.FindStringSubmatch(s.src[start:])
	if m == nil || !s.goLike {
		return fn, false
	}
	open := start + len(m[0]) - 1
	fn = function{source: s, start: start, body: s.closing(open), receiver: m[1], typ: m[2], own: m[3]}
	if fn.body < 0 {
		return fn, false
	}
	_, fn.end = s.around(start)
	for _, p := range s.list(open) {
		param := strings.Fields(s.src[p.Start:p.End])[0]
		if strings.Contains(s.src[p.Start:p.End], "...") {
			param = "" // it is a list
		}
		fn.params = append(fn.params, param)
	}
	return fn, true
}

// list returns what is in the brackets that open at p, up to each comma.
func (s *source) list(p int) []Value {
	first := s.skipSpace(p + 1)
	end := s.argument(first)
	if end <= first {
		return nil
	}
	return append([]Value{s.trimmed(first, end)}, s.arguments(end)...)
}

// mention is a place in Go code where a function or type is declared or used.
type mention struct {
	*source
	pos      int
	pkg      string // ui of ui.Badge
	declares bool   // a function: func Badge(
	method   bool   // or a method: func (b Badge) Color(
}

// mentions returns the places where a bracket follows a name: Badge( or Props{.
func (pr *Project) mentions(name string, bracket byte) []mention {
	key := name + string(bracket)
	list, ok := pr.named[key]
	if ok {
		return list
	}
	for _, s := range pr.files {
		if !s.goLike || !s.has(key) {
			continue
		}
		for i := 0; ; i += len(key) {
			j := strings.Index(s.src[i:], key)
			if j < 0 {
				break
			}
			if i += j; i > 0 && isNameByte(s.src[i-1]) {
				continue
			}
			m := mention{source: s, pos: i}
			line := s.src[strings.LastIndexByte(s.src[:i], '\n')+1 : i]
			switch {
			case line == "func " || line == "templ ":
				m.declares = true
			case methodRe.MatchString(line):
				m.method = true
			case strings.HasSuffix(line, "."):
				if m.pkg = packageRe.FindString(line); m.pkg == "" {
					continue // a method of something
				}
				m.pkg = strings.TrimRight(m.pkg, ".")
			}
			list = append(list, m)
		}
	}
	pr.named[key] = list
	return list
}

var (
	methodRe  = lazyregexp.New(`^(?:func|templ) \([^)]*\) $`)
	packageRe = lazyregexp.New(`\b\w+\.$`)
)

// isIn reports whether what is used here is declared in a folder.
func (m mention) isIn(folder string) bool {
	if m.pkg == "" {
		return m.folder == folder
	}
	return m.imports[m.pkg] == path.Base(folder)
}

// ---- values ----

// place is what a lookup can get to again and again: a function, one of its parameters, or a
// name at the top level.
type place struct {
	*source
	pos  int
	name string
}

// answer is what a lookup found there.
type answer struct {
	found []literal
	all   bool
}

// lookup finds the literals that an expression can be.
type lookup struct {
	*Project
	known      map[place]answer
	left       int // steps
	depth      int
	isSpecial  bool // what it found last holds only for the way that it took: for a call, or at a depth
	forClasses bool // it is for Follow, which reads any expression itself
}

const (
	maxSteps = 1000
	maxDepth = 8
)

// call is a call that the lookup followed into a function.
type call struct {
	function
	args []Value
	from *source // where the call is
	up   *call   // of the function that it is in
}

// once returns what find does, which it calls only once for a place if the answer is the same
// for all that get there. A project can use a function thousands of times.
func (l *lookup) once(at place, find func() ([]literal, bool)) ([]literal, bool) {
	if known, ok := l.known[at]; ok {
		return known.found, known.all
	}
	left, isSpecial := l.left, l.isSpecial
	l.left, l.isSpecial = maxSteps, false
	found, all := find()
	if !l.isSpecial {
		l.known[at] = answer{slices.Clip(found), all}
	}
	l.left, l.isSpecial = left-(maxSteps-l.left), l.isSpecial || isSpecial
	return found, all
}

// value looks up the expression at p, which ends at end if that is not 0. in is
// the call of the function that it is in, nil for any.
func (l *lookup) value(s *source, p, end int, in *call) (found []literal, all bool) {
	if l.left--; l.left < 0 || l.depth > maxDepth {
		l.isSpecial = l.isSpecial || l.depth > maxDepth
		return nil, false
	}
	l.depth++
	defer func() { l.depth-- }()
	ways := s.operands(p, end)
	if l.forClasses && len(ways) == 0 {
		return []literal{{s, part{otherPart, p, max(p, end)}}}, false
	}
	all = len(ways) > 0
	for _, parts := range ways {
		more, ok := l.operand(s, parts, in)
		found, all = append(found, more...), all && ok
	}
	return found, all
}

func (l *lookup) operand(s *source, parts []part, in *call) ([]literal, bool) {
	base, last := parts[:len(parts)-1], parts[len(parts)-1]
	switch last.kind {
	case namePart, fieldPart:
		return l.variable(s, parts, in)
	case argsPart:
		return l.returned(s, base, last, in)
	case indexPart:
		objects, all := l.operand(s, base, in)
		key := strings.TrimSpace(s.src[last.start+1 : last.end-1])
		if _, start := s.openQuote(last.start + 1); start > 0 {
			return l.elements(objects, all, unquoted(key), in)
		}
		return l.elements(objects, all, "", in)
	}
	return []literal{{s, last}}, true
}

// variable returns what a name or field can be: what the function sets it to
// and, unless it declares it, what it is from elsewhere.
func (l *lookup) variable(s *source, parts []part, in *call) (found []literal, all bool) {
	written := s.src[parts[0].start:parts[len(parts)-1].end]
	start, end := s.around(parts[0].start)
	sets, ok := s.sets(written, start, end, parts[0].start)
	if !ok {
		return nil, false
	}
	all = true
	declared := false
	for _, set := range sets {
		declared = declared || set.declares
		if set.pos == 0 || set.declares && len(sets) > 1 && !l.forClasses { // which may replace it every time
			all = false
			continue
		}
		more, ok := l.value(s, set.pos, 0, in)
		if set.ranges {
			more, ok = l.elements(more, ok, "", in)
		}
		found, all = append(found, more...), all && ok
	}
	if all && !declared { // otherwise that can be replaced by what is not known
		more, ok := l.elsewhere(s, parts, start, in)
		found, all = append(found, more...), ok
	}
	return slices.DeleteFunc(found, func(lit literal) bool { return s.compares(start, end, written, lit) }), all
}

// elsewhere returns what a name or field is outside the function that starts at
// start.
func (l *lookup) elsewhere(s *source, parts []part, start int, in *call) ([]literal, bool) {
	first, last := s.text(parts[0]), parts[len(parts)-1]
	if last.kind == fieldPart {
		if folder := s.imports[first]; folder != "" && len(parts) == 2 {
			return l.once(place{name: folder + "." + s.text(last)}, func() ([]literal, bool) {
				return l.global(s.text(last), func(f *source) bool { return path.Base(f.folder) == folder })
			})
		}
		objects, all := l.operand(s, parts[:len(parts)-1], in)
		return l.elements(objects, all, s.text(last), in)
	}
	if !s.goLike {
		if !l.forClasses {
			return nil, false
		}
		if from, d, ok := l.stands(s, first, parts[0].start); ok && !d.isFunction {
			return l.value(from, d.value, 0, nil)
		}
		return nil, false
	}
	if fn, ok := s.function(start); ok {
		if i := slices.Index(fn.params, first); i >= 0 {
			return l.parameter(fn, i, in)
		}
		if first == fn.receiver {
			return l.objects(fn), false
		}
	}
	return l.once(place{name: s.folder + "/." + first}, func() ([]literal, bool) {
		return l.global(first, func(f *source) bool { return f.folder == s.folder })
	})
}

// elements returns what the elements of objects are: those with a key or, when
// that is "", all.
func (l *lookup) elements(objects []literal, all bool, key string, in *call) (found []literal, _ bool) {
	for _, o := range objects {
		if o.kind != objectPart {
			all = false
			continue
		}
		list, ok := o.elements()
		if key != "" {
			list = slices.DeleteFunc(list, func(e element) bool { return e.key != key })
			ok = len(list) > 0
		}
		all = all && ok
		for _, e := range list {
			more, ok := l.value(o.source, e.pos, 0, in.of(o))
			found, all = append(found, more...), all && ok
		}
	}
	return found, all
}

// of returns the call that the lookup came through into the function with o in
// it, nil when there is none.
func (in *call) of(o literal) *call {
	for ; in != nil; in = in.up {
		if in.source == o.source && in.start <= o.start && o.start < in.end {
			return in
		}
	}
	return nil
}

// parameter returns what a function gets for its parameter i.
func (l *lookup) parameter(fn function, i int, in *call) (found []literal, all bool) {
	if in != nil && in.source == fn.source && in.start == fn.start {
		l.isSpecial = true
		if i >= len(in.args) {
			return nil, false
		}
		return l.value(in.from, in.args[i].Start, in.args[i].End, in.up)
	}
	if fn.typ != "" {
		return nil, false // x.Color(...) can be another type's
	}
	return l.once(place{fn.source, fn.start, fn.params[i]}, func() (found []literal, all bool) {
		calls := 0
		all = true
		for _, m := range l.mentions(fn.own, '(') {
			if m.declares || m.method || !m.isIn(fn.folder) {
				continue
			}
			calls++
			args := m.list(m.pos + len(fn.own))
			if i >= len(args) {
				all = false
				continue
			}
			more, ok := l.value(m.source, args[i].Start, args[i].End, nil)
			found, all = append(found, more...), all && ok
		}
		return found, all && calls > 0
	})
}

// objects returns the values that the code has of a method's type: Badge{...}.
func (l *lookup) objects(fn function) (found []literal) {
	for _, m := range l.mentions(fn.typ, '{') {
		open := m.pos + len(fn.typ)
		if end := m.closingWithin(open, maxExpression); end > 0 && m.isIn(fn.folder) {
			found = append(found, literal{m.source, part{objectPart, open, end}})
		}
	}
	return found
}

// global returns what a constant or variable of a package is.
func (l *lookup) global(name string, isIn func(*source) bool) (found []literal, all bool) {
	re := regexp.MustCompile(`(?m)^(?:(?:const|var)[ \t]+|[ \t]+)` + regexp.QuoteMeta(name) + `(?:[ \t]+[\w.\[\]*]+)?[ \t]*=[ \t]*`)
	count := 0
	for _, s := range l.files {
		if !s.goLike || !isIn(s) || !s.has(name) {
			continue
		}
		for _, m := range re.FindAllStringIndex(s.src, -1) {
			if start, _ := s.around(m[0]); !strings.HasPrefix(s.src[start:], "const") && !strings.HasPrefix(s.src[start:], "var") {
				continue
			}
			count++
			found, all = l.value(s, m[1], 0, nil)
		}
	}
	if count != 1 {
		return nil, false
	}
	return found, all
}

var returnRe = lazyregexp.New(`\breturn\b`)

// returned returns what the function that is called gives back.
func (l *lookup) returned(s *source, called []part, with part, in *call) (found []literal, all bool) {
	args := s.list(with.start)
	name := s.src[called[0].start:called[len(called)-1].end]
	switch name {
	case "string", "int", "strconv.Itoa", "fmt.Sprint", "String":
		if len(args) != 1 {
			return nil, false
		}
		return l.value(s, args[0].Start, args[0].End, in)
	}
	if !s.goLike && l.forClasses {
		return l.returnedInScript(s, name, called[0].start, args)
	}
	own := s.text(called[len(called)-1])
	pkg := s.imports[s.text(called[0])]
	var fns []function
	for _, m := range l.mentions(own, '(') {
		switch {
		case len(called) == 1 && m.declares && m.folder == s.folder:
		case len(called) == 2 && pkg != "" && m.declares && path.Base(m.folder) == pkg:
		case len(called) > 1 && pkg == "" && m.method:
		default:
			continue
		}
		if fn, ok := m.function(strings.LastIndexByte(m.src[:m.pos], '\n') + 1); ok {
			fns = append(fns, fn)
		}
	}
	if len(fns) != 1 {
		return nil, false
	}
	fn := fns[0]
	return l.once(place{source: fn.source, pos: fn.start}, func() (found []literal, all bool) {
		body := fn.src[fn.body:fn.end]
		if strings.Contains(body, "func(") {
			return nil, false
		}
		all = true
		into := &call{fn, args, s, in}
		returns := returnRe.FindAllStringIndex(body, -1)
		for _, m := range returns {
			more, ok := l.value(fn.source, fn.body+m[1], 0, into)
			found, all = append(found, more...), all && ok
		}
		return found, all && len(returns) > 0
	})
}

// set is a place where a variable or field gets a value.
type set struct {
	at       int  // where the name is
	pos      int  // of the value, 0 when it is not plain to see
	declares bool // this is where the variable is declared
	ranges   bool // the value is each element of what is at pos
	counts   bool // it is counted up
}

var (
	setRe     = lazyregexp.New(`^(\s*:\s*[\w.<>\[\]]+|[ \t]+[\w.\[\]*]+)?(?:\s*(:=)|\s+(=)(?:[^=>]|$))`)
	tupleRe   = lazyregexp.New(`^\s*(?:,\s*[\w$]+\s*)+:?=[^=]`)
	stepRe    = lazyregexp.New(`^\s*(?:\+\+|--|[-+*/%|&^]=)`)
	rangeRe   = lazyregexp.New(`^\s*range\b`)
	keywordRe = lazyregexp.New(`(?:^|[^\w$.])(?:var|let|const)$`)
)

// isOnlyUsed reports whether what follows a name can't set it. That is so for most, and the
// expressions above take longer to find it out.
func isOnlyUsed(after string) bool {
	if after != "" && strings.IndexByte(".]", after[0]) >= 0 {
		return true
	}
	next := strings.TrimLeft(after, " \t\r\n\f")
	return next == "" || strings.IndexByte(");(}<>?!{\"'`", next[0]) >= 0
}

// sets returns where src[start:end] sets a variable or field. In Go and
// JavaScript only what is before p counts. ok is false when that does not say
// what the values are: it is counted up, or there are two of that name.
func (s *source) sets(written string, start, end, p int) (list []set, ok bool) {
	key := place{pos: start, name: written}
	all, isKnown := s.set[key]
	if !isKnown {
		all = s.allSets(written, start, end)
		if s.set == nil {
			s.set = map[place][]set{}
		}
		s.set[key] = all
	}
	declared := 0
	for _, one := range all {
		switch {
		case one.at >= p && len(s.tops) > 0:
			return list, declared < 2
		case one.counts:
			return nil, false
		case one.declares:
			declared++
		}
		list = append(list, one)
	}
	return list, declared < 2
}

func (s *source) allSets(written string, start, end int) (list []set) {
	for i := start; ; i += len(written) {
		j := strings.Index(s.src[i:end], written)
		if j < 0 {
			return list
		}
		i += j
		const longest = 1 << 9 // from a name to the = after it
		after := s.src[i+len(written) : min(end, i+len(written)+longest)]
		if i > 0 && (isNameByte(s.src[i-1]) || s.src[i-1] == '.') || after != "" && isNameByte(after[0]) {
			continue
		}
		before := strings.TrimRight(s.src[start:i], " \t\r\n")
		if isOnlyUsed(after) && !strings.HasSuffix(before, "&") {
			continue
		}
		if stepRe.MatchString(after) {
			list = append(list, set{at: i, counts: true})
			continue
		}
		if tupleRe.MatchString(after) || strings.HasSuffix(before, "&") {
			list = append(list, set{at: i})
			continue
		}
		m := setRe.FindStringSubmatchIndex(after)
		if m == nil {
			continue
		}
		keyword := keywordRe.MatchString(before[max(0, len(before)-8):])
		if m[2] >= 0 && !keyword {
			continue // color of f(color string) (x = ...
		}
		one := set{at: i, declares: keyword || m[4] >= 0, pos: i + len(written) + max(m[5], m[7])}
		isSecond := strings.HasSuffix(before, ",")
		if r := rangeRe.FindString(s.src[one.pos:end]); r != "" && isSecond {
			one.pos, one.ranges = one.pos+len(r), true
		} else if r != "" || isSecond {
			one.pos = 0
		}
		list = append(list, one)
	}
}

var caseRe = lazyregexp.New(`\bcase\b[^:]*$`)

// isCompared reports whether code compares something with a text.
func isCompared(src, text string) bool {
	const spaces = " \t\r\n\f"
	isEqual := func(op string) bool { return op == "==" || op == "!=" }
	for at := 0; at <= len(src); at++ {
		i := strings.Index(src[at:], text)
		if i < 0 {
			return false
		}
		at += i
		end := at + len(text)
		if at == 0 || !isQuote(src[at-1]) || end == len(src) || !isQuote(src[end]) {
			continue
		}
		if after := strings.TrimLeft(src[end+1:], spaces); len(after) > 1 && isEqual(after[:2]) {
			return true
		}
		before := src[:at-1]
		if op := strings.TrimRight(before, spaces); len(op) > 1 && isEqual(op[len(op)-2:]) {
			return true
		}
		if line := before[strings.LastIndexByte(before, '\n')+1:]; strings.Contains(line, "case") && caseRe.MatchString(line) {
			return true
		}
	}
	return false
}

// compares reports whether src[start:end] compares a variable or field with a
// literal or, if that is a number, may do so.
func (s *source) compares(start, end int, written string, l literal) bool {
	src, value := s.src[start:end], regexp.QuoteMeta(l.text())
	isThere := strings.Contains(src, l.text()) // most are not, and an expression takes longer to find that out
	switch l.kind {
	case textPart:
		return isThere && isCompared(src, l.text())
	case numberPart:
		if l.text() == "0" || isThere && regexp.MustCompile(`(?:[=!]=\s*|\bcase\b[^:\n]*\b)`+value+`\b`).MatchString(src) {
			return true
		}
		for _, m := range regexp.MustCompile(`\b`+regexp.QuoteMeta(written)+`\s*[<>]=?\s*([\w.]+)`).FindAllStringSubmatch(src, -1) {
			if m[1] != "0" && m[1] != "1" {
				return true
			}
		}
	}
	return false
}
