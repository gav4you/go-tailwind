package tailwind

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Obj is an ordered object, like a JavaScript object: keys keep the order in
// which JavaScript would iterate them (integer-like keys first, ascending, then
// the rest in insertion order). Values are string, float64, bool, nil, []any or *Obj.
type Obj struct {
	Keys []string
	M    map[string]any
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
	}
	o.M[k] = v
}

// Delete removes a key.
func (o *Obj) Delete(k string) {
	if _, ok := o.M[k]; !ok {
		return
	}
	delete(o.M, k)
	for i, x := range o.Keys {
		if x == k {
			o.Keys = append(o.Keys[:i], o.Keys[i+1:]...)
			return
		}
	}
}

// isArrayIndex reports whether k is a canonical array index ("0", "12", not "01").
func isArrayIndex(k string) (uint64, bool) {
	if k == "" || len(k) > 10 {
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
	pos := 0
	for pos < len(o.Keys) {
		m, ok2 := isArrayIndex(o.Keys[pos])
		if !ok2 || m > n {
			break
		}
		pos++
	}
	o.Keys = append(o.Keys, "")
	copy(o.Keys[pos+1:], o.Keys[pos:])
	o.Keys[pos] = k
}

// Clone makes a shallow copy.
func (o *Obj) Clone() *Obj {
	c := &Obj{Keys: append([]string(nil), o.Keys...), M: make(map[string]any, len(o.M))}
	for k, v := range o.M {
		c.M[k] = v
	}
	return c
}

// ParseJSON decodes JSON keeping object key order.
func ParseJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing data after JSON value")
	}
	return v, nil
}

func decodeValue(dec *json.Decoder) (any, error) {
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
				v, err := decodeValue(dec)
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
				v, err := decodeValue(dec)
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
	}
	return fmt.Sprint(v)
}

// jsNumber formats a float like JavaScript's Number#toString for ordinary values.
func jsNumber(f float64) string {
	if f == float64(int64(f)) && f < 1e21 && f > -1e21 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// isPlainObject reports whether v is an object (not an array).
func isPlainObject(v any) bool {
	_, ok := v.(*Obj)
	return ok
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
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			cur = x[i]
		case string:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			cur = string(x[i])
		default:
			return nil, false
		}
	}
	return cur, true
}
