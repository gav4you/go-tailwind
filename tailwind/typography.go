package tailwind

// Port of @tailwindcss/typography 0.5.20 (MIT, Tailwind Labs, Inc.). The
// styles of its src/styles.js are typography.json, exported by
// reference/export-typography.cjs.

import (
	_ "embed"
	"strings"
)

//go:embed typography.json
var typographyJSON []byte

type typography struct {
	class  string // the option className, "prose"
	legacy bool   // the option target is "legacy": selectors without :where()
	not    string // the class whose content is left alone, "not-prose"
}

func typographyPlugin(options *Obj) (*PluginDef, error) {
	styles, err := ParseJSON(typographyJSON)
	if err != nil {
		return nil, err
	}
	t := &typography{class: "prose", legacy: options.lookup("target") == "legacy"}
	if v := options.lookup("className"); v != nil {
		t.class = jsString(v)
	}
	return &PluginDef{Handler: t.register, Config: NewObj("theme", NewObj("typography", styles))}, nil
}

// register works on a copy of t, since builds at the same time share the plugin.
func (t typography) register(api *PluginAPI) {
	t.not = api.Prefix(".not-" + t.class)[1:]

	for _, name := range []string{
		"headings", "h1", "h2", "h3", "h4", "h5", "h6", "p", "a", "blockquote", "figure", "figcaption", "strong", "em",
		"kbd", "code", "pre", "ol", "ul", "li", "dl", "dt", "dd", "table", "thead", "tr", "th", "td", "img", "picture",
		"video", "hr", "lead",
	} {
		selectors := []string{name}
		switch name {
		case "headings":
			selectors = []string{"h1", "h2", "h3", "h4", "h5", "h6", "th"}
		case "lead":
			selectors = []string{`[class~="lead"]`}
		}
		if t.legacy {
			for i, s := range selectors {
				selectors[i] = "& " + s
			}
		} else {
			selectors = []string{"& :is(" + t.where(strings.Join(selectors, ", "), "") + ")"}
		}
		if t.legacy && api.functions != nil {
			api.callVariant(t.class+"-"+name, selectors) // one is a list too
			continue
		}
		api.AddVariant(t.class+"-"+name, selectors...)
	}

	var components []*Obj
	for name, v := range api.themeEntries("typography").All() {
		class := "." + t.class
		if name != "DEFAULT" {
			class += "-" + name
		}
		components = append(components, NewObj(class, t.css(class, v)))
	}
	api.AddComponents(components, nil)
}

// css is the styles of a class: the css of its theme entry, an object or a
// list of them.
func (t *typography) css(class string, entry any) *Obj {
	o, _ := entry.(*Obj)
	list, ok := o.lookup("css").([]any)
	if !ok {
		list = []any{o.lookup("css")}
	}
	merged := NewObj()
	for _, css := range list {
		if css, ok := css.(*Obj); ok {
			merged = mergeStyles(merged, css)
		}
	}
	if t.legacy {
		return merged
	}
	out := NewObj()
	for k, v := range merged.All() {
		if _, ok := v.(*Obj); ok {
			k = t.where(k, class)
		}
		out.Set(k, v)
	}
	return out
}

// where makes a selector weigh nothing, so that any utility wins from it, and
// leave out what is in a not-prose element.
func (t *typography) where(selector, class string) string {
	inner, pseudos := commonTrailingPseudos(selector)
	if strings.HasPrefix(selector, ">") {
		inner = class + " " + inner
	}
	not := `[class~="` + t.not + `"]`
	return ":where(" + inner + "):not(:where(" + not + "," + not + " *))" + pseudos
}

// commonTrailingPseudos takes the pseudo-elements that all selectors of a list
// end in off it, because :where() cannot hold them.
func commonTrailingPseudos(selector string) (rest, pseudos string) {
	root := parseSelector(selector)
	for {
		last, value, same := -1, "", true
		for i, s := range root.sels {
			if n := len(s.nodes); n > 0 && s.nodes[n-1].kind == selPseudo && strings.HasPrefix(s.nodes[n-1].value, "::") {
				// Like in JavaScript, selectors without one only count
				// before others that have one.
				same = same && i == last+1 && (i == 0 || value == s.nodes[n-1].value)
				last, value = i, s.nodes[n-1].value
			}
		}
		if last < 0 || !same {
			break
		}
		first := root.sels[0].nodes
		pseudos = first[len(first)-1].String() + pseudos
		for _, s := range root.sels[:last+1] {
			s.nodes = s.nodes[:len(s.nodes)-1]
		}
	}
	if pseudos == "" {
		return selector, ""
	}
	return root.String(), pseudos
}

// mergeStyles returns target with the styles of source added to it, also in
// the objects they both have and in the items of lists.
func mergeStyles(target, source *Obj) *Obj {
	out := NewObj()
	if target != nil {
		out = target.Clone()
	}
	for k, v := range source.All() {
		old := out.lookup(k)
		switch x := v.(type) {
		case *Obj:
			o, ok := old.(*Obj)
			if !ok && truthy(old) {
				continue
			}
			v = mergeStyles(o, x)
		case []any:
			l, ok := old.([]any)
			if !ok && truthy(old) {
				continue
			}
			l = append([]any(nil), l...)
			for i, item := range x {
				if i == len(l) {
					l = append(l, nil)
				}
				a, _ := l[i].(*Obj)
				if b, ok := item.(*Obj); ok && a != nil {
					item = mergeStyles(a, b)
				}
				l[i] = item
			}
			v = l
		}
		out.Set(k, v)
	}
	return out
}
