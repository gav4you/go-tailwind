package go4windmerge

import (
	"slices"
	"strconv"
	"strings"
)

// declaration is one line of a stylesheet, for one of the classes that the rule
// around it is for.
type declaration struct {
	owner
	supports  string // the @supports rules, which are no part of the condition
	property  string
	value     string
	important bool
	depth     int32 // how many layers it is in inside of the one for utilities, or -1 outside of that
	at        int   // its place among all of them
}

// read tells out what a stylesheet says about each class, and returns the names of
// the variables that it sets for the whole page. It takes the CSS that Tailwind
// writes, minified or not, and whatever the app adds to that. It never fails:
// like a browser, it passes over what it can't make sense of.
func read(css string, out func(declaration)) (theme map[string]bool) {
	r := reader{css: strings.TrimPrefix(css, "\ufeff"), out: out, theme: map[string]bool{}}
	hasComponents := strings.Contains(css, "| go4wind/fixes.css ")
	for r.pos < len(r.css) {
		r.block(&scope{depth: -1, hasComponents: hasComponents})
	}
	return r.theme
}

type reader struct {
	css   string
	pos   int
	out   func(declaration)
	theme map[string]bool
}

// scope is what the rules and at-rules around a declaration say.
type scope struct {
	selectors []string // of the innermost rule, with those of the rules around it put in
	at        []string // such as "@media (hover: hover)", in alphabetical order
	supports  string
	depth     int32
	owners    []owner // the classes in the selectors, once a declaration needs them
	ready     bool

	// With `@import "go4wind/fixes.css"` the components of plugins are in the layer for
	// components, as in Tailwind 3. They lose against all utilities, as if that layer were
	// inside of theirs.
	hasComponents bool
}

// owner is a class that a rule is for.
type owner struct {
	class     string
	condition string // the rest of the selector, with & for the class, and the at-rules
	alone     bool   // no other class is in the selector
}

// block reads what is in a pair of braces, up to and including the last one.
func (r *reader) block(in *scope) {
	for {
		text, end := r.next()
		if end == '{' {
			if inner := in.enter(text); inner != nil {
				r.block(inner)
			} else {
				r.skip()
			}
			continue
		}
		if in.selectors != nil {
			r.declare(in, text)
		}
		if end != ';' {
			return
		}
	}
}

// next returns the text up to the next ";", "{" or "}" that isn't inside a pair
// of brackets, and that character. At the end of the stylesheet it is 0.
func (r *reader) next() (text string, end byte) {
	start, depth := r.pos, 0
	for r.pos < len(r.css) {
		c := r.css[r.pos]
		switch c {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case '{', '}', ';':
			if depth > 0 {
				break
			}
			text += r.css[start:r.pos]
			r.pos++
			if c == '{' && strings.HasPrefix(strings.TrimSpace(text), "--") {
				start = r.pos - 1 // the value of a variable
				r.skip()
				continue
			}
			return strings.TrimSpace(text), c
		}
		next := after(r.css, r.pos)
		if c == '/' && next > r.pos+1 { // a comment
			text += r.css[start:r.pos] + " "
			start = next
		}
		r.pos = next
	}
	return strings.TrimSpace(text + r.css[start:]), 0
}

// skip passes over the rest of a block, up to and including its last brace.
func (r *reader) skip() {
	for depth := 1; r.pos < len(r.css) && depth > 0; r.pos = after(r.css, r.pos) {
		switch r.css[r.pos] {
		case '{':
			depth++
		case '}':
			depth--
		}
	}
}

// after returns where the character at i ends. An escape, a string and a comment
// count as one character.
func after(s string, i int) int {
	switch s[i] {
	case '\\':
		return min(i+2, len(s))
	case '/':
		if strings.HasPrefix(s[i:], "/*") {
			if n := strings.Index(s[i+2:], "*/"); n >= 0 {
				return i + 2 + n + 2
			}
			return len(s)
		}
	case '"', '\'':
		for j := i + 1; j < len(s); j++ {
			switch s[j] {
			case '\\':
				j++
			case s[i]:
				return j + 1
			case '\n':
				return j // as in a browser, a string without its end stops with the line
			}
		}
		return len(s)
	}
	return i + 1
}

// enter returns the scope inside a rule or an at-rule, or nil when nothing in it
// is about classes.
func (in *scope) enter(prelude string) *scope {
	inner := *in
	inner.owners, inner.ready = nil, false
	if !strings.HasPrefix(prelude, "@") {
		inner.selectors = nest(in.selectors, split(prelude))
		return &inner
	}
	name, query := prelude, ""
	if n := strings.IndexAny(prelude, " \t\n("); n >= 0 {
		name, query = prelude[:n], strings.TrimSpace(prelude[n:])
	}
	switch name {
	case "@layer":
		for layer := range strings.SplitSeq(query, ".") {
			if inner.depth >= 0 || layer == "utilities" {
				inner.depth++
			} else if layer == "components" && inner.hasComponents {
				inner.depth = 1
			}
		}
	case "@supports":
		inner.supports += " " + prelude
	case "@media", "@container", "@starting-style", "@scope":
		inner.at = append(slices.Clone(in.at), prelude)
		slices.Sort(inner.at) // so that md:hover: and hover:md: are the same
	default: // such as @keyframes, @font-face and @property
		return nil
	}
	return &inner
}

// split splits a list of selectors at its commas.
func split(list string) (out []string) {
	start, depth := 0, 0
	for i := 0; i < len(list); i = after(list, i) {
		switch list[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth <= 0 {
				out = append(out, strings.TrimSpace(list[start:i]))
				start = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(list[start:]))
}

// nest returns the selectors of a rule that is inside another one.
func nest(outer, selectors []string) []string {
	if outer == nil {
		return selectors
	}
	parent := outer[0]
	if len(outer) > 1 {
		parent = ":is(" + strings.Join(outer, ", ") + ")"
	}
	for n, s := range selectors {
		out, start := "", 0
		for i := 0; i < len(s); i = after(s, i) {
			if s[i] == '&' {
				out += s[start:i] + parent
				start = i + 1
			}
		}
		if start == 0 {
			out = parent + " "
		}
		selectors[n] = out + s[start:]
	}
	return selectors
}

func (r *reader) declare(in *scope, text string) {
	property, value, ok := strings.Cut(text, ":")
	if !ok || property == "" || strings.IndexByte("-abcdefghijklmnopqrstuvwxyz", property[0]|0x20) < 0 {
		return
	}
	if !in.ready {
		at := strings.Join(in.at, " ")
		for _, s := range in.selectors {
			for _, o := range owners(s) {
				o.condition += at
				in.owners = append(in.owners, o)
			}
		}
		in.ready = true
	}
	d := declaration{property: strings.TrimSpace(property), value: strings.TrimSpace(value), supports: in.supports, depth: in.depth}
	if !strings.HasPrefix(d.property, "--") {
		d.property = strings.ToLower(d.property)
	} else if slices.Contains(in.selectors, ":root") {
		r.theme[d.property] = true
	}
	if n := strings.LastIndexByte(d.value, '!'); n >= 0 && strings.EqualFold(strings.TrimSpace(d.value[n+1:]), "important") {
		d.important, d.value = true, strings.TrimSpace(d.value[:n])
	}
	for _, d.owner = range in.owners {
		r.out(d)
	}
}

// owners returns the classes that a selector is for. These are all in it, since
// the rule needs each of them. But where Tailwind wrote it for a class with a
// variant, as ".group:hover .group-hover\:p-2", it is for that one only, and
// group is just a mark.
func owners(selector string) (out []owner) {
	type token struct {
		start, end int
		class      string
	}
	var tokens []token
	variant := false
	for i := 0; i < len(selector); {
		switch selector[i] {
		case '.':
			if name, end := identifier(selector, i+1); name != "" {
				tokens = append(tokens, token{i, end, name})
				variant = variant || strings.Contains(name, ":")
				i = end
				continue
			}
		case '[':
			i = simple(selector, i)
			continue
		case ':':
			if strings.HasPrefix(selector[i:], ":not(") { // it isn't for the classes in there
				i = simple(selector, i)
				continue
			}
		}
		i = after(selector, i)
	}
	for n, t := range tokens {
		if variant && !strings.Contains(t.class, ":") ||
			slices.ContainsFunc(tokens[:n], func(u token) bool { return u.class == t.class }) {
			continue
		}
		condition, start, first := "", 0, 0
		for _, u := range tokens[n:] {
			if u.class == t.class {
				condition += selector[start:u.start] + "&"
				start = u.end
				if first == 0 {
					first = len(condition)
				}
			}
		}
		condition += selector[start:]
		// What else the element has to be is in any order, as in ":focus:hover".
		var parts []string
		end := first
		for end < len(condition) && strings.IndexByte(":[.#", condition[end]) >= 0 && !pseudoElement(condition[end:]) {
			next := simple(condition, end)
			parts = append(parts, condition[end:next])
			end = next
		}
		if len(parts) > 1 {
			slices.Sort(parts)
			condition = condition[:first] + strings.Join(parts, "") + condition[end:]
		}
		out = append(out, owner{t.class, condition, len(tokens) == 1})
	}
	return out
}

// pseudoElement reports whether a selector starts with one. What is after it is
// about that, and no longer about the element.
func pseudoElement(s string) bool {
	for _, p := range []string{"::", ":before", ":after", ":first-letter", ":first-line"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// simple returns where the simple selector that starts at i ends, such as ":hover",
// ":not(:hover)" or "[data-open]".
func simple(s string, i int) int {
	if s[i] != '[' {
		if _, i = identifier(s, i+1); i == len(s) || s[i] != '(' {
			return i
		}
	}
	for depth := 0; i < len(s); {
		switch s[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		}
		i = after(s, i)
		if depth == 0 {
			break
		}
	}
	return i
}

// identifier reads a name from i on, with its escapes, as in "md\:p-2" and
// "\32xl\:p-2".
func identifier(s string, i int) (name string, end int) {
	start := i
	for i < len(s) {
		c := s[i]
		if c == '-' || c == '_' || c >= 0x80 || '0' <= c && c <= '9' || 'a' <= c|0x20 && c|0x20 <= 'z' {
			i++
			continue
		}
		if c != '\\' || i+1 == len(s) {
			break
		}
		name += s[start:i]
		i++
		start = i
		for i < len(s) && i < start+6 && strings.IndexByte("0123456789abcdefABCDEF", s[i]) >= 0 {
			i++
		}
		if i > start {
			n, _ := strconv.ParseInt(s[start:i], 16, 32) // six digits always fit
			name += string(rune(n))
			if i < len(s) && strings.IndexByte(" \t\n", s[i]) >= 0 {
				i++
			}
			start = i
		} else {
			i++ // the character stands for itself
		}
	}
	return name + s[start:i], i
}
