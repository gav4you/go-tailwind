package go4windjs

// What goes into a TypeScript config has to pass the type checks of its project. Tailwind's types
// lack some of what Tailwind itself takes: a style can't be a number there, for example.

import (
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/jsstyle"
	"github.com/gav4you/go4wind/tailwind"
)

// ---- calls to the plugin API ----

// typedCall is a call to the plugin API as TypeScript takes it.
func typedCall(c call) call {
	args := slices.Clone(c.args)
	if c.fn != "matchVariant" { // Tailwind passes over more of them too
		args = args[:min(len(args), 2)]
	}
	switch c.fn {
	case "addBase", "addComponents", "addUtilities":
		args[0] = typedStyles(args[0])
	case "matchComponents", "matchUtilities":
		fns, _ := args[0].(object)
		fns = slices.Clone(fns)
		for i, p := range fns {
			switch f := p.value.(type) {
			case arrow:
				fns[i].value = arrow{f.head, typedStyles(f.body)}
			case code:
				fns[i].value = cast{f} // it can return numbers
			}
		}
		args[0] = fns
	case "addVariant":
		if f, ok := at(args, 1).(code); ok {
			args[1] = cast{f} // the type is for functions without arguments
		}
	case "matchVariant":
		if f, ok := args[1].(arrow); ok && f.body == code("null") {
			args[1] = cast{f}
		}
	}
	for i, x := range args[1:] {
		if options, ok := x.(object); ok {
			args[i+1] = typedOptions(options, knownOptions[c.fn])
		}
	}
	return call{c.fn, args}
}

// knownOptions are the options of the plugin API. Tailwind passes over all others.
var knownOptions = map[string][]string{
	"addComponents":   {"respectPrefix", "respectImportant"},
	"addUtilities":    {"respectPrefix", "respectImportant"},
	"matchComponents": {"respectPrefix", "respectImportant", "type", "values", "modifiers", "supportsNegativeValues"},
	"matchUtilities":  {"respectPrefix", "respectImportant", "type", "values", "modifiers", "supportsNegativeValues"},
	"matchVariant":    {"values", "sort"},
}

// valueTypes are what the option type can have.
var valueTypes = list{
	str("any"), str("color"), str("url"), str("image"), str("length"), str("percentage"), str("position"), str("lookup"),
	str("generic-name"), str("family-name"), str("number"), str("line-width"), str("absolute-size"), str("relative-size"), str("shadow"),
}

func typedOptions(options object, known []string) object {
	out := object{}
	for _, p := range options {
		name, _ := p.key.(str)
		if known != nil && !slices.Contains(known, string(name)) {
			continue
		}
		fits := true
		switch x := p.value.(type) {
		case object:
			fits = allTexts(x)
			x = slices.Clone(x)
			for i, p := range x {
				x[i] = typedSpread(p)
			}
			p.value = x
		case list:
			fits = name == "type" && !slices.ContainsFunc(x, func(x any) bool { return !slices.Contains(valueTypes, x) })
		case str:
			fits = name != "type" || slices.Contains(valueTypes, any(x))
		}
		if !fits {
			p.value = cast{p.value}
		}
		out = append(out, p)
	}
	return out
}

// typedSpread is p with a call that can return anything if it is one of theme() with ... before it.
func typedSpread(p property) property {
	if c, ok := p.value.(call); ok && p.key == nil && (c.fn == "theme" || c.fn == "config") {
		c.fn += "<any>"
		p.value = c
	}
	return p
}

// typedStyles are styles with texts in the place of numbers.
func typedStyles(x any) any {
	switch x := x.(type) {
	case object:
		out := object{}
		for _, p := range x {
			p = typedSpread(p)
			if p.value = typedStyle(p); p.value != nil {
				out = append(out, p)
			}
		}
		if slices.ContainsFunc(out, func(p property) bool { _, ok := p.key.(pattern); return ok }) && !sameNames(out) {
			return cast{out}
		}
		return out
	case list:
		out := list{}
		for _, v := range x {
			if l, ok := v.(list); ok { // Tailwind takes a list in a list, but there is no type for it
				out = append(out, typedStyles(l).(list)...)
			} else {
				out = append(out, typedStyles(v))
			}
		}
		return out
	case choice:
		return typedChoice(x, typedStyles)
	case lookup:
		return lookup{cast{typedStyles(x.of)}, x.key, typedStyles(x.other)}
	case arrow:
		return cast{x}
	}
	return x
}

// typedStyle is the value of a property of styles, or nil if it says that there is none.
func typedStyle(p property) any {
	name, ok := p.key.(str)
	if !ok {
		return typedStyles(p.value)
	}
	switch x := p.value.(type) {
	case code:
		n, err := strconv.ParseFloat(string(x), 64)
		isBool := x == "true" || x == "false"
		switch {
		case x == "undefined" || x == "false" && name[0] != '@':
			return nil
		case err != nil && !isBool:
			return x
		case name[0] == '@':
			return str("") // an at-rule without a block
		case isBool:
			return str(x)
		}
		return str(jsstyle.Number(jsstyle.Property(string(name)), n))
	case list:
		out := make(list, len(x))
		for i, v := range x {
			if out[i] = typedStyle(property{name, v}); !isText(out[i]) {
				return cast{x}
			}
		}
		return out
	case choice:
		return typedChoice(x, func(x any) any { return typedStyle(property{name, x}) })
	}
	return typedStyles(p.value)
}

// typedChoice is one of two styles, or of two values.
func typedChoice(x choice, typed func(x any) any) any {
	way := func(x any) any {
		if x = typed(x); x == nil || x == code("undefined") {
			return code("null")
		}
		return x
	}
	x.yes, x.no = way(x.yes), way(x.no)
	if !sameNames(object{{nil, x.yes}, {nil, x.no}}) {
		return cast{x}
	}
	return x
}

// sameNames reports whether all objects among the values of x have the same names. If they don't,
// and x can have one or the other, TypeScript gives each the names of the others with undefined,
// which is no style.
func sameNames(x object) bool {
	var first object
	for _, p := range x {
		o, ok := p.value.(object)
		if ok && first != nil && !slices.EqualFunc(first, o, func(p, q property) bool { return reflect.DeepEqual(p.key, q.key) }) {
			return false
		}
		if ok {
			first = o
		}
	}
	return true
}

// ---- settings ----

// typedConfig is an object at the place at of a config as TypeScript takes it.
func typedConfig(x object, at place) object {
	for i, p := range x {
		name, _ := p.key.(str)
		fits := true
		switch at {
		case inConfig, inPreset:
			switch name {
			case "content":
				o, isObject := unnoted(p.value).(object)
				fits = !isObject || slices.ContainsFunc(o, func(p property) bool { return p.key == str("files") })
			case "darkMode":
				fits = p.value != code("false")
			}
		case inTheme, inExtend:
			fits = fitsSection(string(name), p.value)
		}
		if !fits {
			x[i].value = cast{p.value}
		}
	}
	return x
}

// defaultTheme has the sections that there are types for.
var defaultTheme = sync.OnceValue(tailwind.DefaultTheme)

// fitsSection reports whether x has the type that Tailwind gives this section of the theme.
func fitsSection(name string, x any) bool {
	section, ok := unnoted(x).(object)
	if _, known := defaultTheme().Get(name); !ok || !known {
		return true
	}
	// each reports whether a value that is no text fits in another way.
	each := func(fits func(x any) bool) bool {
		return !slices.ContainsFunc(section, func(p property) bool { return p.key != nil && !isText(p.value) && !fits(p.value) })
	}
	switch name {
	case "container":
		return true
	case "boxShadow", "dropShadow":
		return each(areTexts)
	case "fontFamily":
		return each(func(x any) bool {
			l, _ := x.(list)
			return areTexts(x) || len(l) == 2 && (isText(l[0]) || areTexts(l[0])) && hasTexts(l[1], "fontFeatureSettings", "fontVariationSettings")
		})
	case "fontSize":
		return each(func(x any) bool {
			l, _ := x.(list)
			return len(l) == 2 && isText(l[0]) && (isText(l[1]) || hasTexts(l[1], "lineHeight", "letterSpacing", "fontWeight"))
		})
	case "keyframes":
		return each(func(x any) bool {
			steps, ok := x.(object)
			return ok && !slices.ContainsFunc(steps, func(p property) bool { o, ok := p.value.(object); return !ok || !allTexts(o) })
		})
	case "screens":
		return each(func(x any) bool {
			l, ok := x.(list)
			if !ok {
				l = list{x}
			}
			return !slices.ContainsFunc(l, func(x any) bool { return !hasTexts(x, "raw", "min", "max") })
		})
	case "colors", "fill", "gradientColorStops", "stroke":
		return isColors(section)
	}
	return strings.HasSuffix(name, "Color") && isColors(section) || allTexts(section)
}

func isText(x any) bool {
	switch unnoted(x).(type) {
	case str, pattern, cast:
		return true
	}
	return false
}

func areTexts(x any) bool {
	l, ok := x.(list)
	return ok && !slices.ContainsFunc(l, func(x any) bool { return !isText(x) })
}

// allTexts reports whether an object has only texts, besides what another one gives it.
func allTexts(x object) bool {
	return !slices.ContainsFunc(x, func(p property) bool { return p.key != nil && !isText(p.value) })
}

// hasTexts reports whether x is an object with some of these names, and texts for them.
func hasTexts(x any, names ...string) bool {
	o, ok := x.(object)
	return ok && allTexts(o) && !slices.ContainsFunc(o, func(p property) bool {
		name, _ := p.key.(str)
		return !slices.Contains(names, string(name))
	})
}

// isColors reports whether x is a text or an object with texts, at any depth.
func isColors(x any) bool {
	o, ok := unnoted(x).(object)
	if !ok {
		return isText(x)
	}
	return !slices.ContainsFunc(o, func(p property) bool { return p.key != nil && !isColors(p.value) })
}

// ---- functions ----

// withTypes is the text of a function, which f has from the byte at on, as TypeScript takes it: the
// arguments of it and of the functions in it can be anything, and so can the objects that it makes.
func withTypes(text string, f *jsread.File, at int) string {
	type insert struct {
		at   int
		text string
	}
	var inserts []insert
	add := func(p *jsread.Pattern, typ string) {
		start := p.Offset() - at
		end := start + lenPattern(text[start:])
		if strings.HasPrefix(strings.TrimSpace(text[end:]), "=>") { // a => a
			inserts = append(inserts, insert{start, "("})
			typ += ")"
		}
		inserts = append(inserts, insert{end, typ})
	}
	eachNode(f, func(x any, _ []*jsread.Scope) {
		switch x := x.(type) {
		case jsread.Member:
			if o, ok := x.X.(*jsread.Object); ok && x.Index != nil { // { … }[value]
				start := o.Offset() - at
				inserts = append(inserts, insert{start, "("}, insert{start + lenPattern(text[start:]), " as any)"})
			}
		case jsread.Func:
			for _, p := range x.Params {
				add(p, ": any")
			}
			if x.Rest != nil {
				add(x.Rest, ": any[]")
			}
		case jsread.VarDecl:
			switch x.Init.(type) {
			case *jsread.Object, *jsread.Array: // more can come into it later
				if x.Target.Kind == jsread.NamePattern {
					add(x.Target, ": any")
				}
			}
		}
	})
	slices.SortStableFunc(inserts, func(a, b insert) int { return b.at - a.at })
	for _, in := range inserts {
		text = text[:in.at] + in.text + text[in.at:]
	}
	return text
}

var varName = regexp.MustCompile(`^[\w$\x80-\x{10ffff}]+`)

// lenPattern is how long the name, or the { … } or [ … ], is that a text begins with.
func lenPattern(text string) int {
	depth := 0
	for i := 0; i < len(text); i++ {
		switch quote := text[i]; quote {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			depth--
		case '\'', '"', '`':
			for i++; i < len(text) && text[i] != quote; i++ {
				if text[i] == '\\' {
					i++
				}
			}
		default:
			if depth == 0 {
				return len(varName.FindString(text))
			}
		}
		if depth == 0 {
			return i + 1
		}
	}
	return len(text)
}
