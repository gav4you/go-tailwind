package tailwind4

import (
	"fmt"
	"iter"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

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

// orNull is `v ?? null`.
func orNull(v any) any {
	if v == nil {
		return tailwind.Null{}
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

// anyNumber is Number(value).
func anyNumber(v any) float64 {
	if n, ok := number(v); ok {
		return n
	}
	switch v := v.(type) {
	case tailwind.Null:
		return 0
	case bool:
		if v {
			return 1
		}
		return 0
	case string:
		return toNumber(v)
	case []any:
		return toNumber(jsString(v))
	}
	return math.NaN()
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

// own returns a property of an object, a list or a string.
func own(v any, key string) (any, bool) {
	switch v := v.(type) {
	case *tailwind.Obj:
		return v.Get(key)
	case *mergedTheme:
		return v.section(key)
	case string:
		return own(characters(v), key)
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

// characters returns those of a string as JavaScript counts them.
func characters(s string) []any {
	units := utf16.Encode([]rune(s))
	list := make([]any, len(units))
	for i, unit := range units {
		list[i] = string(rune(unit))
	}
	return list
}

// entries is Object.entries: the properties of an object, or the values of a
// list or the characters of a string by their index.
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
		case string:
			entries(characters(v))(yield)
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
	path := strings.Join(keys, "-")
	start, end := 0, -1      // of the key in the path
	var lengths map[int]bool // of the keys of v, once the key is long
	for i, next := range keys {
		end += 1 + len(next)
		if end-start > 1000 { // to look for each of the long ones takes the square of the length
			if lengths == nil {
				lengths = keyLengths(v)
			}
			if !lengths[end-start] && i < len(keys)-1 {
				continue
			}
		}
		inner, ok := any(nil), false
		if _, isString := v.(string); !isString { // Tailwind doesn't look for characters here
			inner, ok = own(v, path[start:end])
		}
		switch {
		case ok:
			v, start, lengths = inner, end+1, nil
		case i == len(keys)-1:
			return nil, false
		}
	}
	return v, true
}

func keyLengths(v any) map[int]bool {
	if theme, ok := v.(*mergedTheme); ok {
		v = theme.sections
	}
	lengths := map[int]bool{}
	if o, ok := v.(*tailwind.Obj); ok {
		for key := range o.All() {
			lengths[len(key)] = true
		}
	}
	return lengths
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
