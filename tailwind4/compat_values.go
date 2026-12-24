package tailwind4

import (
	"fmt"
	"iter"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/tailwind"
)

// The values of configs and plugins are JavaScript's: objects are
// *tailwind.Obj, lists []any, functions tailwind.JSFunc, undefined is nil and
// null tailwind.Null{}.

func isNullish(v any) bool { return v == nil || v == tailwind.Null{} }

// orNil is `v ?? undefined`.
func orNil(v any) any {
	if isNullish(v) {
		return nil
	}
	return v
}

// truthy reports whether a value counts as true in a condition.
func truthy(v any) bool {
	switch v := v.(type) {
	case nil, tailwind.Null:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case int:
		return v != 0
	case float64:
		return v != 0 && v == v
	}
	return true
}

// number returns a value that is a number.
func number(v any) (float64, bool) {
	switch v := v.(type) {
	case int:
		return float64(v), true
	case float64:
		return v, true
	}
	return 0, false
}

// jsString is String(value).
func jsString(v any) string {
	switch v := v.(type) {
	case nil:
		return "undefined"
	case tailwind.Null:
		return "null"
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case []any:
		return joinValues(v, ",")
	case *tailwind.Obj:
		return "[object Object]"
	}
	if n, ok := number(v); ok {
		return numberString(n)
	}
	what := "a function"
	if s, ok := v.(fmt.Stringer); ok { // an object of Node, from a config that JSReader has read
		what = s.String()
	}
	throw("a plugin has %s where Tailwind needs a plain value", what)
	return ""
}

// joinValues is Array.prototype.join.
func joinValues(list []any, separator string) string {
	parts := make([]string, len(list))
	for i, v := range list {
		if !isNullish(v) {
			parts[i] = jsString(v)
		}
	}
	return strings.Join(parts, separator)
}

// own returns a property of an object or a list.
func own(v any, key string) (any, bool) {
	switch v := v.(type) {
	case *tailwind.Obj:
		return v.Get(key)
	case *mergedTheme:
		return v.section(key)
	case []any:
		if key == "length" {
			return float64(len(v)), true
		}
		if i, err := strconv.Atoi(key); err == nil && i >= 0 && i < len(v) && strconv.Itoa(i) == key {
			return v[i], true
		}
	}
	return nil, false
}

// entries is Object.entries: the properties of an object, or the values of a
// list by their index.
func entries(v any) iter.Seq2[string, any] {
	return func(yield func(string, any) bool) {
		switch v := v.(type) {
		case *tailwind.Obj:
			v.All()(yield)
		case []any:
			for i, item := range v {
				if !yield(strconv.Itoa(i), item) {
					return
				}
			}
		}
	}
}

// ownEntries is entries with everything that Reflect.ownKeys lists: a list has
// its length too.
func ownEntries(v any) iter.Seq2[string, any] {
	return func(yield func(string, any) bool) {
		for key, value := range entries(v) {
			if !yield(key, value) {
				return
			}
		}
		if list, ok := v.([]any); ok {
			yield("length", float64(len(list)))
		}
	}
}

// getPath follows keys into a value. A key that does not exist is taken
// together with the next one: `red.500` also finds `red-500`.
func getPath(v any, keys []string) (any, bool) {
	key := ""
	for i, next := range keys {
		key += next
		inner, ok := own(v, key)
		switch {
		case ok:
			v, key = inner, ""
		case i == len(keys)-1:
			return nil, false
		default:
			key += "-"
		}
	}
	return v, true
}

// call calls a function of a config or a plugin.
func call(f any, args ...any) any {
	switch f := f.(type) {
	case tailwind.JSFunc:
		return f(args...)
	case func(args ...any) any:
		return f(args...)
	}
	throw("%s is not a function", jsString(f))
	return nil
}
