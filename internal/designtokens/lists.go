package designtokens

import (
	"cmp"
	"strings"
)

// setsOfLists reads the tokens.json of a design system that Claude has made. Its groups have lists, and
// a token can have a value for each theme:
//
//	{"color": {"themes": [{"id": "light"}, {"id": "dark"}],
//	           "tokens": [{"name": "ink", "value": {"light": "#111", "dark": "#eee"}}]}}
//
// It returns all tokens for each theme, or nil if the file has another form. What has no value for a
// theme has that of the first one.
func setsOfLists(o *object) *object {
	if o == nil {
		return nil
	}
	var themes []string
	for _, theme := range listIn(o.object("color"), "themes") {
		themes = append(themes, cmp.Or(theme.text("id"), theme.text("name")))
	}
	if len(themes) == 0 {
		themes = []string{"light"}
	}
	var full []string // {ink} is {color.ink}
	for _, name := range o.names {
		for _, token := range listIn(o.object(name), "tokens") {
			full = append(full, "{"+token.text("name")+"}", "{"+name+"."+token.text("name")+"}")
		}
	}
	references := strings.NewReplacer(full...)
	sets, n := newObject(), 0
	add := func(typ string, value func(theme string) any, place ...string) {
		for _, theme := range themes {
			in := sets
			for _, name := range append([]string{theme}, place...) {
				if in.object(name) == nil {
					in.set(name, newObject())
				}
				in = in.object(name)
			}
			in.set("$value", value(theme))
			in.set("$type", typ)
		}
	}
	for _, name := range o.names {
		group := o.object(name)
		if group == nil {
			continue
		}
		for _, token := range listIn(group, "tokens") {
			value := token.values["value"]
			if of, ok := value.(*object); ok && len(of.names) > 0 {
				value = cmp.Or(of.values[themes[0]], of.values[of.names[0]])
			}
			if token.text("name") == "" || value == nil {
				continue
			}
			typ := map[string]string{"color": "color", "shadow": "shadow"}[name] // the values of others say it
			add(typ, func(theme string) any {
				value := value
				if of := token.object("value"); of != nil && of.has(theme) {
					value = of.values[theme]
				}
				if text, ok := value.(string); ok {
					return references.Replace(text)
				}
				return value
			}, name, token.text("name"))
			n++
		}
		families := cmp.Or(group.object("families"), newObject())
		for _, of := range listIn(group, "groups") {
			for _, style := range listIn(of, "styles") {
				value := newObject()
				for _, part := range []string{"fontSize", "lineHeight", "letterSpacing", "fontWeight"} {
					value.set(part, style.values[part])
				}
				if family := cmp.Or(style.text("family"), of.text("family")); families.has(family) {
					value.set("fontFamily", "{"+name+".families."+family+"}")
				}
				add("typography", func(string) any { return value }, name, style.text("name"))
				n++
			}
		}
		for _, family := range families.names {
			add("fontFamily", func(string) any { return families.values[family] }, name, "families", family)
		}
	}
	if n == 0 {
		return nil
	}
	return sets
}

// listIn returns the objects in a list.
func listIn(o *object, name string) (all []*object) {
	if o == nil {
		return nil
	}
	list, _ := o.values[name].([]any)
	for _, x := range list {
		if x, ok := x.(*object); ok {
			all = append(all, x)
		}
	}
	return all
}
