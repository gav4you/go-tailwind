package tailwind4

import (
	"slices"
	"strings"
)

// Tailwind's base styles are for the whole page. This is for a page that has other parts too:
//
//	@scope (.app) to (.raw) {
//	  @import "go4wind/preflight.css";
//	}
//
// Then only what is in .app gets them, up to a .raw inside of it. Those for the page itself, which
// `@import "tailwindcss"` brings, are gone. Tailwind stops at the name, so no stylesheet that it
// builds changes.
//
// Browsers know `@scope` themselves, but Firefox only since December 2025, and in Safari 26 it did
// nothing for the fields of a form until 26.4. Tailwind is made for older ones. Also, no `html` is
// in the .app that could give it the line height and the font. So the selectors say all of it.
//
// The idea is from tailwindcss-scoped-preflight by Roman Kozodoi, a plugin with the MIT licence.

const scopedBase = "go4wind/preflight"

// scope is a part of the page: what is in start, but not what is in end inside of that.
type scope struct{ start, end []string }

// scopedImport returns the import of the base styles that is in a `@scope`, and what else is
// in there. It returns nil if there is none.
func (f fixes) scopedImport(n *node, base string) (i *foundImport, rest []*node) {
	at := slices.IndexFunc(n.nodes, func(n *node) bool {
		if n.kind != atRuleNode || n.name != "@import" && n.name != "@reference" {
			return false
		}
		i := f.parseImport(f.parseValue(n.params))
		return i != nil && strings.TrimSuffix(i.uri, ".css") == scopedBase
	})
	if at < 0 {
		return nil, nil
	}
	own := n.nodes[at]
	defer locate(own.src)
	rule := f.parseImport(f.parseValue(own.params))
	if rule.uri = "tailwindcss/preflight.css"; !rule.hasLayer {
		rule.layer, rule.hasLayer = "base", true
	}
	if other := slices.Concat(n.nodes[:at], n.nodes[at+1:]); len(other) > 0 {
		inner := *n
		inner.nodes = other
		rest = []*node{&inner}
	}
	return &foundImport{rule: rule, src: own.src, base: base, place: context(contextValues{}), scope: parseScope(n.params)}, rest
}

// parseScope reads what follows `@scope`: `(.app)`, `(.app) to (.raw)` or `to (.raw)`.
func parseScope(params string) *scope {
	s := &scope{}
	text := strings.TrimSpace(params)
	list := func() (selectors []string) {
		if !strings.HasPrefix(text, "(") {
			return nil
		}
		depth, end := 0, -1
		for i := 0; i < len(text) && end < 0; i++ {
			switch text[i] {
			case '\\':
				i++
			case '"', '\'':
				if n := strings.IndexByte(text[i+1:], text[i]); n >= 0 {
					i += n + 1
				}
			case '(':
				depth++
			case ')':
				if depth--; depth == 0 {
					end = i
				}
			}
		}
		if end < 0 {
			return nil
		}
		for _, selector := range segment(text[1:end], ',') {
			if selector = strings.TrimSpace(selector); selector == "" || strings.Contains(selector, "::") || strings.ContainsAny(selector, "&{};") {
				return nil
			}
			selectors = append(selectors, selector)
		}
		text = strings.TrimSpace(text[end+1:])
		return selectors
	}
	s.start = list()
	if rest, ok := strings.CutPrefix(text, "to"); ok && strings.HasPrefix(strings.TrimSpace(rest), "(") {
		text = strings.TrimSpace(rest)
		if s.end = list(); s.end == nil {
			text = "?"
		}
	}
	if text != "" || s.start == nil && s.end == nil {
		throw("`%s` has to say for which part of the page the base styles are, as in `@scope (.app) { … }`, `@scope (.app) to (.other) { … }` or `@scope to (.other) { … }`", strings.TrimSpace("@scope "+params))
	}
	return s
}

// selectors returns what follows a selector for an element in the scope, and the one for what
// gets the styles of the page. With isPage that is the page too.
//
// They go as far as a start in an end in a start. An end in that one, which nobody has asked
// for, counts as a part of it.
func (s *scope) selectors() (in, root string, isPage bool) {
	where := func(selectors ...string) string { return ":where(" + strings.Join(selectors, ", ") + ")" }
	with := func(selectors ...string) (all []string) { // what is in them, too
		for _, selector := range selectors {
			all = append(all, selector, selector+" *")
		}
		return all
	}
	notIn := func(selector, other string) string { return selector + ":not(" + other + " *)" }

	// A page is all there is
	var starts, roots []string
	for _, selector := range s.start {
		if selector == ":root" || selector == "html" {
			isPage = true
		} else {
			starts = append(starts, selector)
		}
	}
	isPage = isPage || s.start == nil
	start, scope := anyOf(starts), ":root"
	if !isPage {
		in, scope = where(with(start)...), notIn(start, start)
		roots = append(roots, scope)
	}

	// An end belongs to a start that it is in. A start in an end counts again, and so does one
	// that `.raw *` is for
	var simple, ends, again []string
	for _, end := range s.end {
		isRelative := strings.ContainsAny(end[:1], ">+~")
		switch {
		case !isRelative && !hasCombinator(end):
			simple = append(simple, end)
			continue
		case isRelative:
			end = scope + " " + end
		case strings.Contains(end, ":scope"):
			end = strings.ReplaceAll(end, ":scope", scope)
		case !isPage:
			end = start + " " + end
		}
		if ends = append(ends, end); len(starts) > 0 {
			again = append(again, end+":is("+strings.Join(starts, ", ")+")")
		}
	}
	if len(simple) > 0 {
		end := anyOf(simple)
		if !isPage {
			end = start + " " + end
		}
		ends = append(ends, end)
	}
	if len(ends) == 0 {
		return in, where(roots...), isPage
	}
	if len(starts) > 0 {
		inner := start
		if len(starts) == 1 && hasCombinator(start) {
			inner = ":is(" + start + ")"
		}
		var all []string
		for _, end := range ends {
			all = append(all, end+" "+inner)
		}
		again = append(all, again...)
		roots = append(roots, notIn(anyOf(all), anyOf(again)))
	}
	if in += where(append([]string{":not(" + strings.Join(with(ends...), ", ") + ")"}, with(again...)...)...); len(roots) > 0 {
		root = where(roots...)
	}
	return in, root, isPage
}

// hasCombinator reports whether a selector is for an element that has to be in or next to another.
func hasCombinator(selector string) bool {
	depth := 0
	return strings.ContainsFunc(selector, func(r rune) bool {
		switch r {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ' ', '>', '+', '~':
			return depth == 0
		}
		return false
	})
}

// anyOf returns one selector for what any of them is for.
func anyOf(selectors []string) string {
	if len(selectors) < 2 {
		return strings.Join(selectors, "")
	}
	return ":is(" + strings.Join(selectors, ", ") + ")"
}

// limit changes the selectors of Tailwind's base styles, so that they are only for the scope.
func (s *scope) limit(nodes []*node) {
	in, root, isPage := s.selectors()
	walk(&nodes, func(n *node, _ *visit[*node]) nodeAction {
		if n.kind != ruleNode {
			return nodeAction{}
		}
		var selectors []string
		for _, selector := range segment(n.selector, ',') {
			switch selector = strings.TrimSpace(selector); selector {
			case "html", ":host":
				if isPage {
					selectors = append(selectors, selector)
				}
				if root != "" && !slices.Contains(selectors, root) {
					selectors = append(selectors, root)
				}
				continue
			}
			element, pseudo := selector, ""
			if i := strings.Index(selector, "::"); i >= 0 {
				element, pseudo = selector[:i], selector[i:]
			}
			if element == "*" && in != "" {
				element = ""
			}
			selectors = append(selectors, element+in+pseudo)
		}
		n.selector = strings.Join(selectors, ", ")
		return nodeAction{}
	}, nil)
}

// isPageBase reports whether an import brings Tailwind's base styles for the whole page.
func (i *foundImport) isPageBase() bool {
	switch strings.TrimSuffix(i.rule.uri, ".css") {
	case "tailwindcss", "tailwindcss/index", "tailwindcss/preflight":
		return i.scope == nil
	}
	return false
}

// takeOutBase takes the base styles out of what an import has brought.
func (i *foundImport) takeOutBase() {
	if strings.TrimSuffix(i.rule.uri, ".css") == "tailwindcss/preflight" {
		i.place.nodes = nil
		return
	}
	walk(&i.place.nodes, func(n *node, _ *visit[*node]) nodeAction {
		if n.kind == atRuleNode && n.name == "@layer" && n.params == "base" && len(n.nodes) > 0 {
			return nodeAction{kind: walkReplaceSkip}
		}
		return nodeAction{}
	}, nil)
}
