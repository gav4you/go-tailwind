package tailwind

// lodash 4, as far as plugins and configs use it (https://lodash.com, with the licence
// in licenses/lodash.txt). Its own file needs a JavaScript engine before anything of it
// can be used. These functions give what lodash's give, for the values that configs
// have. The others are there too, but need the engine when they are called.

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmodule"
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
var lodashVersions = lazyregexp.New(`^4\.(17\.(1[1-9]|[2-9]\d)|1[89]\.|[2-9]\d\.)`)

// lodashPackages are the packages with one function, and their versions that give the same.
var lodashPackages = strings.Fields(`add@3.7.0 assign@4.2.0 assignin@4.2.0 camelcase@4.3.0 capitalize@4.2.1 castarray@4.4.0 ceil@4.0.4 chunk@4.2.0 clamp@4.0.3
	clone@4.5.0 clonedeep@4.5.0 compact@3.0.1 concat@4.5.0 constant@3.0.0 countby@4.6.0 defaults@4.2.0 defaultsdeep@4.6.1
	defaultto@4.14.0 difference@4.5.0 divide@4.9.0 drop@4.1.1 dropright@4.1.1 droprightwhile@4.6.0 dropwhile@4.6.0 endswith@4.2.1
	eq@4.0.0 escaperegexp@4.1.2 every@4.6.0 filter@4.6.0 find@4.6.0 findindex@4.6.0 findkey@4.6.0 findlast@4.6.0
	findlastindex@4.6.0 first@3.0.0 flatmap@4.5.0 flatmapdeep@4.10.0 flatmapdepth@4.10.0 flatten@4.4.0 flattendeep@4.4.0
	flattendepth@4.7.0 floor@4.0.4 flow@3.5.0 flowright@3.5.0 foreach@4.5.0 foreachright@4.4.0 forin@4.4.0 forown@4.4.0
	frompairs@4.0.1 get@4.4.2 groupby@4.6.0 gt@3.9.2 gte@3.9.2 has@4.5.2 hasin@4.5.2 head@4.0.1 identity@3.0.0 includes@4.3.0
	indexof@4.0.5 initial@4.1.1 inrange@3.3.6 intersection@4.4.0 invert@4.3.0 isarguments@3.1.0 isarray@4.0.0 isarraylike@4.2.0
	isarraylikeobject@4.2.0 isboolean@3.0.3 isdate@4.0.1 isempty@4.4.0 isequal@4.5.0 iserror@3.1.1 isfinite@3.3.2 isfunction@3.0.9
	isinteger@4.0.4 islength@4.0.1 ismap@4.4.2 ismatch@4.4.0 isnan@3.0.2 isnil@4.0.0 isnull@3.0.0 isnumber@3.0.3 isobject@3.0.2
	isobjectlike@4.0.0 isplainobject@4.0.6 isregexp@4.0.1 issafeinteger@4.0.4 isset@4.4.2 isstring@4.0.1 issymbol@4.0.1
	isundefined@3.0.1 iteratee@4.7.0 join@4.0.1 kebabcase@4.1.1 keyby@4.6.0 keys@4.2.0 last@3.0.0 lastindexof@4.0.5
	lowercase@4.3.0 lowerfirst@4.3.1 lt@3.9.2 lte@3.9.2 map@4.6.0 mapkeys@4.6.0 mapvalues@4.6.0 matches@4.6.0
	matchesproperty@4.7.0 max@4.0.1 maxby@4.6.0 mean@4.1.0 meanby@4.10.0 memoize@4.1.2 merge@4.6.2 mergewith@4.6.2 min@4.0.1
	minby@4.6.0 mixin@4.3.0 multiply@4.9.0 negate@3.0.2 noop@3.0.1 nth@4.11.2 omit@4.18.0 omitby@4.6.0 once@4.1.1 orderby@4.18.0
	over@4.7.0 pad@4.5.1 padend@4.6.1 padstart@4.6.1 parseint@4.0.2 partition@4.6.0 pick@4.4.0 pickby@4.6.0 property@4.4.2
	propertyof@4.4.2 range@3.2.0 reduce@4.6.0 reduceright@4.6.0 reject@4.6.0 replace@4.1.4 round@4.0.4 set@4.3.2 size@4.2.0
	slice@4.2.0 snakecase@4.1.1 some@4.6.0 sortby@4.7.0 sorteduniq@4.2.0 sorteduniqby@4.7.0 split@4.4.2 startcase@4.4.0
	startswith@4.2.1 subtract@4.2.0 sum@4.0.2 sumby@4.6.0 tail@4.1.1 take@4.1.1 takeright@4.1.1 takerightwhile@4.6.0
	takewhile@4.6.0 times@4.3.2 toarray@4.4.0 tofinite@4.12.1 tointeger@4.0.4 tolower@4.1.2 tonumber@4.18.0 topairs@4.3.0
	topath@4.5.2 tostring@4.1.4 toupper@4.1.2 transform@4.6.0 trim@4.18.0 trim@4.5.1 trimend@4.18.0 trimstart@4.5.1 union@4.6.0
	uniq@4.5.0 uniqby@4.7.0 unzip@3.4.0 uppercase@4.3.0 upperfirst@4.3.1 values@4.3.0 without@4.4.0 zip@4.2.0 zipobject@4.1.3
	zipobject@4.18.0 zipwith@4.2.0`)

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
			v, ok := strings.CutPrefix(p, of+"@")
			return ok && npmGets(v, version)
		}) {
			return nil, false
		}
		function = lodashNames[slices.IndexFunc(lodashNames, func(name string) bool { return strings.ToLower(name) == of })]
	case !lodashVersions.MatchString(version) && !npmGets("4.17.21", version) && !npmGets("4.18.1", version):
		return nil, false
	case function == "", function == "lodash":
		return m.run.lodashModule(), true
	}
	f, _ := lodashFunction(function)
	if single {
		f = singleFunction(function, f)
	}
	return lodashNative(function, f), f != nil
}

// npmGets reports whether npm installs a version, if there is no later one, for what a package.json
// asks for: ^4.6.1, ~4.6.0, 4.x, latest and nothing for 4.6.2.
func npmGets(version, asked string) bool {
	if !strings.ContainsAny(asked, "0123456789") {
		return true
	}
	same := 3 // how many of the numbers can't be others
	switch asked[0] {
	case '^', '>':
		same = 1
	case '~':
		same = 2
	}
	have := strings.Split(version, ".")
	for i, n := range strings.Split(strings.TrimLeft(asked, "^~>= "), ".") {
		if i < same && n != have[i] && n != "x" && n != "*" {
			return false
		}
	}
	return true
}

// lodashTexts are the functions that make texts of what they get. In their own packages null in a
// list becomes "", as with String(), and not "null".
var lodashTexts = strings.Fields(`add camelCase capitalize ceil divide endsWith escapeRegExp floor kebabCase lowerCase lowerFirst multiply
	pad padEnd padStart parseInt replace round snakeCase split startCase startsWith subtract toLower toString toUpper trim trimEnd
	trimStart upperCase upperFirst`)

// singleFunction is a function as its own package has it. Some are older than those in lodash.
func singleFunction(name string, f func(c *jsCall) any) func(c *jsCall) any {
	switch {
	case slices.Contains(lodashTexts, name):
		if strings.HasSuffix(name, "Case") {
			f = func(c *jsCall) any { return c.wordCase(name, &lodashFirstWords) }
		}
		return func(c *jsCall) any {
			if slices.ContainsFunc(c.args, func(v any) bool { _, isList := listOf(v); return isList }) {
				c.m.unsupported(c.at, "lodash."+name+"() with a list")
			}
			return f(c)
		}
	case name == "pick": // by names, not by paths
		return func(c *jsCall) any {
			of, out := c.arg(0), ownObj()
			if isNullish(of) {
				return out
			}
			for _, v := range c.flat(nil, c.args[1:], 1) {
				if name := c.m.propertyKey(c.at, v); c.hasPath(of, []string{name}, true) {
					c.put(out, name, c.m.property(of, name, c.at))
				}
			}
			return out
		}
	case name == "times":
		return func(c *jsCall) any {
			if !isNullish(c.arg(1)) && !isFunction(c.arg(1)) {
				c.m.unsupported(c.at, "lodash.times() without a function")
			}
			return f(c)
		}
	}
	return f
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
	asks := strings.HasPrefix(name, "is") && name != "isEqual" && name != "isMatch"
	return &jsNative{name: name, names: sloppyFunction, call: func(c *jsCall) any {
		for _, v := range c.args {
			h, isHost := v.(*jsHost)
			if _, ok := inBox(v); !asks && (ok || isHost && h.tag() != "") {
				c.m.unsupported(c.at, "lodash."+name+"() with "+h.name)
			}
		}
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
	lodashSteps = strings.Fields(`assign assignIn castArray chain chunk compact concat constant countBy defaults defaultsDeep difference
		drop dropRight dropRightWhile dropWhile entries extend filter flatMap flatMapDeep flatMapDepth flatten flattenDeep flattenDepth
		flow flowRight fromPairs groupBy initial intersection invert iteratee keyBy keys map mapKeys mapValues matches matchesProperty
		memoize merge mergeWith mixin negate omit omitBy once orderBy over partition pick pickBy property propertyOf range reject set
		slice sortBy sortedUniq sortedUniqBy split tail take takeRight takeRightWhile takeWhile tap thru toArray toPairs toPath
		transform union uniq uniqBy unzip values without words zip zipObject zipWith`)
	lodashEnds = strings.Fields(`add camelCase capitalize ceil clamp clone cloneDeep defaultTo divide each eachRight endsWith eq
		escapeRegExp every find findIndex findKey findLast findLastIndex first floor forEach forEachRight forIn forOwn get gt gte has
		hasIn head identity inRange includes indexOf isArguments isArray isArrayLike isArrayLikeObject isBoolean isDate isEmpty isEqual
		isError isFinite isFunction isInteger isLength isMap isMatch isNaN isNil isNull isNumber isObject isObjectLike isPlainObject
		isRegExp isSafeInteger isSet isString isSymbol isUndefined join kebabCase last lastIndexOf lowerCase lowerFirst lt lte max maxBy
		mean meanBy min minBy multiply noop nth pad padEnd padStart parseInt reduce reduceRight repeat replace round size snakeCase some
		startCase startsWith subtract sum sumBy times toFinite toInteger toLower toNumber toString toUpper trim trimEnd trimStart
		upperCase upperFirst`)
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
	case "drop", "dropRight", "find", "findLast", "first", "head", "initial", "last", "slice", "tail", "take", "takeRight", "takeRightWhile", "takeWhile":
		if len(w.steps) > 0 {
			return nil // lodash only calls the functions before them for the values that it needs
		}
	case "push", "sort", "unshift":
		return func(c *jsCall) any {
			step := func(v any) any {
				if _, ok := listOf(v); ok {
					c.method(v, name, c.args...)
				}
				return v
			}
			return (&jsChain{value: w.value, steps: append(slices.Clip(w.steps), step), all: w.all}).host()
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
