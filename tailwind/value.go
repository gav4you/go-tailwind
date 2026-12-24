package tailwind

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Obj is an ordered object, like a JavaScript object: keys keep the order in
// which JavaScript would iterate them (integer-like keys first, ascending, then
// the rest in insertion order). Values are string, float64, bool, nil, []any or *Obj.
type Obj struct {
	Keys []string
	M    map[string]any
	own  bool     // a config file made it, and can change it
	js   *jsShape // what else a config file gave it, or nil
}

// NewObj makes an object from alternating key, value pairs.
func NewObj(kv ...any) *Obj {
	o := &Obj{M: map[string]any{}}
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
	return len(o.Keys)
}

// Get returns the value at key.
func (o *Obj) Get(k string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.M[k]
	return v, ok
}

// Has reports whether key is present.
func (o *Obj) Has(k string) bool {
	_, ok := o.Get(k)
	return ok
}

// Set sets key to v, inserting it in JavaScript property order if new.
func (o *Obj) Set(k string, v any) {
	if o.M == nil {
		o.M = map[string]any{}
	}
	if _, ok := o.M[k]; !ok {
		o.insertKey(k)
		if o.js != nil {
			o.js.names.Set(k, nil)
		}
	}
	o.M[k] = v
}

// Delete removes a key.
func (o *Obj) Delete(k string) {
	if o.remove(k) && o.js != nil {
		o.js.names.Delete(k)
	}
}

func (o *Obj) remove(k string) bool {
	if _, ok := o.M[k]; !ok {
		return false
	}
	delete(o.M, k)
	if i := slices.Index(o.Keys, k); i >= 0 {
		o.Keys = slices.Delete(o.Keys, i, i+1)
	}
	return true
}

// isArrayIndex reports whether k is a canonical array index ("0", "12", not "01").
func isArrayIndex(k string) (uint64, bool) {
	if k == "" || len(k) > 10 || k[0] < '0' || k[0] > '9' {
		return 0, false
	}
	if len(k) > 1 && k[0] == '0' {
		return 0, false
	}
	n, err := strconv.ParseUint(k, 10, 32)
	if err != nil || n == 4294967295 {
		return 0, false
	}
	return n, true
}

func (o *Obj) insertKey(k string) {
	n, ok := isArrayIndex(k)
	if !ok {
		o.Keys = append(o.Keys, k)
		return
	}
	// integer keys go before all string keys, ascending
	pos := sort.Search(len(o.Keys), func(i int) bool {
		m, ok := isArrayIndex(o.Keys[i])
		return !ok || m > n
	})
	o.Keys = slices.Insert(o.Keys, pos, k)
}

// All iterates over the keys and values in order. The object must not gain
// or lose keys meanwhile.
func (o *Obj) All() iter.Seq2[string, any] {
	return func(yield func(string, any) bool) {
		for _, k := range o.keys() {
			if !yield(k, o.M[k]) {
				return
			}
		}
	}
}

// Clone makes a shallow copy.
func (o *Obj) Clone() *Obj {
	c := &Obj{Keys: append([]string(nil), o.Keys...), M: make(map[string]any, len(o.M))}
	for k, v := range o.M {
		c.M[k] = v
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
		b.WriteString(jsNumber(x))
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
			o := &Obj{M: map[string]any{}}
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
			arr := []any{}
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
		return jsNumber(x)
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

// jsNumber formats a float like JavaScript's Number#toString.
func jsNumber(f float64) string {
	switch abs := math.Abs(f); {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0: // -0 too
		return "0"
	case abs >= 1e21 || abs < 1e-6:
		// "1e-07" in Go is "1e-7" in JavaScript
		mantissa, exp, _ := strings.Cut(strconv.FormatFloat(f, 'e', -1, 64), "e")
		return mantissa + "e" + exp[:1] + strings.TrimLeft(exp[1:], "0")
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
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
			i := indexIn(p, len(x))
			if i < 0 {
				return nil, false
			}
			cur = x[i]
		case string:
			i := indexIn(p, len(x))
			if i < 0 {
				return nil, false
			}
			cur = string(x[i])
		default:
			return nil, false
		}
	}
	return cur, true
}
