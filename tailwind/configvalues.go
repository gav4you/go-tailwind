package tailwind

// Config values that are not plain data: text given as content, safelist
// patterns (regular expressions) and colours written as functions, with the
// form reference/export-config.cjs gives the last two in JSON.

import (
	"fmt"
	"strings"
)

// RawContent is a content entry given as text instead of a file:
// { raw: '<div class="p-4">', extension: 'html' }.
type RawContent struct {
	Raw       string
	Extension string // picks the transformer; "" is "html"
}

// SafelistPattern is a safelist entry with a regular expression:
// { pattern: /bg-(red|green)-\d+/, variants: ['hover'] }.
type SafelistPattern struct {
	Pattern  string // the JavaScript source between the slashes
	Flags    string // the letters after them
	Variants []string
}

// ColorFunc is a colour written as a function, a leaf of [Config.Theme]:
//
//	brand: ({ opacityValue }) => `rgb(var(--brand) / ${opacityValue})`
//
// It returns the colour, or nil for JavaScript's undefined. An error stops
// the build.
type ColorFunc func(ColorOptions) (any, error)

// ColorOptions is the object Tailwind calls a colour function with.
type ColorOptions struct {
	// OpacityValue is a string such as "0.5" or "var(--tw-bg-opacity, 1)",
	// a number (float64: Tailwind passes 0 for the end of a gradient) or
	// nil for undefined.
	OpacityValue any
	// OpacityVariable is the custom property an opacity utility sets, such
	// as "--tw-bg-opacity"; "" is undefined.
	OpacityVariable string

	// own is set when the code of a config or a plugin calls the function itself. It can
	// have it from theme(), and give it any arguments. own calls f with them, which is the
	// function as that code made it, and returns the result.
	own func(f any) any
}

// call is the JavaScript call f(o).
func (f ColorFunc) call(o ColorOptions) any {
	v, err := f(o)
	if err != nil {
		fail("%s", err)
	}
	return v
}

// colorFunctionKey marks a colour function in an exported theme.
const colorFunctionKey = "$colorFunction"

// decodeExport puts the values JSON has no form for back into a parsed
// export: the ColorFunc leaves of the theme and the SafelistPattern entries of
// the safelist.
func decodeExport(o *Obj) error {
	if theme, ok := o.Get("theme"); ok {
		if _, err := decodeColorFuncs(theme, "theme"); err != nil {
			return err
		}
	}
	safelist, _ := o.Get("safelist")
	list, _ := safelist.([]any)
	for i, v := range list {
		e, ok := v.(*Obj)
		if !ok {
			continue
		}
		pattern, ok := e.values["pattern"].(string)
		if !ok {
			// JSON.stringify writes a regular expression as {}.
			return fmt.Errorf("config: safelist entry %d has no pattern; export the config again with a current reference/export-config.cjs", i+1)
		}
		p := SafelistPattern{Pattern: pattern}
		p.Flags, _ = e.values["flags"].(string)
		variants, _ := e.values["variants"].([]any)
		for _, x := range variants {
			p.Variants = append(p.Variants, jsString(x))
		}
		list[i] = p
	}
	return nil
}

// decodeColorFuncs returns v, the part of the theme at path, with its colour
// functions decoded.
func decodeColorFuncs(v any, path string) (any, error) {
	var err error
	switch x := v.(type) {
	case *Obj:
		if f, ok := x.Get(colorFunctionKey); ok {
			results, ok := f.(*Obj)
			if !ok {
				return nil, fmt.Errorf("config: %s: %s is not an object", path, colorFunctionKey)
			}
			return exportedColorFunc(results, path), nil
		}
		for _, k := range x.names {
			if x.values[k], err = decodeColorFuncs(x.values[k], path+"."+k); err != nil {
				return nil, err
			}
		}
	case []any:
		for i := range x {
			if x[i], err = decodeColorFuncs(x[i], fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return nil, err
			}
		}
	}
	return v, nil
}

// exportedColorFunc is the colour function that returned these results when
// it was exported. A function can't be written in JSON, so the export has
// what it returned for each kind of call Tailwind makes, as text with
// ${opacityValue} and ${opacityVariable} where those were:
//
//	plain     no opacity
//	variable  for an opacity utility, with opacityVariable
//	number    an opacity that is a number, such as "0.5"
//	values    the same for a function that computes with the number: what it
//	          returned for each opacity in the theme
//	text      any other opacity, such as "50%" or "var(--x)"
//	zero      the number 0, for the end of a gradient
//	opacity   all of these except plain, when one text does for them
//
// A call the export has nothing for is an error.
func exportedColorFunc(results *Obj, path string) ColorFunc {
	return func(o ColorOptions) (any, error) {
		kind, value := "text", jsString(o.OpacityValue)
		isNumber := jsNumberValid(value)
		switch {
		case o.OpacityVariable != "":
			kind = "variable"
		case o.OpacityValue == nil:
			kind = "plain"
		case o.OpacityValue == float64(0):
			kind = "zero"
		case isNumber:
			kind = "number"
		}
		v, ok := results.Get(kind)
		if values, isObj := results.values["values"].(*Obj); !ok && isObj && kind == "number" {
			v, ok = values.Get(value)
		}
		if !ok && kind != "plain" {
			v, ok = results.Get("opacity")
		}
		if !ok {
			if kind == "plain" {
				return nil, fmt.Errorf("%s is a function, and the exported config doesn't say what it returns without an opacity", path)
			}
			return nil, fmt.Errorf("%s is a function, and the exported config doesn't say what it returns for the opacity %s", path, value)
		}
		if s, ok := v.(string); ok {
			return strings.NewReplacer("${opacityValue}", value, "${opacityVariable}", o.OpacityVariable).Replace(s), nil
		}
		return v, nil
	}
}
