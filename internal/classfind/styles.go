package classfind

import (
	"path"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

const (
	escapePattern = `\\[0-9a-fA-F]{1,6}[ \t\n]?|\\.`
	classPattern  = `-?(?:[_a-zA-Z\x{80}-\x{10ffff}]|` + escapePattern + `)(?:[-\w\x{80}-\x{10ffff}]|` + escapePattern + `|[#@]\{[^{}]*\})*`
)

var (
	styledRe = lazyregexp.New(`\.(` + classPattern + `)|\[class([~^*|$]?)=["']?([^"'\]]+)["']?\s*[iIsS]?\]`)
	holeRe   = lazyregexp.New(`[#@]\{[^{}]*\}`)
	importRe = lazyregexp.New(`^@(?:import|use|forward)\s+(?:url\(\s*)?["']?([^"')\s]+)`)
	styleRe  = lazyregexp.New(`(?is)<style\b[^>]*>(.*?)</style>`)
)

// Styles is what a stylesheet has rules for.
type Styles struct {
	// Classes are the classes in its selectors.
	Classes []string
	// Patterns are the ones that SCSS or Less makes. A * stands for any text:
	// .col-#{$n} is col-*.
	Patterns []string
	// Parts are the parts of names that it goes by: [class^="icon-"] is icon-*.
	// A stylesheet that Tailwind built has none. They are of its variants, as
	// *size-* of [&_svg:not([class*='size-'])]:size-4.
	Parts []string
	// Imports are the stylesheets it imports, as written.
	Imports []string
}

// Styled returns what a stylesheet has rules for. It reads CSS, SCSS and Less,
// with their nested rules, and anything else as far as it writes a class in
// full.
func Styled(name, src string) Styles {
	r := styleReader{seen: map[string]bool{}}
	switch path.Ext(name) {
	case ".sass", ".styl":
		r.selector(src)
	default:
		r.rules(src)
	}
	return r.styles(src)
}

// InlineStyles returns what the <style> elements in src have rules for.
func InlineStyles(src string) Styles {
	r := styleReader{seen: map[string]bool{}}
	for _, m := range styleRe.FindAllStringSubmatch(src, -1) {
		r.rules(m[1])
	}
	return r.styles(src)
}

type styleReader struct {
	Styles
	seen map[string]bool
}

func (r *styleReader) styles(src string) Styles {
	if strings.Contains(src, "! tailwindcss v") {
		r.Parts = nil
	}
	return r.Styles
}

// rules reads the selectors of all rules in src. Those of nested rules can
// add to the one outside: .btn { &-primary { ... } }.
func (r *styleReader) rules(src string) {
	src = blankStyleComments(src)
	var outside []string // the selectors of the rules that are open
	start := 0
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case '"', '\'':
			if n := strings.IndexByte(src[i+1:], src[i]); n >= 0 {
				i += n + 1
			}
		case '#', '@':
			if strings.HasPrefix(src[i+1:], "{") { // a value filled in, not a rule
				if n := strings.IndexByte(src[i:], '}'); n >= 0 {
					i += n
				}
			}
		case ';':
			statement := strings.TrimSpace(src[start:i])
			if m := importRe.FindStringSubmatch(statement); m != nil {
				r.Imports = append(r.Imports, m[1])
			} else if strings.HasPrefix(statement, "@custom-variant") { // dark (&:where(.dark, .dark *))
				r.selector(statement)
			}
			start = i + 1
		case '{':
			parent := ""
			if len(outside) > 0 {
				parent = outside[len(outside)-1]
			}
			selector := strings.TrimSpace(src[start:i])
			if strings.HasPrefix(selector, "@") {
				if strings.HasPrefix(selector, "@scope") {
					r.selector(selector)
				}
				selector = parent
			} else {
				selector = nested(selector, parent)
				r.selector(selector)
			}
			outside = append(outside, selector)
			start = i + 1
		case '}':
			if len(outside) > 0 {
				outside = outside[:len(outside)-1]
			}
			start = i + 1
		}
	}
}

const maxSelector = 1 << 11

var parentRe = lazyregexp.New(`\\.|&`)

// nested puts each of the parent's selectors in place of the & in selector. The
// one in a class, as in .\[\&_p\]\:mt-4, is not meant.
func nested(selector, parent string) string {
	if !strings.Contains(selector, "&") || len(selector) > maxSelector || len(parent) > maxSelector {
		return selector
	}
	var out []string
	for _, p := range strings.Split(parent, ",") {
		out = append(out, parentRe.ReplaceAllStringFunc(selector, func(s string) string {
			if s == "&" {
				return strings.TrimSpace(p)
			}
			return s
		}))
	}
	return strings.Join(out, ",")
}

func blankStyleComments(src string) string {
	var b strings.Builder
	for {
		i := strings.Index(src, "/*")
		if i < 0 {
			break
		}
		b.WriteString(src[:i])
		n := strings.Index(src[i+2:], "*/")
		if n < 0 {
			return b.String()
		}
		src = src[i+2+n+2:]
	}
	b.WriteString(src)
	src = b.String()
	b.Reset()
	// In Sass and Less a comment can also start with //, but not in https://
	for i := 0; ; {
		n := strings.Index(src[i:], "//")
		if n < 0 {
			break
		}
		if i += n; i > 0 && !isSpace(src[i-1]) {
			i++
			continue
		}
		b.WriteString(src[:i])
		if n = strings.IndexByte(src[i:], '\n'); n < 0 {
			return b.String()
		}
		src, i = src[i+n:], 0
	}
	b.WriteString(src)
	return b.String()
}

func (r *styleReader) selector(s string) {
	for _, m := range styledRe.FindAllStringSubmatch(s, -1) {
		switch class, value := m[1], strings.TrimSpace(m[3]); {
		case holeRe.MatchString(class):
			r.add(&r.Patterns, holeRe.ReplaceAllString(class, "*"))
		case class != "":
			r.add(&r.Classes, Unescape(class))
		case m[2] == "^":
			r.add(&r.Parts, value+"*")
		case m[2] == "$":
			r.add(&r.Parts, "*"+value)
		case m[2] == "*":
			r.add(&r.Parts, "*"+value+"*")
		default:
			for _, c := range strings.Fields(value) {
				r.add(&r.Classes, c)
			}
		}
	}
}

func (r *styleReader) add(to *[]string, class string) {
	if to != &r.Classes && len(strings.Trim(class, "*-_")) < 2 {
		return // .#{$name}-#{$n} says nothing about which classes there are
	}
	if !r.seen[class] {
		r.seen[class] = true
		*to = append(*to, class)
	}
}

var escapeRe = lazyregexp.New(`\\(?:([0-9a-fA-F]{1,6})[ \t\n]?|(.))`)

// Unescape returns a class as it is written in HTML, from how it is written
// in a selector: sm\:p-1\.5 is sm:p-1.5.
func Unescape(class string) string {
	if !strings.Contains(class, `\`) {
		return class
	}
	return escapeRe.ReplaceAllStringFunc(class, func(s string) string {
		m := escapeRe.FindStringSubmatch(s)
		if m[1] == "" {
			return m[2]
		}
		n, _ := strconv.ParseInt(m[1], 16, 32)
		return string(rune(n))
	})
}

// Selected returns the classes that a script, a template or a test looks up:
// the ones in strings that hold a selector, such as closest(".menu-item").
func Selected(src string) []string {
	var out []string
	for i := 0; i < len(src); i++ {
		if !isQuote(src[i]) {
			continue
		}
		n := strings.IndexByte(src[i+1:], src[i])
		if n < 0 || strings.Contains(src[i+1:i+1+n], "\n") {
			continue
		}
		s := src[i+1 : i+1+n]
		i += n + 1
		if !strings.Contains(s, ".") {
			continue
		}
		for _, one := range strings.FieldsFunc(s, func(r rune) bool { return r < 0x80 && strings.IndexByte(" \t\n\f\r>+~,(]", byte(r)) >= 0 }) {
			out = append(out, selected(one)...)
		}
	}
	return out
}

// selected returns the classes at the start of a selector for one element, such as
// button.primary.large:hover.
func selected(selector string) (classes []string) {
	i := 0
	for i < len(selector) && isClassByte(selector[i]) {
		i++
	}
	for i < len(selector) && selector[i] == '.' {
		start := i + 1
		if i++; i < len(selector) && selector[i] == '-' {
			i++
		}
		if i == len(selector) || !isClassByte(selector[i]) || selector[i] == '-' || selector[i] >= '0' && selector[i] <= '9' {
			break
		}
		for i < len(selector) && isClassByte(selector[i]) {
			i++
		}
		classes = append(classes, selector[start:i])
	}
	return classes
}

// isClassByte reports whether c can be in a class without a backslash before it.
func isClassByte(c byte) bool { return isNameByte(c) && c < 0x80 && c != '$' || c == '-' }
