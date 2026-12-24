package tailwind

// JavaScript's library as far as configs use it on plain values (see
// jseval.go): lists, texts, numbers and regular expressions with their methods,
// Object, Array, Math, Set, Map and the like. Everything here gives what Node
// gives. Where that is not certain, it is an UnsupportedError.

import (
	"cmp"
	"math"
	"math/big"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/jsread"
)

type (
	// jsList is a list that a config file made. A list of Tailwind's own is a
	// []any: a config can read it, but not change it, because others have it too.
	jsList struct {
		items  []any
		frozen bool // by Object.freeze()
		// holes says that items were left out, as in [, 1] or Array(3). They read
		// as undefined, but some methods pass over them.
		holes bool
		// props are properties besides the items: a match has index and groups.
		props *Obj
	}
	// jsIter gives one value after the other, once: list.entries().
	jsIter struct{ next func() (v any, ok bool) }

	// jsMap is a Map, or a Set, whose values are the keys. Both keep the order in
	// which keys were added. A key that was deleted leaves a gap in entries.
	jsMap struct {
		set     bool
		entries []*jsEntry
		at      map[any]int // where a key is in entries
	}
	jsEntry struct {
		key, value any
		deleted    bool
	}

	// jsMethods finds a function by its name, nil for one that is not here.
	jsMethods func(name string) func(c *jsCall) any
)

const (
	maxJSLength = 1 << 22 // of a list or a text
	itemSize    = 16      // bytes that a list has for each item
	entrySize   = 128     // about what an object, a Set or a Map has
)

// grow is called for each text or list that gets longer or is made: n is its
// length, for which so many bytes were copied. A loop reaches any length, so
// there is a limit, and what is copied counts as steps too.
func (m *jsModule) grow(at jsread.Stmt, n, bytes int) {
	if n > maxJSLength {
		m.unsupported(at, "a text or list of that length")
	}
	m.run.steps += bytes / 64
	m.run.count(m, at)
}

// listOf returns the items of a list.
func listOf(v any) (items []any, ok bool) {
	switch l := v.(type) {
	case *jsList:
		return l.items, true
	case []any:
		return l, true
	}
	return nil, false
}

// ---- what a function is called with ----

// integer is an argument as JavaScript takes it for a position or a length, or
// def without one.
func (c *jsCall) integer(i int, def float64) float64 {
	v := c.arg(i)
	if v == nil {
		return def
	}
	f := c.m.num(c.at, v)
	if f != f {
		return 0
	}
	return math.Trunc(f)
}

// position is an argument that is a position in n items, from the end if it is
// negative.
func (c *jsCall) position(i, n int, def float64) int {
	p := c.integer(i, def)
	if p < 0 {
		p = max(0, p+float64(n))
	}
	return int(min(p, float64(n)))
}

func (c *jsCall) str(i int) string { return c.m.str(c.at, c.arg(i)) }

// needsFunction stops unless the first argument is a function, which call calls.
func (c *jsCall) needsFunction() {
	if !isFunction(c.arg(0)) {
		c.m.fail(c.at, "%s() needs a function", c.name)
	}
}

func (c *jsCall) call(args ...any) any { return c.m.call(c.at, c.arg(0), args) }

// ---- lists ----

// items are those of the list that a method belongs to, as it is now.
func (c *jsCall) items() []any {
	l, _ := listOf(c.this)
	return l
}

// dense is items for a method that would pass over what was left out.
func (c *jsCall) dense() []any {
	if l, ok := c.this.(*jsList); ok && l.holes {
		c.m.unsupported(c.at, "."+c.name+" of a list with items left out")
	}
	return c.items()
}

// own is the list for a method that changes it.
func (c *jsCall) own() *jsList {
	l, ok := c.this.(*jsList)
	if !ok {
		c.m.unsupported(c.at, "."+c.name+" on a list that the config did not make")
	}
	c.m.changes(c.at, l, "")
	return l
}

// visit calls the function that a method got with each item, its index and the
// list, from the end for findLast and reduceRight. f gets what that returns, and
// stops with false.
func (c *jsCall) visit(f func(i int, item, result any) bool) {
	c.needsFunction()
	n := len(c.dense())
	for k := range n {
		i := k
		if strings.HasPrefix(c.name, "findLast") {
			i = n - 1 - k
		}
		var item any
		if l := c.items(); i < len(l) {
			item = l[i]
		} else if !strings.HasPrefix(c.name, "find") {
			continue // the function took it away; find() sees undefined
		}
		if !f(i, item, c.call(item, float64(i), c.this)) {
			return
		}
	}
}

func listMethod(name string) func(c *jsCall) any {
	switch name {
	case "at":
		return func(c *jsCall) any {
			l, i := c.items(), c.integer(0, 0)
			if i < 0 {
				i += float64(len(l))
			}
			if i < 0 || i >= float64(len(l)) {
				return nil
			}
			return l[int(i)]
		}
	case "concat":
		return func(c *jsCall) any {
			out := &jsList{}
			for _, v := range append([]any{c.this}, c.args...) {
				if items, ok := listOf(v); ok {
					l, own := v.(*jsList)
					out.items, out.holes = append(out.items, items...), out.holes || own && l.holes
				} else {
					out.items = append(out.items, v)
				}
			}
			return out
		}
	case "entries", "keys", "values":
		return func(c *jsCall) any {
			i := -1
			return &jsIter{func() (any, bool) {
				if i++; i >= len(c.items()) {
					i = math.MaxInt32
					return nil, false
				}
				switch name {
				case "entries":
					return &jsList{items: []any{float64(i), c.items()[i]}}, true
				case "keys":
					return float64(i), true
				}
				return c.items()[i], true
			}}
		}
	case "every", "some":
		return func(c *jsCall) any {
			every := name == "every"
			result := every
			c.visit(func(_ int, _, r any) bool {
				if truthy(r) != every {
					result = !every
				}
				return result == every
			})
			return result
		}
	case "fill":
		return func(c *jsCall) any {
			l := c.own()
			n := len(l.items)
			from, to := c.position(1, n, 0), c.position(2, n, float64(n))
			for i := from; i < to; i++ {
				l.items[i] = c.arg(0)
			}
			l.holes = l.holes && (from > 0 || to < n)
			return l
		}
	case "filter":
		return func(c *jsCall) any {
			out := &jsList{}
			c.visit(func(_ int, item, r any) bool {
				if truthy(r) {
					out.items = append(out.items, item)
				}
				return true
			})
			return out
		}
	case "find", "findLast", "findIndex", "findLastIndex":
		return func(c *jsCall) any {
			var found any
			index := -1.0
			c.visit(func(i int, item, r any) bool {
				if truthy(r) {
					found, index = item, float64(i)
				}
				return index < 0
			})
			if strings.HasSuffix(name, "Index") {
				return index
			}
			return found
		}
	case "flat":
		return func(c *jsCall) any {
			c.dense()
			return &jsList{items: c.flatten(nil, c.this, c.integer(0, 1), 0)}
		}
	case "flatMap":
		return func(c *jsCall) any {
			out := []any{}
			c.visit(func(_ int, _, r any) bool {
				out = c.flatten(out, &jsList{items: []any{r}}, 1, 0)
				return true
			})
			return &jsList{items: out}
		}
	case "forEach":
		return func(c *jsCall) any {
			c.visit(func(int, any, any) bool { return true })
			return nil
		}
	case "includes":
		return func(c *jsCall) any {
			l := c.items()
			return slices.ContainsFunc(l[c.position(1, len(l), 0):], func(v any) bool { return sameKey(v, c.arg(0)) })
		}
	case "indexOf":
		return func(c *jsCall) any {
			l := c.dense()
			for i := c.position(1, len(l), 0); i < len(l); i++ {
				if sameValue(l[i], c.arg(0)) {
					return float64(i)
				}
			}
			return -1.0
		}
	case "join":
		return func(c *jsCall) any {
			sep := ","
			if c.arg(0) != nil {
				sep = c.str(0)
			}
			return c.m.join(c.at, c.items(), sep)
		}
	case "lastIndexOf":
		return func(c *jsCall) any {
			l := c.dense()
			from := float64(len(l) - 1)
			if len(c.args) > 1 {
				if from = c.integer(1, 0); from < 0 {
					from += float64(len(l))
				}
			}
			for i := int(min(from, float64(len(l)-1))); i >= 0; i-- {
				if sameValue(l[i], c.arg(0)) {
					return float64(i)
				}
			}
			return -1.0
		}
	case "map":
		return func(c *jsCall) any {
			out := &jsList{items: make([]any, len(c.items()))}
			visited := 0
			c.visit(func(i int, _, r any) bool {
				out.items[i] = r
				visited++
				return true
			})
			out.holes = visited < len(out.items)
			return out
		}
	case "pop", "shift":
		return func(c *jsCall) any {
			l := c.own()
			n := len(l.items)
			if n == 0 {
				return nil
			}
			i := 0
			if name == "pop" {
				i = n - 1
			}
			v := l.items[i]
			l.items = slices.Delete(l.items, i, i+1)
			c.m.grow(c.at, n, n-1-i)
			return v
		}
	case "push", "unshift":
		return func(c *jsCall) any {
			l := c.own()
			at := 0
			if name == "push" {
				at = len(l.items)
			}
			moved := len(l.items) - at
			l.items = slices.Insert(l.items, at, c.args...)
			c.m.grow(c.at, len(l.items), itemSize*len(c.args)+moved)
			return float64(len(l.items))
		}
	case "reduce", "reduceRight":
		return func(c *jsCall) any {
			c.needsFunction()
			n := len(c.dense())
			index := func(k int) int {
				if name == "reduceRight" {
					return n - 1 - k
				}
				return k
			}
			k, result := 0, c.arg(1)
			if len(c.args) < 2 {
				if n == 0 {
					c.m.fail(c.at, "%s() of an empty list needs a value to start with", name)
				}
				k, result = 1, c.items()[index(0)]
			}
			for ; k < n; k++ {
				if i := index(k); i < len(c.items()) {
					result = c.call(result, c.items()[i], float64(i), c.this)
				}
			}
			return result
		}
	case "reverse", "toReversed":
		return func(c *jsCall) any {
			l := &jsList{items: slices.Clone(c.dense())}
			if name == "reverse" {
				l = c.own()
			}
			slices.Reverse(l.items)
			return l
		}
	case "slice":
		return func(c *jsCall) any {
			l := c.items()
			from, to := c.position(0, len(l), 0), c.position(1, len(l), float64(len(l)))
			own, ok := c.this.(*jsList)
			return &jsList{items: slices.Clone(l[min(from, to):to]), holes: ok && own.holes}
		}
	case "sort", "toSorted":
		return func(c *jsCall) any {
			sorted := c.sorted()
			if name == "toSorted" {
				return &jsList{items: sorted}
			}
			l := c.own()
			l.items = sorted
			return l
		}
	case "splice", "toSpliced":
		return func(c *jsCall) any {
			var l *jsList
			if name == "splice" {
				l = c.own()
			} else {
				l = &jsList{items: slices.Clone(c.items())}
			}
			n := len(l.items)
			from, count := c.position(0, n, 0), 0.0
			switch len(c.args) {
			case 0:
			case 1:
				count = float64(n - from)
			default:
				count = min(max(0, c.integer(1, 0)), float64(n-from))
			}
			to := from + int(count)
			removed := &jsList{items: slices.Clone(l.items[from:to]), holes: l.holes}
			var more []any
			if len(c.args) > 2 {
				more = c.args[2:]
			}
			l.items = slices.Replace(l.items, from, to, more...)
			c.m.grow(c.at, len(l.items), itemSize*len(more)+n-from)
			if name == "splice" {
				return removed
			}
			return l
		}
	case "toString":
		return func(c *jsCall) any { return c.m.str(c.at, c.this) }
	case "with":
		return func(c *jsCall) any {
			l, i := slices.Clone(c.items()), c.integer(0, 0)
			if i < 0 {
				i += float64(len(l))
			}
			if i < 0 || i >= float64(len(l)) {
				c.m.fail(c.at, "with() needs the index of an item")
			}
			l[int(i)] = c.arg(1)
			return &jsList{items: l}
		}
	}
	return nil
}

// join writes the items of a list with a text between them.
func (m *jsModule) join(at jsread.Stmt, items []any, sep string) string {
	if m.run.depth++; m.run.depth > maxCallDepth {
		m.unsupported(at, "the text of a list that contains itself")
	}
	defer func() { m.run.depth-- }()
	parts, n := make([]string, len(items)), 0
	for i, v := range items {
		if !isNullish(v) {
			parts[i] = m.str(at, v)
		}
		n += len(parts[i]) + len(sep)
	}
	m.grow(at, n, n)
	return strings.Join(parts, sep)
}

// flatten appends the items of a list to out, and for the lists in it theirs,
// so many levels down.
func (c *jsCall) flatten(out []any, list any, levels float64, depth int) []any {
	if l, ok := list.(*jsList); ok && l.holes || depth > maxConfigDepth {
		c.m.unsupported(c.at, "."+c.name+" of such a list")
	}
	items, _ := listOf(list)
	for _, v := range items {
		if _, ok := listOf(v); ok && levels > 0 {
			out = c.flatten(out, v, levels-1, depth+1)
		} else {
			out = append(out, v)
		}
	}
	c.m.grow(c.at, len(out), itemSize*len(items))
	return out
}

// sorted returns the items of a list in order. Without a function that is the
// order of their texts. undefined is always last.
func (c *jsCall) sorted() []any {
	var values []any
	all := c.dense()
	for _, v := range all {
		if v != nil {
			values = append(values, v)
		}
	}
	missing := make([]any, len(all)-len(values))
	if c.arg(0) == nil {
		texts := make([]keyVal, len(values))
		for i, v := range values {
			texts[i] = keyVal{c.m.str(c.at, v), v}
		}
		slices.SortStableFunc(texts, func(a, b keyVal) int { return compareText(a.k, b.k) })
		for i, kv := range texts {
			values[i] = kv.v
		}
		return append(values, missing...)
	}
	c.needsFunction()
	compare := func(a, b any) float64 { return c.m.num(c.at, c.call(a, b)) }
	if len(values) < 64 {
		insertionSort(values, func(a, b any) bool { return compare(a, b) < 0 })
		return append(values, missing...)
	}
	// Every way of sorting ends the same if the function is a real order. What
	// Node makes of a long list with another one is not worth the code.
	slices.SortStableFunc(values, func(a, b any) int { return cmp.Compare(compare(a, b), 0) })
	for i := 1; i < len(values); i++ {
		if order := compare(values[i-1], values[i]); !(order <= 0) || compare(values[i], values[i-1]) != -order {
			c.m.unsupported(c.at, "sorting so many items with a function that is no order")
		}
	}
	return append(values, missing...)
}

// insertionSort sorts a list as Node does if it has less than 64 items. So what
// comes out is the same also with a function that is no order, such as
// (a, b) => a > b.
func insertionSort(list []any, before func(a, b any) bool) {
	if len(list) < 2 {
		return
	}
	// The items that are in order at the start stay, or are all in reverse order.
	n, reversed := 2, before(list[1], list[0])
	for n < len(list) && before(list[n], list[n-1]) == reversed {
		n++
	}
	if reversed {
		slices.Reverse(list[:n])
	}
	for ; n < len(list); n++ {
		item, low, high := list[n], 0, n
		for low < high {
			if middle := (low + high) / 2; before(item, list[middle]) {
				high = middle
			} else {
				low = middle + 1
			}
		}
		copy(list[low+1:], list[low:n])
		list[low] = item
	}
}

// compareText is the order that < has for texts.
func compareText(a, b string) int {
	switch {
	case a == b:
		return 0
	case utf16Less(a, b):
		return -1
	}
	return 1
}

// arrayMethod finds what Array has.
func arrayMethod(name string) func(c *jsCall) any {
	switch name {
	case "from":
		return func(c *jsCall) any {
			out := &jsList{}
			switch x := c.arg(0).(type) {
			case nil, jsread.Null:
				c.m.fail(c.at, "Array.from() needs a list")
			case float64, bool:
			case *Obj:
				if n, ok := x.Get("length"); ok {
					n := max(0, (&jsCall{m: c.m, at: c.at, args: []any{n}}).integer(0, 0))
					c.m.newItems(c.at, n)
					out.items = make([]any, int(n))
					for i := range out.items {
						out.items[i] = x.lookup(strconv.Itoa(i))
					}
				}
			default:
				out.items = slices.Clone(c.m.iterate(c.at, x))
			}
			if f := c.arg(1); f != nil {
				if !isFunction(f) {
					c.m.fail(c.at, "Array.from() needs a function as its second argument")
				}
				for i, v := range out.items {
					out.items[i] = c.m.call(c.at, f, []any{v, float64(i)})
				}
			}
			return out
		}
	case "isArray":
		return func(c *jsCall) any { _, ok := listOf(c.arg(0)); return ok }
	case "of":
		return func(c *jsCall) any { return &jsList{items: slices.Clone(c.args)} }
	}
	return nil
}

// newArray is Array(3) or Array(1, 2).
func newArray(c *jsCall) any {
	n, ok := c.arg(0).(float64)
	if len(c.args) != 1 || !ok {
		return &jsList{items: slices.Clone(c.args)}
	}
	if n < 0 || n != math.Trunc(n) || n > math.MaxUint32 {
		c.m.fail(c.at, "Array() needs a length")
	}
	c.m.newItems(c.at, n)
	return &jsList{items: make([]any, int(n)), holes: n > 0}
}

// newItems is grow for a new list of n items.
func (m *jsModule) newItems(at jsread.Stmt, n float64) {
	length := int(min(n, maxJSLength+1))
	m.grow(at, length, itemSize*length)
}

// ---- objects ----

// properties lists what a value has: what { ...v } copies.
func (m *jsModule) properties(at jsread.Stmt, v any) []keyVal {
	switch x := v.(type) {
	case *Obj:
		m.grow(at, x.Len(), entrySize*x.Len())
		return forIn(x)
	case string:
		units := m.units(at, x)
		m.grow(at, len(units), entrySize*len(units))
		for i := range units {
			m.text(at, units[i:i+1])
		}
		return forIn(x)
	case *jsList, []any:
		if l, ok := x.(*jsList); ok && (l.holes || l.props != nil) {
			m.unsupported(at, "listing what such a list has")
		}
		items, _ := listOf(x)
		m.grow(at, len(items), entrySize*len(items))
		return forIn(x)
	case nil, jsread.Null, float64, bool, *jsFunc, ConfigFunc, ColorFunc, *RegExp, *jsMap, *jsIter:
		return nil
	case *jsNative:
		if x.props.Len() == 0 && !x.partly {
			return nil
		}
	case *jsExports:
		x.whole()
	}
	m.unsupported(at, "listing what "+describeNode(at)+" has")
	return nil
}

// changes stops before a property of v is changed, unless the config made v and
// did not freeze it.
func (m *jsModule) changes(at jsread.Stmt, v any, name string) {
	switch x := v.(type) {
	case *Obj:
		if d := loadDefaults(); x == m.run.colors && d.colors.Has(name) && !d.colorAliases.Has(name) {
			m.unsupported(at, "changing a color that Tailwind's own theme uses")
		}
		if x.own {
			return
		}
	case *jsList:
		if !x.frozen {
			return
		}
	}
	m.unsupported(at, "changing this object (it is Tailwind's own, or frozen)")
}

// ownObj makes an object that a config can change.
func ownObj(kv ...any) *Obj {
	o := NewObj(kv...)
	o.own = true
	return o
}

// ownCopy is a copy of v that a config can change.
func ownCopy(v any) any {
	switch x := v.(type) {
	case []any:
		l := &jsList{items: make([]any, len(x))}
		for i, e := range x {
			l.items[i] = ownCopy(e)
		}
		return l
	case *Obj:
		o := x.Clone()
		o.own = true
		for k, e := range o.M {
			o.M[k] = ownCopy(e)
		}
		return o
	}
	return v
}

func objectMethod(name string) func(c *jsCall) any {
	switch name {
	case "assign":
		return func(c *jsCall) any {
			target, ok := c.arg(0).(*Obj)
			if !ok {
				c.m.unsupported(c.at, "this Object.assign()")
			}
			for _, src := range c.args[1:] {
				for _, kv := range c.m.properties(c.at, src) {
					c.m.changes(c.at, target, kv.k)
					target.Set(kv.k, kv.v)
				}
			}
			return target
		}
	case "entries", "keys", "values":
		return func(c *jsCall) any {
			if isNullish(c.arg(0)) {
				c.m.fail(c.at, "Object.%s() needs an object, not %s", name, jsToString(c.arg(0)))
			}
			kvs := c.m.properties(c.at, c.arg(0))
			out := &jsList{items: make([]any, len(kvs))}
			for i, kv := range kvs {
				switch name {
				case "entries":
					out.items[i] = &jsList{items: []any{kv.k, kv.v}}
				case "keys":
					out.items[i] = kv.k
				default:
					out.items[i] = kv.v
				}
			}
			return out
		}
	case "freeze":
		return func(c *jsCall) any {
			switch v := c.arg(0).(type) {
			case *Obj:
				v.own = false
			case *jsList:
				v.frozen = true
			case []any, *jsFunc:
				c.m.unsupported(c.at, "this Object.freeze()")
			}
			return c.arg(0)
		}
	case "fromEntries":
		return func(c *jsCall) any {
			out := ownObj()
			for _, e := range c.m.iterate(c.at, c.arg(0)) {
				if !isObject(e) {
					c.m.fail(c.at, "Object.fromEntries() needs pairs of a key and a value")
				}
				out.Set(c.m.propertyKey(c.at, c.m.property(e, "0", c.at)), c.m.property(e, "1", c.at))
				c.m.grow(c.at, out.Len(), entrySize)
			}
			return out
		}
	case "hasOwn":
		return func(c *jsCall) any {
			if isNullish(c.arg(0)) {
				c.m.fail(c.at, "Object.hasOwn() needs an object, not %s", jsToString(c.arg(0)))
			}
			return c.m.has(c.at, c.arg(0), c.str(1))
		}
	}
	return nil
}

// has reports whether a value has a property of its own.
func (m *jsModule) has(at jsread.Stmt, v any, name string) bool {
	switch x := v.(type) {
	case *Obj:
		return x.Has(name)
	case *jsList, []any, string:
		if name == "length" {
			return true
		}
	}
	return slices.ContainsFunc(m.properties(at, v), func(kv keyVal) bool { return kv.k == name })
}

// anyMethod finds what every value has.
func anyMethod(name string) func(c *jsCall) any {
	switch name {
	case "hasOwnProperty":
		return func(c *jsCall) any { return c.m.has(c.at, c.this, c.str(0)) }
	case "toString":
		return func(c *jsCall) any { return c.m.str(c.at, c.this) }
	}
	return nil
}

// ---- Set and Map ----

// newMap is new Set(list) or new Map(pairs).
func newMap(c *jsCall) any {
	s := &jsMap{set: c.name == "Set", at: map[any]int{}}
	if isNullish(c.arg(0)) {
		return s
	}
	for _, v := range c.m.iterate(c.at, c.arg(0)) {
		if s.set {
			s.put(c, v, v)
			continue
		}
		if !isObject(v) {
			c.m.fail(c.at, "new Map() needs pairs of a key and a value")
		}
		s.put(c, c.m.property(v, "0", c.at), c.m.property(v, "1", c.at))
	}
	return s
}

// key is what a Go map can have as the key for v.
func (s *jsMap) key(c *jsCall, v any) any {
	switch x := v.(type) {
	case float64:
		if x != x {
			return "NaN" // a text has its own type
		}
	case string:
		return jsread.PluginName(x)
	case []any:
		if len(x) == 0 {
			c.m.unsupported(c.at, "a list that the config did not make in a Set or Map")
		}
		return &x[0]
	case ConfigFunc, ColorFunc:
		c.m.unsupported(c.at, "a function that the config did not make in a Set or Map")
	}
	return v
}

func (s *jsMap) get(c *jsCall, key any) *jsEntry {
	if i, ok := s.at[s.key(c, key)]; ok {
		return s.entries[i]
	}
	return nil
}

func (s *jsMap) put(c *jsCall, key, value any) {
	if e := s.get(c, key); e != nil {
		if !s.set {
			e.value = value
		}
		return
	}
	if key == 0.0 {
		key = 0.0 // not -0
	}
	if s.set {
		value = key
	}
	s.at[s.key(c, key)] = len(s.entries)
	s.entries = append(s.entries, &jsEntry{key: key, value: value})
	c.m.grow(c.at, len(s.entries), entrySize)
}

// iter goes over the entries, also those that are added meanwhile.
func (s *jsMap) iter(what string) *jsIter {
	i := -1
	return &jsIter{func() (any, bool) {
		for i++; i < len(s.entries); i++ {
			switch e := s.entries[i]; {
			case e.deleted:
			case what == "entries":
				return &jsList{items: []any{e.key, e.value}}, true
			case what == "keys":
				return e.key, true
			default:
				return e.value, true
			}
		}
		i = math.MaxInt32
		return nil, false
	}}
}

func (s *jsMap) method(name string) func(c *jsCall) any {
	switch name {
	case "add":
		if s.set {
			return func(c *jsCall) any { s.put(c, c.arg(0), c.arg(0)); return s }
		}
	case "clear":
		return func(c *jsCall) any {
			for _, e := range s.entries {
				e.deleted = true
			}
			clear(s.at)
			return nil
		}
	case "delete":
		return func(c *jsCall) any {
			e := s.get(c, c.arg(0))
			if e == nil {
				return false
			}
			e.deleted = true
			delete(s.at, s.key(c, e.key))
			return true
		}
	case "entries", "keys", "values":
		return func(c *jsCall) any { return s.iter(name) }
	case "forEach":
		return func(c *jsCall) any {
			c.needsFunction()
			for next := s.iter("entries").next; ; {
				e, ok := next()
				if !ok {
					return nil
				}
				kv := e.(*jsList).items
				c.call(kv[1], kv[0], s)
			}
		}
	case "get":
		if !s.set {
			return func(c *jsCall) any {
				if e := s.get(c, c.arg(0)); e != nil {
					return e.value
				}
				return nil
			}
		}
	case "has":
		return func(c *jsCall) any { return s.get(c, c.arg(0)) != nil }
	case "set":
		if !s.set {
			return func(c *jsCall) any { s.put(c, c.arg(0), c.arg(1)); return s }
		}
	}
	return nil
}

// ---- texts ----

// text makes a text of UTF-16 units, which JavaScript counts and cuts by. A
// text in Go can't have half of a character.
func (m *jsModule) text(at jsread.Stmt, u []uint16) string {
	for i := 0; i < len(u); i++ {
		if !utf16.IsSurrogate(rune(u[i])) {
			continue
		}
		if i+1 == len(u) || utf16.DecodeRune(rune(u[i]), rune(u[i+1])) == unicode.ReplacementChar {
			m.unsupported(at, "half of a character")
		}
		i++
	}
	m.grow(at, len(u), len(u))
	return utf16Decode(u)
}

// units is the opposite of text.
func (m *jsModule) units(at jsread.Stmt, s string) []uint16 {
	m.grow(at, len(s), 2*len(s))
	return utf16Encode(s)
}

func indexUnits(s, sub []uint16, from int) int {
	for i := from; i+len(sub) <= len(s); i++ {
		if slices.Equal(s[i:i+len(sub)], sub) {
			return i
		}
	}
	return -1
}

func stringMethod(name string) func(c *jsCall) any {
	units := func(c *jsCall) []uint16 { return c.m.units(c.at, c.this.(string)) }
	switch name {
	case "at", "charAt", "charCodeAt", "codePointAt":
		return func(c *jsCall) any {
			s, i := units(c), c.integer(0, 0)
			if name == "at" && i < 0 {
				i += float64(len(s))
			}
			if i < 0 || i >= float64(len(s)) {
				return map[string]any{"at": nil, "charAt": "", "charCodeAt": math.NaN(), "codePointAt": nil}[name]
			}
			u := s[int(i):]
			switch name {
			case "charCodeAt":
				return float64(u[0])
			case "codePointAt":
				if len(u) > 1 {
					if r := utf16.DecodeRune(rune(u[0]), rune(u[1])); r != unicode.ReplacementChar {
						return float64(r)
					}
				}
				return float64(u[0])
			}
			return c.m.text(c.at, u[:1])
		}
	case "concat":
		return func(c *jsCall) any {
			s := c.this.(string)
			for i := range c.args {
				s += c.str(i)
				c.m.grow(c.at, len(s), len(s))
			}
			return s
		}
	case "endsWith", "includes", "indexOf", "lastIndexOf", "startsWith":
		return func(c *jsCall) any {
			if _, ok := c.arg(0).(*RegExp); ok && !strings.HasSuffix(name, "ndexOf") {
				c.m.fail(c.at, "%s() needs a text, not a regular expression", name)
			}
			s, sub := units(c), utf16Encode(c.str(0))
			at := func(def float64) int { return int(min(max(0, c.integer(1, def)), float64(len(s)))) }
			switch name {
			case "endsWith":
				to := at(float64(len(s)))
				return to >= len(sub) && slices.Equal(s[to-len(sub):to], sub)
			case "startsWith":
				from := at(0)
				return len(s)-from >= len(sub) && slices.Equal(s[from:from+len(sub)], sub)
			case "lastIndexOf":
				from := len(s)
				if v := c.arg(1); v != nil && !math.IsNaN(c.m.num(c.at, v)) {
					from = at(0)
				}
				for i := min(from, len(s)-len(sub)); i >= 0; i-- {
					if slices.Equal(s[i:i+len(sub)], sub) {
						return float64(i)
					}
				}
				return -1.0
			}
			i := indexUnits(s, sub, at(0))
			if name == "includes" {
				return i >= 0
			}
			return float64(i)
		}
	case "localeCompare":
		return func(c *jsCall) any {
			a, b := c.this.(string), c.str(0)
			if a == b {
				return 0.0
			}
			c.m.unsupported(c.at, "."+name)
			return nil
		}
	case "match", "matchAll", "search":
		return func(c *jsCall) any {
			re, ok := c.arg(0).(*RegExp)
			switch {
			case ok && name == "matchAll" && !strings.Contains(re.Flags, "g"):
				c.m.fail(c.at, `matchAll() needs a regular expression with the flag "g"`)
			case !ok:
				re = &RegExp{}
				if c.arg(0) != nil {
					re.Source = c.str(0)
				}
				if name == "matchAll" {
					re.Flags = "g"
				}
			}
			s := c.m.search(c.at, re, c.this.(string))
			switch {
			case name == "search":
				if found := s.from(0); found != nil {
					return float64(found[0])
				}
				return -1.0
			case !s.global:
				return s.result(s.from(0))
			}
			delete(c.m.run.lastIndex, re)
			all := s.all()
			if name == "matchAll" {
				i := -1
				return &jsIter{func() (any, bool) {
					if i++; i < len(all) {
						return s.result(all[i]), true
					}
					i = math.MaxInt32
					return nil, false
				}}
			}
			if all == nil {
				return jsread.Null{}
			}
			out := &jsList{items: make([]any, len(all))}
			for i, m := range all {
				out.items[i] = c.m.text(c.at, s.in[m[0]:m[1]])
			}
			return out
		}
	case "padEnd", "padStart":
		return func(c *jsCall) any {
			s, fill := units(c), []uint16{' '}
			if c.arg(1) != nil {
				fill = utf16Encode(c.str(1))
			}
			missing := c.integer(0, 0) - float64(len(s))
			if missing <= 0 || len(fill) == 0 {
				return c.this
			}
			c.m.newItems(c.at, missing)
			var pad []uint16
			for len(pad) < int(missing) {
				pad = append(pad, fill...)
			}
			pad = pad[:int(missing)]
			if name == "padStart" {
				return c.m.text(c.at, pad) + c.this.(string)
			}
			return c.this.(string) + c.m.text(c.at, pad)
		}
	case "repeat":
		return func(c *jsCall) any {
			s, n := c.this.(string), c.integer(0, 0)
			if n < 0 || math.IsInf(n, 1) {
				c.m.fail(c.at, "repeat() needs a number that is not negative")
			}
			if s == "" {
				return ""
			}
			length := int(min(n*float64(len(s)), maxJSLength+1))
			c.m.grow(c.at, length, length)
			return strings.Repeat(s, int(n))
		}
	case "replace", "replaceAll":
		return func(c *jsCall) any { return c.replace(name == "replaceAll") }
	case "slice":
		return func(c *jsCall) any {
			s := units(c)
			from, to := c.position(0, len(s), 0), c.position(1, len(s), float64(len(s)))
			return c.m.text(c.at, s[min(from, to):to])
		}
	case "split":
		return (*jsCall).split
	case "substr":
		return func(c *jsCall) any {
			s := units(c)
			from := c.position(0, len(s), 0)
			n := min(max(0, c.integer(1, math.Inf(1))), float64(len(s)-from))
			return c.m.text(c.at, s[from:from+int(n)])
		}
	case "substring":
		return func(c *jsCall) any {
			s := units(c)
			clamp := func(p float64) int { return int(min(max(0, p), float64(len(s)))) }
			from, to := clamp(c.integer(0, 0)), clamp(c.integer(1, float64(len(s))))
			return c.m.text(c.at, s[min(from, to):max(from, to)])
		}
	case "toLowerCase", "toUpperCase":
		return func(c *jsCall) any {
			s := c.this.(string)
			for _, r := range s {
				// Some letters become two, or another one at the end of a word, and
				// Go and Node can know different versions of Unicode.
				if strings.ContainsRune("ŉǰΐΰİΣ", r) || r > 0x0530 && unicode.In(r, unicode.Lu, unicode.Ll, unicode.Lt) {
					c.m.unsupported(c.at, "."+name+" of "+strconv.Quote(string(r)))
				}
			}
			if name == "toLowerCase" {
				return strings.ToLower(s)
			}
			return strings.ToUpper(strings.ReplaceAll(s, "ß", "ss"))
		}
	case "trim":
		return func(c *jsCall) any { return jsTrim(c.this.(string)) }
	case "trimEnd", "trimRight":
		return func(c *jsCall) any { return strings.TrimRightFunc(c.this.(string), isSpaceRune) }
	case "trimLeft", "trimStart":
		return func(c *jsCall) any { return strings.TrimLeftFunc(c.this.(string), isSpaceRune) }
	}
	return nil
}

func isSpaceRune(r rune) bool { return r < 0x10000 && isJSSpace(uint16(r)) }

func (c *jsCall) split() any {
	in, out := c.m.units(c.at, c.this.(string)), &jsList{}
	limit := math.MaxUint32
	if v := c.arg(1); v != nil {
		limit = int(uint32(toInt32(c.m.num(c.at, v))))
	}
	add := func(v any) (more bool) {
		if len(out.items) < limit {
			out.items = append(out.items, v)
		}
		return len(out.items) < limit
	}
	re, isRE := c.arg(0).(*RegExp)
	switch {
	case c.arg(0) == nil:
		add(c.this)
	case isRE:
		s := c.m.search(c.at, re, c.this.(string))
		if len(in) == 0 {
			if found := s.from(0); found == nil {
				add("")
			}
			break
		}
		start := 0
		for i := 0; i < len(in); {
			if !s.re.matchAt(s.state, i) || s.state.end == start || s.state.end > len(in) {
				i++
				continue
			}
			more := add(c.m.text(c.at, in[start:i]))
			start, i = s.state.end, s.state.end
			for g := 2; g < len(s.state.caps) && more; g += 2 {
				more = add(s.group(s.state.caps[g:]))
			}
			if !more {
				return out
			}
		}
		add(c.m.text(c.at, in[start:]))
	default:
		sep := utf16Encode(c.str(0))
		if len(sep) == 0 {
			for i := range in {
				if !add(c.m.text(c.at, in[i:i+1])) {
					break
				}
			}
			break
		}
		start := 0
		for i := indexUnits(in, sep, 0); i >= 0; i = indexUnits(in, sep, start) {
			if !add(c.m.text(c.at, in[start:i])) {
				return out
			}
			start = i + len(sep)
		}
		add(c.m.text(c.at, in[start:]))
	}
	return out
}

func (c *jsCall) replace(all bool) any {
	in := c.m.units(c.at, c.this.(string))
	var found [][]int
	var names []string
	re, isRE := c.arg(0).(*RegExp)
	var with any = c.arg(1)
	if isRE {
		s := c.m.search(c.at, re, c.this.(string))
		names = s.names
		switch {
		case s.global:
			delete(c.m.run.lastIndex, re)
			found = s.all()
		case all:
			c.m.fail(c.at, `replaceAll() needs a regular expression with the flag "g"`)
		default:
			if m := s.from(0); m != nil {
				found = append(found, m)
			}
		}
	} else {
		sub := utf16Encode(c.str(0))
		for i := indexUnits(in, sub, 0); i >= 0; i = indexUnits(in, sub, i+max(1, len(sub))) {
			found = append(found, []int{i, i + len(sub)})
			if !all {
				break
			}
		}
	}
	if !isFunction(with) {
		with = utf16Encode(c.m.str(c.at, with))
	}
	var out []uint16
	end := 0
	for _, m := range found {
		before := len(out)
		out = append(out, in[end:m[0]]...)
		if template, ok := with.([]uint16); ok {
			out = append(out, expand(template, in, m, names)...)
		} else {
			args := []any{c.m.text(c.at, in[m[0]:m[1]])}
			for g := 2; g < len(m); g += 2 {
				args = append(args, c.m.group(c.at, in, m[g:]))
			}
			args = append(args, float64(m[0]), c.this)
			if names != nil {
				args = append(args, c.m.namedGroups(c.at, in, m, names))
			}
			out = append(out, utf16Encode(c.m.str(c.at, c.m.call(c.at, with, args)))...)
		}
		end = m[1]
		c.m.grow(c.at, len(out), 2*(len(out)-before))
	}
	return c.m.text(c.at, append(out, in[end:]...))
}

// expand fills in $1, $& and the like in what replaces a match.
func expand(template, in []uint16, m []int, names []string) []uint16 {
	digit := func(i int) int {
		if i < len(template) && template[i] >= '0' && template[i] <= '9' {
			return int(template[i] - '0')
		}
		return -1
	}
	group := func(g int) []uint16 {
		if m[2*g] < 0 {
			return nil
		}
		return in[m[2*g]:m[2*g+1]]
	}
	var out []uint16
	for i := 0; i < len(template) && len(out) <= maxJSLength; i++ {
		if template[i] != '$' || i+1 == len(template) {
			out = append(out, template[i])
			continue
		}
		switch next := template[i+1]; {
		case next == '$':
			out = append(out, '$')
			i++
		case next == '&':
			out = append(out, group(0)...)
			i++
		case next == '`':
			out = append(out, in[:m[0]]...)
			i++
		case next == '\'':
			out = append(out, in[m[1]:]...)
			i++
		case next == '<' && names != nil:
			end := slices.Index(template[i:], '>')
			if end < 0 {
				out = append(out, '$')
				continue
			}
			if g := slices.Index(names, utf16Decode(template[i+2:i+end])); g >= 0 {
				out = append(out, group(g)...)
			}
			i += end
		case digit(i+1) >= 0:
			g, n := digit(i+1), 1
			if d := digit(i + 2); d >= 0 && 2*(10*g+d) < len(m) {
				g, n = 10*g+d, 2
			}
			if g == 0 || 2*g >= len(m) {
				out = append(out, '$')
				continue
			}
			out = append(out, group(g)...)
			i += n
		default:
			out = append(out, '$')
		}
	}
	return out
}

// ---- regular expressions ----

// jsSearch looks for a regular expression in a text.
type jsSearch struct {
	m      *jsModule
	at     jsread.Stmt
	re     *jsRegex
	state  *reState
	in     []uint16
	text   string
	names  []string // of the groups by number, nil without names
	global bool
}

func (m *jsModule) search(at jsread.Stmt, r *RegExp, text string) *jsSearch {
	re, err := compileJSRegexFlags(r.Source, r.Flags)
	in := m.units(at, text)
	if err != nil || strings.ContainsAny(r.Flags, "dy") ||
		re.flags.unicode && slices.ContainsFunc(in, func(u uint16) bool { return utf16.IsSurrogate(rune(u)) }) {
		m.unsupported(at, "using the regular expression "+r.String())
	}
	state := re.newState(in)
	state.count = func(units int) {
		m.run.steps += units / 16
		m.run.count(m, at)
	}
	return &jsSearch{m, at, re, state, in, text, re.names, strings.Contains(r.Flags, "g")}
}

// from finds the first match that starts at a unit or later: where it starts and
// ends, and the same for each group.
func (s *jsSearch) from(start int) []int {
	for ; start <= len(s.in); start++ {
		if s.re.matchAt(s.state, start) {
			return append([]int{start, s.state.end}, s.state.caps[2:]...)
		}
	}
	return nil
}

func (s *jsSearch) all() (found [][]int) {
	for m := s.from(0); m != nil; {
		found = append(found, m)
		next := m[1]
		if m[1] == m[0] {
			next++
		}
		m = s.from(next)
	}
	return found
}

func (s *jsSearch) group(m []int) any { return s.m.group(s.at, s.in, m) }

// group is the text of a group, or undefined.
func (m *jsModule) group(at jsread.Stmt, in []uint16, g []int) any {
	if g[0] < 0 {
		return nil
	}
	return m.text(at, in[g[0]:g[1]])
}

func (m *jsModule) namedGroups(at jsread.Stmt, in []uint16, found []int, names []string) any {
	if names == nil {
		return nil
	}
	o := ownObj()
	for g, name := range names {
		if name != "" {
			o.Set(name, m.group(at, in, found[2*g:]))
		}
	}
	return o
}

// result is what re.exec(text) returns for a match.
func (s *jsSearch) result(m []int) any {
	if m == nil {
		return jsread.Null{}
	}
	out := &jsList{props: NewObj("index", float64(m[0]), "input", s.text, "groups", s.m.namedGroups(s.at, s.in, m, s.names))}
	for g := 0; g < len(m); g += 2 {
		out.items = append(out.items, s.group(m[g:]))
	}
	return out
}

func regexpMethod(name string) func(c *jsCall) any {
	switch name {
	case "exec", "test":
		return func(c *jsCall) any {
			re := c.this.(*RegExp)
			s := c.m.search(c.at, re, c.str(0))
			m := s.from(c.m.run.lastIndex[re])
			if s.global { // it goes on from there the next time
				if c.m.run.lastIndex == nil {
					c.m.run.lastIndex = map[*RegExp]int{}
				}
				delete(c.m.run.lastIndex, re)
				if m != nil {
					c.m.run.lastIndex[re] = m[1]
				}
			}
			if name == "test" {
				return m != nil
			}
			return s.result(m)
		}
	}
	return nil
}

// newRegExp is new RegExp(source, flags).
func newRegExp(c *jsCall) any {
	re := &RegExp{Source: "(?:)"}
	if old, ok := c.arg(0).(*RegExp); ok {
		re.Source, re.Flags = old.Source, old.Flags
	} else if s := ""; c.arg(0) != nil {
		if s = c.str(0); s != "" {
			re.Source = escapeSlashes(s)
		}
	}
	if c.arg(1) != nil {
		re.Flags = c.str(1)
	}
	if _, err := compileJSRegexFlags(re.Source, re.Flags); err != nil {
		c.m.unsupported(c.at, "the regular expression "+re.String())
	}
	return re
}

// escapeSlashes writes the text of a regular expression as it is between two
// slashes, which its source shows.
func escapeSlashes(s string) string {
	var b strings.Builder
	class := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s) && s[i+1] != '\n' && s[i+1] != '\r':
			b.WriteByte(c)
			i++
			b.WriteByte(s[i])
			continue
		case c == '[':
			class = true
		case c == ']':
			class = false
		case c == '/' && !class:
			b.WriteByte('\\')
		case c == '\n':
			b.WriteString(`\n`)
			continue
		case c == '\r':
			b.WriteString(`\r`)
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// ---- numbers ----

func numberMethod(name string) func(c *jsCall) any {
	switch name {
	case "toFixed":
		return func(c *jsCall) any {
			digits := c.integer(0, 0)
			if digits < 0 || digits > 100 {
				c.m.fail(c.at, "toFixed() needs a number from 0 to 100")
			}
			return toFixed(c.this.(float64), int(digits))
		}
	case "toString":
		return func(c *jsCall) any {
			x, base := c.this.(float64), c.integer(0, 10)
			switch {
			case base < 2 || base > 36:
				c.m.fail(c.at, "toString() needs a base from 2 to 36")
			case base == 10:
				return jsNumber(x)
			case x != math.Trunc(x) || math.Abs(x) > 1<<53:
				c.m.unsupported(c.at, "."+name+" of such a number with a base")
			}
			return strconv.FormatInt(int64(x), int(base))
		}
	}
	return nil
}

// toFixed writes a number with so many digits after the point. Halves are
// rounded up, and only what is half in binary is one: 1.005 is a little less.
func toFixed(x float64, digits int) string {
	if x != x || math.Abs(x) >= 1e21 {
		return jsNumber(x)
	}
	r := new(big.Rat).SetFloat64(math.Abs(x))
	r.Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)))
	r.Add(r, big.NewRat(1, 2))
	s := new(big.Int).Quo(r.Num(), r.Denom()).String()
	if digits > 0 {
		s = strings.Repeat("0", max(0, digits+1-len(s))) + s
		s = s[:len(s)-digits] + "." + s[len(s)-digits:]
	}
	if x < 0 {
		s = "-" + s
	}
	return s
}

// numberFunction finds what Number has.
func numberFunction(name string) func(c *jsCall) any {
	is := func(f func(x float64) bool) func(c *jsCall) any {
		return func(c *jsCall) any { x, ok := c.arg(0).(float64); return ok && f(x) }
	}
	switch name {
	case "isFinite":
		return is(func(x float64) bool { return x-x == 0 })
	case "isInteger":
		return is(func(x float64) bool { return x-x == 0 && x == math.Trunc(x) })
	case "isNaN":
		return is(func(x float64) bool { return x != x })
	case "parseFloat":
		return (*jsCall).parseFloat
	case "parseInt":
		return (*jsCall).parseInt
	}
	return nil
}

func (c *jsCall) parseFloat() any {
	s := jsTrim(c.str(0))
	for prefix, sign := range map[string]int{"Infinity": 1, "+Infinity": 1, "-Infinity": -1} {
		if strings.HasPrefix(s, prefix) {
			return math.Inf(sign)
		}
	}
	if !jsParseFloatOK(s) {
		return math.NaN()
	}
	return parseFloatJS(s)
}

func (c *jsCall) parseInt() any {
	s, base := jsTrim(c.str(0)), toInt32(c.m.num(c.at, orZero(c.arg(1))))
	digits, negative := strings.CutPrefix(s, "-")
	if !negative {
		digits = strings.TrimPrefix(digits, "+")
	}
	if base == 0 || base == 16 {
		if len(digits) > 1 && digits[0] == '0' && (digits[1] == 'x' || digits[1] == 'X') {
			digits, base = digits[2:], 16
		} else if base == 0 {
			base = 10
		}
	}
	if base < 2 || base > 36 {
		return math.NaN()
	}
	end := strings.IndexFunc(digits, func(r rune) bool {
		_, err := strconv.ParseInt(string(r), int(base), 32)
		return err != nil
	})
	if end >= 0 {
		digits = digits[:end]
	}
	n, ok := new(big.Int).SetString(digits, int(base))
	if !ok {
		return math.NaN()
	}
	if n.BitLen() > 53 && base != 10 {
		c.m.unsupported(c.at, "parseInt with so large a number")
	}
	f, _ := new(big.Float).SetInt(n).Float64()
	if negative {
		f = -f
	}
	return f
}

func orZero(v any) any {
	if v == nil {
		return 0.0
	}
	return v
}

// toInt32 is a number as the operators for bits take it.
func toInt32(x float64) int32 {
	if x-x != 0 {
		return 0
	}
	const all = 1 << 32
	x = math.Mod(math.Trunc(x), all)
	if x < 0 {
		x += all
	}
	return int32(uint32(x))
}

var mathObject = &jsHost{name: "Math", methods: mathFunction, props: NewObj(
	"E", math.E, "LN10", math.Ln10, "LN2", math.Ln2, "LOG10E", math.Log10E, "LOG2E", math.Log2E,
	"PI", math.Pi, "SQRT1_2", math.Sqrt2/2, "SQRT2", math.Sqrt2,
)}

// mathFunction finds what Math has, except what is random or can differ in the
// last digit.
func mathFunction(name string) func(c *jsCall) any {
	one := func(f func(x float64) float64) func(c *jsCall) any {
		return func(c *jsCall) any { return f(c.m.num(c.at, c.arg(0))) }
	}
	switch name {
	case "abs":
		return one(math.Abs)
	case "cbrt":
		return one(jsmath.Cbrt)
	case "ceil":
		return one(math.Ceil)
	case "floor":
		return one(math.Floor)
	case "max", "min":
		return func(c *jsCall) any {
			result := math.Inf(-1)
			if name == "min" {
				result = math.Inf(1)
			}
			for _, a := range c.args {
				if x := c.m.num(c.at, a); name == "min" {
					result = min(result, x)
				} else {
					result = max(result, x)
				}
			}
			return result
		}
	case "pow":
		return func(c *jsCall) any { return jsmath.Pow(c.m.num(c.at, c.arg(0)), c.m.num(c.at, c.arg(1))) }
	case "round":
		return one(func(x float64) float64 {
			down := math.Floor(x)
			if x-down >= 0.5 {
				return math.Copysign(down+1, x)
			}
			return down
		})
	case "sign":
		return one(func(x float64) float64 {
			if x == 0 || x != x {
				return x
			}
			return math.Copysign(1, x)
		})
	case "sqrt":
		return one(math.Sqrt)
	case "trunc":
		return one(math.Trunc)
	}
	return nil
}

// ---- the global names ----

// libraryGlobal finds a function or object of JavaScript's library.
func libraryGlobal(name string) any {
	of := func(call func(c *jsCall) any, methods jsMethods) any {
		return &jsNative{name: name, call: call, methods: methods, partly: true}
	}
	switch name {
	case "Array":
		return of(newArray, arrayMethod)
	case "Boolean":
		return of(func(c *jsCall) any { return truthy(c.arg(0)) }, nil)
	case "Math":
		return mathObject
	case "Number":
		return of(func(c *jsCall) any {
			if len(c.args) == 0 {
				return 0.0
			}
			return c.m.num(c.at, c.args[0])
		}, numberFunction)
	case "Object":
		return of(func(c *jsCall) any { c.m.unsupported(c.at, "Object()"); return nil }, objectMethod)
	case "String":
		return of(func(c *jsCall) any {
			if len(c.args) == 0 {
				return ""
			}
			return c.str(0)
		}, nil)
	case "encodeURIComponent":
		return of(func(c *jsCall) any { return encodeURIComponent(c.str(0)) }, nil)
	case "isFinite":
		return of(func(c *jsCall) any { x := c.m.num(c.at, c.arg(0)); return x-x == 0 }, nil)
	case "isNaN":
		return of(func(c *jsCall) any { x := c.m.num(c.at, c.arg(0)); return x != x }, nil)
	case "parseFloat":
		return of((*jsCall).parseFloat, nil)
	case "parseInt":
		return of((*jsCall).parseInt, nil)
	}
	return nil
}

// jsClass finds what new makes something of.
func jsClass(name string) func(c *jsCall) any {
	switch name {
	case "Array":
		return newArray
	case "Map", "Set":
		return newMap
	case "RegExp":
		return newRegExp
	}
	return nil
}

func encodeURIComponent(s string) string {
	s = strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
	return strings.NewReplacer("%21", "!", "%27", "'", "%28", "(", "%29", ")", "%2A", "*").Replace(s)
}
