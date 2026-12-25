package tailwind

// JSON for config files: JSON.parse(), JSON.stringify() and the JSON files that they
// import.

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/jsread"
)

func jsonMethod(name string) func(c *jsCall) any {
	switch name {
	case "parse":
		return func(c *jsCall) any {
			if isFunction(c.arg(1)) {
				c.m.unsupported(c.at, "JSON.parse() with a function")
			}
			text := c.str(0)
			v, wrong := c.m.parseJSON(c.at, text)
			if wrong >= 0 {
				before := text[:wrong]
				c.m.fail(c.at, "JSON.parse(): the text is not JSON (line %d, column %d)", strings.Count(before, "\n")+1, len(before)-strings.LastIndexByte(before, '\n'))
			}
			return v
		}
	case "stringify":
		return stringify
	}
	return nil
}

// jsonFile reads a JSON file that a config imports.
func (r *jsRun) jsonFile(shown string, src []byte) any {
	m := &jsModule{run: r, file: &jsread.File{Name: shown}} // only for the place of an error
	if !utf8.Valid(src) {
		m.unsupported(jsread.At(0), "a file that is not in UTF-8")
	}
	src = bytes.TrimPrefix(src, []byte("\ufeff"))
	v, wrong := m.parseJSON(jsread.At(0), string(src))
	if wrong < 0 {
		return v
	}
	_, err := parseJSONFile(shown, src) // knows what is wrong
	if err == nil {
		err = fmt.Errorf("%s: this is not JSON", shown)
	}
	panic(&posError{msg: err.Error()})
}

// ---- parse ----

type jsonReader struct {
	m    *jsModule
	at   jsread.Stmt
	text string
	i    int
}

// parseJSON reads a text as JSON.parse() does. wrong is the place of a mistake in it,
// or -1.
func (m *jsModule) parseJSON(at jsread.Stmt, text string) (v any, wrong int) {
	r := &jsonReader{m, at, text, 0}
	level := m.run.level
	v, ok := r.value()
	if ok && r.space() == 0 {
		return v, -1
	}
	m.run.level = level
	return nil, min(r.i, len(text))
}

// space skips spaces, and returns the next character, or 0 at the end.
func (r *jsonReader) space() byte {
	for ; r.i < len(r.text); r.i++ {
		switch c := r.text[r.i]; c {
		case ' ', '\t', '\n', '\r':
		case 0:
			return 1 // it is not the end
		default:
			return c
		}
	}
	return 0
}

// skip reads this character if it is the next one.
func (r *jsonReader) skip(c byte) bool {
	if r.i < len(r.text) && r.text[r.i] == c {
		r.i++
		return true
	}
	return false
}

func (r *jsonReader) value() (any, bool) {
	c := r.space()
	switch c {
	case '{', '[':
		r.m.run.enter(r.m, r.at)
		r.i++
		read := r.object
		if c == '[' {
			read = r.list
		}
		v, ok := read()
		r.m.run.level--
		return v, ok
	case '"':
		return r.string()
	}
	for _, w := range [...]struct {
		word  string
		value any
	}{{"true", true}, {"false", false}, {"null", jsread.Null{}}} {
		if strings.HasPrefix(r.text[r.i:], w.word) {
			r.i += len(w.word)
			return w.value, true
		}
	}
	return r.number()
}

func (r *jsonReader) object() (any, bool) {
	o := ownObj()
	r.m.grow(r.at, 0, entrySize)
	if r.space() == '}' {
		r.i++
		return o, true
	}
	for {
		if r.space() != '"' {
			return nil, false
		}
		key, ok := r.string()
		if !ok || r.space() != ':' {
			return nil, false
		}
		r.i++
		v, ok := r.value()
		if !ok {
			return nil, false
		}
		o.Set(key.(string), v)
		r.m.grow(r.at, 0, entrySize)
		switch r.space() {
		case ',':
			r.i++
		case '}':
			r.i++
			return o, true
		default:
			return nil, false
		}
	}
}

func (r *jsonReader) list() (any, bool) {
	l := &jsList{}
	r.m.grow(r.at, 0, entrySize)
	if r.space() == ']' {
		r.i++
		return l, true
	}
	for {
		v, ok := r.value()
		if !ok {
			return nil, false
		}
		l.items = append(l.items, v)
		r.m.grow(r.at, len(l.items), itemSize)
		switch r.space() {
		case ',':
			r.i++
		case ']':
			r.i++
			return l, true
		default:
			return nil, false
		}
	}
}

var jsonEscapes = map[byte]byte{'"': '"', '\\': '\\', '/': '/', 'b': '\b', 'f': '\f', 'n': '\n', 'r': '\r', 't': '\t'}

func (r *jsonReader) string() (any, bool) {
	r.i++
	start := r.i
	var out strings.Builder
	for ; r.i < len(r.text); r.i++ {
		switch c := r.text[r.i]; {
		case c == '"':
			r.i++
			if out.Len() == 0 {
				return r.text[start : r.i-1], true // a part of the text, not a copy
			}
			out.WriteString(r.text[start : r.i-1])
			r.m.grow(r.at, out.Len(), out.Len())
			return out.String(), true
		case c < ' ':
			return nil, false
		case c == '\\':
			out.WriteString(r.text[start:r.i])
			if r.i++; r.i == len(r.text) {
				return nil, false
			}
			if r.text[r.i] == 'u' {
				u, ok := r.escape()
				if !ok {
					return nil, false
				}
				out.WriteRune(u)
			} else if c, ok := jsonEscapes[r.text[r.i]]; ok {
				out.WriteByte(c)
			} else {
				return nil, false
			}
			start = r.i + 1
		}
	}
	return nil, false
}

// escape reads the character that \u stands for, up to its last digit. Some need two.
func (r *jsonReader) escape() (rune, bool) {
	digits := func() (rune, bool) {
		if r.i++; r.i+4 > len(r.text) {
			return 0, false
		}
		n, err := strconv.ParseUint(r.text[r.i:r.i+4], 16, 16)
		r.i += 3
		return rune(n), err == nil
	}
	u, ok := digits()
	if !ok || !utf16.IsSurrogate(u) {
		return u, ok
	}
	if strings.HasPrefix(r.text[r.i+1:], `\u`) {
		r.i += 2
		second, ok := digits()
		if !ok {
			return 0, false
		}
		if u = utf16.DecodeRune(u, second); u != unicode.ReplacementChar {
			return u, true
		}
	}
	r.m.unsupported(r.at, "half of a character")
	return 0, false
}

func (r *jsonReader) number() (any, bool) {
	start := r.i
	digits := func() bool {
		from := r.i
		for r.i < len(r.text) && r.text[r.i]-'0' <= 9 {
			r.i++
		}
		return r.i > from
	}
	r.skip('-')
	if !r.skip('0') && !digits() || r.skip('.') && !digits() {
		return nil, false
	}
	if r.skip('e') || r.skip('E') {
		if !r.skip('-') {
			r.skip('+')
		}
		if !digits() {
			return nil, false
		}
	}
	f, _ := strconv.ParseFloat(r.text[start:r.i], 64) // one that is too large is Infinity
	return f, true
}

// ---- stringify ----

type jsonWriter struct {
	c       *jsCall
	out     strings.Builder
	space   string // for each level
	parents []any  // the objects and lists around a value
	counted int    // how much of out was counted as steps
}

func stringify(c *jsCall) any {
	_, isList := listOf(c.arg(1))
	if isList || isFunction(c.arg(1)) {
		c.m.unsupported(c.at, "JSON.stringify() with a list or a function to choose values")
	}
	w := &jsonWriter{c: c}
	switch space := c.arg(2).(type) {
	case float64:
		if space > 0 {
			w.space = strings.Repeat(" ", int(min(space, 10)))
		}
	case string:
		units := c.m.units(c.at, space)
		w.space = c.m.text(c.at, units[:min(len(units), 10)])
	}
	if !w.value(w.read(c.arg(0), "")) {
		return nil
	}
	return w.out.String()
}

// read lets an object with a function toJSON say what it is.
func (w *jsonWriter) read(v any, key string) any {
	switch v.(type) {
	case jsread.BigInt, *jsHost:
	default:
		if !isObject(v) && !isFunction(v) || isPlain(v) {
			return v
		}
	}
	if f := w.c.m.property(v, "toJSON", w.c.at); isFunction(f) {
		return w.c.m.callWith(w.c.at, f, v, []any{key})
	}
	return v
}

// isPlain reports whether an object has nothing but properties, none of them toJSON.
func isPlain(v any) bool {
	o, ok := v.(*Obj)
	return ok && o.js == nil && !o.Has("toJSON")
}

// value writes a value. It returns false for one that JSON leaves out.
func (w *jsonWriter) value(v any) bool {
	m, at := w.c.m, w.c.at
	switch x := v.(type) {
	case nil, jsSymbol:
		return false
	case jsread.Null:
		w.out.WriteString("null")
		return true
	case bool:
		w.out.WriteString(strconv.FormatBool(x))
		return true
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			w.out.WriteString("null")
		} else {
			w.out.WriteString(jsmath.Format(x))
		}
		return true
	case string:
		w.string(x)
		return true
	case jsread.BigInt:
		m.fail(at, "JSON.stringify() of a BigInt")
	}
	if isFunction(v) {
		return false
	}
	v = behind(v)
	id := identity(v)
	if id != nil && slices.Contains(w.parents, id) {
		m.fail(at, "JSON.stringify() of an object that contains itself")
	}
	m.run.enter(m, at)
	w.parents = append(w.parents, id)
	if items, ok := listOf(v); ok {
		w.list(items)
	} else {
		w.object(v)
	}
	w.parents = w.parents[:len(w.parents)-1]
	m.run.level--
	return true
}

func (w *jsonWriter) list(items []any) {
	w.out.WriteByte('[')
	for i, v := range items {
		if i > 0 {
			w.out.WriteByte(',')
		}
		w.line(0)
		if !w.value(w.read(v, strconv.Itoa(i))) {
			w.out.WriteString("null")
		}
	}
	if len(items) > 0 {
		w.line(1)
	}
	w.out.WriteByte(']')
}

func (w *jsonWriter) object(v any) {
	w.out.WriteByte('{')
	first := true
	_, isObj := v.(*Obj)
	for _, kv := range w.c.m.listed(w.c.at, v) {
		if isObj { // as it is now: a getter or a function toJSON() can have changed it
			kv.v = w.c.m.property(v, kv.k, w.c.at)
		}
		value := w.read(w.c.m.read(w.c.at, v, kv.v), kv.k)
		if value == nil || isFunction(value) || jsTypeof(value) == "symbol" {
			continue
		}
		if !first {
			w.out.WriteByte(',')
		}
		first = false
		w.line(0)
		w.string(kv.k)
		w.out.WriteByte(':')
		if w.space != "" {
			w.out.WriteByte(' ')
		}
		w.value(value)
	}
	if !first {
		w.line(1)
	}
	w.out.WriteByte('}')
}

// line begins a line, less levels to the left, if there are any lines. It also counts
// what was written.
func (w *jsonWriter) line(less int) {
	if w.space != "" {
		w.out.WriteByte('\n')
		for range len(w.parents) - less {
			w.out.WriteString(w.space)
		}
	}
	w.c.m.grow(w.c.at, w.out.Len(), w.out.Len()-w.counted)
	w.counted = w.out.Len()
}

func (w *jsonWriter) string(s string) {
	w.out.WriteByte('"')
	start := 0
	for i := range len(s) {
		c := s[i]
		if c >= ' ' && c != '"' && c != '\\' {
			continue
		}
		w.out.WriteString(s[start:i])
		start = i + 1
		switch j := strings.IndexByte("\b\t\n\f\r\"\\", c); {
		case j >= 0:
			w.out.WriteByte('\\')
			w.out.WriteByte(`btnfr"\`[j])
		default:
			const hex = "0123456789abcdef"
			w.out.WriteString(`\u00`)
			w.out.WriteByte(hex[c>>4])
			w.out.WriteByte(hex[c&15])
		}
	}
	w.out.WriteString(s[start:])
	w.out.WriteByte('"')
}
