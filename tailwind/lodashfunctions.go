package tailwind

// The functions of lodash themselves. lodashStep has those that a chain goes on after.

import (
	"math"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
)

func (c *jsCall) lodashStep(name string) any {
	switch name {
	case "assign", "assignIn", "extend":
		to := c.target()
		for _, from := range c.sources() {
			if name != "assign" {
				c.onlyOwn(from)
			}
			c.copyEach(from, func(name string, v any) {
				if !isSymbol(name) {
					c.put(to, name, v)
				}
			})
		}
		return to
	case "castArray":
		if _, ok := listOf(c.arg(0)); ok {
			return c.arg(0)
		}
		return &jsList{items: slices.Clone(c.args[:min(1, len(c.args))])}
	case "chain":
		return newChain(c.arg(0), true)
	case "chunk":
		one := c.arg(1) == nil
		if truthy(c.arg(2)) {
			one = c.isItem(0)
		}
		size := 1.0
		if !one {
			size = c.whole(1)
		}
		items, out := c.list(0), &jsList{}
		for size >= 1 && len(items) > 0 {
			n := int(min(size, float64(len(items))))
			out.items = append(out.items, &jsList{items: slices.Clone(items[:n])})
			items = items[n:]
		}
		return out
	case "compact":
		return &jsList{items: slices.DeleteFunc(slices.Clone(c.list(0)), func(v any) bool { return !truthy(v) })}
	case "concat":
		if len(c.args) == 0 {
			return &jsList{}
		}
		first, ok := listOf(c.args[0])
		if !ok {
			first = c.args[:1]
		}
		return &jsList{items: c.flat(slices.Clone(first), c.args[1:], 1)}
	case "constant":
		v := c.arg(0)
		return lodashNative(name, func(*jsCall) any { return v })
	case "defaults":
		to, ok := c.target().(*Obj)
		if !ok {
			c.m.unsupported(c.at, "lodash.defaults() for this value")
		}
		for _, from := range c.sources() {
			c.onlyOwn(from)
			for k, v := range c.named(from) {
				if c.m.run.get(to, k) == nil {
					c.m.setProperty(c.at, to, k, v, false)
				}
			}
		}
		return to
	case "defaultsDeep", "merge", "mergeWith":
		to, from := c.target(), c.sources()
		g := &lodashMerge{jsCall: c, inside: map[any]any{}}
		if last := len(from) - 1; name == "mergeWith" && last > 0 && isFunction(from[last]) {
			f := from[last]
			from = from[:last]
			g.customize = func(args ...any) any { return c.m.call(c.at, f, args) }
		}
		if name == "defaultsDeep" {
			g.customize = func(args ...any) any {
				if isAnyObject(args[0]) && isAnyObject(args[1]) {
					g.into(args[0], args[1])
				}
				return args[0]
			}
		}
		for _, v := range from {
			if truthy(v) {
				g.merge(to, v)
			}
		}
		return to
	case "difference", "without":
		var others []any
		for i := 1; i < len(c.args); i++ {
			if name == "without" {
				others = append(others, c.args[i])
			} else {
				others = append(others, c.list(i)...)
			}
		}
		out, not := &jsList{}, c.set(others)
		for _, v := range c.list(0) {
			if not.get(c, v) == nil {
				out.items = append(out.items, positive(v))
			}
		}
		return out
	case "drop", "dropRight", "initial", "slice", "tail", "take", "takeRight":
		items := c.list(0)
		start, end := 0.0, float64(len(items))
		switch name {
		case "drop":
			start = max(c.count(), 0)
		case "dropRight":
			end = max(end-c.count(), 0)
		case "initial":
			end = -1
		case "slice":
			if _, isNumber := c.arg(2).(float64); isNumber || !truthy(c.arg(2)) || !c.isItem(0) {
				if start = c.whole(1); c.arg(2) != nil {
					end = c.whole(2)
				}
			}
		case "tail":
			start = 1
		case "take":
			end = max(c.count(), 0)
		case "takeRight":
			start = max(end-c.count(), 0)
		}
		return part(items, start, end)
	case "dropRightWhile", "dropWhile", "takeRightWhile", "takeWhile":
		items, f, n := c.list(0), c.iteratee(1), 0
		all, right := len(items), strings.Contains(name, "Right")
		for ; n < all; n++ {
			i := n
			if right {
				i = all - 1 - n
			}
			if !truthy(f(items[i], float64(i), c.arg(0))) {
				break
			}
		}
		if right {
			n = all - n
		}
		if right == strings.HasPrefix(name, "drop") {
			items = items[:n]
		} else {
			items = items[n:]
		}
		return &jsList{items: slices.Clone(items)}
	case "entries", "keys", "toPairs", "values":
		out := &jsList{}
		if name == "keys" {
			return listOfTexts(c.names(c.arg(0)))
		}
		if _, ok := c.arg(0).(*jsMap); ok && name != "values" {
			c.m.unsupported(c.at, "lodash."+name+"() of a Map or Set")
		}
		for k, v := range c.named(c.arg(0)) {
			if name != "values" {
				v = &jsList{items: []any{k, v}}
			}
			out.items = append(out.items, v)
		}
		return out
	case "filter", "reject":
		f, out := c.iteratee(1), &jsList{}
		for k, v := range c.each(c.arg(0)) {
			if truthy(f(v, k, c.collection())) == (name == "filter") {
				out.items = append(out.items, v)
			}
		}
		return out
	case "flatMap", "flatMapDeep", "flatMapDepth", "map":
		f, out := c.iteratee(1), &jsList{}
		for k, v := range c.each(c.arg(0)) {
			out.items = append(out.items, f(v, k, c.collection()))
		}
		if name != "map" {
			out.items = c.flat(nil, out.items, c.levels(name, 2))
		}
		return out
	case "flatten", "flattenDeep", "flattenDepth":
		return &jsList{items: c.flat(nil, c.list(0), c.levels(name, 1))}
	case "flow", "flowRight":
		fs := c.flat(nil, c.args, 1)
		for _, f := range fs {
			c.mustCall(f)
		}
		if name == "flowRight" {
			slices.Reverse(fs)
		}
		return lodashNative("", func(c *jsCall) any {
			args := c.args
			for _, f := range fs {
				args = []any{c.m.callWith(c.at, f, c.this, args)}
			}
			return append(slices.Clip(args), nil)[0]
		})
	case "fromPairs":
		out := ownObj()
		for _, pair := range c.list(0) {
			if isNullish(pair) {
				c.m.fail(c.at, "lodash.fromPairs() needs pairs of a key and a value")
			}
			c.m.setProperty(c.at, out, c.m.propertyKey(c.at, c.m.property(pair, "0", c.at)), c.m.property(pair, "1", c.at), false)
		}
		return out
	case "countBy", "groupBy", "keyBy":
		f, out := c.iteratee(1), ownObj()
		for _, v := range c.each(c.arg(0)) {
			k := c.m.propertyKey(c.at, f(v))
			switch name {
			case "countBy":
				n, _ := out.lookup(k).(float64)
				v = n + 1
			case "groupBy":
				group, ok := out.lookup(k).(*jsList)
				if ok {
					group.items = append(group.items, v)
					continue
				}
				v = &jsList{items: []any{v}}
			}
			c.give(out, k, v)
		}
		return out
	case "intersection":
		var others []*jsMap
		for i := 1; i < len(c.args); i++ {
			others = append(others, c.set(c.list(i)))
		}
		return c.set(slices.DeleteFunc(slices.Clone(c.list(0)), func(v any) bool {
			return slices.ContainsFunc(others, func(s *jsMap) bool { return s.get(c, v) == nil })
		})).list()
	case "invert":
		out := ownObj()
		for k, v := range c.named(c.arg(0)) {
			if _, isList := listOf(v); !isList && isAnyObject(v) {
				c.m.unsupported(c.at, "lodash.invert() of an object with others inside")
			}
			c.give(out, c.m.propertyKey(c.at, v), k)
		}
		return out
	case "iteratee", "matches", "matchesProperty", "property":
		of := c.arg(0)
		switch {
		case name == "iteratee" && isFunction(of):
			return of
		case name == "matches":
			of = c.clone(of, map[any]any{})
		case name == "matchesProperty":
			of = &jsList{items: []any{of, c.clone(c.arg(1), map[any]any{})}}
		case name == "property":
			return lodashNative("", func(c *jsCall) any { return c.getPath(c.arg(0), c.pathNames(c.arg(0), of)) })
		case name == "iteratee":
			of = c.clone(of, map[any]any{})
		}
		f := c.iterateeOf(of)
		return lodashNative("", func(c *jsCall) any { return f(c.args...) })
	case "mapKeys", "mapValues":
		f, out := c.iteratee(1), ownObj()
		for k, v := range c.named(c.arg(0)) {
			if r := f(v, k, c.collection()); name == "mapValues" {
				v = r
			} else {
				k = c.m.propertyKey(c.at, r)
			}
			c.give(out, k, v)
		}
		return out
	case "memoize":
		f, key, known := c.arg(0), c.arg(1), c.set(nil)
		if c.mustCall(f); !isNullish(key) {
			c.mustCall(key)
		}
		known.set = false
		made := lodashNative("memoized", func(c *jsCall) any {
			k := c.arg(0)
			if !isNullish(key) {
				k = c.m.callWith(c.at, key, c.this, c.args)
			}
			if e := known.get(c, k); e != nil {
				return e.value
			}
			v := c.m.callWith(c.at, f, c.this, c.args)
			known.put(c, k, v)
			return v
		})
		made.names = append(slices.Clip(made.names), "cache")
		return made
	case "mixin":
		from, ok := c.arg(0).(*Obj)
		all := c.m.run.lodash
		if !ok || len(c.args) > 1 || all == nil || c.this != any(all) {
			c.m.unsupported(c.at, "lodash.mixin() with these arguments")
		}
		for k, f := range c.named(from) {
			if !isFunction(f) || slices.Contains(lodashNames, k) {
				c.m.unsupported(c.at, "lodash.mixin() of "+k)
			}
			all.props.Set(k, f)
		}
		return all
	case "negate", "once":
		f, called := c.arg(0), false
		var result any
		c.mustCall(f)
		return lodashNative("", func(c *jsCall) any {
			if name == "negate" {
				return !truthy(c.m.callWith(c.at, f, c.this, c.args))
			}
			if !called {
				called = true
				result = c.m.callWith(c.at, f, c.this, c.args)
			}
			return result
		})
	case "omit":
		of, out := c.arg(0), ownObj()
		c.onlyOwn(of)
		c.copyEach(of, func(name string, v any) { c.put(out, name, v) })
		for _, path := range c.flat(nil, c.args[min(1, len(c.args)):], 1) {
			names := c.pathNames(of, path)
			if len(names) != 1 {
				c.m.unsupported(c.at, "lodash.omit() with a path into an object")
			}
			out.drop(names[0])
		}
		return out
	case "omitBy", "pickBy":
		f, out := c.iteratee(1), ownObj()
		c.onlyOwn(c.arg(0))
		c.copyEach(c.arg(0), func(k string, v any) {
			key := any(k)
			if isSymbol(k) {
				key = jsSymbol(k)
			}
			if truthy(f(v, key)) == (name == "pickBy") {
				c.put(out, k, v)
			}
		})
		return out
	case "orderBy", "sortBy":
		if isNullish(c.arg(0)) {
			return &jsList{}
		}
		if by := c.args[1:]; name == "sortBy" {
			if len(by) > 1 && c.isItem(0) {
				by = nil
			} else if len(by) > 2 && c.isItem(1) {
				by = by[:1]
			}
			return c.ordered(c.flat(nil, by, 1), nil)
		}
		listed := func(i int) []any {
			items, ok := listOf(c.arg(i))
			if !ok && !isNullish(c.arg(i)) {
				items = []any{c.arg(i)}
			}
			return items
		}
		orders := listed(2)
		if truthy(c.arg(3)) {
			orders = nil
		}
		return c.ordered(listed(1), orders)
	case "over":
		fs := c.flat(nil, c.args, 1)
		return lodashNative("", func(c *jsCall) any {
			out := &jsList{}
			for _, f := range fs {
				if isFunction(f) {
					out.items = append(out.items, c.m.callWith(c.at, f, c.this, c.args))
				} else {
					out.items = append(out.items, c.iterateeOf(f)(c.args...))
				}
			}
			return out
		})
	case "partition":
		f, yes, no := c.iteratee(1), &jsList{}, &jsList{}
		for _, v := range c.each(c.arg(0)) {
			if truthy(f(v)) {
				yes.items = append(yes.items, v)
			} else {
				no.items = append(no.items, v)
			}
		}
		return &jsList{items: []any{yes, no}}
	case "pick":
		of, out := c.arg(0), ownObj()
		if isNullish(of) {
			return out
		}
		for _, path := range c.flat(nil, c.args[1:], 1) {
			if names := c.pathNames(of, path); c.hasPath(of, names, true) {
				c.setPath(out, names, c.getPath(of, names))
			}
		}
		return out
	case "propertyOf":
		of := c.arg(0)
		return lodashNative("", func(c *jsCall) any { return c.getPath(of, c.pathNames(of, c.arg(0))) })
	case "range":
		if c.isItem(0) {
			c.args = c.args[:1]
		}
		start, end := 0.0, c.finite(0)
		if c.arg(1) != nil {
			start, end = end, c.finite(1)
		}
		step := c.finite(2)
		if c.arg(2) == nil {
			if step = -1; start < end {
				step = 1
			}
		}
		n := (end - start) / step
		if step == 0 {
			n = end - start
		}
		n = max(math.Ceil(n), 0)
		c.m.newItems(c.at, n)
		out := &jsList{items: make([]any, int(n))}
		for i := range out.items {
			out.items[i] = start
			start += step
		}
		return out
	case "set":
		if isAnyObject(c.arg(0)) {
			c.setPath(c.arg(0), c.pathNames(c.arg(0), c.arg(1)), c.arg(2))
		}
		return c.arg(0)
	case "sortedUniq", "sortedUniqBy":
		f, out := c.by(name), &jsList{}
		var last any
		for i, v := range c.list(0) {
			if k := f(v); i == 0 || !sameKey(k, last) {
				last = k
				out.items = append(out.items, positive(v))
			}
		}
		return out
	case "split":
		text, by, limit := c.text(0), c.arg(1), c.arg(2)
		if _, isNumber := limit.(float64); !isNumber && truthy(limit) && c.isItem(0) {
			by, limit = nil, nil
		}
		if _, ok := by.(*RegExp); !ok && !isNullish(by) {
			if by = c.toText(by); by == "" {
				c.ascii()
			}
		}
		return c.method(text, "split", by, limit)
	case "tap", "thru":
		result := c.m.call(c.at, c.arg(1), []any{c.arg(0)})
		if name == "tap" {
			return c.arg(0)
		}
		return result
	case "toArray":
		of := c.arg(0)
		if items, ok := itemsOf(of); ok {
			return &jsList{items: slices.Clone(items)}
		}
		switch x := of.(type) {
		case string:
			c.ascii()
		case *jsMap, *jsIter:
			return &jsList{items: slices.Clone(c.m.iterate(c.at, x))}
		case *Obj:
			if c.m.iterable(x) {
				return &jsList{items: c.m.iterate(c.at, x)}
			}
		}
		out := &jsList{}
		for _, v := range c.each(of) {
			out.items = append(out.items, v)
		}
		return out
	case "toPath":
		var names []string
		if _, ok := listOf(c.arg(0)); ok {
			names = c.pathNames(nil, c.arg(0))
		} else {
			names = c.splitPath(c.text(0))
		}
		return listOfTexts(names)
	case "transform":
		of, to, f := c.arg(0), c.arg(2), c.iteratee(1)
		_, isList := listOf(of)
		if isNullish(to) {
			if to = ownObj(); isList {
				to = &jsList{}
			} else if isAnyObject(of) && !c.isPlain(of) {
				c.m.unsupported(c.at, "lodash.transform() of such an object")
			}
		}
		if isList {
			for k, v := range c.each(of) {
				if f(to, v, k, of) == false {
					break
				}
			}
			return to
		}
		for k, v := range c.named(of) {
			if f(to, v, k, c.collection()) == false {
				break
			}
		}
		return to
	case "union", "uniq":
		all := c.list(0)
		for i := 1; name == "union" && i < len(c.args); i++ {
			all = append(slices.Clip(all), c.list(i)...)
		}
		return c.set(all).list()
	case "uniqBy":
		f, out, seen := c.iteratee(1), &jsList{}, c.set(nil)
		for _, v := range c.list(0) {
			if k := f(v); seen.get(c, k) == nil {
				seen.put(c, k, k)
				out.items = append(out.items, positive(v))
			}
		}
		return out
	case "unzip", "zip", "zipWith":
		groups := c.args
		if name == "unzip" {
			groups = c.list(0)
		}
		var f any
		if last := len(groups) - 1; name == "zipWith" && last > 0 && isFunction(groups[last]) {
			f, groups = groups[last], groups[:last]
		}
		var lists [][]any
		n := 0
		for _, group := range groups {
			if items, ok := itemsOf(group); ok {
				lists = append(lists, items)
				n = max(n, len(items))
			} else if isAnyObject(group) && c.isArrayLike(group) {
				c.m.unsupported(c.at, "lodash."+name+"() of an object with a length")
			}
		}
		out := &jsList{}
		for i := range n {
			row := make([]any, len(lists))
			for k, items := range lists {
				if i < len(items) {
					row[k] = items[i]
				}
			}
			c.m.grow(c.at, len(row), itemSize*len(row))
			if f != nil {
				out.items = append(out.items, c.m.call(c.at, f, row))
			} else {
				out.items = append(out.items, &jsList{items: row})
			}
		}
		return out
	case "words":
		if c.arg(1) == nil || truthy(c.arg(2)) {
			text := c.ascii()
			if strings.Contains(text, "'") {
				c.m.unsupported(c.at, "lodash.words() of a text with an apostrophe")
			}
			return listOfTexts(c.words(text, &lodashWords))
		}
		if found := c.method(c.text(0), "match", c.arg(1)); found != (jsread.Null{}) {
			return found
		}
		return &jsList{}
	case "zipObject":
		out, values := ownObj(), c.list(1)
		for i, k := range c.list(0) {
			var v any
			if i < len(values) {
				v = values[i]
			}
			c.put(out, c.m.propertyKey(c.at, k), v)
		}
		return out
	}
	return nil
}

func (c *jsCall) lodashEnd(name string) any {
	switch name {
	case "add", "divide", "multiply", "subtract":
		a, b := c.arg(0), c.arg(1)
		switch {
		case isAnyObject(a) || isAnyObject(b):
			c.m.unsupported(c.at, "lodash."+name+"() of an object")
		case a == nil && b == nil:
			if name == "divide" || name == "multiply" {
				return 1.0
			}
			return 0.0
		case a == nil:
			return b
		case b == nil:
			return a
		case isText(a) || isText(b):
			a, b = c.toText(a), c.toText(b)
		}
		return c.m.operate(c.at, map[string]string{"add": "+", "divide": "/", "multiply": "*", "subtract": "-"}[name], a, b)
	case "camelCase", "kebabCase", "lowerCase", "snakeCase", "startCase", "upperCase":
		return c.wordCase(name, &lodashWords)
	case "capitalize", "lowerFirst", "upperFirst":
		text := c.ascii()
		if text == "" {
			return text
		}
		switch first, rest := text[:1], text[1:]; name {
		case "capitalize":
			return strings.ToUpper(first) + strings.ToLower(rest)
		case "lowerFirst":
			return strings.ToLower(first) + rest
		default:
			return strings.ToUpper(first) + rest
		}
	case "ceil", "floor", "round":
		n, places := c.number(c.arg(0)), 0.0
		if !isNullish(c.arg(1)) {
			places = min(c.whole(1), 292)
		}
		f := func(n float64) float64 {
			return mathFunction(name)(&jsCall{m: c.m, at: c.at, args: []any{n}}).(float64)
		}
		if places == 0 || n != n {
			return f(n)
		} else if n-n != 0 {
			c.m.unsupported(c.at, "lodash."+name+"() of Infinity") // NaN for older versions
		}
		return c.shift(f(c.shift(n, places)), -places)
	case "clamp":
		n, lower, upper := c.number(c.arg(0)), c.arg(1), c.arg(2)
		if upper == nil {
			lower, upper = nil, lower
		}
		end := func(v any) float64 {
			if end := c.number(v); end == end {
				return end
			}
			return 0
		}
		if upper != nil && n > end(upper) {
			n = end(upper)
		}
		if lower != nil && n < end(lower) {
			n = end(lower)
		}
		return n
	case "clone":
		return c.shallow(c.arg(0))
	case "cloneDeep":
		if isFunction(c.arg(0)) {
			c.m.unsupported(c.at, "lodash.cloneDeep() of a function")
		}
		return c.clone(c.arg(0), map[any]any{})
	case "defaultTo":
		if v := c.arg(0); !isNullish(v) && v == v {
			return v
		}
		return c.arg(1)
	case "each", "eachRight", "forEach", "forEachRight":
		f, each := c.iteratee(1), c.each
		if strings.HasSuffix(name, "Right") {
			each = c.eachBack
		}
		for k, v := range each(c.arg(0)) {
			if f(v, k, c.collection()) == false {
				break
			}
		}
		return c.arg(0)
	case "endsWith", "startsWith":
		part, ok := c.arg(1).(string)
		if !ok || c.arg(2) != nil {
			c.m.unsupported(c.at, "lodash."+name+"() with these arguments")
		}
		if name == "endsWith" {
			return strings.HasSuffix(c.text(0), part)
		}
		return strings.HasPrefix(c.text(0), part)
	case "eq":
		return sameKey(c.arg(0), c.arg(1))
	case "escapeRegExp":
		return lodashEscaper.Replace(c.text(0))
	case "every", "some":
		if c.isItem(0) {
			c.args = c.args[:1]
		}
		f := c.iteratee(1)
		for k, v := range c.each(c.arg(0)) {
			if truthy(f(v, k, c.collection())) == (name == "some") {
				return name == "some"
			}
		}
		return name == "every"
	case "find", "findIndex", "findLast", "findLastIndex":
		f, each, isIndex := c.iteratee(1), c.each, strings.HasSuffix(name, "Index")
		if strings.Contains(name, "Last") {
			each = c.eachBack
		}
		if c.arg(2) != nil {
			c.m.unsupported(c.at, "lodash."+name+"() from a place in a list")
		}
		if isIndex {
			c.list(0)
		}
		for k, v := range each(c.arg(0)) {
			if truthy(f(v, k, c.arg(0))) {
				if isIndex {
					return k
				}
				return v
			}
		}
		if isIndex {
			return -1.0
		}
		return nil
	case "findKey":
		f := c.iteratee(1)
		for k, v := range c.named(c.arg(0)) {
			if truthy(f(v, k, c.collection())) {
				return k
			}
		}
		return nil
	case "first", "head", "last":
		switch items := c.list(0); {
		case len(items) == 0:
			return nil
		case name == "last":
			return items[len(items)-1]
		default:
			return items[0]
		}
	case "forIn", "forOwn":
		if name == "forIn" {
			c.onlyOwn(c.arg(0))
		}
		f := c.iteratee(1)
		for k, v := range c.named(c.arg(0)) {
			if f(v, k, c.collection()) == false {
				break
			}
		}
		return c.arg(0)
	case "get":
		if v := c.getPath(c.arg(0), c.pathNames(c.arg(0), c.arg(1))); v != nil {
			return v
		}
		return c.arg(2)
	case "gt", "gte", "lt", "lte":
		a, b := c.arg(0), c.arg(1)
		if !isText(a) || !isText(b) {
			a, b = c.number(a), c.number(b)
		}
		return c.m.operate(c.at, map[string]string{"gt": ">", "gte": ">=", "lt": "<", "lte": "<="}[name], a, b)
	case "has", "hasIn":
		return c.hasPath(c.arg(0), c.pathNames(c.arg(0), c.arg(1)), name == "hasIn")
	case "identity":
		return c.arg(0)
	case "inRange":
		n, start, end := c.number(c.arg(0)), 0.0, c.finite(1)
		if c.arg(2) != nil {
			start, end = end, c.finite(2)
		}
		return n >= min(start, end) && n < max(start, end)
	case "includes":
		if truthy(c.arg(2)) && !truthy(c.arg(3)) {
			c.m.unsupported(c.at, "lodash.includes() from a place in a list")
		}
		if text, ok := c.arg(0).(string); ok {
			return strings.Contains(text, c.str(1))
		}
		for _, v := range c.each(c.arg(0)) {
			if sameKey(v, c.arg(1)) {
				return true
			}
		}
		return false
	case "indexOf", "lastIndexOf":
		if c.arg(2) != nil || c.arg(1) == nil && name == "lastIndexOf" {
			c.m.unsupported(c.at, "lodash."+name+"() with these arguments")
		}
		at := -1.0
		for i, v := range c.list(0) {
			if sameKey(v, c.arg(1)) {
				if at = float64(i); name == "indexOf" {
					break
				}
			}
		}
		return at
	case "isEqual":
		return c.equal(c.arg(0), c.arg(1), false, map[any]any{})
	case "isMatch":
		return isNullish(c.arg(1)) || c.matches(c.arg(1))(c.arg(0)) == true
	case "join":
		sep := ","
		if c.arg(1) != nil {
			sep = c.str(1)
		}
		return c.m.join(c.at, c.list(0), sep)
	case "max", "maxBy", "min", "minBy":
		f, op := c.by(name), ">"
		if strings.HasPrefix(name, "min") {
			op = "<"
		}
		var best, bestOf any
		for _, v := range c.list(0) {
			n := f(v)
			_, isSymbol := n.(jsSymbol)
			if !isNullish(n) && (bestOf == nil && n == n && !isSymbol || bestOf != nil && c.m.operate(c.at, op, n, bestOf) == true) {
				best, bestOf = v, n
			}
		}
		return best
	case "mean", "meanBy", "sum", "sumBy":
		f, items := c.by(name), c.list(0)
		var sum any
		for _, v := range items {
			if n := f(v); sum == nil {
				sum = n
			} else if n != nil {
				sum = c.m.operate(c.at, "+", sum, n)
			}
		}
		switch {
		case strings.HasPrefix(name, "mean"):
			return c.m.num(c.at, sum) / float64(len(items))
		case len(items) == 0:
			return 0.0
		}
		return sum
	case "noop":
		return nil
	case "nth":
		items, n := c.list(0), c.whole(1)
		if n < 0 {
			n += float64(len(items))
		}
		if n < 0 || n >= float64(len(items)) {
			return nil
		}
		return items[int(n)]
	case "pad", "padEnd", "padStart":
		text, with := c.ascii(), " "
		if c.arg(2) != nil {
			if with = c.toText(c.arg(2)); !isASCII(with) {
				c.m.unsupported(c.at, "lodash."+name+"() with other letters than a to z")
			}
		}
		missing := max(c.whole(1)-float64(len(text)), 0)
		c.m.newItems(c.at, missing)
		fill := func(n float64) string {
			if with == "" {
				return ""
			}
			return strings.Repeat(with, int(n)/len(with)+1)[:int(n)]
		}
		switch name {
		case "padEnd":
			return text + fill(missing)
		case "padStart":
			return fill(missing) + text
		}
		return fill(math.Floor(missing/2)) + text + fill(math.Ceil(missing/2))
	case "parseInt":
		base := c.arg(1)
		if isNullish(base) || truthy(c.arg(2)) {
			base = 0.0
		}
		return (&jsCall{m: c.m, at: c.at, args: []any{c.text(0), base}}).parseInt()
	case "reduce", "reduceRight":
		f, result, started, each := c.iteratee(1), c.arg(2), len(c.args) > 2, c.each
		if name == "reduceRight" {
			each = c.eachBack
		}
		for k, v := range each(c.arg(0)) {
			if started {
				result = f(result, v, k, c.collection())
			} else {
				result, started = v, true
			}
		}
		return result
	case "repeat":
		text, n := c.text(0), 1.0
		if one := truthy(c.arg(2)) && c.isItem(0) || !truthy(c.arg(2)) && c.arg(1) == nil; !one {
			n = c.whole(1)
		}
		if n < 1 || n > maxSafeInteger {
			return ""
		}
		return c.method(text, "repeat", n)
	case "replace":
		if text := c.text(0); len(c.args) < 3 {
			return text
		} else {
			return c.method(text, "replace", c.args[1], c.args[2])
		}
	case "size":
		of := c.arg(0)
		if items, ok := itemsOf(of); ok {
			return float64(len(items))
		}
		switch x := of.(type) {
		case string:
			return float64(len(c.ascii()))
		case *jsMap:
			return float64(len(x.at))
		case *Obj:
			if c.hasLength(x) {
				return c.m.run.get(x, "length")
			}
		}
		return float64(len(c.names(of)))
	case "times":
		n := c.integer(0, 0)
		if n < 1 || n > maxSafeInteger {
			return &jsList{}
		}
		c.m.newItems(c.at, n)
		f, out := c.iteratee(1), &jsList{}
		for i := range int(n) {
			out.items = append(out.items, f(float64(i)))
		}
		return out
	case "toFinite":
		return c.finite(0)
	case "toInteger":
		return c.whole(0)
	case "toLower":
		return c.method(c.text(0), "toLowerCase")
	case "toNumber":
		return c.number(c.arg(0))
	case "toString":
		return c.text(0)
	case "toUpper":
		return c.method(c.text(0), "toUpperCase")
	case "trim", "trimEnd", "trimStart":
		text, cut := c.text(0), isJSSpaceRune
		if c.arg(1) != nil && !truthy(c.arg(2)) {
			letters := c.toText(c.arg(1))
			if c.ascii(); !isASCII(letters) {
				c.m.unsupported(c.at, "lodash."+name+"() of other letters than a to z")
			}
			cut = func(r rune) bool { return strings.ContainsRune(letters, r) }
		}
		if name != "trimEnd" {
			text = strings.TrimLeftFunc(text, cut)
		}
		if name != "trimStart" {
			text = strings.TrimRightFunc(text, cut)
		}
		return text
	}
	return c.lodashIs(name)
}

// lodashIs says what the argument is.
func (c *jsCall) lodashIs(name string) bool {
	v := c.arg(0)
	if slices.Contains([]string{"isBoolean", "isNaN", "isNumber", "isString", "isSymbol"}, name) {
		v = unboxed(v)
	}
	n, isNumber := v.(float64)
	items, isList := listOf(v)
	switch name {
	case "isArguments":
		_, ok := v.(*jsArguments)
		return ok
	case "isArray":
		return isList
	case "isArrayLike":
		return c.isArrayLike(v)
	case "isArrayLikeObject":
		return isAnyObject(v) && c.isArrayLike(v)
	case "isBoolean":
		return v == true || v == false
	case "isDate", "isError":
		o, ok := v.(*Obj)
		if h, isHost := v.(*jsHost); isHost && h.name != jsErrorName || ok && name == "isError" && inheritsMore(o) && !o.js.isError {
			c.m.unsupported(c.at, "lodash."+name+"() of such an object")
		} else if isHost {
			return name == "isError"
		}
		return ok && name == "isError" && o.js != nil && o.js.isError
	case "isEmpty":
		if x, ok := v.(*jsMap); ok {
			return len(x.at) == 0
		}
		return v == "" || isList && len(items) == 0 || !isList && !isText(v) && len(c.m.listed(c.at, v)) == 0
	case "isFinite":
		return isNumber && n-n == 0
	case "isFunction":
		return isFunction(v)
	case "isInteger":
		return isNumber && n-n == 0 && n == math.Trunc(n)
	case "isLength", "isSafeInteger":
		return isNumber && n == math.Trunc(n) && math.Abs(n) <= maxSafeInteger && (n >= 0 || name == "isSafeInteger")
	case "isMap", "isSet":
		x, ok := v.(*jsMap)
		return ok && !x.weak && x.set == (name == "isSet")
	case "isNaN":
		return isNumber && n != n
	case "isNil":
		return isNullish(v)
	case "isNull":
		return v == (jsread.Null{})
	case "isNumber":
		return isNumber
	case "isObject":
		return isAnyObject(v)
	case "isObjectLike":
		return isAnyObject(v) && !isFunction(v)
	case "isPlainObject":
		return c.isPlain(v)
	case "isRegExp":
		_, ok := v.(*RegExp)
		return ok
	case "isString":
		return isText(v)
	case "isSymbol":
		_, ok := v.(jsSymbol)
		return ok
	}
	return v == nil // isUndefined
}
