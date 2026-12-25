package tailwind

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"math"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/gav4you/go4wind/internal/jsmath"
)

// Obj is an ordered object, like a JavaScript object: keys keep the order in
// which JavaScript would iterate them (integer-like keys first, ascending, then
// the rest in insertion order). Values are string, float64, bool, nil, []any or *Obj.
//
// [NewObj] and Set also take the other numbers, lists and maps of Go, and keep them
// as these: a []string is a []any then, and a map[string]string an *Obj with its
// keys sorted. Where their order counts, as that of the declarations in a rule
// does, use NewObj instead of a map.
type Obj struct {
	names  []string // the keys, in that order
	values map[string]any
	own    bool     // a config file made it, and can change it
	js     *jsShape // what else a config file gave it, or nil
}

// makeList makes a list with n values. One without any has a place in memory as well, so
// that a config file can tell it from others (see noPlace).
func makeList(n int) []any { return make([]any, n, max(1, n)) }

// NewObj makes an object from alternating key, value pairs.
func NewObj(kv ...any) *Obj {
	o := &Obj{values: map[string]any{}}
	for i := 0; i+1 < len(kv); i += 2 {
		o.Set(kv[i].(string), kv[i+1])
	}
	return o
}

// Len returns the number of keys.
func (o *Obj) Len() int {
	if o == nil {
		return 0
	}
	return len(o.names)
}

// Get returns the value at key.
func (o *Obj) Get(k string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.values[k]
	return v, ok
}

// Has reports whether key is present.
func (o *Obj) Has(k string) bool {
	_, ok := o.Get(k)
	return ok
}

// Set sets key to v, inserting it in JavaScript property order if new.
func (o *Obj) Set(k string, v any) { o.set(k, goValue(v)) }

// set is Set for what is one of the values of an Obj already.
func (o *Obj) set(k string, v any) {
	if o.values == nil {
		o.values = map[string]any{}
	}
	if _, ok := o.values[k]; !ok {
		o.insertKey(k)
		if o.js != nil && o.js.names != nil {
			o.js.names.Set(k, nil)
		}
	}
	o.values[k] = v
}

// Delete removes a key.
func (o *Obj) Delete(k string) {
	if o.remove(k) && o.js != nil && o.js.names != nil {
		o.js.names.Delete(k)
	}
}

func (o *Obj) remove(k string) bool {
	if _, ok := o.values[k]; !ok {
		return false
	}
	delete(o.values, k)
	if i := slices.Index(o.names, k); i >= 0 {
		o.names = slices.Delete(o.names, i, i+1)
	}
	return true
}

// ownPath is what the import paths of this module start with. Its own types, such as
// jsread.PluginName, are not for goValue to change.
var ownPath = strings.TrimSuffix(reflect.TypeFor[Obj]().PkgPath(), "tailwind")

// goValue returns v as one of the values of an Obj, if it is another type of Go
// that stands for one. The rest stays as it is, such as a plugin.
func goValue(v any) any {
	switch v.(type) {
	case nil, string, float64, bool, *Obj: // most of them, and quicker
		return v
	}
	budget := 10_000
	v, _ = convert(v, &budget)
	return v
}

// convert is goValue, and reports whether there is a new value. It looks at as many
// elements of []any as budget says, because a config file can have a list that is in
// itself, or in others so often that this would not end. Those need nothing here.
func convert(v any, budget *int) (any, bool) {
	switch x := v.(type) {
	case nil, string, float64, bool, *Obj, fmt.Stringer:
		return v, false
	case []any:
		changed := false
		for i, e := range x {
			if *budget--; *budget < 0 {
				break
			}
			if n, ok := convert(e, budget); ok {
				if !changed {
					x, changed = slices.Clone(x), true
				}
				x[i] = n
			}
		}
		return x, changed
	case []byte:
		return string(x), true
	case func(*FuncArgs) any:
		return ConfigFunc(x), true
	case func(ColorOptions) (any, error):
		return ColorFunc(x), true
	}
	r := reflect.ValueOf(v)
	if strings.HasPrefix(r.Type().PkgPath(), ownPath) {
		return v, false
	}
	switch {
	case r.CanInt():
		return float64(r.Int()), true
	case r.CanUint():
		return float64(r.Uint()), true
	case r.Kind() == reflect.Float32: // 1.1 is 1.1 then, and not 1.100000023841858
		f, _ := strconv.ParseFloat(strconv.FormatFloat(r.Float(), 'g', -1, 32), 64)
		return f, true
	case r.CanFloat():
		return r.Float(), true
	case r.Kind() == reflect.String:
		return r.String(), true
	case r.Kind() == reflect.Bool:
		return r.Bool(), true
	case r.Kind() == reflect.Slice || r.Kind() == reflect.Array:
		list := make([]any, r.Len())
		for i := range list {
			list[i], _ = convert(r.Index(i).Interface(), budget)
		}
		return list, true
	case r.Kind() == reflect.Map:
		values := map[string]any{}
		for e := r.MapRange(); e.Next(); {
			values[fmt.Sprint(e.Key())] = e.Value().Interface()
		}
		o := NewObj()
		for _, k := range slices.Sorted(maps.Keys(values)) {
			o.Set(k, values[k])
		}
		return o, true
	}
	return v, false
}

// isArrayIndex reports whether k is a canonical array index ("0", "12", not "01").
func isArrayIndex(k string) (uint64, bool) {
	if k == "" || len(k) > 10 || len(k) > 1 && k[0] == '0' {
		return 0, false
	}
	var n uint64
	for _, c := range []byte(k) {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + uint64(c-'0')
	}
	return n, n < math.MaxUint32
}

func (o *Obj) insertKey(k string) {
	n, ok := isArrayIndex(k)
	if !ok {
		o.names = append(o.names, k)
		return
	}
	// integer keys go before all string keys, ascending
	pos := sort.Search(len(o.names), func(i int) bool {
		m, ok := isArrayIndex(o.names[i])
		return !ok || m > n
	})
	o.names = slices.Insert(o.names, pos, k)
}

// All iterates over the keys and values in order. The object must not gain
// or lose keys meanwhile.
func (o *Obj) All() iter.Seq2[string, any] {
	return func(yield func(string, any) bool) {
		for _, k := range o.keys() {
			if !yield(k, o.values[k]) {
				return
			}
		}
	}
}

// Clone makes a shallow copy.
func (o *Obj) Clone() *Obj {
	c := &Obj{names: append([]string(nil), o.names...), values: make(map[string]any, len(o.values))}
	for k, v := range o.values {
		c.values[k] = v
	}
	return c
}

// MarshalJSON writes the object with its keys in order, like JSON.stringify:
// values with no JSON form (functions) are left out.
func (o *Obj) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	if err := writeJSON(&b, o); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeJSON(b *bytes.Buffer, v any) error {
	switch x := v.(type) {
	case *Obj:
		b.WriteByte('{')
		n := 0
		for k, e := range x.All() {
			if !hasJSON(e) {
				continue
			}
			if n > 0 {
				b.WriteByte(',')
			}
			n++
			if err := writeJSON(b, k); err != nil {
				return err
			}
			b.WriteByte(':')
			if err := writeJSON(b, e); err != nil {
				return err
			}
		}
		b.WriteByte('}')
		return nil
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			if !hasJSON(e) {
				e = nil
			}
			if err := writeJSON(b, e); err != nil {
				return err
			}
		}
		b.WriteByte(']')
		return nil
	case float64:
		b.WriteString(jsmath.Format(x))
		return nil
	}
	enc := json.NewEncoder(b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	b.Truncate(b.Len() - 1) // Encode's newline
	return nil
}

func hasJSON(v any) bool {
	switch v.(type) {
	case nil, string, bool, float64, []any, *Obj:
		return true
	}
	return false
}

// ParseJSON decodes JSON keeping object key order.
func ParseJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := decodeValue(dec, 0)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing data after JSON value")
	}
	return v, nil
}

func decodeValue(dec *json.Decoder, depth int) (any, error) {
	if depth > 10_000 { // like json.Unmarshal, while a Decoder has no limit
		return nil, errors.New("exceeded max depth")
	}
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch x := t.(type) {
	case json.Delim:
		switch x {
		case '{':
			o := &Obj{values: map[string]any{}}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				k := kt.(string)
				v, err := decodeValue(dec, depth+1)
				if err != nil {
					return nil, err
				}
				o.Set(k, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return o, nil
		case '[':
			arr := makeList(0)
			for dec.More() {
				v, err := decodeValue(dec, depth+1)
				if err != nil {
					return nil, err
				}
				arr = append(arr, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return arr, nil
		}
	case json.Number:
		f, err := x.Float64()
		return f, err
	default:
		return x, nil
	}
	return nil, fmt.Errorf("unexpected token %v", t)
}

// jsString converts a value the way JavaScript's String(v) / template literals do.
func jsString(v any) string {
	switch x := v.(type) {
	case nil:
		return "undefined"
	case Null:
		return "null"
	case string:
		return x
	case float64:
		return jsmath.Format(x)
	case int:
		return strconv.Itoa(x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if e == nil {
				continue
			}
			parts[i] = jsString(e)
		}
		return strings.Join(parts, ",")
	case *Obj:
		return "[object Object]"
	case ColorFunc: // JavaScript would write the function's source code
		fail("the theme has a function where Tailwind needs a plain value; only colours can be functions")
	case ConfigFunc, JSFunc:
		fail("a plugin has a function where Tailwind needs a plain value")
	case *jsHost:
		fail("the config or a plugin has %s where Tailwind needs a plain value", x)
	}
	return fmt.Sprint(v)
}

// isPlainObject reports whether v is an object (not an array).
func isPlainObject(v any) bool {
	_, ok := v.(*Obj)
	return ok
}

// indexIn returns the index below n that key names in JavaScript, or -1: "1"
// names one, "01" and "+1" don't.
func indexIn(key string, n int) int {
	i, err := strconv.Atoi(key)
	if err != nil || i < 0 || i >= n || strconv.Itoa(i) != key {
		return -1
	}
	return i
}

// lookupPath walks an object by path parts (like lodash get / dlv).
func lookupPath(v any, parts []string) (any, bool) {
	cur := v
	for _, p := range parts {
		switch x := cur.(type) {
		case *Obj:
			nv, ok := x.Get(p)
			if !ok {
				return nil, false
			}
			cur = nv
		case []any:
			if p == "length" {
				cur = float64(len(x))
				continue
			}
			i := indexIn(p, len(x))
			if i < 0 {
				return nil, false
			}
			cur = x[i]
		case string:
			units := utf16.Encode([]rune(x))
			if p == "length" {
				cur = float64(len(units))
				continue
			}
			i := indexIn(p, len(units))
			if i < 0 {
				return nil, false
			}
			cur = string(utf16.Decode(units[i : i+1]))
		default:
			return nil, false
		}
	}
	return cur, true
}
