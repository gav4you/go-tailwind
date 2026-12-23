package gotwjs

// Node's modules events and assert, which packages need as soon as they are
// imported, and the hashes of crypto.

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"hash"
	"slices"

	"github.com/dop251/goja"
)

// emitter has the listeners of an EventEmitter by the name of the event.
type emitter struct {
	names     []goja.Value // in the order of their first listener
	listeners [][]listener
}

type listener struct {
	f    goja.Value
	once bool
}

func (m *emitter) index(name goja.Value) int {
	return slices.IndexFunc(m.names, func(n goja.Value) bool { return n.StrictEquals(name) })
}

func (m *emitter) of(name goja.Value) []listener {
	if i := m.index(name); i >= 0 {
		return m.listeners[i]
	}
	return nil
}

// change sets the listeners for name to what f makes of them. Lists are not
// changed in place, so that emit goes on with the one that it began with.
func (m *emitter) change(name goja.Value, f func(l []listener) []listener) {
	i := m.index(name)
	if i < 0 {
		i = len(m.names)
		m.names, m.listeners = append(m.names, name), append(m.listeners, nil)
	}
	if m.listeners[i] = f(slices.Clone(m.listeners[i])); len(m.listeners[i]) == 0 {
		m.names, m.listeners = slices.Delete(m.names, i, i+1), slices.Delete(m.listeners, i, i+1)
	}
}

// eventsModule is the class EventEmitter, which is also the module.
func (e *engine) eventsModule() goja.Value {
	class := e.vm.ToValue(func(goja.ConstructorCall) *goja.Object { return nil }).(*goja.Object)
	_ = class.DefineDataProperty("name", e.vm.ToValue("EventEmitter"), goja.FLAG_FALSE, goja.FLAG_TRUE, goja.FLAG_FALSE)
	this := func(c goja.FunctionCall) *emitter {
		o := c.This.ToObject(e.vm)
		m, ok := e.goValueOf(o).(*emitter)
		if !ok {
			m = &emitter{}
			e.setGoValue(o, m)
		}
		return m
	}
	add := func(once, first bool) func(c goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			l := listener{c.Argument(1), once}
			if !isFunction(l.f) {
				panic(e.vm.NewTypeError("The \"listener\" argument must be of type function. Received %s", l.f))
			}
			this(c).change(c.Argument(0), func(all []listener) []listener {
				if first {
					return append([]listener{l}, all...)
				}
				return append(all, l)
			})
			return c.This
		}
	}
	remove := func(c goja.FunctionCall) goja.Value {
		this(c).change(c.Argument(0), func(all []listener) []listener {
			for i, l := range slices.Backward(all) {
				if l.f.StrictEquals(c.Argument(1)) {
					return slices.Delete(all, i, i+1)
				}
			}
			return all
		})
		return c.This
	}
	itself := func(c goja.FunctionCall) goja.Value { return c.This }
	proto := class.Get("prototype").(*goja.Object)
	for name, f := range map[string]func(c goja.FunctionCall) goja.Value{
		"on": add(false, false), "addListener": add(false, false), "once": add(true, false),
		"prependListener": add(false, true), "prependOnceListener": add(true, true),
		"off": remove, "removeListener": remove, "setMaxListeners": itself,
		"getMaxListeners": func(goja.FunctionCall) goja.Value { return e.vm.ToValue(10) },
		"removeAllListeners": func(c goja.FunctionCall) goja.Value {
			m := this(c)
			if len(c.Arguments) == 0 {
				*m = emitter{}
			} else {
				m.change(c.Argument(0), func([]listener) []listener { return nil })
			}
			return c.This
		},
		"emit": func(c goja.FunctionCall) goja.Value {
			m, name := this(c), c.Argument(0)
			all := m.of(name)
			if len(all) == 0 && name.String() == "error" {
				if err := c.Argument(1); !isNullish(err) {
					panic(err)
				}
				e.throw("Unhandled error. (undefined)")
			}
			for _, l := range all {
				if l.once {
					m.change(name, func(now []listener) []listener {
						if i := slices.Index(now, l); i >= 0 {
							return slices.Delete(now, i, i+1)
						}
						return now
					})
				}
				f, _ := goja.AssertFunction(l.f)
				if _, err := f(c.This, c.Arguments[1:]...); err != nil {
					panic(err)
				}
			}
			return e.vm.ToValue(len(all) > 0)
		},
		"listenerCount": func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(len(this(c).of(c.Argument(0)))) },
		"listeners": func(c goja.FunctionCall) goja.Value {
			list := []any{}
			for _, l := range this(c).of(c.Argument(0)) {
				list = append(list, l.f)
			}
			return e.vm.NewArray(list...)
		},
		"eventNames": func(c goja.FunctionCall) goja.Value {
			list := []any{}
			for _, n := range this(c).names {
				list = append(list, n)
			}
			return e.vm.NewArray(list...)
		},
	} {
		e.hide(proto, name, e.function(name, f))
	}
	set(class, "EventEmitter", class)
	set(class, "defaultMaxListeners", 10)
	e.lacks(class, "events", "EventEmitterAsyncResource captureRejectionSymbol errorMonitor getEventListeners on once")
	return class
}

// assertModule is the function assert with its simple comparisons.
func (e *engine) assertModule() goja.Value {
	check := func(holds func(c goja.FunctionCall) bool, message int, text string) func(c goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			if holds(c) {
				return goja.Undefined()
			}
			err, ok := c.Argument(message).(*goja.Object)
			if !ok || err.ClassName() != "Error" {
				if m := c.Argument(message); !isNullish(m) {
					text = m.String()
				}
				err = e.newError(text)
				set(err, "name", "AssertionError")
				set(err, "code", "ERR_ASSERTION")
			}
			panic(err)
		}
	}
	truth := func(c goja.FunctionCall) bool { return isTrue(c.Argument(0)) }
	same := func(c goja.FunctionCall) bool { return c.Argument(0).SameAs(c.Argument(1)) }
	equal := func(c goja.FunctionCall) bool { return c.Argument(0).Equals(c.Argument(1)) || same(c) }
	not := func(f func(c goja.FunctionCall) bool) func(c goja.FunctionCall) bool {
		return func(c goja.FunctionCall) bool { return !f(c) }
	}
	ok := check(truth, 1, "The expression evaluated to a falsy value")
	o := e.function("assert", ok)
	e.functions(o, map[string]func(c goja.FunctionCall) goja.Value{
		"ok": ok, "equal": check(equal, 2, "The values are not equal"), "notEqual": check(not(equal), 2, "The values are equal"),
		"strictEqual":    check(same, 2, "The values are not strictly equal"),
		"notStrictEqual": check(not(same), 2, "The values are strictly equal"),
		"fail":           check(func(goja.FunctionCall) bool { return false }, 0, "Failed"),
	})
	set(o, "strict", o)
	e.lacks(o, "assert", `AssertionError deepEqual deepStrictEqual doesNotMatch doesNotReject doesNotThrow ifError match
		notDeepEqual notDeepStrictEqual partialDeepStrictEqual rejects throws`)
	return o
}

// createHash is crypto.createHash for the usual hashes.
func (e *engine) createHash(c goja.FunctionCall) goja.Value {
	var h hash.Hash
	switch name := c.Argument(0).String(); name {
	case "md5":
		h = md5.New()
	case "sha1":
		h = sha1.New()
	case "sha256":
		h = sha256.New()
	case "sha512":
		h = sha512.New()
	default:
		e.throw("Node's hash %s is not available in go-tailwind's JavaScript engine", name)
	}
	o := e.vm.NewObject()
	e.functions(o, map[string]func(c goja.FunctionCall) goja.Value{
		"update": func(c goja.FunctionCall) goja.Value {
			if v := c.Argument(0); goja.IsString(v) {
				enc := "utf8"
				if x := c.Argument(1); !isNullish(x) {
					enc = x.String()
				}
				h.Write(e.encode(v.String(), enc))
			} else {
				h.Write(e.bytes(v))
			}
			return c.This
		},
		"digest": func(c goja.FunctionCall) goja.Value {
			if isNullish(c.Argument(0)) {
				return e.buffer(h.Sum(nil))
			}
			return e.vm.ToValue(e.decode(h.Sum(nil), c.Argument(0).String()))
		},
	})
	e.lacks(o, "crypto.Hash", "copy")
	return o
}
