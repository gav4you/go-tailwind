package tailwind

// lodash 4, as far as plugins and configs use it (https://lodash.com, with the licence
// in licenses/lodash.txt). Its own file needs a JavaScript engine before anything of it
// can be used. These functions give what lodash's give, for the values that configs
// have. The others are there too, but need the engine when they are called.

import (
	"iter"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// lodashVersion is the version that the functions are compared with.
const lodashVersion = "4.18.1"

// lodashNames are the names of all functions in lodash 4.
var lodashNames = strings.Fields(`after ary assign assignIn assignInWith assignWith at before bind bindAll bindKey castArray chain chunk
	compact concat cond conforms constant countBy create curry curryRight debounce defaults defaultsDeep defer delay difference
	differenceBy differenceWith drop dropRight dropRightWhile dropWhile fill filter flatMap flatMapDeep flatMapDepth flatten
	flattenDeep flattenDepth flip flow flowRight fromPairs functions functionsIn groupBy initial intersection intersectionBy
	intersectionWith invert invertBy invokeMap iteratee keyBy keys keysIn map mapKeys mapValues matches matchesProperty memoize
	merge mergeWith method methodOf mixin negate nthArg omit omitBy once orderBy over overArgs overEvery overSome partial
	partialRight partition pick pickBy property propertyOf pull pullAll pullAllBy pullAllWith pullAt range rangeRight rearg reject
	remove rest reverse sampleSize set setWith shuffle slice sortBy sortedUniq sortedUniqBy split spread tail take takeRight
	takeRightWhile takeWhile tap throttle thru toArray toPairs toPairsIn toPath toPlainObject transform unary union unionBy
	unionWith uniq uniqBy uniqWith unset unzip unzipWith update updateWith values valuesIn without words wrap xor xorBy xorWith
	zip zipObject zipObjectDeep zipWith entries entriesIn extend extendWith add attempt camelCase capitalize ceil clamp clone
	cloneDeep cloneDeepWith cloneWith conformsTo deburr defaultTo divide endsWith eq escape escapeRegExp every find findIndex
	findKey findLast findLastIndex findLastKey floor forEach forEachRight forIn forInRight forOwn forOwnRight get gt gte has hasIn
	head identity includes indexOf inRange invoke isArguments isArray isArrayBuffer isArrayLike isArrayLikeObject isBoolean
	isBuffer isDate isElement isEmpty isEqual isEqualWith isError isFinite isFunction isInteger isLength isMap isMatch isMatchWith
	isNaN isNative isNil isNull isNumber isObject isObjectLike isPlainObject isRegExp isSafeInteger isSet isString isSymbol
	isTypedArray isUndefined isWeakMap isWeakSet join kebabCase last lastIndexOf lowerCase lowerFirst lt lte max maxBy mean meanBy
	min minBy stubArray stubFalse stubObject stubString stubTrue multiply nth noConflict noop now pad padEnd padStart parseInt
	random reduce reduceRight repeat replace result round runInContext sample size snakeCase some sortedIndex sortedIndexBy
	sortedIndexOf sortedLastIndex sortedLastIndexBy sortedLastIndexOf startCase startsWith subtract sum sumBy template times
	toFinite toInteger toLength toLower toNumber toSafeInteger toString toUpper trim trimEnd trimStart truncate unescape uniqueId
	upperCase upperFirst each eachRight first`)

// lodashVersions are the versions of lodash that these functions are the same for. Before them
// merge() put the properties of an object into a function that was there, where Tailwind
// doesn't see them.
var lodashVersions = lazyregexp.New(`^4\.(17\.(1[1-9]|[2-9]\d)|1[89]\.|[2-9]\d\.)|^$`)

// lodashPackages are the packages with one function, and their versions that give the same.
var lodashPackages = strings.Fields(`assign@4.2.0 camelcase@4.3.0 capitalize@4.2.1 castarray@4.4.0 clonedeep@4.5.0 defaults@4.2.0
	defaultsdeep@4.6.1 defaultto@4.14.0 difference@4.5.0 endswith@4.2.1 every@4.6.0 filter@4.6.0 find@4.6.0 flatmap@4.5.0
	flatten@4.4.0 flattendeep@4.4.0 foreach@4.5.0 frompairs@4.0.1 get@4.4.2 groupby@4.6.0 has@4.5.2 head@4.0.1 includes@4.3.0
	intersection@4.4.0 isempty@4.4.0 isinteger@4.0.4 isnil@4.0.0 isobjectlike@4.0.0 isplainobject@4.0.6 isregexp@4.0.1
	isstring@4.0.1 join@4.0.1 kebabcase@4.1.1 keyby@4.6.0 keys@4.2.0 lowercase@4.3.0 lowerfirst@4.3.1 map@4.6.0 mapkeys@4.6.0
	mapvalues@4.6.0 merge@4.6.2 mergewith@4.6.2 omit@4.18.0 omitby@4.6.0 over@4.7.0 partition@4.6.0 pickby@4.6.0 reduce@4.6.0
	reject@4.6.0 set@4.3.2 snakecase@4.1.1 some@4.6.0 startcase@4.4.0 startswith@4.2.1 tail@4.1.1 topairs@4.3.0 topath@4.5.2
	trim@4.5.1 trim@4.18.0 union@4.6.0 uniq@4.5.0 uniqby@4.7.0 uppercase@4.3.0 upperfirst@4.3.1 values@4.3.0 without@4.4.0
	zipobject@4.1.3 zipobject@4.18.0`)

// lodash finds the module lodash, or one that is a single function of it: lodash/merge,
// or the package lodash.merge. A project need not have it installed.
func (m *jsModule) lodash(name string) (any, bool) {
	pkg, function, _ := strings.Cut(name, "/")
	of, single := strings.CutPrefix(pkg, "lodash.")
	if pkg != "lodash" && (!single || function != "") {
		return nil, false
	}
	version := jsmodule.ReadFile(m.run.readFile).Version(filepath.Dir(m.path), pkg)
	function = strings.TrimSuffix(function, ".js")
	switch {
	case single:
		if !slices.ContainsFunc(lodashPackages, func(p string) bool {
			return p == of+"@"+version || version == "" && strings.HasPrefix(p, of+"@")
		}) {
			return nil, false
		}
		function = lodashNames[slices.IndexFunc(lodashNames, func(name string) bool { return strings.ToLower(name) == of })]
	case !lodashVersions.MatchString(version):
		return nil, false
	case function == "", function == "lodash":
		return m.run.lodashModule(), true
	}
	f, _ := lodashFunction(function)
	if single && strings.HasSuffix(of, "case") {
		f = func(c *jsCall) any { return c.wordCase(function, &lodashFirstWords) }
	}
	return lodashNative(function, f), f != nil
}

// lodashModule is the function _, which has all the others.
func (r *jsRun) lodashModule() *jsNative {
	if r.lodash == nil {
		r.lodash = lodashNative("lodash", func(c *jsCall) any { return newChain(c.arg(0), false) })
		r.lodash.props = NewObj("templateSettings", &jsHost{name: "lodash.templateSettings"}, "VERSION", lodashVersion, "_", r.lodash)
		for _, name := range lodashNames {
			f := notHere("lodash." + name)
			if call, _ := lodashFunction(name); call != nil {
				f = lodashNative(name, call)
			}
			r.lodash.props.Set(name, f)
		}
	}
	return r.lodash
}

func lodashNative(name string, f func(c *jsCall) any) *jsNative {
	return &jsNative{name: name, names: sloppyFunction, call: func(c *jsCall) any {
		result := f(c)
		if items, ok := listOf(result); ok {
			c.m.grow(c.at, len(items), itemSize*len(items))
		}
		return result
	}}
}

// lodashSteps are the functions that a chain goes on after, as in _(list).map(f).value(): most
// give a list or an object. After one of lodashEnds it is over, unless _.chain() made it.
var (
	lodashSteps = strings.Fields(`assign castArray chain compact constant defaults defaultsDeep difference entries filter flatMap flatten
		flattenDeep fromPairs groupBy intersection keyBy keys map mapKeys mapValues merge mergeWith omit omitBy over partition pick
		pickBy range reject set tail tap thru toPairs toPath union uniq uniqBy values without zipObject`)
	lodashEnds = strings.Fields(`camelCase capitalize cloneDeep defaultTo each endsWith every find first forEach get has head identity
		includes isArray isBoolean isEmpty isFinite isFunction isInteger isNaN isNil isNull isNumber isObject isObjectLike isPlainObject
		isRegExp isString isUndefined join kebabCase last lowerCase lowerFirst noop reduce snakeCase some startCase startsWith times
		trim upperCase upperFirst`)
)

// lodashFunction finds one of them by its name. chains says that it is a step.
func lodashFunction(name string) (f func(c *jsCall) any, chains bool) {
	switch {
	case slices.Contains(lodashSteps, name):
		return func(c *jsCall) any { return c.lodashStep(name) }, true
	case slices.Contains(lodashEnds, name):
		return func(c *jsCall) any { return c.lodashEnd(name) }, false
	}
	return nil, false
}

func (c *jsCall) lodashStep(name string) any {
	switch name {
	case "assign":
		to := c.target()
		for _, from := range c.sources() {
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
	case "compact":
		return &jsList{items: slices.DeleteFunc(slices.Clone(c.list(0)), func(v any) bool { return !truthy(v) })}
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
			if truthy(f(v, k, c.arg(0))) == (name == "filter") {
				out.items = append(out.items, v)
			}
		}
		return out
	case "flatMap", "map":
		f, out := c.iteratee(1), &jsList{}
		for k, v := range c.each(c.arg(0)) {
			out.items = append(out.items, f(v, k, c.arg(0)))
		}
		if name == "flatMap" {
			out.items = c.flat(nil, out.items, 1)
		}
		return out
	case "flatten", "flattenDeep":
		levels := 1
		if name == "flattenDeep" {
			levels = maxConfigDepth
		}
		return &jsList{items: c.flat(nil, c.list(0), levels)}
	case "fromPairs":
		out := ownObj()
		for _, pair := range c.list(0) {
			if isNullish(pair) {
				c.m.fail(c.at, "lodash.fromPairs() needs pairs of a key and a value")
			}
			c.m.setProperty(c.at, out, c.m.propertyKey(c.at, c.m.property(pair, "0", c.at)), c.m.property(pair, "1", c.at), false)
		}
		return out
	case "groupBy", "keyBy":
		f, out := c.iteratee(1), ownObj()
		for _, v := range c.each(c.arg(0)) {
			k := c.m.propertyKey(c.at, f(v))
			if name == "groupBy" {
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
	case "mapKeys", "mapValues":
		f, out := c.iteratee(1), ownObj()
		for k, v := range c.named(c.arg(0)) {
			if r := f(v, k, c.arg(0)); name == "mapValues" {
				v = r
			} else {
				k = c.m.propertyKey(c.at, r)
			}
			c.give(out, k, v)
		}
		return out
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
	case "over":
		var fs []func(args ...any) any
		for _, f := range c.flat(nil, c.args, 1) {
			fs = append(fs, (&jsCall{name: name, m: c.m, at: c.at, args: []any{f}}).iteratee(0))
		}
		return lodashNative("", func(c *jsCall) any {
			out := &jsList{}
			for _, f := range fs {
				out.items = append(out.items, f(c.args...))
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
	case "range":
		if c.isItem(0) {
			c.args = c.args[:1]
		}
		number := func(i int) float64 {
			n := c.m.num(c.at, c.arg(i))
			if n != n {
				return 0
			}
			return min(max(n, -math.MaxFloat64), math.MaxFloat64)
		}
		start, end := 0.0, number(0)
		if c.arg(1) != nil {
			start, end = end, number(1)
		}
		step := number(2)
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
	case "tail":
		items := c.list(0)
		return &jsList{items: slices.Clone(items[min(1, len(items)):])}
	case "tap", "thru":
		result := c.m.call(c.at, c.arg(1), []any{c.arg(0)})
		if name == "tap" {
			return c.arg(0)
		}
		return result
	case "toPath":
		var names []string
		if _, ok := listOf(c.arg(0)); ok {
			names = c.pathNames(nil, c.arg(0))
		} else {
			names = c.splitPath(c.text(0))
		}
		return listOfTexts(names)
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
	case "each", "forEach":
		f := c.iteratee(1)
		for k, v := range c.each(c.arg(0)) {
			if f(v, k, c.arg(0)) == false {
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
	case "every", "some":
		if c.isItem(0) {
			c.args = c.args[:1]
		}
		f := c.iteratee(1)
		for k, v := range c.each(c.arg(0)) {
			if truthy(f(v, k, c.arg(0))) == (name == "some") {
				return name == "some"
			}
		}
		return name == "every"
	case "find":
		if c.arg(2) != nil {
			c.m.unsupported(c.at, "lodash.find() from a place in a list")
		}
		f := c.iteratee(1)
		for k, v := range c.each(c.arg(0)) {
			if truthy(f(v, k, c.arg(0))) {
				return v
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
	case "get":
		if v := c.getPath(c.arg(0), c.pathNames(c.arg(0), c.arg(1))); v != nil {
			return v
		}
		return c.arg(2)
	case "has":
		return c.hasPath(c.arg(0), c.pathNames(c.arg(0), c.arg(1)), false)
	case "identity":
		return c.arg(0)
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
	case "join":
		sep := ","
		if c.arg(1) != nil {
			sep = c.str(1)
		}
		return c.m.join(c.at, c.list(0), sep)
	case "noop":
		return nil
	case "reduce":
		f, result, started := c.iteratee(1), c.arg(2), len(c.args) > 2
		for k, v := range c.each(c.arg(0)) {
			if started {
				result = f(result, v, k, c.arg(0))
			} else {
				result, started = v, true
			}
		}
		return result
	case "times":
		n := c.integer(0, 0)
		if n < 1 || n > 1<<53-1 {
			return &jsList{}
		}
		c.m.newItems(c.at, n)
		f, out := c.iteratee(1), &jsList{}
		for i := range int(n) {
			out.items = append(out.items, f(float64(i)))
		}
		return out
	case "trim":
		if c.arg(1) != nil && !truthy(c.arg(2)) {
			c.m.unsupported(c.at, "lodash.trim() of other characters than space")
		}
		return jsTrim(c.text(0))
	}
	return c.lodashIs(name)
}

// lodashIs says what the argument is.
func (c *jsCall) lodashIs(name string) bool {
	v := c.arg(0)
	n, isNumber := v.(float64)
	items, isList := listOf(v)
	switch name {
	case "isArray":
		return isList
	case "isBoolean":
		return v == true || v == false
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
	}
	return v == nil // isUndefined
}

// ---- what the functions are called with ----

// each goes through a list or an object as lodash does, with the index or the name of
// each value. How many there are is settled at the start, and a value is read when its
// turn comes.
func (c *jsCall) each(v any) iter.Seq2[any, any] {
	if o, ok := v.(*Obj); ok && c.hasLength(o) {
		c.m.unsupported(c.at, "lodash."+c.name+"() of an object with a length")
	}
	return func(yield func(key, value any) bool) {
		if items, ok := itemsOf(v); ok {
			for i := range items {
				var item any
				if now, _ := itemsOf(v); i < len(now) {
					item = now[i]
				}
				if !yield(float64(i), item) {
					return
				}
			}
			return
		}
		for name, value := range c.named(v) {
			if !yield(name, value) {
				return
			}
		}
	}
}

// named goes through the properties of a value. Those of a list have the names "0", "1".
func (c *jsCall) named(v any) iter.Seq2[string, any] {
	names := c.names(v)
	return func(yield func(name string, value any) bool) {
		for _, name := range names {
			value, _, _ := c.m.own(c.at, v, name)
			if !yield(name, c.m.read(c.at, v, value)) {
				return
			}
		}
	}
}

func (c *jsCall) names(v any) []string {
	if isText(v) {
		c.m.unsupported(c.at, "lodash."+c.name+"() of a text")
	}
	c.notPrototype(v)
	var names []string
	var kvs []keyVal
	if l, ok := v.(*jsList); ok && l.holes && l.props == nil { // to lodash nothing is left out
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
	return items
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
func (c *jsCall) flat(out, items []any, levels int) []any {
	c.m.grow(c.at, len(items), itemSize*len(items))
	for _, v := range items {
		switch inner, ok := itemsOf(v); {
		case !ok || levels == 0 && c.name != "flattenDeep":
			out = append(out, v)
		case levels == 0:
			c.m.unsupported(c.at, "lodash.flattenDeep() of lists that are nested so deeply")
		default:
			out = c.flat(out, inner, levels-1)
		}
	}
	return out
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

// iteratee is the function that lodash makes of an argument. Without one it is the value
// itself that counts, and with a text the property at that path.
func (c *jsCall) iteratee(i int) func(args ...any) any {
	f := c.arg(i)
	if isFunction(f) {
		return func(args ...any) any { return c.m.call(c.at, f, args) }
	}
	if isAnyObject(f) {
		c.m.unsupported(c.at, "lodash."+c.name+"() with an object in place of a function")
	}
	return func(args ...any) any {
		var v any
		if len(args) > 0 {
			v = args[0]
		}
		if isNullish(f) {
			return v
		}
		return c.getPath(v, c.pathNames(v, f))
	}
}

// isItem reports whether the arguments from i on are those that a function gets for each
// value: the value, its name or index, and what has it. Then only the first one counts, as in
// _.reduce(list, _.merge, {}).
func (c *jsCall) isItem(i int) bool {
	of := c.arg(i + 2)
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
		if c.m.search(c.at, &lodashWord, text).from(0) == nil && c.m.search(c.at, &lodashDeepPath, text).from(0) != nil {
			has := false
			if isAnyObject(of) {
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
	return names
}

func (c *jsCall) splitPath(path string) (names []string) {
	if strings.HasPrefix(path, ".") {
		names = append(names, "")
	}
	s := c.m.search(c.at, &lodashPathName, path)
	for _, found := range s.all(0) {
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

// ---- texts ----

// text is an argument as a text. Without one it is empty.
func (c *jsCall) text(i int) string {
	v := c.arg(i)
	if isNullish(v) {
		return ""
	}
	if n, ok := v.(float64); isAnyObject(v) || ok && n == 0 && math.Signbit(n) {
		c.m.unsupported(c.at, "lodash."+c.name+"() of this value")
	}
	return c.m.str(c.at, v)
}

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

func (c *jsCall) wordCase(name string, find *RegExp) string {
	s := c.m.search(c.at, find, strings.ReplaceAll(c.ascii(), "'", ""))
	var words []string
	for i, found := range s.all(0) {
		word := s.group(found).(string)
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
		words = append(words, word)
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
	case *PluginDef:
		return true
	case *jsNamedPlugin:
		return !isFunction(x)
	case *jsHost, *jsExports:
		c.m.unsupported(c.at, "lodash."+c.name+"() with such an object")
	}
	return false
}

// copyPlugin is a copy of a plugin that is an object with a handler and a config.
func (c *jsCall) copyPlugin(v any) (any, bool) {
	switch x := v.(type) {
	case *PluginDef:
		copied := *x
		v = &copied
	case *jsNamedPlugin:
		copied := *x
		v = &copied
	default:
		return nil, false
	}
	return v, true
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
	if copied, ok := g.copyPlugin(v); ok {
		return copied, false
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
		out := &jsList{}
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
	if copied, ok := c.copyPlugin(v); ok {
		seen[key] = copied
		return copied
	}
	c.m.unsupported(c.at, "lodash.cloneDeep() of such an object")
	return nil
}

// ---- chains ----

// jsChain is what _(value) gives: the functions that are called on it run one after the
// other when its value is asked for.
type jsChain struct {
	value any
	steps []func(v any) any
	all   bool // from _.chain(): functions that lodashEnd finds are steps too
}

// newChain is _(value), or _.chain(value). A chain stays the same one.
func newChain(value any, all bool) *jsHost {
	if h, ok := value.(*jsHost); ok && h.chain != nil {
		h.chain.all = h.chain.all || all
		return h
	}
	return (&jsChain{value: value, all: all}).host()
}

func (w *jsChain) host() *jsHost { return &jsHost{name: "lodash()", chain: w, methods: w.method} }

func (w *jsChain) run() any {
	v := w.value
	for _, step := range w.steps {
		v = step(v)
	}
	return v
}

func (w *jsChain) method(name string) func(c *jsCall) any {
	switch name {
	case "value", "valueOf", "toJSON":
		return func(*jsCall) any { return w.run() }
	case "chain":
		return func(c *jsCall) any { return newChain(c.this, true) }
	case "find", "first", "head", "last", "tail":
		if len(w.steps) > 0 {
			return nil // lodash only calls the functions before them for the values that it needs
		}
	}
	f, chains := lodashFunction(name)
	if f == nil {
		return nil
	}
	return func(c *jsCall) any {
		step := func(v any) any {
			return f(&jsCall{name: name, m: c.m, at: c.at, args: append([]any{v}, c.args...)})
		}
		if !chains && !w.all {
			return step(w.run())
		}
		return (&jsChain{value: w.value, steps: append(slices.Clip(w.steps), step), all: w.all}).host()
	}
}
