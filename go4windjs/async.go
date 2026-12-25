package go4windjs

import (
	"maps"

	"github.com/dop251/goja"
)

// stores are the values that each AsyncLocalStorage has in the code that runs.
// A map is not changed once it is in use, because what waits for a promise goes
// on with the one from before.
type stores map[*goja.Object]goja.Value

// asyncContext has the stores of the code that runs. The engine calls its
// methods when something starts to wait for a promise, and before and after it
// goes on.
type asyncContext struct{ now stores }

func (a *asyncContext) Grab() any         { return a.now }
func (a *asyncContext) Resumed(saved any) { a.now = saved.(stores) }
func (a *asyncContext) Exited()           { a.now = nil }

// asyncLocalStorage is the class of that name in Node's module async_hooks. With
// it a package gives a value to everything that a function calls. Some make one as
// soon as they are imported, such as those of Nuxt.
func (e *engine) asyncLocalStorage() goja.Value {
	a := &asyncContext{}
	e.vm.SetAsyncContextTracker(a)
	with := func(storage, value goja.Value) stores {
		s := stores{}
		maps.Copy(s, a.now)
		s[storage.ToObject(e.vm)] = value
		return s
	}
	call := func(s stores, f goja.Value, args ...goja.Value) goja.Value {
		callable, ok := goja.AssertFunction(f)
		if !ok {
			panic(e.vm.NewTypeError("%s is not a function", f))
		}
		defer func(before stores) { a.now = before }(a.now)
		a.now = s
		return e.call(callable, args...)
	}
	rest := func(c goja.FunctionCall, i int) []goja.Value { return c.Arguments[min(i, len(c.Arguments)):] }

	class := e.vm.ToValue(func(goja.ConstructorCall) *goja.Object { return nil }).(*goja.Object)
	_ = class.DefineDataProperty("name", e.vm.ToValue("AsyncLocalStorage"), goja.FLAG_FALSE, goja.FLAG_TRUE, goja.FLAG_FALSE)
	e.functions(class.Get("prototype").(*goja.Object), map[string]func(c goja.FunctionCall) goja.Value{
		"getStore": func(c goja.FunctionCall) goja.Value {
			if v := a.now[c.This.ToObject(e.vm)]; v != nil {
				return v
			}
			return goja.Undefined()
		},
		"run": func(c goja.FunctionCall) goja.Value {
			return call(with(c.This, c.Argument(0)), c.Argument(1), rest(c, 2)...)
		},
		"exit": func(c goja.FunctionCall) goja.Value {
			return call(with(c.This, goja.Undefined()), c.Argument(0), rest(c, 1)...)
		},
		"enterWith": func(c goja.FunctionCall) goja.Value {
			a.now = with(c.This, c.Argument(0))
			return goja.Undefined()
		},
		"disable": func(c goja.FunctionCall) goja.Value {
			a.now = with(c.This, goja.Undefined())
			return goja.Undefined()
		},
	})
	e.functions(class, map[string]func(c goja.FunctionCall) goja.Value{
		"bind": func(c goja.FunctionCall) goja.Value {
			s, f := a.now, c.Argument(0)
			return e.function("bound", func(c goja.FunctionCall) goja.Value { return call(s, f, c.Arguments...) })
		},
		"snapshot": func(goja.FunctionCall) goja.Value {
			s := a.now
			return e.function("snapshot", func(c goja.FunctionCall) goja.Value { return call(s, c.Argument(0), rest(c, 1)...) })
		},
	})
	return class
}
