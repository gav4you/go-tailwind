package tailwind

// JavaScript's library as far as configs use it on plain values (see
// jseval.go): lists, objects, Set and Map with their methods here, and texts,
// regular expressions, numbers and Math in jstext.go. Everything gives what
// Node gives. Where that is not certain, it is an UnsupportedError.

import (
	"math"
	"math/bits"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/jssort"
)

type (
	// jsList is a list that a config file made. A list of Tailwind's own is a
	// []any: a config can read it, but not change it, because others have it too.
	jsList struct {
		items  []any
		twin   *[]any // the engine's list, see jstheme.go
		stale  bool   // that has not got a change yet
		part   bool   // the config did not make this list, but got it from Tailwind
		frozen bool   // by Object.freeze()
		// css says that these are the nodes of a CSS node, which only its methods change.
		css bool
		// holes says that items were left out, as in [, 1] or Array(3). They read
		// as undefined, but some methods pass over them. left has their indexes if
		// an assignment beyond the end made all of them, else nil.
		holes bool
		left  map[int]bool
		// props are the properties besides the items, or nil: those that the config gave
		// the list, and those that a match has, such as its index.
		props *Obj
	}
	// jsIter gives one value after the other, once: list.entries().
	jsIter struct{ next func() (v any, ok bool) }

	// jsMap is a Map, or a Set, whose values are the keys. Both keep the order in
	// which keys were added. A key that was deleted leaves a gap in entries.
	jsMap struct {
		set     bool
		weak    bool // a WeakMap or WeakSet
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

// looks is for a function that goes through n items or letters and makes nothing of that length:
// this counts as steps too.
func (m *jsModule) looks(n int) { m.run.steps += n / 16 }

// listOf returns the items of a list.
func listOf(v any) (items []any, ok bool) {
	switch l := v.(type) {
	case *jsList:
		return l.items, true
	case []any:
		return l, true
	case *jsHost:
		return nil, l == arrayPrototype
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

func (c *jsCall) str(i int) string {
	s := c.m.str(c.at, c.arg(i))
	c.m.looks(len(s))
	return s
}

// needsFunction stops unless the first argument is a function, which call calls.
func (c *jsCall) needsFunction() {
	if !isFunction(c.arg(0)) {
		c.m.fail(c.at, "%s() needs a function", c.name)
	}
}

func (c *jsCall) call(args ...any) any { return c.m.call(c.at, c.arg(0), args) }

// callFor is call for a method that can also get what this is in the function.
func (c *jsCall) callFor(args ...any) any { return c.m.callWith(c.at, c.arg(0), c.arg(1), args) }

// ---- lists ----

// source is what a method of lists was called on, for a function that gets that.
func (c *jsCall) source() any {
	if c.like != nil {
		return c.like
	}
	return c.this
}

// items are those of the list that a method belongs to, as it is now.
func (c *jsCall) items() []any {
	if a, ok := c.this.(*jsArguments); ok {
		return a.list()
	}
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

// known are the items and which of them were left out, for a method that passes over those.
func (c *jsCall) known() (items []any, left map[int]bool) {
	if l, ok := c.this.(*jsList); ok && l.left != nil {
		return l.items, l.left
	}
	return c.dense(), nil
}

// own is the list for a method that changes it.
func (c *jsCall) own() *jsList {
	l, ok := c.this.(*jsList)
	if !ok {
		c.m.unsupported(c.at, "."+c.name+" on a list that the config did not make")
	}
	c.m.changes(c.at, l, "")
	if c.name != "push" && c.name != "pop" {
		l.left = nil // the others can be anywhere now
	}
	return l
}

// set puts an item at an index, which can be beyond the end.
func (l *jsList) set(i int, v any) {
	if i < len(l.items) {
		l.items[i] = v
		l.fill(i)
		return
	}
	l.extend(i)
	l.items = append(l.items, v)
}

// extend makes the list n long, with nothing in the places that are new.
func (l *jsList) extend(n int) {
	i := len(l.items)
	if i >= n {
		return
	}
	if !l.holes {
		l.holes, l.left = true, map[int]bool{}
	}
	if len(l.left)+n-i > 1000 {
		l.left = nil
	}
	l.items = append(l.items, make([]any, n-i)...)
	for ; i < n && l.left != nil; i++ {
		l.left[i] = true
	}
}

// remove takes an item away, whose place stays empty.
func (l *jsList) remove(i int) {
	if !l.holes {
		l.holes, l.left = true, map[int]bool{}
	}
	l.items[i] = nil
	if l.left != nil {
		l.left[i] = true
	}
	if len(l.left) > 1000 {
		l.left = nil
	}
}

// fill is for a place that has an item now, or is gone.
func (l *jsList) fill(i int) {
	if delete(l.left, i); l.left != nil && len(l.left) == 0 {
		l.holes, l.left = false, nil
	}
}

// visit calls the function that a method got with each item, its index and the
// list, from the end for findLast and reduceRight. f gets what that returns, and
// stops with false.
func (c *jsCall) visit(f func(i int, item, result any) bool) {
	c.needsFunction()
	own, _ := c.this.(*jsList)
	n, all := len(c.items()), strings.HasPrefix(c.name, "find")
	for k := range n {
		i := k
		if strings.HasPrefix(c.name, "findLast") {
			i = n - 1 - k
		}
		if own != nil && own.left == nil {
			c.dense()
		}
		var item any
		if l := c.items(); i < len(l) && (all || own == nil || !own.left[i]) {
			item = l[i]
		} else if !all {
			continue // the function took it away; find() sees undefined
		}
		if !f(i, item, c.callFor(item, float64(i), c.source())) {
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
			c.m.grow(c.at, len(out.items), itemSize*len(out.items))
			return out
		}
	case "entries", "keys", "values":
		return func(c *jsCall) any {
			i := -1
			return &jsIter{func() (any, bool) {
				if i++; i >= len(c.items()) {
					i = pastEnd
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
			c.m.looks(4 * max(0, to-from))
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
			return &jsList{items: c.flatten(nil, &jsList{items: c.dense()}, c.integer(0, 1), 0)}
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
			return c.m.indexOf(c.at, l, c.arg(0), c.position(1, len(l), 0), func(i int) bool { return sameKey(l[i], c.arg(0)) }) >= 0
		}
	case "indexOf":
		return func(c *jsCall) any {
			l, left := c.known()
			i := c.position(1, len(l), 0) - 1
			for next := true; next; next = i >= 0 && left[i] {
				i = c.m.indexOf(c.at, l, c.arg(0), i+1, nil)
			}
			return number(float64(i))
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
			l, left := c.known()
			from := float64(len(l) - 1)
			if len(c.args) > 1 {
				if from = c.integer(1, 0); from < 0 {
					from += float64(len(l))
				}
			}
			for i := int(min(from, float64(len(l)-1))); i >= 0; i-- {
				if c.m.looks(16); !left[i] && c.m.same(c.at, l[i], c.arg(0)) {
					return float64(i)
				}
			}
			return -1.0
		}
	case "map":
		return func(c *jsCall) any {
			n := len(c.items())
			out := &jsList{items: make([]any, 0, n)}
			c.visit(func(i int, _, r any) bool {
				out.set(i, r)
				return true
			})
			out.extend(n)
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
			l.fill(i)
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
					result = c.call(result, c.items()[i], float64(i), c.source())
				}
			}
			return result
		}
	case "reverse", "toReversed":
		return func(c *jsCall) any {
			l := &jsList{items: c.dense()}
			c.m.grow(c.at, len(l.items), itemSize*len(l.items))
			if name == "reverse" {
				l = c.own()
			} else {
				l.items = slices.Clone(l.items)
			}
			slices.Reverse(l.items)
			return l
		}
	case "slice":
		return func(c *jsCall) any {
			l := c.items()
			own, isOwn := c.this.(*jsList)
			from, to := c.position(0, len(l), 0), c.position(1, len(l), float64(len(l)))
			part := l[min(from, to):to]
			c.m.grow(c.at, len(part), itemSize*len(part))
			return &jsList{items: slices.Clone(part), holes: isOwn && own.holes}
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
				c.m.grow(c.at, len(l.items), itemSize*len(l.items))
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
	case "with":
		return func(c *jsCall) any {
			l, i := slices.Clone(c.items()), c.integer(0, 0)
			if i < 0 {
				i += float64(len(l))
			}
			if i < 0 || i >= float64(len(l)) {
				c.m.fail(c.at, "with() needs the index of an item")
			}
			c.m.grow(c.at, len(l), itemSize*len(l))
			l[int(i)] = c.arg(1)
			return &jsList{items: l}
		}
	}
	return nil
}

// indexOf is where a value stands in a list, from an index on, or -1. also says what else counts
// as the same.
func (m *jsModule) indexOf(at jsread.Stmt, l []any, v any, from int, also func(i int) bool) int {
	simple := false // nothing but itself is the same, and it takes no time to see that
	switch x := v.(type) {
	case nil, bool:
		simple = true
	case string:
		simple = len(x) <= shortText
	case float64:
		simple = x == x
	}
	i := from
	for i < len(l) && !(simple && l[i] == v) {
		if !simple {
			if m.run.count(m, at); m.same(at, l[i], v) || also != nil && also(i) {
				break
			}
		}
		i++
	}
	if m.looks(4 * (i - from)); i < len(l) {
		return i
	}
	return -1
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
	m.looks(8 * len(items))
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
	c.m.run.steps += len(all)
	if c.arg(0) == nil {
		c.m.run.steps += len(values) * bits.Len(uint(len(values)))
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
	values = jssort.Sort(values, func(a, b any) int {
		if c.m.num(c.at, c.call(a, b)) < 0 {
			return -1
		}
		return 0
	})
	return append(values, missing...)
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
			out, f := &jsList{}, c.arg(1)
			add := func(v any) {
				if f != nil {
					v = c.m.callWith(c.at, f, c.arg(2), []any{v, float64(len(out.items))})
				}
				out.items = append(out.items, v)
				c.m.grow(c.at, len(out.items), itemSize)
			}
			if f != nil && !isFunction(f) {
				c.m.fail(c.at, "Array.from() needs a function as its second argument")
			}
			switch x := c.arg(0).(type) {
			case nil, jsread.Null:
				c.m.fail(c.at, "Array.from() needs a list")
			case float64, bool:
			case *Obj:
				if !c.m.iterable(x) {
					for _, v := range c.m.likeList(c.at, x).items {
						add(v)
					}
					break
				}
				c.m.each(c.at, x, add)
			default:
				if isFunction(x) { // which has a length
					for _, v := range c.m.likeList(c.at, x).items {
						add(v)
					}
					break
				}
				c.m.each(c.at, x, add)
			}
			return out
		}
	case "isArray":
		return func(c *jsCall) any { _, ok := listOf(c.m.targetOf(c.at, c.arg(0))); return ok }
	case "of":
		return func(c *jsCall) any { return &jsList{items: slices.Clone(c.args)} }
	}
	return nil
}

// likeList is what JavaScript makes of { length: 1, 0: x } where a list belongs.
func (m *jsModule) likeList(at jsread.Node, v any) *jsList {
	n := max(0, (&jsCall{m: m, at: at, args: []any{m.property(v, "length", at)}}).integer(0, 0))
	m.newItems(at, n)
	l := &jsList{items: make([]any, int(n))}
	for i := range l.items {
		name := strconv.Itoa(i)
		if l.items[i] = m.property(v, name, at); l.items[i] == nil && isObject(v) && !m.isIn(at, v, name) {
			l.remove(i)
		}
	}
	return l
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
	l := &jsList{}
	l.extend(int(n))
	return l
}

// newItems is grow for a new list of n items.
func (m *jsModule) newItems(at jsread.Stmt, n float64) {
	length := int(min(n, maxJSLength+1))
	m.grow(at, length, itemSize*length)
}

// ---- objects ----

// properties lists what a value has: what { ...v } copies.
func (m *jsModule) properties(at jsread.Stmt, v any) []keyVal {
	kvs := m.listed(at, v)
	o, isObj := v.(*Obj)
	isObj = isObj && o.js != nil // a getter can have changed the others by now
	out := kvs[:0]
	for _, kv := range kvs {
		ok := true
		if isObj {
			kv.v, ok = o.prop(kv.k)
			ok = ok && o.attrs(kv.k)&hidden == 0
		}
		if ok {
			kv.v = m.run.read(v, kv.v)
			out = append(out, kv)
		}
	}
	return out
}

// lists counts what it takes to list the properties of an object.
func (m *jsModule) lists(at jsread.Stmt, o *Obj) {
	m.grow(at, o.Len(), entrySize*o.Len())
	if o.many != nil {
		m.run.steps += 6 * o.Len() // to find a name among many takes longer
	}
}

// listed is properties for the names. A value can be a jsGetter.
func (m *jsModule) listed(at jsread.Stmt, v any) []keyVal {
	if p, ok := v.(*jsProxy); ok {
		kvs := m.listed(at, m.targetOf(at, p, "ownKeys", "getOwnPropertyDescriptor"))
		for i, kv := range kvs {
			kvs[i].v = &jsGetter{m: m, of: func() any { return m.property(p, kv.k, at) }}
		}
		return kvs
	}
	switch x := unboxed(behind(v)).(type) {
	case *Obj:
		m.sure(at, x, "")
		m.lists(at, x)
		kvs := forIn(x)
		if _, ok := v.(*jsExports); ok && x.Has("default") {
			def := m.property(v, "default", at) // stops if jiti has another one than Node
			for i := range kvs {
				if kvs[i].k == "default" {
					kvs[i].v = def
				}
			}
		}
		return kvs
	case string:
		units := m.units(at, x)
		m.grow(at, units.len(), entrySize*units.len())
		for i := range units.units {
			m.cut(at, units, i, i+1) // stops at half of a character
		}
		return forIn(x)
	case *jsList, []any:
		if l, ok := x.(*jsList); ok && l.holes && l.left == nil {
			m.unsupported(at, "listing what such a list has")
		}
		items, _ := listOf(x)
		m.grow(at, len(items), entrySize*len(items))
		return append(forIn(x), forIn(m.run.props(x))...)
	case *jsFunc:
		m.notClass(at, x)
		return m.given(x)
	case *jsArguments:
		return m.listed(at, &jsList{items: x.list()})
	case nil, jsread.Null, float64, bool, jsSymbol, jsread.BigInt, ConfigFunc, ColorFunc, *RegExp, *jsMap, *jsIter:
		return nil
	case *jsNative:
		if x.v8 && x.bound == nil && x.name != jsErrors[0] {
			return nil
		}
		if !x.partly && (x.props.Len() == 0 || x.names != nil) && !isLibrary(x, jsErrors[0]) {
			return append(forIn(x.props), m.given(x)...)
		}
	case *jsNamedPlugin, *jsPluginWithOptions:
		var kvs []keyVal
		for _, k := range m.ownNames(at, v) {
			if value, attrs, _ := m.own(at, v, k); attrs&hidden == 0 {
				kvs = append(kvs, keyVal{k, value})
			}
		}
		return kvs
	case *jsExports:
		if x.names == nil {
			x.whole()
		}
		return forIn(x.props)
	case *jsHost:
		if t, ok := x.node.(*jsTyped); ok {
			return t.listed(m, at)
		}
		if x.library || x.tag() != "" && x.name != bufferName {
			return nil
		}
		m.unsupported(at, "all of "+x.name)
	}
	m.unsupported(at, "listing what "+describeNode(at)+" has")
	return nil
}

// given lists what a config gave the function f. Its length and its name come
// first, once they can be listed: a function has them from the start.
func (m *jsModule) given(f any) []keyVal {
	kvs := forIn(m.run.props(f))
	for _, name := range []string{"name", "length"} {
		if i := slices.IndexFunc(kvs, func(kv keyVal) bool { return kv.k == name }); i > 0 {
			kv := kvs[i]
			copy(kvs[1:], kvs[:i])
			kvs[0] = kv
		}
	}
	return kvs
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
			if x.twin != nil && !x.stale {
				m.run.changing(m, at, x)
			}
			return
		}
	case *jsList:
		if x.css {
			m.unsupported(at, "changing the list of nodes that a CSS node has")
		}
		if !x.frozen {
			if x.twin != nil && !x.stale {
				m.run.changing(m, at, x)
			}
			return
		}
	case *jsFunc, *jsPluginWithOptions:
		return
	case *jsNative:
		if x.bound != nil {
			return
		}
	case *jsHost:
		if x == globalThis {
			if _, ok := m.run.made.prop(name); !ok {
				if _, ok := m.global(&jsread.Ident{At: jsread.At(at.Offset()), Name: name}); ok {
					m.unsupported(at, "changing the global "+name)
				}
			}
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
		for i, e := range o.few {
			o.few[i] = ownCopy(e)
		}
		for k, e := range o.many {
			o.many[k] = ownCopy(e)
		}
		return o
	}
	return v
}

func objectMethod(name string) func(c *jsCall) any {
	switch name {
	case "assign":
		return func(c *jsCall) any {
			target := c.arg(0)
			if isNullish(target) {
				c.m.fail(c.at, "Object.assign() needs an object, not %s", jsToString(target))
			}
			if !isAnyObject(target) { // it would make an object of it
				c.m.unsupported(c.at, "this Object.assign()")
			}
			for _, src := range c.args[1:] {
				c.m.copyEach(c.at, src, func(name string, v any) { c.m.setProperty(c.at, target, name, v, true) })
			}
			return target
		}
	case "create":
		return func(c *jsCall) any {
			o := c.m.create(c.at, c.arg(0))
			if c.arg(1) != nil {
				c.m.defineAll(c.at, o, c.arg(1))
			}
			return o
		}
	case "defineProperties":
		return func(c *jsCall) any {
			c.m.defineAll(c.at, c.arg(0), c.arg(1))
			return c.arg(0)
		}
	case "defineProperty":
		return func(c *jsCall) any {
			c.m.define(c.at, c.arg(0), c.m.propertyKey(c.at, c.arg(1)), c.arg(2))
			return c.arg(0)
		}
	case "entries", "keys", "values":
		return func(c *jsCall) any {
			if isNullish(c.arg(0)) {
				c.m.fail(c.at, "Object.%s() needs an object, not %s", name, jsToString(c.arg(0)))
			}
			kvs := c.m.listed(c.at, c.arg(0))
			if name != "keys" {
				kvs = c.m.properties(c.at, c.arg(0))
			}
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
				v.shape().frozen = true
			case *jsList:
				if v.css {
					c.m.changes(c.at, v, "")
				}
				v.frozen = true
				if v.props != nil {
					v.props.shape().frozen = true
				}
			case []any, *jsFunc, *jsPluginWithOptions:
				c.m.unsupported(c.at, "this Object.freeze()")
			case *RegExp:
				if strings.ContainsAny(v.Flags, "gy") { // using it changes its lastIndex
					c.m.unsupported(c.at, "this Object.freeze()")
				}
			}
			return c.arg(0)
		}
	case "isFrozen":
		return func(c *jsCall) any {
			switch v := c.arg(0).(type) {
			case *Obj:
				return v.js != nil && v.js.frozen
			case *jsList:
				return v.frozen
			}
			if isAnyObject(c.arg(0)) {
				c.m.unsupported(c.at, "this Object.isFrozen()")
			}
			return true
		}
	case "fromEntries":
		return func(c *jsCall) any {
			out := ownObj()
			c.m.each(c.at, c.arg(0), func(e any) {
				if !isObject(e) {
					c.m.fail(c.at, "Object.fromEntries() needs pairs of a key and a value")
				}
				out.Set(c.m.propertyKey(c.at, c.m.property(e, "0", c.at)), c.m.property(e, "1", c.at))
				c.m.grow(c.at, out.Len(), entrySize)
			})
			return out
		}
	case "getOwnPropertyDescriptor":
		return func(c *jsCall) any { return c.m.descriptor(c.at, c.arg(0), c.m.propertyKey(c.at, c.arg(1))) }
	case "getOwnPropertyDescriptors":
		return func(c *jsCall) any {
			out := ownObj()
			for _, k := range c.m.ownNames(c.at, c.arg(0)) {
				out.Set(k, c.m.descriptor(c.at, c.arg(0), k))
				c.m.grow(c.at, out.Len(), 5*entrySize) // each is an object with four properties
			}
			return out
		}
	case "getOwnPropertyNames":
		return func(c *jsCall) any {
			out := &jsList{}
			for _, k := range c.m.ownNames(c.at, c.arg(0)) {
				out.items = append(out.items, k)
			}
			c.m.grow(c.at, len(out.items), entrySize*len(out.items))
			return out
		}
	case "getOwnPropertySymbols":
		return func(c *jsCall) any {
			out := &jsList{}
			for _, k := range c.m.symbols(c.at, c.arg(0)) {
				out.items = append(out.items, jsSymbol(k))
			}
			return out
		}
	case "getPrototypeOf":
		return func(c *jsCall) any { return c.m.prototype(c.at, c.arg(0)) }
	case "is":
		return func(c *jsCall) any {
			a, ok1 := c.arg(0).(float64)
			b, ok2 := c.arg(1).(float64)
			if c.m.same(c.at, c.arg(0), c.arg(1)) {
				return !ok1 || math.Signbit(a) == math.Signbit(b)
			}
			return ok1 && ok2 && a != a && b != b
		}
	case "setPrototypeOf":
		return func(c *jsCall) any {
			c.m.setPrototype(c.at, c.arg(0), c.arg(1))
			return c.arg(0)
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
	if isNullish(v) {
		m.fail(at, "%s has no properties", jsToString(v))
	}
	m.sure(at, v, name)
	_, _, ok := m.own(at, v, name)
	return ok
}

// ---- Set and Map ----

// newMap is new Set(list) or new Map(pairs).
func newMap(c *jsCall) any {
	s := &jsMap{set: strings.HasSuffix(c.name, "Set"), weak: strings.HasPrefix(c.name, "Weak"), at: map[any]int{}}
	if isNullish(c.arg(0)) {
		return s
	}
	c.m.each(c.at, c.arg(0), func(v any) {
		if s.set {
			s.put(c, v, v)
			return
		}
		if !isObject(v) {
			c.m.fail(c.at, "new Map() needs pairs of a key and a value")
		}
		s.put(c, c.m.property(v, "0", c.at), c.m.property(v, "1", c.at))
	})
	return s
}

func (s *jsMap) class() string {
	name := "Map"
	if s.set {
		name = "Set"
	}
	if s.weak {
		name = "Weak" + name
	}
	return name
}

// key is what a Go map can have as the key for v.
func (s *jsMap) key(c *jsCall, v any) any {
	switch x := v.(type) {
	case float64:
		if x != x {
			return "NaN" // a text has its own type
		}
	case string:
		c.m.looks(len(x) / 8)
		return jsread.PluginName(x)
	case []any:
		if noPlace(x) {
			c.m.unsupported(c.at, "a list that the config did not make in a Set or Map")
		}
		return place(x)
	case *jsNative:
		if x.of != nil {
			return jsMethodKey{x.of, x.name}
		}
	case ConfigFunc, ColorFunc:
		c.m.unsupported(c.at, "a function that the config did not make in a Set or Map")
	}
	return v
}

// jsMethodKey is the key for a function of JavaScript.
type jsMethodKey struct {
	of   any
	name string
}

func (s *jsMap) get(c *jsCall, key any) *jsEntry {
	if i, ok := s.at[s.key(c, key)]; ok {
		return s.entries[i]
	}
	return nil
}

func (s *jsMap) put(c *jsCall, key, value any) {
	if _, ok := key.(jsSymbol); s.weak && ok { // only new versions of Node take one
		c.m.unsupported(c.at, "this key of a WeakMap or WeakSet")
	}
	if s.weak && !isAnyObject(key) {
		c.m.fail(c.at, "a WeakMap or WeakSet only takes objects")
	}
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

// pastEnd is where an iterator is that has come to its end: it stays there when
// the list grows. One more fits in 32 bits.
const pastEnd = math.MaxInt32 - 1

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
		i = pastEnd
		return nil, false
	}}
}

// mapMethod finds what a Map, a Set, a WeakMap or a WeakSet has.
func mapMethod(class, name string) func(c *jsCall) any {
	isSet := strings.HasSuffix(class, "Set")
	if strings.HasPrefix(class, "Weak") && !slices.Contains([]string{"add", "delete", "get", "has", "set"}, name) {
		return nil
	}
	of := func(c *jsCall) *jsMap { return c.this.(*jsMap) }
	switch name {
	case "add":
		if isSet {
			return func(c *jsCall) any { of(c).put(c, c.arg(0), c.arg(0)); return c.this }
		}
	case "clear":
		return func(c *jsCall) any {
			c.m.looks(len(of(c).entries))
			for _, e := range of(c).entries {
				e.deleted = true
			}
			clear(of(c).at)
			return nil
		}
	case "delete":
		return func(c *jsCall) any {
			s := of(c)
			e := s.get(c, c.arg(0))
			if e == nil {
				return false
			}
			e.deleted = true
			delete(s.at, s.key(c, e.key))
			return true
		}
	case "entries", "keys", "values":
		return func(c *jsCall) any { return of(c).iter(name) }
	case "forEach":
		return func(c *jsCall) any {
			c.needsFunction()
			for next := of(c).iter("entries").next; ; {
				e, ok := next()
				if !ok {
					return nil
				}
				kv := e.(*jsList).items
				c.callFor(kv[1], kv[0], c.this)
			}
		}
	case "get":
		if !isSet {
			return func(c *jsCall) any {
				if e := of(c).get(c, c.arg(0)); e != nil {
					return e.value
				}
				return nil
			}
		}
	case "has":
		return func(c *jsCall) any { return of(c).get(c, c.arg(0)) != nil }
	case "set":
		if !isSet {
			return func(c *jsCall) any { of(c).put(c, c.arg(0), c.arg(1)); return c.this }
		}
	}
	return nil
}
