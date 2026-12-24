package gotwjs

// What goja's JavaScript lacks, or does differently from Node's, as far as a
// config can show it.

import (
	"fmt"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dop251/goja"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/gav4you/go4wind/internal/jsmath"
)

func (e *engine) setLanguage() {
	g := e.vm.GlobalObject()
	class := func(name string) *goja.Object { return g.Get(name).(*goja.Object) }
	prototype := func(name string) *goja.Object { return class(name).Get("prototype").(*goja.Object) }

	e.hide(class("Math"), "pow", e.function("pow", e.pow))
	for name, f := range map[string]func(float64) float64{
		"cbrt": jsmath.Cbrt, "sin": jsmath.Sin, "cos": jsmath.Cos, "tan": jsmath.Tan,
		"asin": jsmath.Asin, "acos": jsmath.Acos, "atan": jsmath.Atan,
	} {
		e.hide(class("Math"), name, e.function(name, func(c goja.FunctionCall) goja.Value {
			return e.vm.ToValue(f(c.Argument(0).ToFloat()))
		}))
	}
	e.hide(prototype("String"), "localeCompare", e.function("localeCompare", e.localeCompare))
	e.hide(prototype("Number"), "toLocaleString", e.function("toLocaleString", e.localeNumber))

	regexpClass := prototype("RegExp")
	describe, _ := goja.AssertFunction(class("Object").Get("getOwnPropertyDescriptor"))
	source, _ := goja.AssertFunction(e.call(describe, regexpClass, e.vm.ToValue("source")).(*goja.Object).Get("get"))
	_ = regexpClass.DefineAccessorProperty("source", e.function("source", func(c goja.FunctionCall) goja.Value {
		v, err := source(c.This)
		if err != nil {
			panic(err)
		}
		return e.vm.ToValue(regexpSource(v.String()))
	}), nil, goja.FLAG_TRUE, goja.FLAG_FALSE)
	e.hide(regexpClass, "toString", e.function("toString", func(c goja.FunctionCall) goja.Value {
		o := c.This.ToObject(e.vm)
		return e.vm.ToValue(fmt.Sprintf("/%s/%s", o.Get("source"), o.Get("flags")))
	}))

	e.hide(class("Error"), "stackTraceLimit", 10)
	e.hide(class("Error"), "captureStackTrace", e.function("captureStackTrace", func(c goja.FunctionCall) goja.Value {
		o, ok := c.Argument(0).(*goja.Object)
		if !ok {
			panic(e.vm.NewTypeError("Invalid object passed to captureStackTrace"))
		}
		e.hide(o, "stack", e.message(o))
		return goja.Undefined()
	}))

	// A config is read in one go, and Tailwind doesn't wait for a timer either:
	// what one would call later is not called.
	timer := e.vm.NewObject()
	self := func(c goja.FunctionCall) goja.Value { return c.This }
	for _, name := range []string{"ref", "unref", "refresh", "close"} {
		e.hide(timer, name, e.function(name, self))
	}
	for _, name := range []string{"setTimeout", "setInterval", "setImmediate"} {
		e.hide(g, name, e.function(name, func(c goja.FunctionCall) goja.Value {
			if !isFunction(c.Argument(0)) {
				panic(e.vm.NewTypeError("The \"callback\" argument must be of type function. Received %s", c.Argument(0)))
			}
			return e.vm.CreateObject(timer)
		}))
	}
	for _, name := range []string{"clearTimeout", "clearInterval", "clearImmediate"} {
		e.hide(g, name, e.function(name, func(goja.FunctionCall) goja.Value { return goja.Undefined() }))
	}
	e.hide(g, "queueMicrotask", e.function("queueMicrotask", func(c goja.FunctionCall) goja.Value {
		f, ok := goja.AssertFunction(c.Argument(0))
		if !ok {
			panic(e.vm.NewTypeError("The \"callback\" argument must be of type function. Received %s", c.Argument(0)))
		}
		e.later(func() { e.call(f) })
		return goja.Undefined()
	}))
}

// later calls f when the JavaScript that runs now is done, like the reaction to
// a promise.
func (e *engine) later(f func()) {
	p, resolve, _ := e.vm.NewPromise()
	_ = resolve(goja.Undefined())
	promise := e.vm.ToValue(p).(*goja.Object)
	then, _ := goja.AssertFunction(promise.Get("then"))
	reaction := e.function("", func(goja.FunctionCall) goja.Value {
		f()
		return goja.Undefined()
	})
	if _, err := then(promise, reaction); err != nil {
		panic(err)
	}
}

// regexpSource is the source of a regular expression as Node shows it: a slash
// is \/ or, between brackets, just /. goja has \u002f for both.
func regexpSource(s string) string {
	inClass := false
	return regexpToken.ReplaceAllStringFunc(s, func(token string) string {
		switch token {
		case "[", "]":
			inClass = token == "["
		case `\u002f`:
			if inClass {
				return "/"
			}
			return `\/`
		}
		return token
	})
}

var regexpToken = regexp.MustCompile(`(?s)\\u002f|\\.|[\[\]]`)

// pow is Math.pow, and the operator ** (see power).
func (e *engine) pow(c goja.FunctionCall) goja.Value {
	x, bigX := c.Argument(0).Export().(*big.Int)
	y, bigY := c.Argument(1).Export().(*big.Int)
	switch {
	case bigX && bigY:
		if y.Sign() < 0 {
			panic(e.newErrorOf("RangeError", "Exponent must be non-negative"))
		}
		return e.vm.ToValue(new(big.Int).Exp(x, y, nil))
	case bigX || bigY:
		panic(e.vm.NewTypeError("Cannot mix BigInt and other types, use explicit conversions"))
	}
	return e.vm.ToValue(jsmath.Pow(c.Argument(0).ToFloat(), c.Argument(1).ToFloat()))
}

// localeCompare is String.prototype.localeCompare. goja's has no options, such
// as numeric, with which "2xl" comes before "10xl".
func (e *engine) localeCompare(c goja.FunctionCall) goja.Value {
	if isNullish(c.This) {
		panic(e.vm.NewTypeError("String.prototype.localeCompare called on null or undefined"))
	}
	numeric, sensitivity := false, "variant"
	if o, ok := c.Argument(2).(*goja.Object); ok {
		numeric = isTrue(o.Get("numeric"))
		if v := o.Get("sensitivity"); !isNullish(v) {
			sensitivity = v.String()
		}
		for _, name := range []string{"caseFirst", "ignorePunctuation"} {
			if v := o.Get(name); isTrue(v) && v.String() != "false" {
				e.throw("localeCompare: gotwjs doesn't have the option %s", name)
			}
		}
	}
	l := e.locale(c.Argument(1))
	key := fmt.Sprint(l, numeric, sensitivity)
	order := e.collators[key]
	if order == nil {
		var options []collate.Option
		if numeric {
			options = append(options, collate.Numeric)
		}
		switch sensitivity {
		case "variant":
		case "base":
			options = append(options, collate.Loose)
		case "accent":
			options = append(options, collate.IgnoreCase, collate.IgnoreWidth)
		default:
			e.throw("localeCompare: gotwjs doesn't have sensitivity: %q", sensitivity)
		}
		order = collate.New(l, options...)
		e.collators[key] = order
	}
	return e.vm.ToValue(order.CompareString(c.This.String(), c.Argument(0).String()))
}

// locale is the language that a function gets: a name, a list of names, or none
// for English, which is what Node has when the system names none.
func (e *engine) locale(v goja.Value) language.Tag {
	if o, ok := v.(*goja.Object); ok {
		v = o.Get("0")
	}
	if isNullish(v) {
		return language.English
	}
	l, err := language.Parse(v.String())
	if err != nil {
		panic(e.newErrorOf("RangeError", "Incorrect locale information provided"))
	}
	return l
}

// localeNumber is Number.prototype.toLocaleString for English: 1234.5678 is
// 1,234.568.
func (e *engine) localeNumber(c goja.FunctionCall) goja.Value {
	if base, _ := e.locale(c.Argument(0)).Base(); base.String() != "en" || !isNullish(c.Argument(1)) {
		e.throw("Number.toLocaleString: gotwjs has it for English only, and without options")
	}
	x := c.This.ToFloat()
	switch {
	case x != x:
		return e.vm.ToValue("NaN")
	case math.IsInf(x, 1):
		return e.vm.ToValue("∞")
	case math.IsInf(x, -1):
		return e.vm.ToValue("-∞")
	}
	// The number is rounded as it is written, half away from zero.
	s, _ := new(big.Rat).SetString(strconv.FormatFloat(math.Abs(x), 'f', -1, 64))
	text := strings.TrimRight(strings.TrimRight(s.FloatString(3), "0"), ".")
	whole, fraction, point := strings.Cut(text, ".")
	var groups []string
	for ; len(whole) > 3; whole = whole[:len(whole)-3] {
		groups = append(groups, whole[len(whole)-3:])
	}
	groups = append(groups, whole)
	slices.Reverse(groups)
	text = strings.Join(groups, ",")
	if point {
		text += "." + fraction
	}
	if math.Signbit(x) {
		text = "-" + text
	}
	return e.vm.ToValue(text)
}
