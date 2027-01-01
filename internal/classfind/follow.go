package classfind

import (
	"path"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/workers"
)

// This file follows names from a class attribute to the strings that they stand for:
//
//	var sizes = map[Size]string{Small: "text-sm", Large: "text-lg"}
//
//	templ Button(size Size) {
//		<button class={ "font-bold", sizes[size] }>{ children... }</button>
//	}
//
// Find reads "font-bold" as a class, because it is in the attribute. "text-sm" could be anything,
// if it weren't for the place that it gets to.

// note keeps the value at p, whose first name ends at q, for Follow. It leaves out what gives no
// classes, or what Find reads anyway. last is what comes before it, and frames the brackets
// around it.
func (f *finder) note(p, q int, last string, spaced bool, frames []frame) {
	name := f.src[p:q]
	switch name {
	case "return", "if", "else", "case", "range", "for", "in", "new", "await", "typeof", "async", "func", "function", "class", "string", "map",
		"true", "false", "nil", "null", "undefined", "this":
		return
	}
	switch {
	case name[0] == '.' || name[0] >= '0' && name[0] <= '9' || p > 0 && f.src[p-1] == '\\':
		return
	case last == "!" || isComparison(last) || f.isJoin(last) && !spaced: // a condition, or a part of a name
		return
	case slices.ContainsFunc(frames, func(fr frame) bool { return fr.keys }):
		return
	case len(frames) > 0 && frames[len(frames)-1].value: // the condition of {"flex": isOpen}
		return
	}
	end := f.operand(p)
	if end <= p {
		return
	}
	if f.src[end-1] != ')' && namedForClassesRe.MatchString(f.src[p:end]) {
		return // Find reads these where they get their value
	}
	if q < len(f.src) && (f.src[q] == '(' || f.src[q] == '`') {
		if fr := f.callFrame(name); (fr.inherit || fr.classes) && !fr.keys {
			return // what it gets is noted by itself
		}
	}
	switch after := f.operator(end); after {
	case "?", "&&", "=>", "=", ":=", "+=", "{":
		return
	case ":":
		if last != "?" {
			return
		}
	default:
		if isComparison(after) || f.isJoin(after) && f.gluedAfter(end) {
			return
		}
	}
	*f.also.Values = append(*f.also.Values, Value{p, end})
}

// namedForClassesRe matches a name whose values Find reads wherever it gets them.
var namedForClassesRe = lazyregexp.New(`(?:[cC]lass(?:es|Names?|List)?|CLASS(?:ES|_NAMES?)?|[cC]ls)$`)

// returnsClasses reports whether a function gives back classes for something else, going by its
// name: sizeClasses(size), and not Classes("flex").
func returnsClasses(name string) bool {
	last := name[strings.LastIndexByte(name, '.')+1:]
	at := classNameRe.FindStringIndex(last)
	return at != nil && at[0] > 0 && last != "SafeClass"
}

// CanLead reports whether Follow can get from one file to another, going by their extensions.
func CanLead(from, to string) bool {
	isGo := func(ext string) bool { return ext == ".go" || ext == ".templ" }
	from, to = path.Ext(from), path.Ext(to)
	return isGo(from) && isGo(to) || hasScript(from) && hasScript(to)
}

// LeadingTo returns the files that Follow can get to some from, so that only these need to be
// looked at. In JavaScript they import a name from one of them, or from a file that does. In Go they
// are all, because the value of a parameter is wherever something is called.
func (pr *Project) LeadingTo(files []string) (all []string) {
	type way struct {
		*source
		from string
	}
	importing := map[string][]way{} // by the names that they import
	pr.inScripts(namesFromRe, func(s *source, m []string) {
		for _, one := range importsIn(m) {
			importing[one.name] = append(importing[one.name], way{s, one.from})
		}
	})
	exported := map[string][]string{} // the names by the file that has them
	for name, all := range pr.allExports() {
		for _, s := range all {
			exported[s.name] = append(exported[s.name], name)
		}
	}
	for _, s := range pr.files {
		if s.goLike && slices.ContainsFunc(files, func(file string) bool { return CanLead(s.name, file) }) {
			all = append(all, s.name)
		}
	}
	seen := map[string]bool{}
	for todo := slices.Clone(files); len(todo) > 0; todo = todo[1:] {
		for _, name := range exported[todo[0]] {
			for _, w := range importing[name] {
				if !seen[w.name] && (len(pr.exports[name]) == 1 || w.reaches(w.from, todo[0])) { // as in stands
					seen[w.name] = true
					all, todo = append(all, w.name), append(todo, w.name)
				}
			}
		}
	}
	return all
}

// Follow returns the lists of classes that values can be, as far as the code says so plainly. The
// values are those of Also.Values, and both are by the names of the files. Each list comes once,
// also when several values lead to it.
func (pr *Project) Follow(values map[string][]Value) map[string][]List {
	type target struct {
		*source
		Value
	}
	var todo []target
	for _, s := range pr.files {
		for _, v := range values[s.name] {
			if v.End > 0 && v.End <= len(s.raw) {
				todo = append(todo, target{s, v})
			}
		}
	}
	found := map[string][]List{}
	finders := map[*source]*finder{}
	known := map[place]answer{}
	for ; len(todo) > 0; todo = todo[1:] {
		from := todo[0]
		l := lookup{Project: pr, known: known, left: maxSteps, forClasses: true}
		all, _ := l.value(from.read(), from.Start, from.End, nil)
		for _, lit := range all {
			if lit.source == from.source && lit.start == from.Start || lit.kind == numberPart {
				continue // it leads nowhere
			}
			f := finders[lit.source]
			if f == nil {
				f = newFinder(path.Ext(lit.name), lit.src)
				f.whole = true
				finders[lit.source] = f
			}
			start, end := lit.start, lit.end
			if lit.kind == textPart { // with its quotes
				start, end = start-1, end+1
				if lit.src[end-1] == '\\' {
					start, end = start-1, end+1
				}
			}
			if start = f.skipSpace(start); start >= len(f.src) || f.done[start] {
				continue
			}
			var more []Value
			inner := *f
			inner.lists, inner.value, inner.also.Values = &[]List{}, start, &more
			if end > start {
				inner.src = f.src[:end]
			}
			inner.expression(start, Code, nil)
			f.done[start] = true
			found[lit.name] = append(found[lit.name], *inner.lists...)
			for _, v := range more {
				todo = append(todo, target{lit.source, v})
			}
		}
	}
	return found
}

// ---- JavaScript ----

// hasScript reports whether files with an extension are in JavaScript or TypeScript, or are
// components with a script in them.
func hasScript(ext string) bool {
	switch ext {
	case ".js", ".mjs", ".cjs", ".jsx", ".ts", ".mts", ".cts", ".tsx", ".vue", ".svelte", ".astro":
		return true
	}
	return false
}

// declaration is a function or variable in JavaScript, also in a component with a script in it.
type declaration struct {
	pos        int // where it is declared
	value      int // where its value starts, or the parameters of a function
	isFunction bool
	isTop      bool // it is outside all functions, as far as that is known
}

// declaresRe matches a declaration from its keyword on.
var declaresRe = lazyregexp.New(`^(?:function(?:\s*\*\s*|\s+)([\w$]+)\s*[(<]|(?:const|let|var)\s+([\w$]+)\s*([:=]))`)

// declarations returns where that matches. To look for the keywords first takes a tenth of the time
// that the expression needs for a whole file.
func declarations(src string) (all [][]int) {
	const longest = 1 << 9
	for _, keyword := range []string{"function", "const", "let", "var"} {
		for p := 0; ; p += len(keyword) {
			i := strings.Index(src[p:], keyword)
			if i < 0 {
				break
			}
			if p += i; p > 0 && (isNameByte(src[p-1]) || src[p-1] == '.') {
				continue
			}
			if m := declaresRe.FindStringSubmatchIndex(src[p:min(len(src), p+longest)]); m != nil {
				for i := range m {
					if m[i] >= 0 {
						m[i] += p
					}
				}
				all = append(all, m)
			}
		}
	}
	return all
}

// declared returns what a name at p stands for: the only one of that name in the same function
// or component or, when there is none, at the top level. p is -1 for a name from another file.
func (s *source) declared(name string, p int) (d declaration, ok bool) {
	if s.names == nil {
		s.names = map[string][]declaration{}
		add := func(start, end, value int, isFunction bool) {
			top, _ := s.around(start)
			isTop := len(s.tops) == 0 || !strings.ContainsAny(s.src[top:start], "={(;")
			s.names[s.src[start:end]] = append(s.names[s.src[start:end]], declaration{start, value, isFunction, isTop})
		}
		for _, m := range declarations(s.src) {
			if m[2] >= 0 {
				add(m[2], m[3], m[1]-1, true)
				continue
			}
			value := s.skipSpace(m[1])
			if s.src[m[6]] == ':' {
				value = s.afterType(value)
			}
			if value > 0 {
				add(m[4], m[5], value, false)
			}
		}
	}
	start, end := s.around(p)
	count, isNear := 0, false
	for _, one := range s.names[name] {
		inside := one.pos >= start && one.pos < end
		switch {
		case inside && !isNear:
			d, count, isNear = one, 1, true
		case inside == isNear && (inside || one.isTop):
			d, count = one, count+1
		}
	}
	return d, count == 1
}

var (
	exportRe    = lazyregexp.New(`export\s+(?:default\s+)?(?:async\s+)?(?:(?:function\b\s*\*?|const|let|var)\s+([\w$]+)|\{([^{}]*)\}(\s*from\b)?)`)
	namesFromRe = lazyregexp.New(`import\s+(?:[\w$]+\s*,\s*)?\{([^{}]*)\}\s*from\s*["']([^"'\n]+)["']`)
)

// imported is a name from another file: Size as Large of import { Size as Large } from "./sizes".
type imported struct {
	name string // Size
	here string // Large
	from string // ./sizes
}

// importsIn returns the names in a match of namesFromRe.
func importsIn(m []string) (all []imported) {
	for _, part := range strings.Split(m[1], ",") {
		name, here, isRenamed := strings.Cut(strings.TrimPrefix(strings.Join(strings.Fields(part), " "), "type "), " as ")
		if !isRenamed {
			here = name
		}
		if name != "" {
			all = append(all, imported{name, here, m[2]})
		}
	}
	return all
}

// stands returns what a name at p stands for, and the file that says so.
func (l *lookup) stands(s *source, name string, p int) (in *source, d declaration, ok bool) {
	if d, ok = s.declared(name, p); ok || len(s.names[name]) > 0 {
		return s, d, ok
	}
	one, ok := s.imported(name)
	if !ok {
		return nil, d, false
	}
	files := l.allExports()[one.name]
	if len(files) > 1 {
		files = slices.DeleteFunc(slices.Clone(files), func(f *source) bool { return !s.reaches(one.from, f.name) })
	}
	if len(files) != 1 {
		return nil, d, false
	}
	in = files[0].read()
	d, ok = in.declared(one.name, -1)
	return in, d, ok
}

// imported returns where a file has a name from.
func (s *source) imported(name string) (one imported, ok bool) {
	if s.others == nil {
		s.others = map[string]imported{}
		for _, m := range namesFromRe.FindAllStringSubmatch(s.src, -1) {
			for _, one := range importsIn(m) {
				s.others[one.here] = one
			}
		}
	}
	one, ok = s.others[name]
	return one, ok
}

// inScripts calls visit with what an expression finds in the files in JavaScript, as they are.
func (pr *Project) inScripts(re *lazyregexp.Regexp, visit func(s *source, m []string)) {
	found := make([][][]string, len(pr.files))
	workers.Each(len(pr.files), func(i int) {
		if s := pr.files[i]; hasScript(path.Ext(s.name)) {
			found[i] = re.FindAllStringSubmatch(s.raw, -1)
		}
	})
	for i, all := range found {
		for _, m := range all {
			visit(pr.files[i], m)
		}
	}
}

// allExports returns the files in JavaScript by the names that they give to others.
func (pr *Project) allExports() map[string][]*source {
	if pr.exports == nil {
		pr.exports = map[string][]*source{}
		pr.inScripts(exportRe, func(s *source, m []string) {
			names := []string{m[1]}
			if m[1] == "" && m[3] == "" {
				names = strings.FieldsFunc(m[2], func(r rune) bool { return r == ',' || r <= ' ' })
			}
			for _, one := range names {
				if one != "" && !slices.Contains(pr.exports[one], s) {
					pr.exports[one] = append(pr.exports[one], s)
				}
			}
		})
	}
	return pr.exports
}

// reaches reports whether an import in a file can mean another file: ./sizes, @/lib/sizes and
// @acme/ui/sizes, each also with an extension or for the index of a folder.
func (s *source) reaches(from, file string) bool {
	file = strings.TrimSuffix(strings.TrimSuffix(file, path.Ext(file)), "/index")
	if hasScript(path.Ext(from)) {
		from = strings.TrimSuffix(from, path.Ext(from))
	}
	if strings.HasPrefix(from, ".") {
		return path.Join(s.folder, from) == file
	}
	_, rest, ok := strings.Cut(from, "/")
	return ok && strings.HasSuffix(file, "/"+rest)
}

var (
	// functionRe matches a function up to its parameters.
	functionRe = lazyregexp.New(`^(?:async\s+)?(?:function\b[^(]*)?(?:<[^()]*>)?\(`)
	// arrowRe matches what is between them and what it gives back.
	arrowRe = lazyregexp.New(`^\s*(?::\s*[\w$.<>\[\]|'" ]+?)?\s*(?:=>\s*|\{)`)
	// shortRe matches both, for only one.
	shortRe = lazyregexp.New(`^[\w$]+\s*=>\s*`)
	// innerRe matches a function in a function, with a body of its own.
	innerRe = lazyregexp.New(`=>\s*\{|\bfunction\b`)
)

// given returns what the function in JavaScript gives back whose parameters or value start at p.
func (l *lookup) given(s *source, p int) ([]literal, bool) {
	const longest = 1 << 9
	rest := func() string { return s.src[p:min(len(s.src), p+longest)] }
	if m := shortRe.FindString(rest()); m != "" {
		p += len(m)
	} else {
		m := functionRe.FindString(rest())
		if m == "" {
			return nil, false
		}
		if p = s.closing(p + len(m) - 1); p < 0 {
			return nil, false
		}
		if m = arrowRe.FindString(rest()); m == "" {
			return nil, false
		}
		if p += len(m); strings.HasSuffix(m, "{") {
			p--
		}
	}
	if p >= len(s.src) || s.src[p] != '{' {
		return l.value(s, p, 0, nil)
	}
	return l.once(place{source: s, pos: p}, func() (found []literal, all bool) {
		end := s.closingWithin(p, maxExpression)
		if end < 0 || innerRe.MatchString(s.src[p:end]) {
			return nil, false
		}
		for _, m := range returnRe.FindAllStringIndex(s.src[p:end], -1) {
			more, _ := l.value(s, p+m[1], 0, nil)
			found = append(found, more...)
		}
		return found, false
	})
}

// returnedInScript returns what a call in JavaScript gives back, when the function is in the same
// file, or is one that only calls the function that it gets.
func (l *lookup) returnedInScript(s *source, called string, p int, args []Value) (found []literal, all bool) {
	switch called {
	case "computed", "useMemo", "React.useMemo", "createMemo", "$derived.by":
		if len(args) > 0 {
			return l.given(s, args[0].Start)
		}
	case "$derived":
		if len(args) > 0 {
			return l.value(s, args[0].Start, args[0].End, nil)
		}
	}
	if in, d, ok := l.stands(s, called, p); ok {
		return l.given(in, d.value)
	}
	return nil, false
}
