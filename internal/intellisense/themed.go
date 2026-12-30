package intellisense

import (
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/tailwind4"
)

// Many projects have their colors in variables that a stylesheet sets itself, so that a page can
// be light or dark:
//
//	:root { --primary: #171717; }
//	.dark { --primary: #e5e5e5; }
//
// Then the class bg-primary only says var(--primary). This file finds out what that is, and
// what a color is that a `@theme dark` has another value for.

// themed is the value that a variable has in a part of the page.
type themed struct {
	pagePart
	value string
}

// pagePart is a part of the page: that in .dark, or all of it.
type pagePart struct {
	where           string // "" for all of it, or else one or both of the next two
	media, selector string
	isInside        bool // it can't be the page itself, which has the variables of the theme
}

// shown are the values as somebody reads them who does not have the stylesheet.
func (s *System) shown() *Values {
	v := s.asSet()
	if s.Sheet != nil {
		v.inUse = s.inUse
	}
	return &v
}

// asSet are the values without those of the theme that the stylesheet sets again itself.
func (s *System) asSet() Values {
	v := s.Values
	if s.Sheet != nil && v.Variable != nil {
		v.Variable = func(name string) (string, bool) {
			if len(s.setOutside()[name]) > 0 {
				return "", false
			}
			return s.Values.Variable(name)
		}
	}
	return v
}

// setOutside returns the variables that the stylesheet sets itself, outside of the theme.
func (s *System) setOutside() map[string][]themed {
	if s.outside != nil {
		return s.outside
	}
	s.outside = map[string][]themed{}
	if s.Sheet == nil {
		return s.outside
	}
	var read func(nodes []*tailwind4.TreeNode, media, selector string)
	read = func(nodes []*tailwind4.TreeNode, media, selector string) {
		for _, n := range nodes {
			switch {
			case n.Type == "rule":
				read(n.Nodes, media, within(selector, elementsOf(n.Selector)))
			case n.Type == "atrule" && n.Name == "media":
				read(n.Nodes, strings.TrimSpace(media+" @media "+n.Params), selector)
			case n.Type == "atrule" && (n.Name == "layer" && n.Params != "theme" || n.Name == "supports"):
				read(n.Nodes, media, selector)
			case n.Type == "decl" && strings.HasPrefix(n.Prop, "--"):
				is := themed{pagePart{strings.TrimSpace(media + " " + selector), media, selector, len(wordsOf(selector)) > 1}, n.Value}
				all := s.outside[n.Prop]
				if i := slices.IndexFunc(all, func(t themed) bool { return t.where == is.where }); i >= 0 {
					all[i] = is
				} else {
					s.outside[n.Prop] = append(all, is)
				}
			}
		}
	}
	if s.four != nil {
		for _, part := range s.four.ThemeParts() {
			where := strings.TrimSpace(part.Media + " " + part.Selector)
			for name, value := range part.Values {
				s.outside[name] = append(s.outside[name], themed{pagePart{where, part.Media, part.Selector, false}, value})
			}
		}
	}
	read(s.built(), "", "")
	return s.outside
}

// elementsOf returns the shortest of the selectors in a list, or "" for the whole page.
func elementsOf(list string) (short string) {
	for _, selector := range splitAtCommas(list) {
		switch selector {
		case ":root", ":host", "html", "body", "*", ":where(:root)", ":where(:host)", ":root:not([data-theme])":
			return ""
		}
		if short == "" || len(selector) < len(short) {
			short = selector
		}
	}
	return short
}

// within returns the selector of a rule in another one.
func within(outer, selector string) string {
	switch {
	case outer == "" || selector == "":
		return outer + selector
	case strings.Contains(selector, "&"):
		return strings.ReplaceAll(selector, "&", outer)
	}
	return outer + " " + selector
}

func splitAtCommas(list string) (parts []string) {
	depth, start := 0, 0
	for i := 0; i <= len(list); i++ {
		switch {
		case i == len(list) || depth == 0 && list[i] == ',':
			parts = append(parts, strings.TrimSpace(list[start:i]))
			start = i + 1
		case list[i] == '(' || list[i] == '[':
			depth++
		case list[i] == ')' || list[i] == ']':
			depth--
		}
	}
	return parts
}

// themes returns what a value with such variables is in all of the page, and then in the parts of
// it where it is something else. There is nothing for a value without them, or if one of them has
// no value.
func (s *System) themes(value string) []themed {
	if all := s.withUsual(value); len(all) > 0 && all[0].value != "" {
		return all
	}
	return nil
}

// withUsual is themes for a value that may be unknown in all of the page. Then the first text is "".
func (s *System) withUsual(value string) []themed {
	if !strings.Contains(value, "var(--") {
		return nil
	}
	if known, ok := s.inThemes[value]; ok {
		return known
	}
	if s.inThemes == nil {
		s.inThemes = map[string][]themed{}
	}
	key := value
	value = strings.ReplaceAll(value, "<alpha-value>", "1")
	places, isOutside := []pagePart{{}}, false
	replaceVariables(value, false, func(r reference) (string, bool) {
		for _, t := range s.setOutside()[strings.TrimSpace(r.name)] {
			if isOutside = true; !slices.Contains(places, t.pagePart) {
				places = append(places, t.pagePart)
			}
		}
		return "", false
	})
	e := inPlaces{s, map[string]string{}, map[string]bool{}}
	in := func(p pagePart) string {
		is, ok := e.value(value, p)
		if !ok {
			return ""
		}
		values := s.Values
		values.Pixels = false
		return values.Inlined(oneSpaced(is))
	}
	var all []themed
	if isOutside {
		all = append(all, themed{places[0], in(places[0])})
		for _, p := range places[1:] {
			if other := in(p); other != "" && other != all[0].value {
				all = append(all, themed{p, other})
			}
		}
	}
	s.inThemes[key] = all
	return all
}

// inPlaces finds out what variables are in the parts of a page.
type inPlaces struct {
	*System
	known map[string]string // by name and place
	busy  map[string]bool   // to see those that use each other
}

// value puts the values of all variables in a value. ok is false if one of them has none.
func (e inPlaces) value(value string, p pagePart) (_ string, ok bool) {
	ok = true
	value = replaceVariables(value, false, func(r reference) (string, bool) {
		if is, ok := e.variable(strings.TrimSpace(r.name), p); ok {
			return is, true
		}
		if r.hasFallback {
			if is, ok := e.value(r.fallback, p); ok {
				return is, true
			}
		}
		ok = false
		return "", true
	})
	return value, ok && len(value) < maxGrowth
}

// variable returns the value of one. Elements in the page have those of the page that are not
// set for them, just as they are there.
func (e inPlaces) variable(name string, p pagePart) (value string, ok bool) {
	is := e.setOutside()[name]
	at := slices.IndexFunc(is, func(t themed) bool { return t.pagePart == p })
	if at < 0 {
		at = slices.IndexFunc(is, func(t themed) bool { return t.where == "" })
		if p.isInside {
			p = pagePart{}
		}
	}
	key := name + " " + p.where
	if value, ok := e.known[key]; ok || e.busy[key] {
		return value, ok
	}
	if at >= 0 {
		value = is[at].value
	} else if e.Values.Variable == nil {
		return "", false
	} else if value, ok = e.Values.Variable(name); !ok {
		return "", false
	}
	e.busy[key] = true
	value, ok = e.value(value, p)
	delete(e.busy, key)
	if ok {
		e.known[key] = value
	}
	return value, ok
}

// inUse writes them, as in "#171717, #e5e5e5 in .dark".
func (s *System) inUse(value string) string {
	const longest, most = 60, 2
	var texts []string
	var places [][]string // of each text
	for _, t := range s.themes(value) {
		text := t.value
		if c, ok := ReadColor(mixed(text)); ok {
			text = c.Hex()
		} else if same := replaceCalc(s.Values.inPixels(text), func(expression string, _, _ int) (string, bool) { return Evaluate(expression) }); same != text {
			text += " = " + same
		}
		if len(text) > longest {
			break
		}
		i := slices.Index(texts, text)
		if i < 0 {
			i = len(texts)
			texts, places = append(texts, text), append(places, nil)
		}
		if t.where != "" {
			places[i] = append(places[i], t.where)
		}
	}
	for i := 1; i < min(len(texts), most+1); i++ { // the first is that of all other pages
		texts[i] += " in " + places[i][0]
		if n := len(places[i]) - 1; n > 0 {
			texts[i] += " and " + strconv.Itoa(n) + " more"
		}
	}
	if more := len(texts) - 1 - most; more > 0 {
		texts = append(texts[:most+1], "others in "+strconv.Itoa(more)+" more")
	}
	return strings.Join(texts, ", ")
}
