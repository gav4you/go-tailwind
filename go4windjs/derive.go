package go4windjs

// Finding what the function of a utility or a variant does, to write it for
// go4wind. The function is called with marks, with a colour and with the values of
// the theme: what comes out shows where the value goes.

import (
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/dop251/goja"
)

// Marks stand for a value, or for a part of what is made from it. Only their
// places in a result matter.
const (
	valueMark    = "\ue000"
	stringMark   = "\ue001" // the value as text
	modifierMark = "\ue002"
	suffixMark   = "\ue003" // the modifier, or nothing without one
	colorMark    = "\ue004" // the colour that the value is, or that it returns
	variableMark = "\ue005" // around the variable for the opacity of that colour
	opacityMark  = "\ue006"
)

// marked is the code for each mark.
var marked = map[string]string{
	valueMark:    "value",
	stringMark:   "value",
	modifierMark: "modifier",
	suffixMark:   "modifier ?? ''",
	colorMark:    "toColorValue(value)",
	opacityMark:  "opacityValue",
}

// filled is a result with code in the places of the marks.
func filled(x any) any {
	return mapped(x, func(s string, isKey bool) any {
		var p pattern
		last, from := "", 0
		for i, r := range s {
			if c, ok := marked[string(r)]; ok {
				last = string(r)
				p = append(p, s[from:i], c)
				from = i + len(last)
			}
		}
		p = append(p, s[from:])
		switch {
		case len(p) == 1:
			return str(s)
		case s == last && !isKey && last != stringMark && last != suffixMark:
			return code(p[1])
		}
		return p
	})
}

// mapped is x with what f returns for its strings.
func mapped(x any, f func(s string, isKey bool) any) any {
	switch x := x.(type) {
	case str:
		return f(string(x), false)
	case list:
		out := make(list, len(x))
		for i, v := range x {
			out[i] = mapped(v, f)
		}
		return out
	case object:
		out := make(object, len(x))
		for i, p := range x {
			key := p.key
			if s, ok := key.(str); ok {
				key = f(string(s), true)
			}
			out[i] = property{key, mapped(p.value, f)}
		}
		return out
	case choice:
		return choice{mapped(x.test, f), mapped(x.yes, f), mapped(x.no, f)}
	case lookup:
		return lookup{mapped(x.of, f), mapped(x.key, f), mapped(x.other, f)}
	case call:
		return call{x.fn, mapped(list(x.args), f).(list)}
	}
	return x
}

// with is x with new text in the place of old.
func with(x any, old, new string) any {
	return mapped(x, func(s string, _ bool) any { return str(strings.ReplaceAll(s, old, new)) })
}

// has reports whether there is one of the marks in x.
func has(x any, marks string) (found bool) {
	mapped(x, func(s string, _ bool) any {
		found = found || strings.ContainsAny(s, marks)
		return str(s)
	})
	return found
}

// namedValue is one of the values that a utility or a variant has a name for.
type namedValue struct {
	name  string
	value goja.Value
	as    string // for an object: the text that the new config has in its place
}

// ofValue is the function f of a utility or a variant as code. From the ways to
// write it, it takes the one that is right for the most classes: others returns
// how many it is wrong for, or -1 when go4wind can't use it. named says that the
// options have texts in the place of objects, see withNames.
func (g *migration) ofValue(f *goja.Object, values []namedValue, named bool, others func(x any) int) (best any, least int) {
	mark := g.e.vm.ToValue(valueMark)
	ofExample := func(t string) any {
		if x := g.result(f, g.e.vm.ToValue(t), nil); isNothing(x) {
			return nil
		}
		return g.result(f, g.e.vm.ToValue(t), func(x any) any { return with(x, t, valueMark) })
	}
	byExample := func() any {
		texts := []string{}
		for _, v := range values {
			if goja.IsString(v.value) && len(v.value.String()) > 1 {
				texts = append(texts, v.value.String())
			}
		}
		// A long one is easy to find in a result.
		slices.SortStableFunc(texts, func(a, b string) int { return len(b) - len(a) })
		for _, t := range texts {
			if x := ofExample(t); x != nil {
				return x
			}
		}
		return nil
	}
	var ofMark any
	g.inTheEnd(func() { ofMark = g.result(f, mark, nil) })
	if slices.ContainsFunc(values, isObject) && saysUndefined(ofMark) {
		ofMark = nil // the function needs an object, and what it makes of a text is no use
	}
	// onlyIf is for a function that does nothing for what is not a number.
	onlyIf := func(test string) func() any {
		return func() any {
			x := byExample()
			if isNothing(x) || ofMark == nil || !isNothing(ofMark) {
				return nil
			}
			return returning(choice{code(test), x, ofMark})
		}
	}
	// withUnit is for a function that gives a number its unit, and takes another text as it is.
	withUnit := func() any {
		x := ofExample("123")
		if isNothing(x) || isNothing(ofMark) {
			return nil
		}
		return returning(either(ofMark, x, func(x, y any) any { return choice{code("isNaN(+value)"), x, y} }))
	}
	ways := []func() any{
		func() any { return returning(ofMark) },
		func() any { return returning(with(ofMark, valueMark, stringMark)) },
		func() any { return returning(g.result(f, g.colorProbe(), withAlpha)) },
		func() any { return returning(byExample()) },
		onlyIf("parseFloat(value) >= 0"),
		onlyIf("parseFloat(value) >= 0 && String(parseFloat(value)) !== value"), // with a unit
		withUnit,
	}
	if !named {
		ways = append(ways, func() any { return g.source(f, ofPlugins...) })
	}
	if len(values) > quickValues && !g.patient {
		g.tooMuch = fmt.Sprintf("has a utility with %d values", len(values))
	} else if named || !slices.ContainsFunc(values, isObject) {
		all := g.withNegative(values)
		ways = append(ways,
			func() any { return returning(g.table(f, values, ofMark)) },
			func() any { return returning(g.table(f, values, byExample())) },
			func() any { return returning(g.table(f, all, ofMark)) },
			func() any { return returning(g.table(f, all, byExample())) },
		)
	}
	best, least = arrow{"() =>", code("null")}, math.MaxInt
	var tried []any
	for _, way := range ways {
		var x any
		g.inTheEnd(func() { x = way() })
		if x == nil || slices.ContainsFunc(tried, func(y any) bool { return reflect.DeepEqual(x, y) }) {
			continue
		}
		tried = append(tried, x)
		if n := others(x); n >= 0 && n < least {
			best, least = x, n
		}
		if least == 0 {
			break
		}
	}
	return best, least
}

// result is what f returns for a value, with the modifier in its places, or nil
// when it fails. change is for the result, before that.
func (g *migration) result(f *goja.Object, v goja.Value, change func(x any) any) any {
	run, _ := goja.AssertFunction(f)
	call := func(modifier any) (x any) {
		_ = g.try(func() {
			defer g.e.stopAfter(longestCall)()
			extra := g.e.vm.NewObject()
			set(extra, "modifier", modifier)
			x = g.value(g.e.call(run, v, extra), inCall, 0)
		})
		each(x, func(part any) {
			if _, ok := part.(*goja.Object); ok {
				x = nil // a function
			}
		})
		if x != nil && change != nil {
			x = change(x)
		}
		return x
	}
	x, y := call(goja.Null()), call(modifierMark)
	if x == nil || y == nil {
		return x
	}
	return byModifier(x, y)
}

// longestCall is how long a function can take for one value. Most of the values that it is called
// with here are made up, and there are loops that only end for the ones that it is made for.
const longestCall = 2 * time.Second

// stopAfter stops what runs in the engine after a time, except when end is called before that.
func (e *engine) stopAfter(d time.Duration) (end func()) {
	stopped := make(chan struct{})
	timer := time.AfterFunc(d, func() {
		e.vm.Interrupt("it takes too long")
		close(stopped)
	})
	return func() {
		if !timer.Stop() {
			<-stopped
			e.vm.ClearInterrupt()
		}
	}
}

// isNothing reports whether a function that returned x says with it that a
// class does not exist.
func isNothing(x any) bool {
	l, ok := x.(list)
	return x == nil || x == code("undefined") || x == code("null") || x == str("") || ok && len(l) == 0
}

// returning is a function of a value and its modifier that returns x, or nil
// when that is nothing or has a mark that there is no code for.
func returning(x any) any {
	if isNothing(x) || has(x, variableMark) {
		return nil
	}
	value, modifier := has(x, valueMark+stringMark+colorMark), has(x, modifierMark+suffixMark)
	each(x, func(x any) {
		if c, ok := x.(code); ok {
			value = value || uses(string(c), "value") > 0
		}
	})
	head := "() =>"
	switch {
	case value && modifier:
		head = "(value, { modifier }) =>"
	case value:
		head = "(value) =>"
	case modifier:
		head = "(_, { modifier }) =>"
	}
	return arrow{head, filled(x)}
}

// byModifier is code for the result x without a modifier and y with one.
func byModifier(x, y any) any {
	return either(x, y, func(x, y any) any {
		switch a := x.(type) {
		case str:
			if b, ok := y.(str); ok && strings.ReplaceAll(string(b), modifierMark, "") == string(a) {
				return with(b, modifierMark, suffixMark)
			}
		case code: // null
			if y == str(modifierMark) {
				return y
			}
		}
		return choice{str(modifierMark), y, x}
	})
}

// either is code for two results, with choose for the parts that they don't have in common.
func either(x, y any, choose func(x, y any) any) any {
	if reflect.DeepEqual(x, y) {
		return x
	}
	switch a := x.(type) {
	case object:
		b, ok := y.(object)
		if !ok || !slices.EqualFunc(a, b, func(p, q property) bool { return p.key == q.key }) {
			break
		}
		out := make(object, len(a))
		for i, p := range a {
			out[i] = property{p.key, either(p.value, b[i].value, choose)}
		}
		return out
	case list:
		b, ok := y.(list)
		if !ok || len(a) != len(b) {
			break
		}
		out := make(list, len(a))
		for i, v := range a {
			out[i] = either(v, b[i], choose)
		}
		return out
	}
	return choose(x, y)
}

// colorProbe is a colour that is a function. It returns marks.
func (g *migration) colorProbe() goja.Value {
	return g.e.function("color", func(c goja.FunctionCall) goja.Value {
		color := colorMark
		if o, ok := c.Argument(0).(*goja.Object); ok {
			if v := o.Get("opacityVariable"); !isNullish(v) {
				color += variableMark + v.String() + variableMark
			} else if !isNullish(o.Get("opacityValue")) {
				color += variableMark
			}
		}
		return g.e.vm.ToValue(color)
	})
}

// withAlpha is a result for the colour probe with what withAlphaVariable() of
// Tailwind made in it as a call of that function.
func withAlpha(x any) any {
	switch x := x.(type) {
	case list:
		out := make(list, len(x))
		for i, v := range x {
			out[i] = withAlpha(v)
		}
		return out
	case object:
		var out object
		for _, p := range x {
			s, _ := p.value.(str)
			parts := strings.Split(string(s), variableMark)
			if len(parts) != 3 || parts[0] != colorMark || parts[2] != "" {
				out = append(out, property{p.key, withAlpha(p.value)})
				continue
			}
			// The variable comes before the properties that use it.
			variable := str(parts[1])
			i := slices.IndexFunc(out, func(q property) bool { return q.key == variable })
			if i < 0 {
				return x
			}
			options := object{{str("color"), str(valueMark)}, {str("property"), p.key}, {str("variable"), variable}}
			if before, ok := out[i].value.(call); ok {
				properties := before.args[0].(object)[1].value
				if l, ok := properties.(list); ok {
					options[1].value = append(l, p.key)
				} else {
					options[1].value = list{properties, p.key}
				}
			}
			out[i].value = call{"withAlphaVariable", list{options}}
		}
		for i, p := range out {
			if c, ok := p.value.(call); ok && c.fn == "withAlphaVariable" {
				if out[i].key = nil; len(out) == 1 {
					return c
				}
			}
		}
		return out
	}
	return x
}

// table looks up the results of f for these values, except where ofMark, the
// result for a mark, says already what they are. For other values it is that.
func (g *migration) table(f *goja.Object, values []namedValue, ofMark any) any {
	if isNothing(ofMark) {
		ofMark = code("null")
	}
	results := object{}
	functions := false
	var ofFunction any = code("null") // if that is the same for all of them
	for _, v := range values {
		x := g.result(f, v.value, nil)
		if isFunction(v.value) {
			if x == nil || functions && !reflect.DeepEqual(x, ofFunction) {
				x = code("null")
			}
			functions, ofFunction = true, x
			continue
		}
		key := str(v.value.String())
		if isObject(v) {
			key = str(v.as)
		} else if reflect.DeepEqual(x, mapped(ofMark, func(s string, isKey bool) any {
			if s == valueMark && !isKey {
				return g.value(v.value, inCall, 0)
			}
			return str(strings.ReplaceAll(s, valueMark, v.value.String()))
		})) {
			continue
		}
		if x != nil && !slices.ContainsFunc(results, func(p property) bool { return p.key == key }) {
			results = append(results, property{key, x})
		}
	}
	if len(results) == 0 && isNothing(ofFunction) {
		return nil
	}
	x := ofMark
	if len(results) > 0 {
		if !isNothing(ofMark) {
			for i, p := range results {
				if isNothing(p.value) {
					results[i].value = list{} // which is nothing too, but not for the ?? after the table
				}
			}
		}
		x = lookup{results, code("value"), ofMark}
	}
	if functions {
		x = choice{code("typeof value === 'function'"), ofFunction, x}
	}
	return x
}

// positive is a value that Tailwind has the negative of for classes such as -top-1.
var positive = regexp.MustCompile(`^(\d+|\d*\.\d+)(e[+-]?\d+)?(%|\w+)?$`)

// withNegative are these values and their negatives.
func (g *migration) withNegative(values []namedValue) []namedValue {
	all := slices.Clone(values)
	for _, v := range values {
		if s := v.value.String(); positive.MatchString(s) && s != "0" {
			all = append(all, namedValue{name: "-" + v.name, value: g.e.vm.ToValue("-" + s)})
		}
	}
	return all
}

// saysUndefined reports whether a function that returned x used a property that its value lacks.
func saysUndefined(x any) (found bool) {
	mapped(x, func(s string, _ bool) any {
		found = found || strings.Contains(s, "undefined")
		return str(s)
	})
	return found
}

// isObject reports whether a value is an object, or has one in it. A table can't have that.
func isObject(v namedValue) bool { return v.as != "" }

// inBestWay is what write returns, with the fewest classes that get other CSS. If some values are
// objects, it can try their names in their place, for a table.
func inBestWay(values []namedValue, write func(named bool) (x any, others int)) any {
	x, others := write(false)
	if others > 0 && slices.ContainsFunc(values, isObject) {
		if named, n := write(true); n < others {
			return named
		}
	}
	return x
}

// withNames are the options of a call with texts in the place of the values that are objects.
func withNames(options any, values []namedValue) any {
	texts := object{}
	for _, v := range values {
		if isObject(v) {
			texts = append(texts, property{str(v.name), str(v.as)})
		}
	}
	if len(texts) == 0 {
		return options
	}
	o, _ := options.(object)
	i := slices.IndexFunc(o, func(p property) bool { return p.key == str("values") })
	if i < 0 {
		panic(errUnwritable)
	}
	o = slices.Clone(o)
	if len(texts) == len(values) {
		o[i].value = texts
		return o
	}
	all, isLiteral := o[i].value.(object)
	if all = slices.Clone(all); !isLiteral {
		all = object{{nil, o[i].value}}
	}
	for _, p := range texts {
		if i := slices.IndexFunc(all, func(q property) bool { return q.key == p.key }); i >= 0 {
			all[i] = p
		} else {
			all = append(all, p)
		}
	}
	o[i].value = all
	return o
}
