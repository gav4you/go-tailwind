package tailwind

// How the functions of lodash compare values: _.isEqual(), an object in place of a function
// as in _.find(users, { name: 'ann' }), and the order of _.sortBy().

import (
	"slices"

	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/jssort"
)

// iterateeOf is the function that lodash makes of a value. undefined and null give the value
// that they are called with itself, a text the property at that path, and an object or a pair
// of a path and a value whether that is there.
func (c *jsCall) iterateeOf(f any) func(args ...any) any {
	if isFunction(f) {
		return func(args ...any) any { return c.m.call(c.at, f, args) }
	}
	made := func(v any) any { return v }
	if pair, ok := listOf(f); ok {
		c.m.grow(c.at, len(pair), itemSize*len(pair))
		pair = append(slices.Clone(pair), nil, nil)
		made = c.matchesProperty(pair[0], pair[1])
	} else if isAnyObject(f) {
		made = c.matches(f)
	} else if !isNullish(f) {
		made = func(v any) any { return c.getPath(v, c.pathNames(v, f)) }
	}
	return func(args ...any) any {
		var v any
		if len(args) > 0 {
			v = args[0]
		}
		return made(v)
	}
}

// matches is _.matches(source): whether a value has all that source has.
func (c *jsCall) matches(source any) func(v any) any {
	if _, ok := source.(*Obj); !ok {
		c.m.unsupported(c.at, "lodash."+c.name+"() with such an object in place of a function")
	}
	var parts []keyVal
	for name, v := range c.named(source) {
		parts = append(parts, keyVal{name, v})
	}
	return func(v any) any {
		return !slices.ContainsFunc(parts, func(part keyVal) bool {
			name := []string{part.k}
			got := c.getPath(v, name)
			return !c.equal(part.v, got, true, map[any]any{}) || got == nil && !c.hasPath(v, name, true)
		})
	}
}

// matchesProperty is _.matchesProperty(path, want).
func (c *jsCall) matchesProperty(path, want any) func(v any) any {
	return func(v any) any {
		names := c.pathNames(v, path)
		got := c.getPath(v, names)
		return c.equal(want, got, true, map[any]any{}) && (got != nil || c.hasPath(v, names, true))
	}
}

// equal is _.isEqual(a, b). With part it is what matches() asks for: b may have more than a, and
// lists may have another order. inside has the objects that are being compared, each with the
// other one.
func (c *jsCall) equal(a, b any, part bool, inside map[any]any) bool {
	c.m.run.count(c.m, c.at)
	if text, ok := a.(string); ok {
		other, ok := b.(string)
		return ok && c.m.equal(text, other)
	}
	if sameKey(a, b) {
		return true
	}
	if !isAnyObject(a) || !isAnyObject(b) || isFunction(a) || isFunction(b) {
		return false
	}
	c.m.grow(c.at, 0, entrySize)
	if c.m.run.depth++; c.m.run.depth > maxCallDepth {
		c.m.unsupported(c.at, "lodash."+c.name+"() of objects that are nested so deeply")
	}
	defer func() { c.m.run.depth-- }()

	kind := c.kind(a)
	if kind != c.kind(b) {
		return false
	}
	if kind == "RegExp" {
		return c.m.str(c.at, a) == c.m.str(c.at, b)
	}
	var names []string
	listA, _ := listOf(a)
	listB, _ := listOf(b)
	sizeA, sizeB := len(listA), len(listB)
	if kind == "Object" {
		c.m.copyEach(c.at, a, func(name string, _ any) { names = append(names, name) })
		c.m.copyEach(c.at, b, func(string, any) { sizeB++ })
		sizeA = len(names)
		if slices.ContainsFunc(names, func(name string) bool { return !c.hasPath(b, []string{name}, part) }) {
			return false
		}
	}
	if sizeA != sizeB && !(part && (sizeB > sizeA || kind == "Object")) {
		return false
	}
	// An object can have itself inside
	idA, idB := identity(a), identity(b)
	if x, y := inside[idA], inside[idB]; x != nil && y != nil {
		return x == idB && y == idA
	}
	if idA != nil && idB != nil {
		inside[idA], inside[idB] = idB, idA
		defer func() {
			delete(inside, idA)
			delete(inside, idB)
		}()
	}
	if kind == "Array" {
		if part {
			return c.eachIn(listA, listB, inside)
		}
		for i, v := range listA {
			if !c.equal(v, listB[i], part, inside) {
				return false
			}
		}
		return true
	}
	for _, name := range names {
		if !c.equal(c.m.property(a, name, c.at), c.m.property(b, name, c.at), part, inside) {
			return false
		}
	}
	if !part && !slices.Contains(names, "constructor") {
		c.sameClass(a.(*Obj), b.(*Obj))
	}
	return true
}

// eachIn reports whether each of some values has one that is equal to it among the others.
func (c *jsCall) eachIn(some, others []any, inside map[any]any) bool {
	used := make([]bool, len(others))
	for _, v := range some {
		found := false
		for i := 0; i < len(others) && !found; i++ {
			c.m.run.count(c.m, c.at)
			if !used[i] && c.equal(v, others[i], true, inside) {
				used[i], found = true, true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// kind is what an object is to _.isEqual().
func (c *jsCall) kind(v any) string {
	if _, ok := listOf(v); ok {
		return "Array"
	}
	switch v := v.(type) {
	case *RegExp:
		return "RegExp"
	case *Obj:
		if _, tagged := v.prop(tagName); !tagged && !(v.js != nil && v.js.isError) {
			return "Object"
		}
	}
	c.m.unsupported(c.at, "lodash."+c.name+"() of such objects")
	return ""
}

// sameClass stops for two objects of different classes, which are not equal.
func (c *jsCall) sameClass(a, b *Obj) {
	class := func(o *Obj) any {
		if o.js == nil {
			return nil
		}
		return o.js.proto
	}
	if x, y := class(a), class(b); x != y && x != (jsread.Null{}) && y != (jsread.Null{}) {
		c.m.unsupported(c.at, "lodash."+c.name+"() of objects of different classes")
	}
}

// ---- order ----

// ordered is _.sortBy() and _.orderBy(): the values in the order of what some functions make of
// them. orders has "desc" for the functions that count the other way round.
func (c *jsCall) ordered(by, orders []any) *jsList {
	type item struct {
		value any
		by    []any
	}
	var fs []func(args ...any) any
	c.m.grow(c.at, len(by), itemSize*len(by))
	for _, f := range by {
		if _, ok := listOf(f); ok { // that is a path only since lodash 4.17.21
			c.m.unsupported(c.at, "lodash."+c.name+"() with a list in place of a function")
		}
		fs = append(fs, c.iterateeOf(f))
	}
	if len(fs) == 0 {
		fs = append(fs, c.iterateeOf(nil))
	}
	var items []item
	for _, v := range c.each(c.arg(0)) {
		it := item{value: v}
		for _, f := range fs {
			it.by = append(it.by, f(v))
		}
		items = append(items, it)
		c.m.grow(c.at, len(items), itemSize*(2+len(fs)))
	}
	items = jssort.Sort(items, func(a, b item) int {
		for i := range fs {
			if order := c.compare(a.by[i], b.by[i]); order != 0 {
				if i < len(orders) && c.m.operate(c.at, "==", orders[i], "desc") == true {
					return -order
				}
				return order
			}
		}
		return 0
	})
	out := &jsList{}
	for _, it := range items {
		out.items = append(out.items, it.value)
	}
	return out
}

// compare says which of two values comes first. null, undefined and NaN come last, in this order.
func (c *jsCall) compare(a, b any) int {
	c.m.run.count(c.m, c.at)
	if sameValue(a, b) {
		return 0
	}
	last := func(v any) int {
		n, isNumber := v.(float64)
		switch {
		case v == jsread.Null{}:
			return 1
		case v == nil:
			return 2
		case isNumber && n != n:
			return 3
		}
		if _, ok := v.(jsSymbol); ok {
			c.m.unsupported(c.at, "lodash."+c.name+"() of symbols")
		}
		return 0
	}
	switch x, y := last(a), last(b); {
	case x == 3: // also when both are NaN
		return 1
	case x != y:
		return x - y
	case c.m.operate(c.at, ">", a, b) == true:
		return 1
	case c.m.operate(c.at, "<", a, b) == true:
		return -1
	}
	return 0
}
