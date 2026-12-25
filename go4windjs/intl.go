package go4windjs

// Intl, which goja does not have. Here it writes numbers in English, and sorts texts.

import (
	"errors"
	"strings"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/internal/jslang"
)

func (e *engine) setIntl() {
	intl := e.vm.NewObject()
	tag := func(o *goja.Object, name string) {
		_ = o.DefineDataPropertySymbol(goja.SymToStringTag, e.vm.ToValue(name), goja.FLAG_FALSE, goja.FLAG_TRUE, goja.FLAG_FALSE)
	}
	tag(intl, "Intl")
	// class adds a class whose objects have one function, which make gives for the arguments.
	class := func(name, function string, make func(args []goja.Value) func(goja.FunctionCall) goja.Value, others ...string) {
		prototype := e.vm.NewObject()
		f := e.vm.ToValue(func(c goja.ConstructorCall) *goja.Object {
			defer e.rethrow()
			o := e.vm.CreateObject(prototype)
			e.hide(o, function, e.function("", make(c.Arguments)))
			return o
		}).(*goja.Object)
		_ = f.DefineDataProperty("name", e.vm.ToValue(name), goja.FLAG_FALSE, goja.FLAG_TRUE, goja.FLAG_FALSE)
		_ = f.DefineDataProperty("prototype", prototype, goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_FALSE)
		e.hide(prototype, "constructor", f)
		tag(prototype, "Intl."+name)
		for _, other := range others {
			e.hide(prototype, other, e.function(other, func(goja.FunctionCall) goja.Value {
				e.throw("go4windjs doesn't have Intl.%s.%s()", name, other)
				return nil
			}))
		}
		e.hide(intl, name, f)
	}
	class("NumberFormat", "format", func(args []goja.Value) func(goja.FunctionCall) goja.Value {
		format := e.numberFormat("Intl.NumberFormat", args)
		return func(c goja.FunctionCall) goja.Value {
			x := c.Argument(0)
			if s := x.String(); (goja.IsString(x) || goja.IsBigInt(x)) && !jslang.FitsNumber(s) {
				e.throw("Intl.NumberFormat: go4windjs can't write a number with so many digits")
			} else if goja.IsBigInt(x) {
				x = e.vm.ToValue(s)
			}
			return e.vm.ToValue(format(x.ToFloat()))
		}
	}, "formatRange", "formatRangeToParts", "formatToParts", "resolvedOptions")
	class("Collator", "compare", func(args []goja.Value) func(goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			a, b := c.Argument(0).ToString(), c.Argument(1).ToString()
			return e.localeCompare(goja.FunctionCall{This: a, Arguments: append([]goja.Value{b}, args...)})
		}
	}, "resolvedOptions")
	e.hide(e.vm.GlobalObject(), "Intl", intl)
}

// numberFormat reads a language and options for numbers.
func (e *engine) numberFormat(name string, args []goja.Value) func(x float64) string {
	c := goja.FunctionCall{Arguments: args}
	if l := e.locale(c.Argument(0)); !jslang.PlainNumbers(l.String()) {
		e.throw("%s: go4windjs has it for English only, not for %q", name, l)
	}
	if goja.IsUndefined(c.Argument(1)) {
		return jslang.Number
	} else if goja.IsNull(c.Argument(1)) {
		panic(e.vm.NewTypeError("%s called on null or undefined", name))
	}
	options := c.Argument(1).ToObject(e.vm)
	f, err := jslang.NewNumberFormat(func(name string) any {
		switch v := options.Get(name); {
		case v == nil || goja.IsUndefined(v):
			return nil
		case goja.IsNumber(v) || strings.HasSuffix(name, "Digits"):
			return v.ToFloat()
		default:
			return v.Export()
		}
	})
	if no := jslang.Unsupported(""); errors.As(err, &no) {
		e.throw("%s: go4windjs doesn't have it with this %s", name, string(no))
	} else if err != nil {
		panic(e.newErrorOf("RangeError", err.Error()))
	}
	return f.Format
}
