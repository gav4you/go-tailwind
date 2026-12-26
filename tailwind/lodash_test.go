package tailwind

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// TestLodashAsked has a package.json that asks for a version of lodash, which is not installed.
func TestLodashAsked(t *testing.T) {
	for _, c := range []struct {
		pkg, asked string
		inGo       bool
	}{
		{"lodash", "^4.17.21", true}, {"lodash", "^4.0.0", true}, {"lodash", "^4", true}, {"lodash", "~4.17.4", true}, {"lodash", "4.17.21", true},
		{"lodash", "4.x", true}, {"lodash", "4", true}, {"lodash", "*", true}, {"lodash", "latest", true}, {"lodash", "workspace:*", true}, {"lodash", ">= 4.17", true},
		{"lodash", "4.17.4", false}, {"lodash", "~4.16.0", false}, {"lodash", "^3.10.1", false}, {"lodash", "3.x", false}, {"lodash", "^5.0.0", false},
		{"lodash.merge", "^4.6.2", true}, {"lodash.merge", "^4.0.0", true}, {"lodash.merge", "~4.6.0", true}, {"lodash.merge", "4.6.2", true},
		{"lodash.merge", "4.6.1", false}, {"lodash.merge", "~4.5.0", false}, {"lodash.merge", "^3.0.0", false},
	} {
		read := readFiles(map[string]string{
			"/p/package.json":       `{ "devDependencies": { "` + c.pkg + `": "` + c.asked + `" } }`,
			"/p/tailwind.config.js": "module.exports = { x: typeof require('" + c.pkg + "') }",
		})
		if got, err := ReadConfigFile("/p/tailwind.config.js", read); (err == nil) != c.inGo {
			t.Errorf("%s %s: %v", c.pkg, c.asked, err)
		} else if x := got.lookup("x"); err == nil && x != "function" {
			t.Errorf("%s %s: a %v", c.pkg, c.asked, x)
		}
	}
}

// TestLodashVersions tells the functions in Go from the file that a project has.
// Values are in testdata/config-values/lodash.js and testdata/random/programs.json.gz.
func TestLodashVersions(t *testing.T) {
	for _, c := range []struct {
		module, version string
		inGo            bool
	}{
		{"lodash", "", true}, {"lodash", "4.17.11", true}, {"lodash", "4.17.21", true}, {"lodash", "4.18.1", true}, {"lodash", "4.20.0", true},
		{"lodash", "4.17.10", false}, {"lodash", "4.17.4", false}, {"lodash", "4.16.6", false}, {"lodash", "4.0.0", false}, {"lodash", "3.10.1", false}, {"lodash", "5.0.0", false},
		{"lodash/merge", "4.17.21", true}, {"lodash/merge.js", "4.17.21", true}, {"lodash/lodash.js", "4.17.21", true}, {"lodash/merge", "4.17.4", false},
		{"lodash/chunk", "4.17.21", true}, {"lodash/shuffle", "4.17.21", false}, {"lodash/fp", "4.17.21", false}, {"lodash/fp/merge", "4.17.21", false}, {"lodash-es", "", false},
		{"lodash.merge", "", true}, {"lodash.merge", "4.6.2", true}, {"lodash.merge", "4.6.1", false}, {"lodash.trim", "4.5.1", true},
		{"lodash.merge/index.js", "4.6.2", false}, {"lodash.pick", "4.4.0", true}, {"lodash.pick", "3.1.0", false},
		{"lodash.words", "4.2.0", false}, {"lodash.shuffle", "", false}, {"lodash.nothing", "", false},
	} {
		pkg, file, _ := strings.Cut(c.module, "/")
		file = strings.TrimSuffix(file, ".js") + ".js"
		read := readFiles(map[string]string{
			"/p/tailwind.config.js":                    "module.exports = { x: typeof require('" + c.module + "') }",
			"/p/node_modules/" + pkg + "/package.json": `{ "main": ".js", "version": "` + c.version + `" }`,
			"/p/node_modules/" + pkg + "/" + file:      "module.exports = 'its own'",
		})
		got, err := ReadConfigFile("/p/tailwind.config.js", read)
		if err != nil {
			t.Errorf("%s %s: %v", c.module, c.version, err)
		} else if x := got.lookup("x"); (x == "function") != c.inGo {
			t.Errorf("%s %s: a %v", c.module, c.version, x)
		}
	}
}

func TestLodashNames(t *testing.T) {
	inGo := slices.Concat(lodashSteps, lodashEnds)
	for _, name := range inGo {
		if !slices.Contains(lodashNames, name) {
			t.Errorf("lodash has no function %s", name)
		}
	}
	for _, p := range lodashPackages {
		name, _, _ := strings.Cut(p, "@")
		if !slices.ContainsFunc(inGo, func(f string) bool { return strings.ToLower(f) == name }) {
			t.Errorf("lodash.%s is not in Go", name)
		}
	}
}

func TestLodashErrors(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"_.shuffle([1, 2])", "lodash.shuffle()"},
		{"_.debounce(() => {})", "lodash.debounce()"},
		{"_.templateSettings.escape", "lodash.templateSettings.escape"},
		{"_.sortBy([{ a: 1 }], [['a']])", "lodash.sortBy() with a list in place of a function"},
		{"_.map({ length: 2 }, (x) => x)", "lodash.map() of an object with a length"},
		{"_.isEqual(new Set([1]), new Set([1]))", "lodash.isEqual() of such objects"},
		{"_.uniq('text')", "lodash.uniq() of something that is no list"},
		{"_.omit({ a: { b: 1 } }, 'a.b')", "lodash.omit() with a path into an object"},
		{"_.kebabCase('déjà vu')", "lodash.kebabCase() of a text that has other letters than a to z"},
		{"_.trim('-a-', '-é')", "lodash.trim() of other letters than a to z"},
		{"_.cloneDeep(new Map())", "lodash.cloneDeep() of such an object"},
		{"_([1, 2]).map((x) => x).first()", "lodash().first"},
		{"_([1, 2]).reverse()", "lodash().reverse"},
		{"_.set({}, '__proto__.x', 1).x + _.zipObject(['__proto__'], [1])", "a property with the name __proto__"},
		{"_.merge({}, { constructor: { x: 1 } })", "lodash.merge() of an object with a constructor"},
		{"_.range(1e9)", "a text or list of that length"},
		{"_.flattenDeep(((a) => { a.push(a); return a })([]))", "lodash.flattenDeep() of lists that are nested so deeply"},
	} {
		_, err := ReadConfigFile("/p/tailwind.config.js", readFiles(map[string]string{"/p/tailwind.config.js": "const _ = require('lodash')\nmodule.exports = { x: " + c.src + " }"}))
		var unsupported *UnsupportedError
		if !errors.As(err, &unsupported) {
			t.Errorf("%s: %v", c.src, err)
		} else if unsupported.What != c.want {
			t.Errorf("%s\ngot  %s\nwant %s", c.src, unsupported.What, c.want)
		}
	}
}
