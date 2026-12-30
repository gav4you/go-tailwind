package go4windjs

// Node's class Buffer: bytes with texts in several encodings, as in lib/buffer.js of Node.

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math"
	"math/big"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/internal/jsmodule"
)

// ---- the class ----

func (e *engine) bufferClass() *goja.Object {
	if e.buffers != nil {
		return e.buffers
	}
	class := e.vm.ToValue(func(c goja.ConstructorCall) *goja.Object {
		switch size := c.Argument(0); {
		case !goja.IsNumber(size):
			return e.bufferFrom(c.Arguments...)
		case goja.IsString(c.Argument(1)):
			e.throwCode("TypeError", "ERR_INVALID_ARG_TYPE", fmt.Sprintf(`The "string" argument must be of type string. Received %s`, size))
			return nil
		default:
			return e.newBuffer(e.vm.ToValue(e.size(size, "size", maxBuffer)))
		}
	}).(*goja.Object)
	e.buffers = class
	_ = class.DefineDataProperty("name", e.vm.ToValue("Buffer"), goja.FLAG_FALSE, goja.FLAG_TRUE, goja.FLAG_FALSE)
	parent, proto := e.vm.Get("Uint8Array").(*goja.Object), class.Get("prototype").(*goja.Object)
	if err := class.SetPrototype(parent); err != nil {
		panic(err)
	}
	if err := proto.SetPrototype(parent.Get("prototype").(*goja.Object)); err != nil {
		panic(err)
	}
	// What makes the results of map() and the like
	species := e.vm.ToValue(func(c goja.ConstructorCall) *goja.Object { return e.newBuffer(c.Arguments...) })
	_ = class.DefineDataPropertySymbol(goja.SymSpecies, species, goja.FLAG_FALSE, goja.FLAG_TRUE, goja.FLAG_FALSE)

	alloc := func(c goja.FunctionCall) goja.Value {
		size := e.size(c.Argument(0), "size", maxBuffer)
		b := e.newBuffer(e.vm.ToValue(size))
		if v := c.Argument(1); !goja.IsUndefined(v) && size > 0 {
			e.bufferFill(e.bytes(b), v, 0, size, c.Argument(2))
		}
		return b
	}
	unfilled := func(c goja.FunctionCall) goja.Value {
		return alloc(goja.FunctionCall{Arguments: c.Arguments[:min(len(c.Arguments), 1)]})
	}
	e.functions(class, map[string]func(c goja.FunctionCall) goja.Value{
		"alloc": alloc, "allocUnsafe": unfilled, "allocUnsafeSlow": unfilled,
		"from":     func(c goja.FunctionCall) goja.Value { return e.bufferFrom(c.Arguments...) },
		"of":       func(c goja.FunctionCall) goja.Value { return e.newBuffer(e.vm.NewArray(anys(c.Arguments)...)) },
		"isBuffer": func(c goja.FunctionCall) goja.Value { return e.vm.ToValue(e.isBuffer(c.Argument(0))) },
		"isEncoding": func(c goja.FunctionCall) goja.Value {
			return e.vm.ToValue(goja.IsString(c.Argument(0)) && encodingOf(c.Argument(0)) != "")
		},
		"byteLength": func(c goja.FunctionCall) goja.Value {
			if s, ok := c.Argument(0).(goja.String); ok {
				return e.vm.ToValue(encodedSize(s, encodingOf(c.Argument(1))))
			}
			return e.vm.ToValue(len(e.bytes(c.Argument(0))))
		},
		"compare": func(c goja.FunctionCall) goja.Value {
			return e.vm.ToValue(bytes.Compare(e.byteList(c.Argument(0), "buf1"), e.byteList(c.Argument(1), "buf2")))
		},
		"concat": func(c goja.FunctionCall) goja.Value {
			list, ok := c.Argument(0).(*goja.Object)
			if !ok || list.ClassName() != "Array" {
				e.throwCode("TypeError", "ERR_INVALID_ARG_TYPE", `The "list" argument must be an instance of Array`)
			}
			n := list.Get("length").ToInteger()
			if n == 0 {
				return e.newBuffer()
			}
			size := e.offset(c.Argument(1), "length", -1, maxBuffer)
			var all []byte
			for i := range n {
				all = append(all, e.byteList(list.GetIdx(i), fmt.Sprintf("list[%d]", i))...)
			}
			if size >= 0 {
				all = append(all[:min(size, len(all))], make([]byte, max(0, size-len(all)))...)
			}
			return e.buffer(all)
		},
	})
	e.lacks(class, "Buffer", "copyBytesFrom")

	methods := map[string]func(b []byte, c goja.FunctionCall) goja.Value{
		"toString": e.bufferText, "toLocaleString": e.bufferText,
		"toJSON": func(b []byte, _ goja.FunctionCall) goja.Value {
			data := make([]any, len(b))
			for i, x := range b {
				data[i] = x
			}
			o := e.vm.NewObject()
			set(o, "type", "Buffer")
			set(o, "data", e.vm.NewArray(data...))
			return o
		},
		"equals": func(b []byte, c goja.FunctionCall) goja.Value {
			return e.vm.ToValue(bytes.Equal(b, e.byteList(c.Argument(0), "otherBuffer")))
		},
		"compare": func(b []byte, c goja.FunctionCall) goja.Value {
			with := e.byteList(c.Argument(0), "target")
			from, to := e.offset(c.Argument(1), "targetStart", 0, anySize), e.offset(c.Argument(2), "targetEnd", len(with), len(with))
			start, end := e.offset(c.Argument(3), "sourceStart", 0, anySize), e.offset(c.Argument(4), "sourceEnd", len(b), len(b))
			return e.vm.ToValue(bytes.Compare(b[min(start, end):end], with[min(from, to):to]))
		},
		"copy": func(b []byte, c goja.FunctionCall) goja.Value {
			to := e.byteList(c.Argument(0), "target")
			into := e.whole(c.Argument(1), "targetStart", 0, anySize)
			start, end := e.whole(c.Argument(2), "sourceStart", 0, len(b)), min(e.whole(c.Argument(3), "sourceEnd", len(b), anySize), len(b))
			return e.vm.ToValue(copy(to[min(into, len(to)):], b[min(start, end):end]))
		},
		"fill": func(b []byte, c goja.FunctionCall) goja.Value {
			from, to, encoding := c.Argument(1), c.Argument(2), c.Argument(3)
			if goja.IsString(c.Argument(0)) {
				if goja.IsUndefined(from) || goja.IsString(from) {
					from, encoding = goja.Undefined(), from
				} else if goja.IsString(to) {
					to, encoding = goja.Undefined(), to
				}
				e.encoding(encoding) // the first mistake that Node names
			}
			if goja.IsUndefined(from) {
				to = from
			}
			e.bufferFill(b, c.Argument(0), e.offset(from, "offset", 0, anySize), e.offset(to, "end", len(b), len(b)), encoding)
			return c.This
		},
		"write": func(b []byte, c goja.FunctionCall) goja.Value {
			at, n, encoding := c.Argument(1), c.Argument(2), c.Argument(3)
			switch {
			case goja.IsUndefined(at):
				n, encoding = at, at
			case goja.IsString(at) && goja.IsUndefined(n):
				at, encoding = n, at
			case goja.IsString(n):
				n, encoding = goja.Undefined(), n
			}
			start, size := e.offset(at, "offset", 0, len(b)), e.offset(n, "length", len(b), len(b))
			b = b[start:]
			b = b[:min(size, len(b))]
			enc := e.encoding(encoding)
			s, ok := c.Argument(0).(goja.String)
			if !ok {
				e.throwCode("TypeError", "ERR_INVALID_ARG_TYPE", "argument must be a string")
			}
			data := e.encode(s, enc)
			if cut := len(b); cut < len(data) { // whole characters only
				switch enc {
				case "utf8":
					for cut > 0 && data[cut]&0xc0 == 0x80 {
						cut--
					}
				case "utf16le":
					cut &^= 1
				}
				data = data[:cut]
			}
			return e.vm.ToValue(copy(b, data))
		},
		"indexOf":     func(b []byte, c goja.FunctionCall) goja.Value { return e.vm.ToValue(e.bufferFind(b, c, true)) },
		"lastIndexOf": func(b []byte, c goja.FunctionCall) goja.Value { return e.vm.ToValue(e.bufferFind(b, c, false)) },
		"includes":    func(b []byte, c goja.FunctionCall) goja.Value { return e.vm.ToValue(e.bufferFind(b, c, true) >= 0) },
	}
	part := func(b []byte, c goja.FunctionCall) goja.Value {
		at := func(v goja.Value) int { // as the arguments of slice() of a list
			f := math.Trunc(v.ToFloat())
			if f < 0 {
				f += float64(len(b))
			}
			return within(f, len(b))
		}
		start, end := at(c.Argument(0)), len(b)
		if v := c.Argument(1); !goja.IsUndefined(v) {
			end = at(v)
		}
		o := c.This.(*goja.Object)
		return e.newBuffer(o.Get("buffer"), e.vm.ToValue(o.Get("byteOffset").ToInteger()+int64(start)), e.vm.ToValue(max(0, end-start)))
	}
	methods["slice"], methods["subarray"] = part, part
	for _, n := range []int{2, 4, 8} {
		methods[fmt.Sprintf("swap%d", n*8)] = func(b []byte, c goja.FunctionCall) goja.Value {
			if len(b)%n != 0 {
				e.throwCode("RangeError", "ERR_INVALID_BUFFER_SIZE", fmt.Sprintf("Buffer size must be a multiple of %d-bits", n*8))
			}
			for one := range slices.Chunk(b, n) {
				slices.Reverse(one)
			}
			return c.This
		}
	}
	e.bufferNumbers(methods)
	for name, f := range methods {
		set(proto, name, e.function(name, func(c goja.FunctionCall) goja.Value { return f(e.byteList(c.This, "this"), c) }))
	}
	return class
}

func anys(values []goja.Value) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

// newBuffer is new Uint8Array(args...) as a Buffer.
func (e *engine) newBuffer(args ...goja.Value) *goja.Object {
	o, err := e.vm.New(e.vm.Get("Uint8Array"), args...)
	if err == nil {
		err = o.SetPrototype(e.bufferClass().Get("prototype").(*goja.Object))
	}
	if err != nil {
		panic(err)
	}
	return o
}

// uint8Array and buffer have these bytes, not a copy of them.
func (e *engine) uint8Array(b []byte) *goja.Object {
	o, err := e.vm.New(e.vm.Get("Uint8Array"), e.vm.ToValue(e.vm.NewArrayBuffer(b)))
	if err != nil {
		panic(err)
	}
	return o
}

func (e *engine) buffer(b []byte) goja.Value {
	return e.newBuffer(e.vm.ToValue(e.vm.NewArrayBuffer(b)))
}

func (e *engine) isBuffer(v goja.Value) bool {
	return e.vm.InstanceOf(v, e.bufferClass())
}

// bufferFrom is Buffer.from().
func (e *engine) bufferFrom(args ...goja.Value) *goja.Object {
	c := goja.FunctionCall{Arguments: args}
	v := c.Argument(0)
	if s, ok := v.(goja.String); ok {
		return e.buffer(e.encode(s, e.encoding(c.Argument(1)))).(*goja.Object)
	}
	_, isFunction := goja.AssertFunction(v)
	if o, ok := v.(*goja.Object); ok && !isFunction {
		if b, ok := o.Export().(goja.ArrayBuffer); ok {
			from, size := c.Argument(1).ToFloat(), c.Argument(2).ToFloat()
			if math.IsNaN(from) {
				from = 0
			}
			most := float64(len(b.Bytes())) - from
			if goja.IsUndefined(c.Argument(2)) {
				size = most
			}
			if most < 0 || size > most {
				e.throwCode("RangeError", "ERR_BUFFER_OUT_OF_BOUNDS", `"offset" or "length" is outside of buffer bounds`)
			}
			return e.newBuffer(v, e.vm.ToValue(from), e.vm.ToValue(max(0, within(size, len(b.Bytes())))))
		}
		if valueOf, ok := goja.AssertFunction(o.Get("valueOf")); ok {
			x := e.callAs(o, valueOf, nil)
			if _, isObject := x.(*goja.Object); goja.IsString(x) || isObject && !x.StrictEquals(o) {
				return e.bufferFrom(append([]goja.Value{x}, args[1:]...)...)
			}
		}
		if n := o.Get("length"); n != nil && !goja.IsUndefined(n) {
			if !goja.IsNumber(n) {
				return e.newBuffer()
			}
			return e.newBuffer(o)
		}
		if data, ok := o.Get("data").(*goja.Object); ok && data.ClassName() == "Array" && o.Get("type").String() == "Buffer" {
			return e.newBuffer(data)
		}
		if primitive, ok := goja.AssertFunction(o.GetSymbol(goja.SymToPrimitive)); ok {
			if x := e.callAs(o, primitive, []goja.Value{e.vm.ToValue("string")}); goja.IsString(x) {
				return e.bufferFrom(append([]goja.Value{x}, args[1:]...)...)
			}
		}
	}
	e.throwCode("TypeError", "ERR_INVALID_ARG_TYPE",
		"The first argument must be of type string or an instance of Buffer, ArrayBuffer, or Array or an Array-like Object.")
	return nil
}

// bytes are those of an ArrayBuffer or of any view of one, such as a Buffer.
func (e *engine) bytes(v goja.Value) []byte {
	o, ok := v.(*goja.Object)
	if ok {
		switch b := o.Export().(type) {
		case []byte:
			return b
		case goja.ArrayBuffer:
			return b.Bytes()
		}
		isView, _ := goja.AssertFunction(e.vm.Get("ArrayBuffer").(*goja.Object).Get("isView"))
		if e.call(isView, o).ToBoolean() {
			all, from := o.Get("buffer").Export().(goja.ArrayBuffer).Bytes(), o.Get("byteOffset").ToInteger()
			return all[from:][:o.Get("byteLength").ToInteger()]
		}
	}
	e.throwCode("TypeError", "ERR_INVALID_ARG_TYPE", "The argument must be of type string or an instance of Buffer, TypedArray, or DataView.")
	return nil
}

// byteList are the bytes of an argument that has to be a Buffer or a Uint8Array.
func (e *engine) byteList(v goja.Value, name string) []byte {
	if o, ok := v.(*goja.Object); ok {
		if b, ok := o.Export().([]byte); ok {
			return b
		}
	}
	e.throwCode("TypeError", "ERR_INVALID_ARG_TYPE", fmt.Sprintf("The %q argument must be an instance of Buffer or Uint8Array.", name))
	return nil
}

// throwCode throws an error of Node with this class and this code.
func (e *engine) throwCode(class, code, message string) {
	err, ex := e.vm.New(e.vm.Get(class), e.vm.ToValue(message))
	if ex != nil {
		panic(ex)
	}
	set(err, "code", code)
	panic(err)
}

// within is a number as one from 0 to most: 0 for NaN.
func within(f float64, most int) int {
	if !(f > 0) {
		return 0
	}
	return int(min(f, float64(most)))
}

func (e *engine) outOfRange(name, must string, v goja.Value) {
	e.throwCode("RangeError", "ERR_OUT_OF_RANGE", fmt.Sprintf("The value of %q is out of range. It must be %s. Received %s", name, must, v))
}

// size is an argument from 0 to most.
//
// Any number that isn't negative is right with anySize as the limit. The result is no more
// than that.
func (e *engine) size(v goja.Value, name string, most int) int {
	if !goja.IsNumber(v) {
		e.throwCode("TypeError", "ERR_INVALID_ARG_TYPE", fmt.Sprintf("The %q argument must be of type number. Received %s", name, v))
	}
	f := v.ToFloat()
	if !(f >= 0 && (f <= float64(most) || most == anySize)) {
		e.outOfRange(name, fmt.Sprintf(">= 0 && <= %d", most), v)
	}
	return int(min(f, float64(most)))
}

const (
	anySize = math.MaxInt32
	// maxBuffer is the size that a Buffer can have here. In Node it can be larger.
	maxBuffer = 1 << 30
)

// offset is size for a whole number, or other if the argument is undefined.
func (e *engine) offset(v goja.Value, name string, other, most int) int {
	if goja.IsUndefined(v) {
		return other
	}
	if f := v.ToFloat(); goja.IsNumber(v) && (f != math.Trunc(f) || math.Abs(f) > 1<<53-1) {
		e.outOfRange(name, "an integer", v)
	}
	return e.size(v, name, most)
}

// whole is offset for copy(), which takes anything for a number, and rounds it.
func (e *engine) whole(v goja.Value, name string, other, most int) int {
	if goja.IsUndefined(v) {
		return other
	}
	f := math.Floor(v.ToFloat())
	if math.IsNaN(f) || math.Abs(f) > 1<<53-1 {
		return 0
	}
	return e.size(e.vm.ToValue(min(f, math.MaxInt32)), name, most)
}

// ---- texts ----

// encodingOf is the name that this file has for an encoding, or "" for one that Node lacks.
func encodingOf(v goja.Value) string {
	switch name := strings.ToLower(v.String()); name {
	case "utf8", "utf-8":
		return "utf8"
	case "utf16le", "utf-16le", "ucs2", "ucs-2":
		return "utf16le"
	case "latin1", "binary":
		return "latin1"
	case "ascii", "base64", "base64url", "hex":
		return name
	}
	return ""
}

// encoding is an argument with an encoding: utf8 if it is not there.
func (e *engine) encoding(v goja.Value) string {
	if !isTrue(v) {
		return "utf8"
	}
	name := encodingOf(v)
	if name == "" {
		e.throwCode("TypeError", "ERR_UNKNOWN_ENCODING", "Unknown encoding: "+v.String())
	}
	return name
}

func (e *engine) bufferText(b []byte, c goja.FunctionCall) goja.Value {
	start, end := 0, len(b)
	if f := c.Argument(1).ToFloat(); f >= float64(len(b)) {
		return e.vm.ToValue("")
	} else if f > 0 {
		start = int(f)
	}
	if v := c.Argument(2); !goja.IsUndefined(v) {
		end = within(v.ToFloat(), len(b))
	}
	b = b[min(start, end):end]
	if len(b) == 0 {
		return e.vm.ToValue("")
	}
	encoding := "utf8"
	if v := c.Argument(0); !goja.IsUndefined(v) {
		if encoding = encodingOf(v); encoding == "" {
			e.throwCode("TypeError", "ERR_UNKNOWN_ENCODING", "Unknown encoding: "+v.String())
		}
	}
	return e.decode(b, encoding)
}

// decode is the text of bytes in an encoding that encodingOf gave.
func (e *engine) decode(b []byte, encoding string) goja.Value {
	switch encoding {
	case "base64":
		return e.vm.ToValue(base64.StdEncoding.EncodeToString(b))
	case "base64url":
		return e.vm.ToValue(base64.RawURLEncoding.EncodeToString(b))
	case "hex":
		return e.vm.ToValue(hex.EncodeToString(b))
	case "utf16le":
		units := make([]uint16, len(b)/2)
		for i := range units {
			units[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
		}
		return goja.StringFromUTF16(units)
	case "latin1", "ascii":
		r := make([]rune, len(b))
		for i, c := range b {
			if encoding == "ascii" {
				c &= 0x7f
			}
			r[i] = rune(c)
		}
		return e.vm.ToValue(string(r))
	}
	return e.vm.ToValue(jsmodule.Decode(string(b)))
}

// encode is the reverse of decode.
func (e *engine) encode(s goja.String, encoding string) []byte {
	if encoding == "utf8" {
		return []byte(s.String())
	}
	units := make([]uint16, s.Length())
	for i := range units {
		units[i] = s.CharAt(i)
	}
	var b []byte
	switch encoding {
	case "utf16le":
		for _, u := range units {
			b = append(b, byte(u), byte(u>>8))
		}
	case "latin1", "ascii":
		for _, u := range units {
			b = append(b, byte(u))
		}
	case "hex": // up to the first pair that is none
		text := string(utf16.Decode(units))
		b = make([]byte, len(text)/2)
		n, _ := hex.Decode(b, []byte(text[:len(text)/2*2]))
		b = b[:n]
	case "base64", "base64url": // both alphabets, without what is in none of them
		bits, n := 0, 0
		for _, u := range units {
			if u == '=' {
				break
			}
			i := -1
			switch {
			case u == '-':
				i = 62
			case u == '_':
				i = 63
			case u < 0x80:
				i = strings.IndexByte("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/", byte(u))
			}
			if i < 0 {
				continue
			}
			if bits, n = bits<<6|i, n+6; n >= 8 {
				n -= 8
				b = append(b, byte(bits>>n))
				bits &= 1<<n - 1
			}
		}
		b = b[:min(len(b), encodedSize(s, encoding))]
	}
	return b
}

// encodedSize is how many bytes Node expects of a text, which can be more than there are.
func encodedSize(s goja.String, encoding string) int {
	n := s.Length()
	switch encoding {
	case "utf16le":
		return 2 * n
	case "latin1", "ascii":
		return n
	case "hex":
		return n / 2
	case "base64", "base64url":
		for range 2 {
			if n > 0 && s.CharAt(n-1) == '=' {
				n--
			}
		}
		return n * 3 / 4
	}
	return len(s.String())
}

// ---- searching and filling ----

// bufferFind is indexOf(), or lastIndexOf().
func (e *engine) bufferFind(b []byte, c goja.FunctionCall, forward bool) int {
	from, encoding := c.Argument(1), c.Argument(2)
	if goja.IsString(from) {
		from, encoding = goja.Undefined(), from
	}
	at := math.Trunc(max(-1<<31, min(from.ToFloat(), 1<<31-1)))
	if math.IsNaN(at) {
		if at = 0; !forward {
			at = float64(len(b))
		}
	}
	enc := "utf8"
	if !goja.IsUndefined(encoding) {
		enc = encodingOf(encoding)
	}
	var what []byte
	switch v := c.Argument(0).(type) {
	case goja.String:
		if enc == "" {
			e.throwCode("TypeError", "ERR_UNKNOWN_ENCODING", "Unknown encoding: "+encoding.String())
		}
		what = e.encode(v, enc)
	default:
		if goja.IsNumber(v) {
			what, enc = []byte{byte(int64(math.Mod(v.ToFloat(), 1<<32)))}, "utf8"
		} else {
			what = e.byteList(v, "value")
		}
	}
	size := len(b)
	if enc == "utf16le" {
		if b = b[:size&^1]; goja.IsString(c.Argument(0)) {
			size = len(b)
		}
	}
	start := int(at)
	if start < 0 { // from the end
		if start += size; start < 0 {
			if !forward && len(what) > 0 {
				return -1
			}
			start = 0
		}
	}
	switch {
	case len(what) == 0:
		return min(start, len(b))
	case start+len(what) <= len(b):
	case forward || len(b) == 0:
		return -1
	default:
		start = len(b) - 1
	}
	step := 1
	if enc == "utf16le" { // only between two characters
		if step = 2; len(b) < 2 || len(what) < 2 {
			return -1
		}
		if forward && goja.IsString(c.Argument(0)) {
			start++
		}
		start &^= 1
		what = what[:len(what)&^1]
	}
	last := len(b) - len(what)
	if forward {
		for i := start; i <= last; i += step {
			if bytes.Equal(b[i:i+len(what)], what) {
				return i
			}
		}
		return -1
	}
	for i := min(start, last); i >= 0; i -= step {
		if bytes.Equal(b[i:i+len(what)], what) {
			return i
		}
	}
	return -1
}

// bufferFill is what fill() and alloc() do.
func (e *engine) bufferFill(b []byte, v goja.Value, start, end int, encoding goja.Value) {
	s, isText := v.(goja.String)
	enc := "utf8"
	if isText {
		enc = e.encoding(encoding)
	}
	if start >= end {
		return
	}
	b = b[start:end]
	with := []byte{0}
	switch o, _ := v.(*goja.Object); {
	case isText:
		if s.Length() > 0 {
			if with = e.encode(s, enc); len(with) == 0 {
				e.throwCode("TypeError", "ERR_INVALID_ARG_VALUE", "The argument 'value' is invalid. Received '"+s.String()+"'")
			}
		}
	case o != nil:
		if x, ok := o.Export().([]byte); ok {
			if with = slices.Clone(x); len(with) == 0 {
				e.throwCode("TypeError", "ERR_INVALID_ARG_VALUE", "The argument 'value' is invalid. Received an empty Buffer")
			}
		} else {
			with[0] = byte(o.ToInteger())
		}
	default:
		if f := v.ToFloat(); !math.IsNaN(f) && !math.IsInf(f, 0) {
			with[0] = byte(int64(math.Mod(math.Trunc(f), 256)))
		}
	}
	for i := range b {
		b[i] = with[i%len(with)]
	}
}

// ---- numbers ----

// bufferNumbers makes the methods that read and write numbers, such as readUInt16LE and writeDoubleBE.
func (e *engine) bufferNumbers(methods map[string]func(b []byte, c goja.FunctionCall) goja.Value) {
	type kind struct {
		name   string
		size   int // in bytes, or 0 for an argument with it
		signed bool
	}
	kinds := []kind{
		{"UInt8", 1, false}, {"Int8", 1, true}, {"UInt16", 2, false}, {"Int16", 2, true}, {"UInt32", 4, false}, {"Int32", 4, true},
		{"BigUInt64", 8, false}, {"BigInt64", 8, true}, {"Float", 4, true}, {"Double", 8, true}, {"UInt", 0, false}, {"Int", 0, true},
	}
	for _, k := range kinds {
		for _, end := range []string{"LE", "BE"} {
			names := []string{k.name + end}
			if k.size == 1 {
				names[0] = k.name
			}
			if strings.Contains(k.name, "UInt") {
				names = append(names, strings.Replace(names[0], "UInt", "Uint", 1))
			}
			number := func(offset goja.Value) goja.Value {
				if goja.IsUndefined(offset) && k.size > 0 {
					offset = e.vm.ToValue(0)
				}
				if !goja.IsNumber(offset) {
					e.throwCode("TypeError", "ERR_INVALID_ARG_TYPE", fmt.Sprintf("The \"offset\" argument must be of type number. Received %s", offset))
				}
				return offset
			}
			// at is where the number is, which has size bytes.
			at := func(b []byte, offset goja.Value, size int) []byte {
				offset = number(offset)
				f, most := offset.ToFloat(), len(b)-size
				switch {
				case f != math.Floor(f):
					e.outOfRange("offset", "an integer", offset)
				case f >= 0 && f <= float64(most):
				case most < 0:
					e.throwCode("RangeError", "ERR_BUFFER_OUT_OF_BOUNDS", "Attempt to access memory outside buffer bounds")
				default:
					e.outOfRange("offset", fmt.Sprintf(">= 0 and <= %d", most), offset)
				}
				return b[int(f):][:size]
			}
			sizeOf := func(v goja.Value) int {
				if k.size > 0 {
					return k.size
				}
				n := e.offset(v, "byteLength", -1, 6)
				if n < 0 {
					e.throwCode("TypeError", "ERR_INVALID_ARG_TYPE", `The "byteLength" argument must be of type number. Received undefined`)
				} else if n == 0 {
					e.outOfRange("byteLength", ">= 1 and <= 6", v)
				}
				return n
			}
			little := end == "LE"
			for _, name := range names {
				methods["read"+name] = func(b []byte, c goja.FunctionCall) goja.Value {
					offset := c.Argument(0)
					if k.size == 0 && goja.IsUndefined(offset) {
						e.throwCode("TypeError", "ERR_INVALID_ARG_TYPE", `The "offset" argument must be of type number. Received undefined`)
					}
					b = at(b, offset, sizeOf(c.Argument(1)))
					var u uint64
					for i := range b {
						if little {
							i = len(b) - 1 - i
						}
						u = u<<8 | uint64(b[i])
					}
					rest := 64 - 8*len(b)
					switch {
					case k.name == "Float":
						return e.vm.ToValue(float64(math.Float32frombits(uint32(u))))
					case k.name == "Double":
						return e.vm.ToValue(math.Float64frombits(u))
					case k.name == "BigInt64":
						return e.vm.ToValue(big.NewInt(int64(u)))
					case k.name == "BigUInt64":
						return e.vm.ToValue(new(big.Int).SetUint64(u))
					case k.signed:
						return e.vm.ToValue(int64(u<<rest) >> rest)
					}
					return e.vm.ToValue(int64(u))
				}
				methods["write"+name] = func(b []byte, c goja.FunctionCall) goja.Value {
					v, offset := c.Argument(0), c.Argument(1)
					size := sizeOf(c.Argument(2))
					var u uint64
					mixed := false
					switch k.name {
					case "Float":
						u = uint64(math.Float32bits(float32(v.ToFloat())))
					case "Double":
						if u = 0x7ff8 << 48; !math.IsNaN(v.ToFloat()) { // Go's NaN has other bits
							u = math.Float64bits(v.ToFloat())
						}
					case "BigInt64", "BigUInt64":
						x, ok := v.Export().(*big.Int)
						if mixed = !ok; mixed {
							break
						}
						if k.signed && !x.IsInt64() || !k.signed && !x.IsUint64() {
							e.outOfRange("value", "a number of 64 bits", v)
						}
						if u = x.Uint64(); k.signed {
							u = uint64(x.Int64())
						}
					default:
						f, low, high := v.ToFloat(), 0.0, math.Pow(2, float64(8*size))-1
						if k.signed {
							high = math.Pow(2, float64(8*size-1)) - 1
							low = -high - 1
						}
						if size == 1 {
							number(offset) // Node looks at that first here
						}
						if f < low || f > high {
							e.outOfRange("value", fmt.Sprintf(">= %.0f and <= %.0f", low, high), v)
						}
						if !math.IsNaN(f) {
							u = uint64(int64(f))
							if size > 4 { // Node rounds what is above 32 bits by itself
								u = uint64(int64(math.Floor(f/(1<<32))))<<32 | u&math.MaxUint32
							}
						}
					}
					to := at(b, offset, size)
					if mixed {
						panic(e.vm.NewTypeError("Cannot mix BigInt and other types, use explicit conversions"))
					}
					for i := range to {
						if !little {
							i = size - 1 - i
						}
						to[i] = byte(u)
						u >>= 8
					}
					return e.vm.ToValue(offset.ToInteger() + int64(size))
				}
			}
		}
	}
}
