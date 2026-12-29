package go4windjs

// The theme that plugins change, see tailwind.Twins.

import (
	"strconv"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/tailwind"
)

// twinValues are the values of JavaScript for tailwind.Twins: a goja.Value, or nil.
type twinValues struct{ e *engine }

var _ tailwind.TwinValues = twinValues{}

func (t twinValues) IsData(v any) bool {
	o, ok := v.(*goja.Object)
	if !ok {
		return false
	}
	if p := t.e.proxied[o]; p != nil {
		o = p
	}
	switch o.ClassName() {
	case "Array":
		return true
	case "Function", "RegExp", "String", "Number", "Boolean":
		return false
	}
	return !isFunction(o) && (t.e.v4 || t.e.cssNode(o) == nil)
}

func isList(v any) bool { return v.(*goja.Object).ClassName() == "Array" }

func (t twinValues) Contents(v any) (names []string, values []any) {
	o := v.(*goja.Object)
	if isList(v) {
		values = make([]any, o.Get("length").ToInteger())
		for i := range values {
			values[i] = o.GetIdx(int64(i))
		}
		return nil, values
	}
	names = append([]string{}, o.Keys()...)
	values = make([]any, len(names))
	for i, k := range names {
		values[i] = o.Get(k)
	}
	return names, values
}

func (t twinValues) Same(v any, names []string, n int, value func(i int) any) bool {
	o := v.(*goja.Object)
	if isList(v) {
		if o.Get("length").ToInteger() != int64(n) {
			return false
		}
		for i := range n {
			if !sameValue(o.GetIdx(int64(i)), value(i)) {
				return false
			}
		}
		return true
	}
	now := o.Keys()
	if len(now) != n {
		return false
	}
	for i, k := range now {
		if k != names[i] || !t.Has(v, k, value(i)) {
			return false
		}
	}
	return true
}

// Has is true for a property that is a function in the config, which returns something else each
// time.
func (t twinValues) Has(v any, name string, value any) bool {
	o := v.(*goja.Object)
	return sameValue(o.Get(name), value) || t.e.isAccessor(o, name)
}

func sameValue(a goja.Value, b any) bool {
	v, _ := b.(goja.Value)
	if a == nil || v == nil {
		return isUndefined(a) && isUndefined(v)
	}
	return a.SameAs(v)
}

func isUndefined(v goja.Value) bool { return v == nil || goja.IsUndefined(v) }

// isAccessor reports whether o has a function for the property name instead of a value.
func (e *engine) isAccessor(o *goja.Object, name string) bool {
	describe, _ := goja.AssertFunction(e.vm.GlobalObject().Get("Object").(*goja.Object).Get("getOwnPropertyDescriptor"))
	d, ok := e.call(describe, o, e.vm.ToValue(name)).(*goja.Object)
	return ok && d.Get("get") != nil
}

func (t twinValues) Put(v any, names []string, values []any) {
	o := v.(*goja.Object)
	if isList(v) {
		set(o, "length", 0)
		for i, e := range values {
			set(o, strconv.Itoa(i), e)
		}
		return
	}
	for _, k := range o.Keys() {
		if !t.e.isAccessor(o, k) {
			_ = o.Delete(k)
		}
	}
	for i, k := range names {
		if !t.e.isAccessor(o, k) {
			set(o, k, values[i])
		}
	}
}

func (t twinValues) New(names []string, values []any) any {
	if names == nil {
		return t.e.vm.NewArray(values...)
	}
	o := t.e.vm.NewObject()
	for i, k := range names {
		v, _ := values[i].(goja.Value)
		if v == nil {
			v = goja.Undefined()
		}
		_ = o.DefineDataProperty(k, v, goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_TRUE)
	}
	return o
}

func (t twinValues) ToGo(v any, api bool) any {
	js, _ := v.(goja.Value)
	return (&converter{e: t.e, api: api}).convert(js)
}

func (t twinValues) FromGo(name string, v any) any {
	if f, ok := v.(tailwind.JSFunc); ok {
		giving4 := t.e.giving4
		t.e.giving4 = t.e.v4
		defer func() { t.e.giving4 = giving4 }()
		return t.e.named(name, f)
	}
	return t.e.give(v)
}

func (t twinValues) Fail(message string) { t.e.throw("%s", message) }
