package tailwind

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/jsread"
)

// wholeCalls are calls that have to look at all of something long, one a line.
const wholeCalls = `
list.concat(1)
list.every(yes)
other.fill(0)
list.filter(no)
list.find(no)
list.findIndex(no)
list.findLast(no)
list.findLastIndex(no)
list.flat()
list.flatMap(no)
list.forEach(no)
list.includes(-1)
list.includes(NaN)
list.indexOf(-1)
list.indexOf(list)
list.join("")
list.lastIndexOf(-1)
list.map(no)
list.reduce(no)
list.reduceRight(no)
other.reverse()
other.shift()
list.slice()
list.some(no)
other.sort()
other.sort(order)
more.splice(1)
list.toReversed()
list.toSorted()
list.toSpliced(0, 1)
list.toString()
other.unshift(1)
list.with(0, 1)
Array.from(list)
Array.from(set)
Array.from({ length: n })
Array(n)
[...list]
Math.max(...list)
Math.max.apply(null, list)
for (const x of list) ;
for (const x in object) ;
for (const x in object) break
text.concat("c")
text.endsWith(same)
text.includes("c")
text.indexOf("c")
wide.indexOf("c")
wide.indexOf(alike)
text.lastIndexOf("c")
wide.lastIndexOf("c")
wide.lastIndexOf(alike)
text.localeCompare(same)
text.match(/c/)
text.match(same)
text.matchAll(/c/g)
text.padEnd(3 * n)
text.padStart(3 * n)
text.repeat(2)
text.replace("c", "")
text.replace(/c/, "")
text.replaceAll("c", "")
text.search(/c/)
wide.slice(1)
text.split("")
text.split("c")
text.split(/c/)
text.startsWith(same)
wide.substr(1)
wide.substring(1)
text.toLocaleLowerCase()
text.toLocaleUpperCase()
text.toLowerCase()
wide.toLowerCase()
text.toUpperCase()
wide.toUpperCase()
spaces.trim()
spaces.trimEnd()
spaces.trimLeft()
spaces.trimRight()
spaces.trimStart()
text === same
wide !== alike
text < same
+digits
text + 1
"" + list
switch (text) { case same: }
/c/.exec(text)
/c/.test(wide)
/x*$/.test(text)
new RegExp(text)
parseFloat(digits)
parseInt(digits)
isNaN(digits)
atob(text)
btoa(text)
encodeURI(text)
encodeURIComponent(wide)
decodeURI(text)
decodeURIComponent(text)
Object.assign({}, object)
Object.create(null, properties)
Object.defineProperties({}, properties)
Object.entries(object)
Object.fromEntries(pairs)
Object.getOwnPropertyDescriptors(object)
Object.getOwnPropertyNames(object)
Object.keys(object)
Object.keys(proxy)
Object.values(object)
Reflect.apply(id, null, list)
Reflect.construct(Map, [pairs])
Reflect.ownKeys(object)
({ ...object })
const { t0, ...rest } = object
delete object.t1
object[text]
map.forEach(no)
map.clear()
map.get(text)
new Map(pairs)
new Set(list)
set.forEach(no)
set.clear()
JSON.parse(json)
JSON.parse(digits)
JSON.stringify(objects)
JSON.stringify(wide)
JSON.stringify({}, texts)
structuredClone(object)
new Uint8Array(list)
buffer.toString("base64")
require("path").basename(text)
flat(object)`

// quickFunctions are the others: they take no longer when there is more.
var quickFunctions = map[string]string{
	"Array":           "isArray of",
	"Array.prototype": "at entries keys pop push values",
	"Map.prototype":   "delete entries get has keys set size values",
	"Object": `create defineProperty freeze getOwnPropertyDescriptor getOwnPropertySymbols getPrototypeOf hasOwn is isExtensible
		isFrozen isSealed preventExtensions seal setPrototypeOf`,
	"RegExp.prototype": "dotAll flags global ignoreCase multiline source sticky toString unicode",
	"Set.prototype":    "add delete entries has keys size values",
	"String.prototype": "at charAt charCodeAt codePointAt toString valueOf",
	"_": `chain constant eq flow flowRight isArguments isArray isArrayLike isArrayLikeObject isBoolean isDate isError isFinite
		isFunction isInteger isLength isMap isNaN isNil isNull isNumber isObject isObjectLike isPlainObject isRegExp
		isSafeInteger isSet isString isSymbol isUndefined memoize negate noop once property propertyOf thru`,
}

// stepsOf runs calls with things that have n parts. It returns how many steps each took, or -1
// for one that is an error in Node too, and -2 for one that go4wind doesn't know.
func stepsOf(t *testing.T, n int, calls []string) []int {
	t.Helper()
	var src strings.Builder
	fmt.Fprintf(&src, `const n = %d, _ = require("lodash"), flat = require("tailwindcss/lib/util/flattenColorPalette").default
const list = Array.from({ length: n }, (_, i) => i), other = [...list], more = [...list], texts = list.map(i => "t" + i)
const pairs = texts.map((name, i) => [name, i]), object = Object.fromEntries(pairs), twin = { ...object }, objects = list.map(i => ({ i }))
const map = new Map(pairs), set = new Set(list), proxy = new Proxy(object, {}), properties = Object.getOwnPropertyDescriptors(object)
const text = "ab".repeat(n), same = "ab".repeat(n - 1) + "ab", wide = "äb".repeat(n), alike = "äb".repeat(n - 1) + "äb"
const spaces = " ".repeat(n), digits = "1".repeat(n), json = JSON.stringify(objects), buffer = Buffer.from(text)
const no = () => false, yes = () => true, id = x => x, order = (a, b) => b - a
`, n)
	for i, call := range calls {
		fmt.Fprintf(&src, "exports.f%d = () => { %s }\n", i, call)
	}
	r := &jsRun{modules: map[string]*jsModule{}, finder: jsmodule.New(func(string) ([]byte, error) { return nil, fs.ErrNotExist })}
	m := r.load("steps.cjs", "steps.cjs", []byte(src.String()), true)
	steps := make([]int, len(calls))
	for i := range calls {
		func() {
			defer func() {
				if e := recover(); e != nil {
					if steps[i] = -1; isUnsupported(e) {
						steps[i] = -2
					}
				}
			}()
			r.steps, r.checkAt, r.heap, r.level, r.depth, r.calls = 0, 1_000_000, 0, 0, 0, nil
			m.call(&jsread.Call{Fn: &jsread.Ident{Name: "f"}}, m.exports.lookup(fmt.Sprintf("f%d", i)), nil)
			steps[i] = r.steps
		}()
	}
	return steps
}

func isUnsupported(e any) bool { _, ok := e.(*UnsupportedError); return ok }

// TestSteps: what a function does with a long list or text counts as steps. Without that,
// "while (true) list.includes(-1)" goes on for hours, although maxSteps is there to stop it.
func TestSteps(t *testing.T) {
	const few, many = 50, 500
	run := func(calls []string) (a, b []int) { return stepsOf(t, few, calls), stepsOf(t, many, calls) }
	counts := func(a, b int) bool { return a >= 0 && b-a >= (many-few)/64 }

	calls := strings.Split(strings.TrimSpace(wholeCalls), "\n")
	a, b := run(calls)
	for i, call := range calls {
		if !counts(a[i], b[i]) {
			t.Errorf("%s takes %d steps for %d and %d for %d", call, a[i], few, b[i], many)
		}
	}

	// Each match counts
	calls = []string{"text.match(/a/g)", "text.replace(/a/g, 'c')", "text.replace(/[ab]/g, 'c')", "text.replace(/./g, no)"}
	a, b = run(calls)
	for i, call := range calls {
		if b[i]-a[i] < many-few {
			t.Errorf("%s takes %d steps for %d and %d for %d", call, a[i], few, b[i], many)
		}
	}

	// Each function is in one of the lists, if go4wind has it
	receivers := map[string]string{"Array.prototype": "list", "Map.prototype": "map", "RegExp.prototype": "/a/", "Set.prototype": "set", "String.prototype": "text"}
	var others []string
	for of, quick := range quickFunctions {
		for _, sets := range librarySets() {
			for name := range sets[of] {
				receiver, whole := of, of+"."+name+"("
				if r, ok := receivers[of]; ok {
					receiver, whole = r, "."+name+"("
				}
				if !strings.Contains(wholeCalls, whole) && !slices.Contains(strings.Fields(quick), name) {
					others = append(others, receiver+"."+name+"()")
				}
			}
		}
	}
	for i, steps := range stepsOf(t, 1, others) {
		if steps != -2 {
			t.Errorf("%s belongs into wholeCalls or quickFunctions", others[i])
		}
	}

	// Those of lodash count for one of these at least
	calls = nil
	with := []string{"list", "text", "object", "objects", "digits", "pairs", "list, no", "list, -1", "text, 'c'", "text, same", "list, list", "list, other", "object, no", "object, twin", "no, list", "object, list", "list, 2, no", "n"}
	for _, name := range lodashNames {
		for _, args := range with {
			calls = append(calls, "_."+name+"("+args+")")
		}
	}
	a, b = run(calls)
	for i, name := range lodashNames {
		known, whole := false, false
		for k := range with {
			k += i * len(with)
			known, whole = known || a[k] != -2, whole || counts(a[k], b[k])
		}
		if known && whole == slices.Contains(strings.Fields(quickFunctions["_"]), name) {
			t.Errorf("_.%s() counts what it does: %v", name, whole)
		}
	}
}
