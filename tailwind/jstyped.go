package tailwind

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
)

// jsTyped is what a jsHost has that is a typed array: numbers of one kind, in a list whose
// length stays the same. Tailwind 4 takes values apart with a Uint8Array of the open brackets,
// and some plugins have a copy of that code.
type jsTyped struct {
	class string
	items []float64
}

// typedArrays has how these classes keep a number, and how many bytes one takes.
var typedArrays = map[string]struct {
	size int
	as   func(v float64) float64
}{
	"Float32Array":      {4, func(v float64) float64 { return float64(float32(v)) }},
	"Float64Array":      {8, func(v float64) float64 { return v }},
	"Int16Array":        {2, func(v float64) float64 { return float64(int16(toInt32(v))) }},
	"Int32Array":        {4, func(v float64) float64 { return float64(toInt32(v)) }},
	"Int8Array":         {1, func(v float64) float64 { return float64(int8(toInt32(v))) }},
	"Uint16Array":       {2, func(v float64) float64 { return float64(uint16(toInt32(v))) }},
	"Uint32Array":       {4, func(v float64) float64 { return float64(uint32(toInt32(v))) }},
	"Uint8Array":        {1, func(v float64) float64 { return float64(uint8(toInt32(v))) }},
	"Uint8ClampedArray": {1, func(v float64) float64 { return math.RoundToEven(min(max(v, 0), 255)) }},
}

// newTyped is new Uint8Array(length), or with a list of numbers in place of the length.
func newTyped(c *jsCall) any {
	t := &jsTyped{class: c.name}
	switch x := c.arg(0).(type) {
	case nil, jsread.Null, bool, float64, string:
		n := math.Trunc(c.m.num(c.at, x))
		if x == nil || n != n {
			n = 0
		}
		if n < 0 || n > 1<<53-1 {
			c.m.fail(c.at, "Invalid typed array length: %s", jsToString(x))
		}
		if n > maxJSLength {
			c.m.unsupported(c.at, "a list of that length")
		}
		c.m.grow(c.at, int(n), 8*int(n))
		t.items = make([]float64, int(n))
	case *jsList, []any:
		for _, v := range c.m.iterate(c.at, x) {
			t.items = append(t.items, t.as(c.m.num(c.at, v)))
		}
		c.m.grow(c.at, len(t.items), 8*len(t.items))
	default:
		c.m.unsupported(c.at, "new "+c.name+"() of this value")
	}
	return &jsHost{name: "a typed array", node: t}
}

// as is what the array keeps of a number.
func (t *jsTyped) as(v float64) float64 {
	if v = typedArrays[t.class].as(v); v != v && t.class == "Uint8ClampedArray" {
		return 0
	}
	return v
}

func (t *jsTyped) get(m *jsModule, at jsread.Stmt, name string) (any, bool) {
	if i, isIndex := isArrayIndex(name); isIndex {
		if i < uint64(len(t.items)) {
			return t.items[i], true
		}
		return nil, true
	}
	switch name {
	case "length":
		return float64(len(t.items)), true
	case "byteLength":
		return float64(len(t.items) * typedArrays[t.class].size), true
	case "BYTES_PER_ELEMENT":
		return float64(typedArrays[t.class].size), true
	case "byteOffset":
		return 0.0, true
	case "constructor":
		return m.global(&jsread.Ident{At: jsread.At(at.Offset()), Name: t.class})
	}
	return nil, !slices.Contains(typedNames, name) && !slices.Contains(objectMethods, name)
}

// typedNames are those of what else these arrays have in some version of Node.
var typedNames = strings.Fields(`at buffer copyWithin entries every fill filter find findIndex findLast findLastIndex forEach includes indexOf
	join keys lastIndexOf map reduce reduceRight reverse set setFromBase64 setFromHex slice some sort subarray toBase64 toHex toReversed
	toSorted values with`)

func (t *jsTyped) set(m *jsModule, at jsread.Stmt, name string, v any) {
	i, isIndex := isArrayIndex(name)
	if !isIndex {
		m.unsupported(at, "this assignment")
	}
	n := t.as(m.num(jsread.At(at.Offset()), v))
	if i < uint64(len(t.items)) { // what is beyond the end is lost
		t.items[i] = n
	}
}

// listed are the items with their names.
func (t *jsTyped) listed(m *jsModule, at jsread.Stmt) []keyVal {
	m.grow(at, len(t.items), entrySize*len(t.items))
	kvs := make([]keyVal, len(t.items))
	for i, v := range t.items {
		kvs[i] = keyVal{strconv.Itoa(i), v}
	}
	return kvs
}

func (t *jsTyped) print(m *jsModule, at jsread.Stmt) string {
	var b []byte
	for i, v := range t.items {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, jsToString(v)...)
	}
	m.grow(at, len(b), len(b))
	return string(b)
}

// The names of what is here only as something that has a class, because lodash looks whether
// new DataView(new ArrayBuffer(1)) works.
const (
	arrayBufferName = "an ArrayBuffer"
	dataViewName    = "a DataView"
)

func newArrayBuffer(c *jsCall) any {
	if n := c.m.num(c.at, c.arg(0)); n < 0 || n > maxJSLength || len(c.args) > 1 {
		c.m.unsupported(c.at, "new ArrayBuffer() with these arguments")
	}
	return &jsHost{name: arrayBufferName}
}

func newDataView(c *jsCall) any {
	if h, ok := c.arg(0).(*jsHost); !ok || h.name != arrayBufferName || len(c.args) > 1 {
		c.m.unsupported(c.at, "new DataView() with these arguments")
	}
	return &jsHost{name: dataViewName}
}

// tag is what Object.prototype.toString() calls a value that is an object of one of JavaScript's
// classes, but not one of those that this reader has whole. For any other it is "".
func (h *jsHost) tag() string {
	switch h.name {
	case arrayBufferName:
		return "ArrayBuffer"
	case bufferName:
		return "Uint8Array"
	case dataViewName:
		return "DataView"
	case promiseName:
		return "Promise"
	}
	if t, ok := h.node.(*jsTyped); ok {
		return t.class
	}
	return ""
}
