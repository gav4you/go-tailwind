package tailwind

// Port of tailwindcss-rtl 1.0.0 (MIT, 20lives), for Tailwind 3 and 4.

import (
	"math"
	"strconv"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// rtlPlugin is tailwindcss-rtl. With the option forms it turns around the arrow of a
// <select> that has the look of @tailwindcss/forms: "base" for the elements, "class" for
// .form-select, and true for both.
func rtlPlugin(options *Obj) (*PluginDef, error) {
	forms, _ := options.Get("forms")
	return &PluginDef{Handler: func(api *PluginAPI) {
		r := rtl{PluginAPI: api}
		if api.functions != nil {
			_, is3 := api.functions.lookup("corePlugins").(JSFunc)
			r.is4 = !is3
		}
		if !r.is4 {
			r.logical()
		}
		r.corners()
		r.between()
		r.mirrored()
		r.forms(forms)
	}}, nil
}

type rtl struct {
	*PluginAPI
	is4 bool
}

// has reports whether a core plugin of Tailwind 3 is on.
func (r rtl) has(name string) bool {
	if r.functions != nil {
		on, _ := r.call("corePlugins", name).(bool)
		return on
	}
	return r.corePluginEnabled(name)
}

// rtlStyle makes the CSS of a utility from its value.
type rtlStyle = func(value any) *Obj

// match adds utilities with the values of the theme. named has the name and the style of each.
func (r rtl) match(values *Obj, negative bool, named ...any) {
	var utilities []NamedUtility
	for i := 0; i < len(named); i += 2 {
		style := named[i+1].(rtlStyle)
		utilities = append(utilities, NamedUtility{Name: named[i].(string), Fn: func(value, _ any) []*Obj {
			return []*Obj{style(value)}
		}})
	}
	r.MatchUtilities(utilities, MatchOptions{Values: values, SupportsNegativeValues: negative})
}

// property is a style that gives the value to properties as it is.
func property(names ...string) rtlStyle {
	return func(value any) *Obj {
		o := NewObj()
		for _, name := range names {
			o.Set(name, value)
		}
		return o
	}
}

// logical adds the classes that Tailwind got between 3.0 and 3.4. This is 3.4, which has them
// all, so the plugin leaves them out, unless the config switches off the core plugin that they
// are in. With a list of core plugins that lacks those which came with 3.4, the plugin takes
// this for an older version, and then adds classes that Tailwind has as well.
func (r rtl) logical() {
	is34 := r.has("size") || r.has("textWrap") || r.has("contain")
	is33 := is34 || r.has("lineClamp") || r.has("hyphens") || r.has("listStyleImage") ||
		r.Theme("gradientColorStopPositions") != nil && r.Theme("listStyleImage") != nil
	is31 := is33 || r.has("borderSpacing")

	if !is31 || !r.has("textAlign") {
		r.AddUtilities(NewObj(".text-start", NewObj("text-align", "start"), ".text-end", NewObj("text-align", "end")), nil)
	}
	if !is33 || !r.has("margin") {
		r.match(r.ThemeObj("margin"), true, "ms", property("margin-inline-start"), "me", property("margin-inline-end"))
	}
	if !is33 || !r.has("padding") {
		r.match(r.ThemeObj("padding"), false, "ps", property("padding-inline-start"), "pe", property("padding-inline-end"))
	}
	if !is33 || !r.has("inset") {
		r.match(r.ThemeObj("inset"), true, "start", property("inset-inline-start"), "end", property("inset-inline-end"))
	}
	if !is33 || !r.has("borderRadius") {
		r.match(r.ThemeObj("borderRadius"), false,
			"rounded-s", property("border-start-start-radius", "border-end-start-radius"),
			"rounded-e", property("border-start-end-radius", "border-end-end-radius"))
	}
	if !is33 || !r.has("borderWidth") {
		r.match(r.ThemeObj("borderWidth"), false, "border-s", property("border-inline-start-width"), "border-e", property("border-inline-end-width"))
	}
	if !is34 || !r.has("float") {
		r.AddUtilities(NewObj(".float-start", NewObj("float", "inline-start"), ".float-end", NewObj("float", "inline-end")), nil)
	}
	if !is34 || !r.has("clear") {
		r.AddUtilities(NewObj(".clear-start", NewObj("clear", "inline-start"), ".clear-end", NewObj("clear", "inline-end")), nil)
	}
}

// ---- values ----

var (
	rtlNumber  = lazyregexp.New(`^\d+(\.\d+)?$`)
	rtlInteger = lazyregexp.New(`^\d+$`)
)

// values are those of a section. With Tailwind 4 they are without the names that are numbers:
// bare says what the number in a class name stands for.
func (r rtl) values(section string, number *lazyregexp.Regexp, bare func(number string) string) *Obj {
	if !r.is4 {
		if values := r.ThemeObj(section); values != nil {
			return values
		}
		return NewObj()
	}
	values := NewObj()
	// Not r.Theme, which leaves out null: a class whose value is that has no CSS. A list has only
	// numbers for names, so theme stays nil then.
	var theme *Obj
	if f, ok := r.functions.lookup("theme").(JSFunc); ok {
		theme, _ = f(section).(*Obj)
	}
	for name, value := range theme.All() {
		if !number.MatchString(name) {
			values.Set(name, value)
		}
	}
	if bare != nil {
		values.Set(bareValue, JSFunc(func(args ...any) any {
			v, _ := args[0].(*Obj)
			text, _ := v.lookup("value").(string)
			if _, isFraction := v.lookup("fraction").(string); !isFraction && number.MatchString(text) {
				if value := bare(text); value != "" {
					return value
				}
			}
			return nil
		}))
	}
	return values
}

// spacing are the values of a section with lengths. With Tailwind 4 a number is a multiple of
// --spacing, in steps of a quarter.
func (r rtl) spacing(section string) *Obj {
	return r.values(section, rtlNumber, func(number string) string {
		if n, _ := strconv.ParseFloat(number, 64); math.Mod(n, 0.25) != 0 {
			return ""
		}
		return "calc(var(--spacing) * " + number + ")"
	})
}

// ---- what Tailwind has no class for ----

func (r rtl) corners() {
	r.match(r.values("borderRadius", rtlInteger, nil), false,
		"rounded-ts", property("border-start-start-radius"),
		"rounded-te", property("border-start-end-radius"),
		"rounded-bs", property("border-end-start-radius"),
		"rounded-be", property("border-end-end-radius"))
}

// between adds the space and the lines between the children of an element.
func (r rtl) between() {
	const siblings = " > :not([hidden]) ~ :not([hidden])"
	add := func(name string, values *Obj, negative bool, before, after string) {
		reverse := "--tw-" + name + "-reverse"
		r.match(values, negative, name, func(value any) *Obj {
			size := "calc(" + jsString(value) + " * "
			return NewObj("&"+siblings, NewObj(reverse, "0", before, size+"var("+reverse+"))", after, size+"calc(1 - var("+reverse+")))"))
		})
		r.AddUtilities(NewObj("."+name+"-reverse"+siblings, NewObj(reverse, "1")), nil)
	}
	add("space-s", r.spacing("space"), true, "margin-inline-end", "margin-inline-start")
	width := r.values("divideWidth", rtlNumber, func(number string) string {
		if !rtlInteger.MatchString(number) {
			return ""
		}
		return number + "px"
	})
	add("divide-s", width, false, "border-inline-end-width", "border-inline-start-width")
}

// mirrored adds the classes that CSS has no logical property for. These have a second rule for
// pages from right to left.
func (r rtl) mirrored() {
	const inRTL = "&:where(:dir(rtl))"
	for _, u := range [][2]string{{"origin", "transform-origin"}, {"bg", "background-position"}} {
		name, property := u[0], u[1]
		classes := NewObj()
		for _, side := range []string{"", "top-", "bottom-"} {
			left, right := "left", "right"
			if side != "" {
				left, right = side[:len(side)-1]+" left", side[:len(side)-1]+" right"
			}
			classes.Set("."+name+"-"+side+"start", NewObj(property, left, inRTL, NewObj(property, right)))
			classes.Set("."+name+"-"+side+"end", NewObj(property, right, inRTL, NewObj(property, left)))
		}
		r.AddUtilities(classes, nil)
	}

	transform := [2]string{"transform", "translate(var(--tw-translate-x), var(--tw-translate-y, 0)) rotate(var(--tw-rotate, 0)) " +
		"skewX(var(--tw-skew-x, 0)) skewY(var(--tw-skew-y, 0)) scaleX(var(--tw-scale-x, 1)) scaleY(var(--tw-scale-y, 1))"}
	if r.is4 {
		transform = [2]string{"translate", "var(--tw-translate-x) var(--tw-translate-y, 0)"}
	}
	translate := func(ltr, rtl any) *Obj {
		return NewObj("--tw-translate-x", ltr, transform[0], transform[1], inRTL, NewObj("--tw-translate-x", rtl))
	}
	flipped := func(value any) any { return "calc(" + jsString(value) + " * -1)" }
	r.match(r.spacing("translate"), true,
		"translate-e", func(value any) *Obj { return translate(value, flipped(value)) },
		"translate-s", func(value any) *Obj { return translate(flipped(value), value) })
}

// forms turns around the arrow that @tailwindcss/forms gives a <select>. Its rules have to come
// after those of that plugin.
func (r rtl) forms(strategy any) {
	arrow := NewObj("background-position", "left 0.5rem center", "padding-right", "0.75rem", "padding-left", "2.5rem")
	without := NewObj("background-position", "initial", "padding-left", "0.75rem")
	if strategy == true || strategy == "base" {
		r.AddBase(NewObj(
			"select:where(:dir(rtl))", arrow,
			`select:where([multiple]):where(:dir(rtl)), select:where([size]:not([size="1"])):where(:dir(rtl))`, without))
	}
	if strategy == true || strategy == "class" {
		r.AddComponents(NewObj(
			".form-select:where(:dir(rtl))", arrow,
			`.form-select:where([size]:not([size="1"])):where(:dir(rtl))`, without), nil)
	}
}
