package go4windjs

// What goja's JavaScript lacks, or does differently from Node's, as far as a
// config can show it.

import (
	"fmt"
	"math"
	"math/big"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dop251/goja"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/jsmodule"
)

func (e *engine) setLanguage() {
	g := e.vm.GlobalObject()
	class := func(name string) *goja.Object { return g.Get(name).(*goja.Object) }
	prototype := func(name string) *goja.Object { return class(name).Get("prototype").(*goja.Object) }

	e.hide(class("Math"), "pow", e.function("pow", e.pow))
	for name, f := range map[string]func(float64) float64{
		"cbrt": jsmath.Cbrt, "sin": jsmath.Sin, "cos": jsmath.Cos, "tan": jsmath.Tan,
		"asin": jsmath.Asin, "acos": jsmath.Acos, "atan": jsmath.Atan,
		"exp": jsmath.Exp, "log": jsmath.Log, "log2": jsmath.Log2, "log10": jsmath.Log10,
	} {
		e.hide(class("Math"), name, e.function(name, func(c goja.FunctionCall) goja.Value {
			return e.vm.ToValue(f(c.Argument(0).ToFloat()))
		}))
	}
	e.hide(class("Math"), "atan2", e.function("atan2", func(c goja.FunctionCall) goja.Value {
		y, x := c.Argument(0).ToFloat(), c.Argument(1).ToFloat()
		return e.vm.ToValue(jsmath.Atan2(y, x))
	}))
	e.hide(class("Math"), "hypot", e.function("hypot", func(c goja.FunctionCall) goja.Value {
		n := make([]float64, len(c.Arguments))
		for i, a := range c.Arguments {
			n[i] = a.ToFloat()
		}
		return e.vm.ToValue(jsmath.Hypot(n...))
	}))
	stringify, _ := goja.AssertFunction(class("JSON").Get("stringify"))
	e.hide(class("JSON"), "stringify", e.function("stringify", func(c goja.FunctionCall) goja.Value {
		space := c.Argument(2)
		if space.ExportType() == reflect.TypeFor[float64]() {
			// What goja takes NaN and Infinity for depends on the processor
			space = e.vm.ToValue(max(0, min(space.ToInteger(), 10)))
		}
		return e.call(stringify, c.Argument(0), c.Argument(1), space)
	}))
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
	e.setCallSites(class("Error"), prototype("Error"))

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
		if !isFunction(c.Argument(0)) {
			panic(e.vm.NewTypeError("The \"callback\" argument must be of type function. Received %s", c.Argument(0)))
		}
		e.later(c.Argument(0))
		return goja.Undefined()
	}))
}

// setCallSites makes Error.prepareStackTrace work, a function that V8 calls for the
// stack of an error. With one, packages find out which file calls them.
func (e *engine) setCallSites(class, prototype *goja.Object) {
	prepare := goja.Undefined()
	construct, _ := goja.AssertFunction(e.vm.Get("Reflect").(*goja.Object).Get("construct"))
	// The class Error from the moment on that there is such a function.
	prepared := e.vm.ToValue(e.vm.NewProxy(class, &goja.ProxyTrapConfig{
		Construct: func(_ *goja.Object, args []goja.Value, newTarget *goja.Object) *goja.Object {
			list := e.vm.NewArray()
			for _, v := range args {
				_ = list.Set(strconv.FormatInt(list.Get("length").ToInteger(), 10), v)
			}
			o := e.call(construct, class, list, newTarget).(*goja.Object)
			if f, ok := goja.AssertFunction(prepare); ok {
				e.hide(o, "stack", e.call(f, o, e.callSites()))
			}
			return o
		},
	}))
	_ = class.DefineAccessorProperty("prepareStackTrace",
		e.function("prepareStackTrace", func(goja.FunctionCall) goja.Value { return prepare }),
		e.function("prepareStackTrace", func(c goja.FunctionCall) goja.Value {
			prepare = c.Argument(0)
			e.hide(e.vm.GlobalObject(), "Error", prepared)
			e.hide(prototype, "constructor", prepared)
			return goja.Undefined()
		}), goja.FLAG_TRUE, goja.FLAG_FALSE)
}

// callSites is the list of the calls that run, the innermost first.
func (e *engine) callSites() goja.Value {
	sites := []any{}
	for _, f := range e.vm.CaptureCallStack(0, nil) {
		name := goja.Undefined()
		if m := e.moduleOf(f); m != nil && e.place(f) != nil {
			name = e.vm.ToValue(m.file)
			if m.loader == node && m.compiled {
				name = e.vm.ToValue(jsmodule.FileURL(m.file))
			}
		} else if len(sites) == 0 || f.SrcName() != "<native>" {
			continue
		}
		site := e.vm.NewObject()
		set(site, "getFileName", e.function("getFileName", func(goja.FunctionCall) goja.Value { return name }))
		e.lacks(site, "call site", `getColumnNumber getEnclosingColumnNumber getEnclosingLineNumber getEvalOrigin getFunction
			getFunctionName getLineNumber getMethodName getPosition getPromiseIndex getScriptHash getScriptNameOrSourceURL getThis
			getTypeName isAsync isConstructor isEval isNative isPromiseAll isToplevel`)
		sites = append(sites, site)
	}
	return e.vm.NewArray(sites...)
}

// later calls f when the JavaScript that runs now is done, like the reaction to
// a promise. The engine has to call it: after a call from Go, it would at once do
// what waits then, and not what has waited longer.
func (e *engine) later(f goja.Value, args ...goja.Value) {
	method := func(this goja.Value, name string, args ...goja.Value) goja.Value {
		m, _ := goja.AssertFunction(this.ToObject(e.vm).Get(name))
		v, err := m(this, args...)
		if err != nil {
			panic(err)
		}
		return v
	}
	p, resolve, _ := e.vm.NewPromise()
	_ = resolve(goja.Undefined())
	method(e.vm.ToValue(p), "then", method(f, "bind", append([]goja.Value{goja.Undefined()}, args...)...))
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
				e.throw("localeCompare: go4windjs doesn't have the option %s", name)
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
			e.throw("localeCompare: go4windjs doesn't have sensitivity: %q", sensitivity)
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
		e.throw("Number.toLocaleString: go4windjs has it for English only, and without options")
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
