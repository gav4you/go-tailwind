package go4windjs

// Writing values of the engine as code that go4wind can read: data as it is, and
// functions as what they return. Plugins are in writeplugin.go.

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/tailwind"
)

var errUnwritable = errors.New("the config has something that is not data and that a config has no place for")

// write is a value as code for the place p of a config. ok is false for what is
// neither data nor something that a config can have there.
func (g *migration) write(v goja.Value, p place) (x any, ok bool) {
	err := g.try(func() {
		if x = g.value(v, p, 0); x == code("undefined") && isFunction(v) {
			panic(errUnwritable)
		}
	})
	if err != nil {
		g.failure = err
	}
	return x, err == nil
}

func (g *migration) value(v goja.Value, p place, depth int) any {
	if depth > 100 {
		panic(errUnwritable)
	}
	o, ok := v.(*goja.Object)
	switch {
	case v == nil || goja.IsUndefined(v):
		return code("undefined")
	case ok:
	case goja.IsString(v):
		return g.string(v.String())
	case goja.IsNull(v), goja.IsNumber(v), v.ExportType().Kind() == reflect.Bool:
		return code(v.String())
	default:
		panic(errUnwritable)
	}
	if at, ok := g.places[o]; ok && p == elsewhere {
		p = at
	}
	if n := g.e.cssNode(o); n != nil {
		return styles(n)
	}
	switch {
	case p == inPlugin:
		return g.plugin(o)
	case p == inPreset:
		return g.preset(o)
	case isFunction(o):
		return g.function(o, p)
	}
	switch o.ClassName() {
	case "Array":
		l := list{}
		for i := range o.Get("length").ToInteger() {
			v := o.GetIdx(i)
			x := g.value(v, p.in(strconv.FormatInt(i, 10)), depth+1)
			if o, ok := v.(*goja.Object); ok && g.e.cssNode(o) != nil {
				if sheet, ok := x.(list); ok {
					l = append(l, sheet...)
					continue
				}
			}
			l = append(l, x)
		}
		return l
	case "RegExp":
		return code(o.String())
	case "String":
		return g.string(o.String())
	case "Number", "Boolean":
		return code(o.String())
	case "Object":
		return g.object(o, p, depth)
	}
	panic(errUnwritable)
}

// object is an object without the functions in it that can't be in the new config.
func (g *migration) object(o *goja.Object, p place, depth int) any {
	x, keys := object{}, o.Keys()
	if from, n := g.fromTheme(o, keys); from != nil && p == inCall {
		if n == len(keys) && (g.among == 0 || g.isOfTheme(o)) { // else others can change it later
			return from
		}
		x, keys = object{{nil, from}}, keys[n:]
	}
	var note string
	var left []string
	minor := true
	for _, k := range keys {
		v, in := o.Get(k), p.in(k)
		var y any
		write := func() { y = g.value(v, in, depth+1) }
		switch {
		case (in == inExtract || in == inTransform) && p != in && !isNullish(v):
			if g.try(write) != nil {
				note, g.leftOut = readers[k], true
				continue
			}
		case isFunction(v) && (in == elsewhere || in == inSection || in == inColors):
			if g.try(write) != nil || y == code("undefined") {
				left, minor = append(left, k), minor && in == elsewhere
				continue
			}
		default:
			write()
		}
		x = append(x, property{str(k), y})
	}
	if g.typed {
		x = typedConfig(x, p)
	}
	switch {
	case note != "":
		return noted{note: note, of: x}
	case len(left) == 1:
		return noted{note: left[0] + " is left out, because it is a function that needs more than its arguments", of: x, minor: minor}
	case left != nil:
		return noted{note: someOf(left) + " are left out, because they are functions that need more than their arguments", of: x, minor: minor}
	}
	return x
}

// readers are the notes about functions for the content that go4wind can't read.
var readers = map[string]string{
	"extract":          "go4wind can't read content.extract, so it is left out",
	"transform":        "go4wind can't read content.transform, so it is left out",
	"defaultExtractor": "go4wind can't read defaultExtractor, so it is left out",
	"extractors":       "go4wind can't read extractors, so they are left out",
}

// string is a string, as a path from the file when it is one in its directory.
func (g *migration) string(s string) any {
	dir := filepath.ToSlash(filepath.Dir(g.file))
	path := strings.TrimPrefix(s, "!")
	if rest, ok := strings.CutPrefix(path, dir); ok && len(dir) > 1 && (rest == "" || rest[0] == '/') && g.hasDir() {
		return pattern{s[:len(s)-len(path)], "__dirname", rest}
	}
	return str(s)
}

func (g *migration) function(o *goja.Object, p place) any {
	f, _ := goja.AssertFunction(o)
	switch p {
	case inCall:
		return o // for the call to write
	case inExtract, inTransform:
		if x := g.source(o); x != nil && g.reads(g.style.text(x, "", 0), o, p) {
			return x
		}
		panic(errUnwritable)
	case inSection:
		args := g.e.sectionArgs(&tailwind.FuncArgs{Theme: g.theme})
		return g.first(o, p, "",
			func() any { return g.source(o) },
			func() any {
				x := g.value(g.e.call(f, args...), inColors, 0)
				if !reflect.DeepEqual(g.value(g.e.call(f, args...), inColors, 0), x) {
					return noted{note: "a function that gives something else each time always gives the same now", of: x}
				}
				return x
			})
	case inColors:
		return g.color(o, f)
	case inDark:
		return g.first(o, p, "the function in darkMode changes rules in a way that go4wind can't, so dark: gives other CSS",
			func() any {
				text := g.source(o)
				if text == nil {
					return nil
				}
				config, err := g.readConfig(g.withConfig(g.style.text(text, "", 0), p))
				if err != nil {
					return nil
				}
				mode, _ := config.Get("darkMode")
				if _, err := g.darkCSS(mode); err != nil {
					return nil // the build would stop at it
				}
				return text
			},
			func() any { return g.darkVariant(o) })
	case elsewhere: // Tailwind doesn't call it
		return g.first(o, p, "", func() any { return g.source(o) }, func() any { return code("undefined") })
	}
	panic(errUnwritable)
}

// first is the first way to write v that go4wind reads as v, or the last one with
// the note.
func (g *migration) first(v goja.Value, p place, note string, ways ...func() any) (x any) {
	for _, way := range ways {
		var y any
		if g.try(func() { y = way() }) != nil || y == nil {
			continue
		}
		if x = y; g.reads(g.style.text(x, "", 0), v, p) {
			return x
		}
	}
	switch {
	case x == nil && p == inDark:
		panic(errors.New("go4wind can't run the function in darkMode"))
	case x == nil:
		panic(errUnwritable)
	case note == "":
		return x
	}
	return noted{note: note, of: x}
}

// source is the text of a function that needs nothing but its arguments, what is in the file, and
// these names, or nil.
func (g *migration) source(o *goja.Object, names ...string) any {
	s := o.String()
	if strings.Contains(s, "[native code]") {
		return nil
	}
	lines := strings.Split(s, "\n")
	template := func(l string) bool { return strings.Count(l, "`")%2 == 1 } // that goes on in the next line
	if len(lines) > 1 && !slices.ContainsFunc(lines, template) {
		common := -1
		for _, l := range lines[1:] {
			if n := len(l) - len(strings.TrimLeft(l, " \t")); strings.TrimSpace(l) != "" && (common < 0 || n < common) {
				common = n
			}
		}
		for i, l := range lines[1:] {
			l = l[min(max(common, 0), len(l)):]
			text := strings.TrimLeft(l, "\t")
			lines[i+1] = strings.Repeat(g.style.indent, len(l)-len(text)) + text
		}
	}
	text, f, at := parseFunction(g.name, strings.Join(lines, "\n"))
	if f == nil || g.lacksNames(f, names) {
		return nil
	}
	if g.typed {
		text = withTypes(text, f, at)
	}
	return code(text)
}

// color is a colour that is a function of its opacity.
func (g *migration) color(o *goja.Object, f goja.Callable) any {
	head, typed := "({ opacityValue }) =>", func(x any) any { return x }
	if g.typed { // the type of a colour is a text
		head, typed = "({ opacityValue }: any) =>", func(x any) any { return cast{x} }
	}
	with := func(opacity string) any {
		args := g.e.vm.NewObject()
		if opacity != "" {
			set(args, "opacityValue", opacity)
		}
		return g.value(g.e.call(f, args), inCall, 0)
	}
	return g.first(o, inColors, "a colour that is computed from its opacity in its own way is always opaque now",
		func() any {
			plain, half := with(""), with(string(opacityMark))
			if reflect.DeepEqual(plain, half) {
				return typed(arrow{"() =>", plain})
			}
			return typed(arrow{head, choice{code("opacityValue === undefined"), plain, filled(half)}})
		},
		func() any {
			if x := g.source(o); x != nil {
				return typed(x)
			}
			return nil
		},
		func() any { return with("") })
}
