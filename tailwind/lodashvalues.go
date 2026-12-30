package tailwind

// What the functions of lodash are called with, and what they do with it.

import (
	"iter"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/jsread"
)

// ---- what the functions are called with ----

// each goes through a list, a text or an object as lodash does, with the index or the name of
// each value. How many there are is settled at the start, and a value is read when its
// turn comes. eachBack begins at the end.
func (c *jsCall) each(v any) iter.Seq2[any, any]     { return c.eachFrom(v, false) }
func (c *jsCall) eachBack(v any) iter.Seq2[any, any] { return c.eachFrom(v, true) }

func (c *jsCall) eachFrom(v any, end bool) iter.Seq2[any, any] {
	if o, ok := v.(*Obj); ok && c.hasLength(o) {
		c.m.unsupported(c.at, "lodash."+c.name+"() of an object with a length")
	}
	var n int
	var get func(i int) (key, value any)
	if items, ok := itemsOf(v); ok {
		n = len(items)
		get = func(i int) (key, value any) {
			if now, _ := itemsOf(v); i < len(now) {
				value = now[i]
			}
			return float64(i), value
		}
	} else if text, ok := v.(string); ok {
		units := c.m.units(c.at, text)
		n = units.len()
		get = func(i int) (key, value any) { return float64(i), c.m.cut(c.at, units, i, i+1) }
	} else {
		names := c.names(v)
		n = len(names)
		get = func(i int) (key, value any) { return names[i], c.valueAt(v, names[i]) }
	}
	return func(yield func(key, value any) bool) {
		for i := range n {
			if end {
				i = n - 1 - i
			}
			c.m.run.count(c.m, c.at)
			if !yield(get(i)) {
				return
			}
		}
	}
}

// collection is the first argument as a function gets it that is called for each value: lodash
// makes an object of a text.
func (c *jsCall) collection() any {
	if isText(c.arg(0)) {
		return &jsHost{name: "a text as an object"}
	}
	return c.arg(0)
}

// named goes through the properties of a value. Those of a list have the names "0", "1".
func (c *jsCall) named(v any) iter.Seq2[string, any] {
	names := c.names(v)
	return func(yield func(name string, value any) bool) {
		for _, name := range names {
			c.m.run.count(c.m, c.at)
			if !yield(name, c.valueAt(v, name)) {
				return
			}
		}
	}
}

func (c *jsCall) valueAt(v any, name string) any {
	value, _, _ := c.m.own(c.at, v, name)
	return c.m.read(c.at, v, value)
}

func (c *jsCall) names(v any) []string {
	c.notPrototype(v)
	var names []string
	var kvs []keyVal
	if l, ok := v.(*jsList); ok && l.holes { // to lodash nothing is left out
		for i := range l.items {
			names = append(names, strconv.Itoa(i))
		}
		kvs = forIn(c.m.run.props(l))
	} else {
		kvs = c.m.listed(c.at, v)
	}
	for _, kv := range kvs {
		names = append(names, kv.k)
	}
	return names
}

// copyEach calls f for the properties that lodash copies from a value.
func (c *jsCall) copyEach(from any, f func(name string, v any)) {
	if l, ok := from.(*jsList); ok && l.holes {
		for name, v := range c.named(l) {
			f(name, v)
		}
		return
	}
	c.notPrototype(from)
	c.m.copyEach(c.at, from, f)
}

// notPrototype stops for the prototype of a function, whose property constructor lodash
// does not list.
func (c *jsCall) notPrototype(v any) {
	o, ok := v.(*Obj)
	if !ok || !o.Has("constructor") {
		return
	}
	if f, ok := c.m.run.get(o, "constructor").(*jsFunc); ok && f.isConstructor() && f.prototype() == any(o) {
		c.m.unsupported(c.at, "lodash."+c.name+"() of the prototype of a function")
	}
}

// onlyOwn stops for an object of which lodash also takes the properties that it inherits.
func (c *jsCall) onlyOwn(v any) {
	if inheritsMore(v) && len(c.m.enumerable(c.at, v)) > len(c.m.listed(c.at, v)) {
		c.m.unsupported(c.at, "lodash."+c.name+"() of an object that inherits properties")
	}
}

// hasLength tells of the objects that lodash takes for a list.
func (c *jsCall) hasLength(o *Obj) bool {
	n, ok := c.m.run.get(o, "length").(float64)
	return ok && n >= 0 && n == math.Trunc(n)
}

// list is an argument that is a list, or missing.
func (c *jsCall) list(i int) []any {
	items, ok := itemsOf(c.arg(i))
	if !ok && !isNullish(c.arg(i)) {
		c.m.unsupported(c.at, "lodash."+c.name+"() of something that is no list")
	}
	c.m.grow(c.at, len(items), itemSize*len(items))
	return items
}

// isArrayLike tells of what lodash goes through by index.
func (c *jsCall) isArrayLike(v any) bool {
	if o, ok := v.(*Obj); ok {
		return c.hasLength(o)
	}
	if isHost(v) {
		c.m.unsupported(c.at, "lodash."+c.name+"() of such an object")
	}
	_, ok := itemsOf(v)
	return ok || isText(v)
}

// part is the items from a place up to another one. A negative place counts from the end.
func part(items []any, start, end float64) *jsList {
	n := float64(len(items))
	if start < 0 {
		start = max(n+start, 0)
	}
	if end = min(end, n); end < 0 {
		end += n
	}
	if start >= end {
		return &jsList{}
	}
	return &jsList{items: slices.Clone(items[int(start):int(end)])}
}

func listOfTexts(texts []string) *jsList {
	l := &jsList{items: make([]any, len(texts))}
	for i, text := range texts {
		l.items[i] = text
	}
	return l
}

// itemsOf is listOf for lodash, to which the arguments of a function are a list too.
func itemsOf(v any) ([]any, bool) {
	if a, ok := v.(*jsArguments); ok {
		return a.list(), true
	}
	return listOf(v)
}

// flat adds items to out. What a list has that is one of them is added in its place, up to
// so many levels.
func (c *jsCall) flat(out, items []any, levels float64) []any {
	if c.m.run.depth++; c.m.run.depth > maxCallDepth {
		c.m.unsupported(c.at, "lodash."+c.name+"() of lists that are nested so deeply")
	}
	defer func() { c.m.run.depth-- }()
	c.m.grow(c.at, len(items), itemSize*len(items))
	for _, v := range items {
		if inner, ok := itemsOf(v); ok && levels > 0 {
			out = c.flat(out, inner, levels-1)
		} else {
			out = append(out, v)
		}
	}
	return out
}

// levels is how deep a function goes into lists that are inside each other: all the way for a
// name with Deep, and for one with Depth as deep as the argument i says.
func (c *jsCall) levels(name string, i int) float64 {
	switch {
	case strings.HasSuffix(name, "Deep"):
		return math.Inf(1)
	case strings.HasSuffix(name, "Depth") && c.arg(i) != nil:
		return c.whole(i)
	}
	return 1
}

// set makes a Set, in which NaN and lists are found as lodash finds them.
func (c *jsCall) set(items []any) *jsMap {
	s := &jsMap{set: true, at: map[any]int{}}
	for _, v := range items {
		s.put(c, v, v)
	}
	return s
}

func (s *jsMap) list() *jsList {
	out := &jsList{}
	for _, e := range s.entries {
		out.items = append(out.items, e.key)
	}
	return out
}

// positive makes 0 of -0.
func positive(v any) any {
	if v == 0.0 {
		return 0.0
	}
	return v
}

// iteratee is the function that lodash makes of an argument.
func (c *jsCall) iteratee(i int) func(args ...any) any { return c.iterateeOf(c.arg(i)) }

// by is iteratee(1) for maxBy() and the like. For max() the value itself counts.
func (c *jsCall) by(name string) func(args ...any) any {
	if strings.HasSuffix(name, "By") {
		return c.iteratee(1)
	}
	return c.iterateeOf(nil)
}

// mustCall stops for what is no function.
func (c *jsCall) mustCall(f any) {
	if !isFunction(f) {
		c.m.fail(c.at, "lodash.%s() needs a function", c.name)
	}
}

// method calls a method of a value: c.method("a b", "split", " ").
func (c *jsCall) method(of any, name string, args ...any) any {
	return c.m.callWith(c.at, c.m.property(of, name, c.at), of, args)
}

// isItem reports whether the arguments from i on are those that a function gets for each
// value: the value, its name or index, and what has it. Then only the first one counts, as in
// _.reduce(list, _.merge, {}).
func (c *jsCall) isItem(i int) bool {
	of := c.arg(i + 2)
	if isHost(of) {
		c.m.unsupported(c.at, "lodash."+c.name+"() with these arguments")
	}
	if !isObject(of) {
		return false
	}
	if n, ok := c.arg(i + 1).(float64); ok {
		list, _ := listOf(of)
		return n >= 0 && n < float64(len(list)) && n == math.Trunc(n) && sameKey(c.m.read(c.at, of, list[int(n)]), c.arg(i))
	}
	name, ok := c.arg(i + 1).(string)
	if !ok {
		return false
	}
	v, _, ok := c.m.own(c.at, of, name)
	return ok && sameKey(c.m.read(c.at, of, v), c.arg(i))
}

// target is the object that a function changes, and sources are those that it takes the
// properties from.
func (c *jsCall) target() any {
	v := c.arg(0)
	if isNullish(v) {
		return ownObj()
	}
	if !isAnyObject(v) {
		c.m.unsupported(c.at, "lodash."+c.name+"() for a value that is no object")
	}
	return v
}

func (c *jsCall) sources() []any {
	if len(c.args) > 3 && c.isItem(1) {
		return c.args[1:2]
	}
	return c.args[min(1, len(c.args)):]
}

// put sets a property, unless it has this value.
func (c *jsCall) put(to any, name string, v any) {
	if old, _, ok := c.m.own(c.at, to, name); !ok || !sameKey(c.m.read(c.at, to, old), v) {
		c.give(to, name, v)
	}
}

func (c *jsCall) give(to any, name string, v any) {
	if name == "__proto__" { // to lodash that is a name as any other
		c.m.unsupported(c.at, "a property with the name __proto__")
	}
	c.m.setProperty(c.at, to, name, v, false)
}

// ---- paths ----

var (
	lodashWord     = RegExp{Source: `^\w*$`}
	lodashDeepPath = RegExp{Source: `\.|\[(?:[^[\]]*|(["'])(?:(?!\1)[^\\]|\\.)*?\1)\]`}
	lodashPathName = RegExp{Source: `[^.[\]]+|\[(?:(-?\d+(?:\.\d+)?)|(["'])((?:(?!\2)[^\\]|\\.)*?)\2)\]|(?=(?:\.|\[\])(?:\.|\[\]|$))`, Flags: "g"}
)

// pathNames lists the names in a path, which is a list of them or a text such as "a.b[0]". If of
// has a property with the whole text as its name, it is that one.
func (c *jsCall) pathNames(of, path any) []string {
	items, ok := listOf(path)
	if text, isText := path.(string); isText {
		word, deep := c.m.search(c.at, &lodashWord, text), c.m.search(c.at, &lodashDeepPath, text)
		if word.from(0) == nil && deep.from(0) != nil {
			has := false
			if h, ok := of.(*jsHost); isAnyObject(of) && !(ok && h.node != nil) {
				_, _, has = c.m.own(c.at, of, text)
			}
			if !has {
				return c.splitPath(text)
			}
		}
	} else if !ok && isAnyObject(path) {
		c.m.unsupported(c.at, "lodash."+c.name+"() with an object as a path")
	}
	if !ok {
		items = []any{path}
	}
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = c.m.propertyKey(c.at, item)
		if n, ok := item.(float64); ok && n == 0 && math.Signbit(n) {
			names[i] = "-0"
		}
	}
	c.m.grow(c.at, len(names), itemSize*len(names))
	return names
}

func (c *jsCall) splitPath(path string) (names []string) {
	if strings.HasPrefix(path, ".") {
		names = append(names, "")
	}
	s := c.m.search(c.at, &lodashPathName, path)
	for found := range s.all(0) {
		name := s.group(found)
		if s.group(found[4:]) != nil { // in quotes
			name = strings.NewReplacer(`\\`, `\`, `\`, "").Replace(s.group(found[6:]).(string))
		} else if number := s.group(found[2:]); number != nil {
			name = number
		}
		names = append(names, name.(string))
	}
	return names
}

func (c *jsCall) getPath(of any, names []string) any {
	for _, name := range names {
		if isNullish(of) {
			return nil
		}
		of = c.m.property(of, name, c.at)
	}
	if len(names) == 0 {
		return nil
	}
	return of
}

// hasPath reports whether there is something at the path, by itself or also from the
// prototype of an object.
func (c *jsCall) hasPath(of any, names []string, inherited bool) bool {
	for k, name := range names {
		has := false
		switch {
		case isNullish(of):
		case isAnyObject(of):
			_, _, has = c.m.own(c.at, of, name)
			has = has || inherited && c.m.inherits(c.at, of, name)
			if l, ok := of.(*jsList); ok && k == len(names)-1 { // at the end also what was left out
				i, isIndex := isArrayIndex(name)
				has = has || isIndex && i < uint64(len(l.items))
			}
		case inherited:
			has = c.m.property(of, name, c.at) != nil
		case isText(of):
			_, _, has = c.m.own(c.at, of, name)
		}
		if !has {
			return false
		}
		of = c.m.property(of, name, c.at)
	}
	return len(names) > 0
}

// setPath makes the objects on the way that are not there yet. Before an index that is a list.
func (c *jsCall) setPath(of any, names []string, v any) {
	for i, name := range names {
		if isNullish(of) || slices.Contains([]string{"__proto__", "constructor", "prototype"}, name) {
			return
		}
		next := v
		if i < len(names)-1 {
			if next = c.m.property(of, name, c.at); !isAnyObject(next) {
				if next = ownObj(); isIndex(names[i+1]) {
					next = &jsList{}
				}
			}
		}
		c.put(of, name, next)
		of = c.m.property(of, name, c.at)
	}
}

// ---- numbers ----

const maxSafeInteger = 1<<53 - 1

// number is _.toNumber(v).
func (c *jsCall) number(v any) float64 {
	if _, ok := v.(jsSymbol); ok || isFunction(v) {
		return math.NaN()
	}
	return c.m.num(c.at, v)
}

// finite is _.toFinite() of an argument: 0 for what is no number.
func (c *jsCall) finite(i int) float64 {
	n := c.number(c.arg(i))
	if n != n {
		return 0
	}
	return min(max(n, -math.MaxFloat64), math.MaxFloat64)
}

// whole is _.toInteger() of an argument.
func (c *jsCall) whole(i int) float64 {
	n := c.finite(i)
	if rest := math.Mod(n, 1); rest != 0 {
		return n - rest
	}
	return n
}

// count is how many items a function takes or leaves: one without an argument, and when it is
// called for each item of a list.
func (c *jsCall) count() float64 {
	if c.arg(1) == nil || truthy(c.arg(2)) {
		return 1
	}
	return c.whole(1)
}

// shift moves the point in a number by some places. lodash does it in the text, where 1.005 is
// "1.005e2" then.
func (c *jsCall) shift(n, places float64) float64 {
	digits, exponent, _ := strings.Cut(c.toText(n), "e")
	return c.m.num(c.at, digits+"e"+c.m.str(c.at, c.m.num(c.at, exponent)+places))
}

// ---- texts ----

// text is an argument as a text. Without one it is empty.
func (c *jsCall) text(i int) string {
	if isNullish(c.arg(i)) {
		return ""
	}
	s := c.toText(c.arg(i))
	c.m.grow(c.at, len(s), 4*len(s))
	return s
}

// toText is a value as a text, as lodash has it: with the sign of -0, and "null" for null in a
// list.
func (c *jsCall) toText(v any) string {
	if items, ok := listOf(v); ok {
		if c.m.run.depth++; c.m.run.depth > maxCallDepth {
			c.m.unsupported(c.at, "lodash."+c.name+"() of lists that are nested so deeply")
		}
		defer func() { c.m.run.depth-- }()
		texts := make([]string, len(items))
		for i, item := range items {
			texts[i] = c.toText(item)
		}
		text := strings.Join(texts, ",")
		c.m.grow(c.at, len(text), itemSize*len(items)+len(text))
		return text
	}
	if _, ok := v.(*jsProxy); ok {
		c.m.unsupported(c.at, "lodash."+c.name+"() of a Proxy")
	}
	v = c.m.primitive(c.at, v)
	if n, ok := v.(float64); ok && n == 0 && math.Signbit(n) {
		return "-0"
	}
	return c.m.str(c.at, v)
}

// lodashEscaper is for _.escapeRegExp().
var lodashEscaper = func() *strings.Replacer {
	var pairs []string
	for _, letter := range `\^$.*+?()[]{}|` {
		pairs = append(pairs, string(letter), `\`+string(letter))
	}
	return strings.NewReplacer(pairs...)
}()

// ascii is text(0) for functions that go by letters.
func (c *jsCall) ascii() string {
	s := c.text(0)
	if strings.ContainsFunc(s, func(r rune) bool { return r >= utf8.RuneSelf }) {
		c.m.unsupported(c.at, "lodash."+c.name+"() of a text that has other letters than a to z")
	}
	return s
}

// lodashWords finds the words in a text: "fooBar2ndXML" has "foo", "Bar", "2nd" and "XML". lodash's
// own expression is this one for texts in ASCII. For lodashFirstWords "2" and "nd" are two words, as
// for the packages with one function.
var (
	lodashWords = RegExp{Flags: "g", Source: lodashLetters + `|\d*(?:1ST|2ND|3RD|(?![123])\dTH)(?=\b|[a-z_])` +
		`|\d*(?:1st|2nd|3rd|(?![123])\dth)(?=\b|[A-Z_])|\d+`}
	lodashFirstWords = RegExp{Flags: "g", Source: lodashLetters + `|\d+`}
)

const lodashLetters = `[A-Z]?[a-z]+(?=[\x00-\x2f\x3a-\x40\x5b-\x60\x7b-\x7f]|[A-Z]|$)` +
	`|[A-Z]+(?=[\x00-\x2f\x3a-\x40\x5b-\x60\x7b-\x7f]|[A-Z][a-z]|$)|[A-Z]?[a-z]+|[A-Z]+`

func (c *jsCall) words(text string, find *RegExp) (words []string) {
	c.m.run.steps += len(text)
	s := c.m.search(c.at, find, text)
	for found := range s.all(0) {
		words = append(words, s.group(found).(string))
	}
	return words
}

func (c *jsCall) wordCase(name string, find *RegExp) string {
	words := c.words(strings.ReplaceAll(c.ascii(), "'", ""), find)
	for i, word := range words {
		switch lower := strings.ToLower(word); {
		case name == "startCase" || name == "camelCase" && i > 0:
			if name == "camelCase" {
				word = lower
			}
			word = strings.ToUpper(word[:1]) + word[1:]
		case name == "upperCase":
			word = strings.ToUpper(word)
		default:
			word = lower
		}
		words[i] = word
	}
	between, ok := map[string]string{"camelCase": "", "kebabCase": "-", "snakeCase": "_"}[name]
	if !ok {
		between = " "
	}
	return strings.Join(words, between)
}

// ---- objects ----

// isAnyObject reports whether v is more than a simple value. A function is an object too.
func isAnyObject(v any) bool {
	kind := jsTypeof(v)
	return (kind == "object" || kind == "function") && v != (jsread.Null{})
}

// isPlain is isPlainObject(): v is an object as { a: 1 } makes it.
func (c *jsCall) isPlain(v any) bool {
	switch x := behind(v).(type) {
	case *Obj:
		_, tagged := x.prop(tagName)
		if inheritsMore(x) && x.js.proto != (jsread.Null{}) {
			if class, _ := c.m.run.props(x.js.proto).prop("constructor"); isLibrary(class, "Object") {
				c.m.unsupported(c.at, "lodash."+c.name+"() with such an object")
			}
			return false
		}
		return !(tagged && x.attrs(tagName)&readOnly != 0)
	case *jsHost, *jsExports:
		c.m.unsupported(c.at, "lodash."+c.name+"() with such an object")
	}
	return false
}

// emptyCopy is what lodash puts copies of the items of a list into. Of the list's own
// properties it has only those of a match.
func (c *jsCall) emptyCopy(list any) *jsList {
	out := &jsList{}
	if l, ok := list.(*jsList); ok && len(l.items) > 0 && isText(l.items[0]) && c.m.has(c.at, l, "index") {
		out.props = ownObj("index", c.m.property(l, "index", c.at), "input", c.m.property(l, "input", c.at))
	}
	return out
}

// shallow is _.clone(v): what is inside stays the same.
func (c *jsCall) shallow(v any) any {
	if items, ok := listOf(v); ok {
		out := c.emptyCopy(v)
		out.items = slices.Clone(items)
		return out
	}
	if _, ok := v.(*Obj); isAnyObject(v) && (!ok || !c.isPlain(v)) {
		c.m.unsupported(c.at, "lodash.clone() of such an object")
	} else if !ok {
		return v
	}
	out := ownObj()
	c.m.copyEach(c.at, v, func(name string, v any) { c.put(out, name, v) })
	return out
}

// lodashMerge is one call of merge(), mergeWith() or defaultsDeep().
type lodashMerge struct {
	*jsCall
	// customize gives another value for a property, or undefined. It gets the old value, the
	// new one, the name, and the two objects.
	customize func(args ...any) any
	inside    map[any]any // what the objects go into that are being merged
}

func (g *lodashMerge) merge(to, from any) {
	if sameValue(to, from) {
		return
	}
	if g.m.run.depth++; g.m.run.depth > maxCallDepth {
		g.m.unsupported(g.at, "lodash."+g.name+"() of objects that are nested so deeply")
	}
	defer func() { g.m.run.depth-- }()
	g.onlyOwn(from)
	for name, v := range g.named(from) {
		if name == "constructor" {
			g.m.unsupported(g.at, "lodash."+g.name+"() of an object with a constructor")
		}
		g.property(to, name, v, from)
	}
}

func (g *lodashMerge) property(to any, name string, v, from any) {
	old := g.m.property(to, name, g.at)
	next, ok := g.inside[identity(v)]
	if !ok && g.customize != nil {
		next = g.customize(old, v, name, to, from, &jsHost{name: "lodash's stack"})
	}
	if !ok && next == nil {
		var isPart bool
		if next, isPart = g.place(old, v); isPart {
			g.into(next, v)
		}
	}
	_, _, has := g.m.own(g.at, to, name)
	if has {
		old = g.m.property(to, name, g.at)
	}
	if next == nil && !has && !g.m.inherits(g.at, to, name) || next != nil && !sameKey(old, next) {
		g.m.setProperty(g.at, to, name, next, false)
	}
}

// into merges v into the object that takes its place.
func (g *lodashMerge) into(place, v any) {
	key := identity(v)
	g.inside[key] = place
	g.merge(place, v)
	delete(g.inside, key)
}

// place is what a property becomes that v is merged into. If that is only the object for the
// properties of v, isPart says so: it is the old value, or a new one.
func (g *lodashMerge) place(old, v any) (next any, isPart bool) {
	for _, v := range []any{old, v} {
		if _, ok := v.(*jsArguments); ok {
			g.m.unsupported(g.at, "lodash."+g.name+"() of the arguments of a function")
		}
	}
	if _, isList := listOf(v); isList {
		if _, isList := listOf(old); isList {
			return old, true
		}
		if o, ok := old.(*Obj); ok && g.hasLength(o) {
			g.m.unsupported(g.at, "lodash."+g.name+"() of a list into an object with a length")
		}
		return &jsList{}, true
	}
	if !isAnyObject(v) || !g.isPlain(v) {
		return v, false
	}
	if isAnyObject(old) && !isFunction(old) {
		return old, true
	}
	return ownObj(), true
}

// clone is cloneDeep(). seen has the copies that were made.
func (c *jsCall) clone(v any, seen map[any]any) any {
	if !isAnyObject(v) || isFunction(v) {
		return v
	}
	key := identity(v)
	if copied, ok := seen[key]; ok && key != nil {
		return copied
	}
	if c.m.run.depth++; c.m.run.depth > maxCallDepth {
		c.m.unsupported(c.at, "lodash.cloneDeep() of objects that are nested so deeply")
	}
	defer func() { c.m.run.depth-- }()
	if items, ok := listOf(v); ok {
		out := c.emptyCopy(v)
		seen[key] = out
		for _, item := range items {
			out.items = append(out.items, c.clone(item, seen))
		}
		c.m.grow(c.at, len(items), itemSize*len(items))
		return out
	}
	if o, ok := v.(*Obj); ok && c.isPlain(o) {
		out := ownObj()
		seen[key] = out
		c.m.copyEach(c.at, o, func(name string, v any) { c.put(out, name, c.clone(v, seen)) })
		return out
	}
	if r, ok := v.(*RegExp); ok {
		copied := *r
		return &copied
	}
	c.m.unsupported(c.at, "lodash.cloneDeep() of such an object")
	return nil
}
