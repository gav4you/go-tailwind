package tailwind

// JSON for config files: JSON.parse(), JSON.stringify() and the JSON files that they
// import.

import (
	"bytes"
	"fmt"
	"math"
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
			text := c.str(0)
			v, wrong := c.m.parseJSON(c.at, text)
			if wrong >= 0 {
				before := text[:wrong]
				c.m.fail(c.at, "JSON.parse(): the text is not JSON (line %d, column %d)", strings.Count(before, "\n")+1, len(before)-strings.LastIndexByte(before, '\n'))
			}
			if f := function(c.arg(1)); isFunction(f) {
				c.m.twoArguments(c.at, f)
				return c.m.revive(c.at, f, ownObj("", v), "")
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

// A jsonReader reads JSON for a config, or for ParseJSON if it has no module.
type jsonReader struct {
	m    *jsModule
	at   jsread.Stmt
	text string
	i    int
	open int // how many objects and lists it is in, without a module
}

// parseJSON reads a text as JSON.parse() does. wrong is the place of a mistake in it,
// or -1.
func (m *jsModule) parseJSON(at jsread.Stmt, text string) (v any, wrong int) {
	m.looks(len(text))
	r := &jsonReader{m: m, at: at, text: text}
	level := m.run.level
	v, ok := r.value()
	if ok && r.space() == 0 {
		return v, -1
	}
	m.run.level = level
	return nil, min(r.i, len(text))
}

// enter counts an object or a list that begins, and leave one that ends.
func (r *jsonReader) enter() (ok bool) {
	if r.m == nil {
		r.open++
		return r.open <= 10_000 // like encoding/json
	}
	r.m.run.enter(r.m, r.at)
	return true
}

func (r *jsonReader) leave() {
	if r.m == nil {
		r.open--
	} else {
		r.m.run.level--
	}
}

// grow counts what a config takes in memory.
func (r *jsonReader) grow(n, bytes int) {
	if r.m != nil {
		r.m.grow(r.at, n, bytes)
	}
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
		if !r.enter() {
			return nil, false
		}
		r.i++
		read := r.object
		if c == '[' {
			read = r.list
		}
		v, ok := read()
		r.leave()
		return v, ok
	case '"':
		return r.string()
	}
	null := any(jsread.Null{})
	if r.m == nil {
		null = nil
	}
	for _, w := range [...]struct {
		word  string
		value any
	}{{"true", true}, {"false", false}, {"null", null}} {
		if strings.HasPrefix(r.text[r.i:], w.word) {
			r.i += len(w.word)
			return w.value, true
		}
	}
	return r.number()
}

func (r *jsonReader) object() (any, bool) {
	o := NewObj()
	o.own = r.m != nil
	r.grow(0, entrySize)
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
		o.set(key.(string), v)
		r.grow(0, entrySize)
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
	var items []any
	made := func() any {
		if r.m != nil {
			return &jsList{items: items}
		} else if items == nil {
			return makeList(0)
		}
		return items
	}
	r.grow(0, entrySize)
	if r.space() == ']' {
		r.i++
		return made(), true
	}
	for {
		v, ok := r.value()
		if !ok {
			return nil, false
		}
		items = append(items, v)
		r.grow(len(items), itemSize)
		switch r.space() {
		case ',':
			r.i++
		case ']':
			r.i++
			return made(), true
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
			r.grow(out.Len(), out.Len())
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
	if r.m != nil {
		r.m.unsupported(r.at, "half of a character")
	}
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
	f, err := strconv.ParseFloat(r.text[start:r.i], 64)
	return f, err == nil || r.m != nil // one that is too large is Infinity in a config
}

// twoArguments stops for a function that would see a third argument, which JSON.parse() has
// for it in new versions of Node.
func (m *jsModule) twoArguments(at jsread.Stmt, fn any) {
	switch f := fn.(type) {
	case *jsFunc:
		if len(f.fn.Params) < 3 && f.fn.Rest == nil && !strings.Contains(f.m.file.Text(f.fn), "arguments") {
			return
		}
	case *jsNative:
		if n, ok := f.length(); ok && n < 3 && f.method == nil {
			return
		}
	}
	m.unsupported(at, "JSON.parse() with this function")
}

// revive replaces holder[key] and all in it by what a function makes of it.
func (m *jsModule) revive(at jsread.Node, f, holder any, key string) any {
	m.run.enter(m, at)
	m.run.count(m, at)
	v := m.property(holder, key, at)
	each := func(key string) {
		if made := m.revive(at, f, v, key); made == nil {
			m.remove(at, v, key)
		} else {
			m.setProperty(at, v, key, made, false)
		}
	}
	if items, ok := listOf(v); ok {
		for i := range items {
			each(strconv.Itoa(i))
		}
	} else if isObject(v) {
		for _, kv := range m.listed(at, v) {
			each(kv.k)
		}
	} else if isAnyObject(v) {
		m.unsupported(at, "JSON.parse() with this function")
	}
	m.run.level--
	return m.callWith(at, f, holder, []any{key, v})
}

// ---- stringify ----

type jsonWriter struct {
	c       *jsCall
	replace any      // the function that replaces values, or nil
	names   []string // of the properties to write; nil: all
	out     strings.Builder
	space   string       // for each level
	parents map[any]bool // the objects and lists around a value
	depth   int          // how many
	counted int          // how much of out was counted as steps
}

func stringify(c *jsCall) any {
	w := &jsonWriter{c: c, parents: map[any]bool{}}
	if list, ok := listOf(c.arg(1)); ok {
		w.names = []string{}
		c.m.grow(c.at, len(list), entrySize*len(list))
		seen := map[string]bool{}
		for _, v := range list {
			switch v.(type) {
			case string, float64:
				if name := c.m.str(c.at, v); !seen[name] {
					seen[name] = true
					w.names = append(w.names, name)
				}
			}
		}
	} else if isFunction(c.arg(1)) {
		w.replace = c.arg(1)
	} else if _, ok := c.arg(1).(*jsProxy); ok {
		c.m.unsupported(c.at, "JSON.stringify() with a Proxy to choose values")
	}
	switch space := c.arg(2).(type) {
	case float64:
		if space > 0 {
			w.space = strings.Repeat(" ", int(min(space, 10)))
		}
	case string:
		units := c.m.units(c.at, space)
		w.space = c.m.cut(c.at, units, 0, min(units.len(), 10)).(string)
	}
	if !w.value(w.read(ownObj("", c.arg(0)), c.arg(0), "")) {
		return nil
	}
	w.grew()
	return w.out.String()
}

// read is what gets written for the value v, which holder has as key: an object with a function
// toJSON says that itself.
func (w *jsonWriter) read(holder, v any, key string) any {
	m, at := w.c.m, w.c.at
	h, isHost := v.(*jsHost)
	asks := isAnyObject(v) && !isPlain(v) && !(isHost && h.name != bufferName && h.tag() != "")
	if _, ok := v.(jsread.BigInt); ok || asks {
		if f := m.property(v, "toJSON", at); isFunction(f) {
			v = m.callWith(at, f, v, []any{key})
		}
	}
	if w.replace != nil {
		v = m.callWith(at, w.replace, holder, []any{key, v})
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
	if value, ok := inBox(v); ok && jsTypeof(value) != "symbol" {
		return w.value(value)
	}
	switch v { // the prototypes of these classes are of the class too
	case stringPrototype:
		return w.value("")
	case prototypes["Number"]:
		return w.value(0.0)
	case prototypes["Boolean"]:
		return w.value(false)
	}
	id := identity(v)
	p, isProxy := v.(*jsProxy)
	if isProxy {
		id = p
	}
	if id != nil {
		if w.parents[id] {
			m.fail(at, "JSON.stringify() of an object that contains itself")
		}
		w.parents[id] = true
		defer delete(w.parents, id)
	}
	m.run.enter(m, at)
	w.depth++
	if _, ok := listOf(m.targetOf(at, v)); ok {
		w.list(v)
	} else {
		w.object(v)
	}
	w.depth--
	m.run.level--
	return true
}

func (w *jsonWriter) list(v any) {
	w.out.WriteByte('[')
	n := int(w.c.m.num(w.c.at, w.c.m.property(v, "length", w.c.at)))
	for i := range n {
		if i > 0 {
			w.out.WriteByte(',')
		}
		w.line(0)
		key := strconv.Itoa(i)
		var item any
		if items, _ := listOf(v); i < len(items) { // as it is now: a function can have changed it
			item = items[i]
		} else {
			item = w.c.m.property(v, key, w.c.at)
		}
		if !w.value(w.read(v, item, key)) {
			w.out.WriteString("null")
		}
	}
	if n > 0 {
		w.line(1)
	}
	w.out.WriteByte(']')
}

func (w *jsonWriter) object(v any) {
	w.out.WriteByte('{')
	first := true
	_, isObj := v.(*Obj)
	var kvs []keyVal
	if w.names == nil {
		kvs = w.c.m.listed(w.c.at, v)
	}
	for _, name := range w.names {
		w.c.m.run.count(w.c.m, w.c.at)
		kvs = append(kvs, keyVal{k: name})
	}
	for _, kv := range kvs {
		if isObj || w.names != nil { // as it is now: a getter or a function can have changed it
			kv.v = w.c.m.property(v, kv.k, w.c.at)
		}
		value := w.read(v, w.c.m.read(w.c.at, v, kv.v), kv.k)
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

// line begins a line, less levels to the left, if there are any lines.
func (w *jsonWriter) line(less int) {
	if w.space != "" {
		w.out.WriteByte('\n')
		for range w.depth - less {
			w.out.WriteString(w.space)
		}
	}
	w.grew()
}

// grew counts what was written since the last time.
func (w *jsonWriter) grew() {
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
