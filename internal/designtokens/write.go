package designtokens

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/intellisense"
)

// This file writes a theme for Tailwind 4 as a stylesheet, and for Tailwind 3 as JSON for the config.

// CSS returns a stylesheet with the theme for Tailwind 4. head is the text of the comment at its start.
func (t *Theme) CSS(head string) string {
	var b strings.Builder
	b.WriteString("/* " + strings.ReplaceAll(head, "*/", "* /") + " */\n")
	if len(t.Themes) > 0 {
		b.WriteString("@import \"go4wind/theme.css\";\n\n")
	}
	block := func(name string, lines func(v *Value) []string) {
		b.WriteString("@theme" + name + " {\n")
		group := ""
		for _, v := range t.sorted() {
			for _, line := range lines(v) {
				if own := v.Group; own != group {
					if group != "" {
						b.WriteString("\n")
					}
					group = own
				}
				b.WriteString("  " + line + "\n")
			}
		}
		b.WriteString("}\n")
	}
	for _, theme := range append([]string{""}, t.Themes...) {
		if theme != "" {
			b.WriteString("\n")
		}
		block(strings.TrimRight(" "+theme, " "), func(v *Value) (lines []string) {
			text := v.In[theme]
			if text == nil {
				return nil
			}
			line := func(name, css, note string) {
				if note != "" {
					note = " /* " + note + " */"
				}
				lines = append(lines, name+": "+css+";"+note)
			}
			line(v.Variable(), text.CSS, text.Note)
			for _, p := range text.With {
				line(v.Variable()+"--"+p.Name, p.CSS, p.Note)
			}
			return lines
		})
		if theme == "" && len(t.Inline) > 0 {
			b.WriteString("\n@theme inline {\n")
			for _, i := range t.Inline {
				fmt.Fprintf(&b, "  %s: %s;\n", i[0], i[1])
			}
			b.WriteString("}\n")
		}
	}
	return b.String()
}

var groupOrder = []string{"color", "font", "text", "font-weight", "leading", "tracking", "spacing", "radius", "border-width", "shadow", "inset-shadow", "blur", "opacity", "breakpoint", "container", "aspect", "z-index", "transition-duration", "transition-delay", "ease"}

// sorted returns the values of each group together, and in a group as they are in the files. The line
// height of a text comes behind its size.
func (t *Theme) sorted() []*Value {
	all := slices.Clone(t.Values)
	place := map[string]int{}
	for i, v := range t.Values {
		if v.Group == "text" && !strings.Contains(v.Name, "--") {
			place[v.Name] = i
		}
	}
	at := map[*Value]int{}
	for i, v := range t.Values {
		at[v] = i
		if name, _, ok := strings.Cut(v.Name, "--"); ok {
			at[v] = place[name]
		}
	}
	slices.SortStableFunc(all, func(a, b *Value) int {
		return cmp.Or(cmp.Compare(slices.Index(groupOrder, a.Group), slices.Index(groupOrder, b.Group)), cmp.Compare(at[a], at[b]))
	})
	return all
}

// inConfig are the names of the groups in the config of Tailwind 3.
var inConfig = map[string]string{
	"color": "colors", "font": "fontFamily", "text": "fontSize", "font-weight": "fontWeight", "leading": "lineHeight", "tracking": "letterSpacing",
	"spacing": "spacing", "radius": "borderRadius", "border-width": "borderWidth", "shadow": "boxShadow", "inset-shadow": "boxShadow", "blur": "blur",
	"opacity": "opacity", "breakpoint": "screens", "container": "maxWidth", "aspect": "aspectRatio", "z-index": "zIndex",
	"transition-duration": "transitionDuration", "transition-delay": "transitionDelay", "ease": "transitionTimingFunction",

	"text-color": "textColor", "background-color": "backgroundColor", "border-color": "borderColor", "ring-color": "ringColor",
	"outline-color": "outlineColor", "fill": "fill", "stroke": "stroke",
}

// JSON returns the theme for theme.extend in the config of Tailwind 3, which has one value for each
// name. So the values of other themes aren't in it.
func (t *Theme) JSON() string {
	config := newObject()
	set := func(group, name string, value any) {
		to := inConfig[group]
		if !config.has(to) {
			config.set(to, newObject())
		}
		if name == "" {
			name = "DEFAULT"
		}
		if group == "inset-shadow" {
			name = "inset-" + name
		}
		in := config.object(to)
		// gray-500 belongs to the other shades of gray
		if i := strings.LastIndexByte(name, '-'); i > 0 && strings.HasSuffix(to, "olors") && strings.Trim(name[i+1:], "0123456789") == "" {
			shades := in.object(name[:i])
			if shades == nil {
				shades = newObject()
				if in.has(name[:i]) {
					shades.set("DEFAULT", in.values[name[:i]])
				}
				in.set(name[:i], shades)
			}
			shades.set(name[i+1:], value)
			return
		}
		if in.object(name) != nil {
			in.object(name).set("DEFAULT", value)
			return
		}
		// If the background brand were a text, there would be no bg-brand-500 any more
		if colors := config.object("colors"); strings.HasSuffix(to, "Color") && colors.object(name) != nil {
			shades := newObject()
			shades.set("DEFAULT", value)
			value = shades
		}
		in.set(strings.ReplaceAll(name, "_", "."), value)
	}
	plain := map[string]string{}
	for _, v := range t.sorted() {
		text := v.In[""]
		var value any = text.Plain
		switch v.Group {
		case "color":
			// Tailwind 3 has no bg-brand/50 for a color such as oklch(…)
			if c, ok := intellisense.ReadColor(text.Plain); ok && !strings.HasPrefix(text.Plain, "rgb") && !strings.HasPrefix(text.Plain, "hsl") {
				value = c.Hex()
			}
			plain["var("+v.Variable()+")"] = value.(string)
		case "font":
			var names []any
			for _, name := range splitOutside(text.Plain) {
				names = append(names, name)
			}
			value = names
		case "text":
			if name, part, isPart := strings.Cut(strings.ReplaceAll(v.Name, "_", "."), "--"); isPart {
				list, _ := config.object("fontSize").values[name].([]any)
				if list == nil {
					list = []any{config.object("fontSize").values[name], newObject()}
					config.object("fontSize").set(name, list)
				}
				list[1].(*object).set(partInConfig[part], text.Plain)
				continue
			}
			if len(text.With) > 0 {
				with := newObject()
				for _, p := range text.With {
					with.set(partInConfig[p.Name], p.Plain)
				}
				value = []any{text.Plain, with}
			}
		case "breakpoint": // all in one unit, which is the only way to sort them
			if q, ok := quantityOf(value); ok && q.unit == "rem" {
				value = number(q.n*16) + "px"
			}
		}
		set(v.Group, v.Name, value)
	}
	for _, i := range t.Inline {
		for _, group := range []string{"text-color", "background-color", "border-color", "ring-color", "outline-color", "fill", "stroke"} {
			if name, ok := strings.CutPrefix(i[0], "--"+group+"-"); ok {
				set(group, name, plain[i[1]])
			}
		}
	}
	var b strings.Builder
	writeJSON(&b, config, "")
	b.WriteByte('\n')
	return b.String()
}

var partInConfig = map[string]string{"line-height": "lineHeight", "letter-spacing": "letterSpacing", "font-weight": "fontWeight"}

func writeJSON(b *strings.Builder, value any, indent string) {
	switch x := value.(type) {
	case *object:
		b.WriteString("{\n")
		for i, name := range x.names {
			if i > 0 {
				b.WriteString(",\n")
			}
			b.WriteString(indent + "  " + quoted(name) + ": ")
			writeJSON(b, x.values[name], indent+"  ")
		}
		b.WriteString("\n" + indent + "}")
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteString(", ")
			}
			if o, ok := e.(*object); ok {
				b.WriteByte('{')
				for i, name := range o.names {
					if i > 0 {
						b.WriteString(", ")
					}
					b.WriteString(quoted(name) + ": " + quoted(o.text(name)))
				}
				b.WriteByte('}')
				continue
			}
			writeJSON(b, e, indent)
		}
		b.WriteByte(']')
	case string:
		b.WriteString(quoted(x))
	}
}

func quoted(s string) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(s) // which works for every text
	return strings.TrimSpace(b.String())
}
