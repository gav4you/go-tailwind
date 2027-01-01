package tailwind

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestPostCSSVersions: PostCSS and the packages around it are in Go, for the versions that
// work alike. Another one that is installed is read, as any package.
func TestPostCSSVersions(t *testing.T) {
	const css, selectors = "postcss", "postcss-selector-parser"
	for _, c := range []struct {
		module, version string
		inGo            bool
	}{
		{css, "", true}, {css, "8.5.26", true}, {css, "^8.4.0", true}, {css, "~8.0.0", true}, {css, "8", true},
		{css, "7.0.39", false}, {css, "^7.0.0", false}, {css, "0.0.0", false}, {css, "80.0.0", false}, {css, ">=8", false},
		{selectors, "", true}, {selectors, "6.0.10", true}, {selectors, "6.1.2", true}, {selectors, "7.0.0", true}, {selectors, "^7.2.0", true},
		{selectors, "7.2.0", false}, {selectors, "5.0.0", false}, {selectors, "2.2.3", false}, {selectors, "60.0.0", false},
		{"picocolors", "1.1.1", true}, {"css-selector-tokenizer", "0.8.0", false}, {"postcss-js", "4.0.1", false},
	} {
		read := readFiles(map[string]string{
			"/p/tailwind.config.js":                         "module.exports = { own: require('" + c.module + "') === 'its own' }",
			"/p/node_modules/" + c.module + "/package.json": `{ "version": "` + c.version + `" }`,
			"/p/node_modules/" + c.module + "/index.js":     "module.exports = 'its own'",
		})
		if got, err := ReadConfigFile("/p/tailwind.config.js", read); err != nil {
			t.Errorf("%s %s: %v", c.module, c.version, err)
		} else if got.lookup("own") == c.inGo {
			t.Errorf("%s %s is in Go: %v", c.module, c.version, !c.inGo)
		}
	}
}

// TestWalkResult: since 8.5.17, the walk functions of PostCSS don't give what their function
// gave last.
func TestWalkResult(t *testing.T) {
	const config = `const { parse } = require('postcss')
const root = parse('.a { b: c }')
module.exports = { got: String([root.walk(() => 5), root.walkRules(() => false), root.walkDecls('b', () => 6), root.walkAtRules(() => 7)]) }`
	for version, want := range map[string]string{"": ",false,,", "8.5.26": ",false,,", "8.5.17": ",false,,", "8.5.16": "5,false,6,", "8.4.49": "5,false,6,", "8.0.0": "5,false,6,"} {
		read := readFiles(map[string]string{"/p/tailwind.config.js": config, "/p/node_modules/postcss/package.json": `{ "version": "` + version + `" }`})
		if got, err := ReadConfigFile("/p/tailwind.config.js", read); err != nil || got.lookup("got") != want {
			t.Errorf("%s: %v, %v, want %s", version, got, err, want)
		}
	}
}

// TestPostCSSChanges: the versions of PostCSS don't move, visit and write nodes in the same
// way. The values are those that Node gives with them.
func TestPostCSSChanges(t *testing.T) {
	const config = `const postcss = require('postcss'), { parse, rule, decl, atRule, comment } = postcss
const caught = (f) => { try { return f() } catch { return 'an error' } }
const spaced = parse('a {}\n\nb {}'), own = parse('  c {}').first.clone(), seen = [], media = parse('@media(print);')
spaced.append(own)
media.first.params = 'print'
postcss([{ postcssPlugin: 'p', Declaration(d) { seen.push(d.prop); if (d.prop === 'b') d.after('x: y') } }]).process('a { b: c; d: e }').css
module.exports = { got: [spaced, rule({ selector: 'a', nodes: [atRule({ name: 'x', params: 'y' }), comment({ text: 'c' })] }),
  rule({ selector: 'a', nodes: [decl({ prop: '--x', value: 'y' }), comment({ text: 'c' })] }), media, caught(() => rule({ selector: 'a' }).append(undefined)), seen].map(String) }`
	want := []string{"a {}\n\nb {}\n\nc {}", "a {\n    @x y\n    /* c */\n}", "a {\n    --x: y\n    /* c */\n}", "@mediaprint;", "an error", "b,x,d"}
	for _, c := range []struct {
		version string
		i       int // what is new in this version
		want    string
	}{
		{"8.4.19", 0, want[0]}, {"8.4.34", 0, want[0]}, {"8.4.35", 4, "a {}"}, {"8.5.16", 0, want[0]}, {"8.5.17", 5, "b,d,x"}, {"8.5.18", 0, want[0]},
		{"8.5.19", 0, "a {}\n\nb {}  c {}"}, {"8.5.20", 3, "@media print;"}, {"8.5.21", 1, "a {\n    @x y;\n    /* c */\n}"},
		{"8.5.22", 2, "a {\n    --x: y;\n    /* c */\n}"}, {"8.5.24", 5, "b,d,x"}, {"8.5.25", 5, "b,x,d"}, {"8.5.35", 5, "b,x,d"}, {"", 5, "b,x,d"},
	} {
		want[c.i] = c.want
		read := readFiles(map[string]string{"/p/tailwind.config.js": config, "/p/node_modules/postcss/package.json": `{ "version": "` + c.version + `" }`})
		got, err := ReadConfigFile("/p/tailwind.config.js", read)
		if err != nil {
			t.Fatalf("%s: %v", c.version, err)
		}
		if got, want := toJSON(t, got.lookup("got")), toJSON(t, want); got != want {
			t.Errorf("%s\ngot  %s\nwant %s", c.version, got, want)
		}
	}

	const later = `const postcss = require('postcss'), { parse, list, comment, rule } = postcss
const caught = (f) => { try { return f() } catch { return 'an error' } }
const commented = (css) => { const root = parse(css); root.first.append(comment({ text: 'c' })); return root }
module.exports = { got: [list.comma('a,,b').length, commented('a{*--x:y}'), commented('a{b:c; ;--x:y}'), list.comma('a/*,*/,b').length, caught(() => parse('a{b:url(c),url(/d/*)}')),
  list.space('a\rb').length, parse('a{b:! important}').first.first.important, postcss([]).process('a{b:"</style>"}').css, rule({ selector: 'a,,b' }).selectors.length].map(String) }`
	want = []string{"2", "a{*--x:y;/* c */}", "a{b:c; ;--x:y; /* c */}", "3", "an error", "1", "undefined", "", "2"}
	for _, c := range []struct {
		version string
		want    map[int]string // what is new in this version
	}{
		{"8.5.26", nil},
		{"8.5.27", map[int]string{0: "3", 8: "3", 1: "a{*--x:y/* c */}", 2: "a{b:c; ;--x:y /* c */}"}}, {"8.5.28", nil},
		{"8.5.29", map[int]string{2: "a{b:c; ;--x:y; /* c */}", 3: "2"}}, {"8.5.32", nil},
		{"8.5.33", map[int]string{4: "a{b:url(c),url(/d/*)}"}}, {"8.5.34", nil},
		{"8.5.35", map[int]string{5: "2", 6: "true", 7: `a{b:"\3c /style>"}`}}, {"", nil},
	} {
		for i, s := range c.want {
			want[i] = s
		}
		src := later
		if want[7] == "" { // which the reader leaves to an engine
			src = strings.Replace(src, `postcss([]).process('a{b:"</style>"}').css`, "''", 1)
		}
		read := readFiles(map[string]string{"/p/tailwind.config.js": src, "/p/node_modules/postcss/package.json": `{ "version": "` + c.version + `" }`})
		got, err := ReadConfigFile("/p/tailwind.config.js", read)
		if err != nil {
			t.Fatalf("%s: %v", c.version, err)
		}
		if got, want := toJSON(t, got.lookup("got")), toJSON(t, want); got != want {
			t.Errorf("%s\ngot  %s\nwant %s", c.version, got, want)
		}
	}

	const engine = " can't be read without a JavaScript engine"
	for _, c := range []struct{ version, src, want string }{
		{"8.4.18", "postcss([]).process('a {}').css", "process() of PostCSS before version 8.4.19" + engine},
		{"8.4.16", "postcss.parse('a { b: c; d: e }').first.each((n) => { n.parent.last.after(n) })", ".after() that moves a CSS node to the back with this version of PostCSS" + engine},
		{"8.4.6", "postcss.parse('a { --b: /* c */ d }')", "a comment or space that this version of PostCSS reads in another way" + engine},
		{"8.5.28", "postcss([() => {}]).process('a { b: \"</style>\" }').css", "the text of these styles" + engine}, {"8.5.29", "postcss([() => {}]).process('a { b: \"</style>\" }').css", ""},
		{"8.4.7", "postcss.parse('a { --b: /* c */ d }')", ""}, {"8.4.6", "postcss.parse('a { b: /* c */ d }')", ""},
	} {
		read := readFiles(map[string]string{"/p/tailwind.config.js": "const postcss = require('postcss')\n" + c.src, "/p/node_modules/postcss/package.json": `{ "version": "` + c.version + `" }`})
		if _, err := ReadConfigFile("/p/tailwind.config.js", read); (err == nil) != (c.want == "") || err != nil && !strings.HasSuffix(err.Error(), ": "+c.want) {
			t.Errorf("%s: %s\ngot  %v\nwant %s", c.version, c.src, err, c.want)
		}
	}
}

// TestPostCSSVersion: a build does what Tailwind does with the version of PostCSS that a
// project has. The values are those that Node gives with them.
func TestPostCSSVersion(t *testing.T) {
	const (
		urls   = "bg-[url(a.png),url(/b/*.png)]" // before 8.5.33 not CSS, but the start of a comment
		commas = "@layer utilities { .a,,b { color: red } }\n"
	)
	cfg, err := LoadConfigFile("/p/tailwind.config.js", readFiles(map[string]string{"/p/tailwind.config.js": "module.exports = { corePlugins: ['backgroundImage'], important: '#x' }"}))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ version, css, class, want string }{
		{"8.5.32", "", urls, ""},
		{"8.5.33", "", urls, `#x .bg-\[url\(a\.png\)\2c url\(\/b\/\*\.png\)\] {` + "\n    background-image: url(a.png),url(/b/*.png)\n}"},
		{"8.5.26", commas, "a", "#x .a,#x b { color: red }"},
		{"8.5.27", commas, "a", "#x .a,#x ,#x b { color: red }"},
	} {
		got, err := BuildWith(cfg, c.css+"@tailwind utilities;", []string{c.class}, Options{PostCSS: true, PostCSSVersion: c.version})
		if err != nil || strings.TrimSpace(got) != c.want {
			t.Errorf("%s: %s%s\ngot  %v %s\nwant %s", c.version, c.css, c.class, err, got, c.want)
		}
	}
}

// TestPostCSSCopies: a node that one copy of PostCSS makes is no instance of the classes of
// another copy, and the reader has only one.
func TestPostCSSCopies(t *testing.T) {
	files := map[string]string{
		"/p/tailwind.config.js":                "const { Rule } = require('postcss'), make = require('other')\nmodule.exports = { got: make() instanceof Rule }",
		"/p/node_modules/postcss/package.json": `{ "version": "8.5.26" }`,
		"/p/node_modules/other/index.js":       "const { rule } = require('postcss')\nmodule.exports = () => rule({ selector: 'a' })",
	}
	if got, err := ReadConfigFile("/p/tailwind.config.js", readFiles(files)); err != nil || got.lookup("got") != true {
		t.Errorf("one copy: %v, %v", got, err)
	}
	files["/p/node_modules/other/node_modules/postcss/package.json"] = `{ "version": "8.4.49" }`
	const want = "the instanceof operator with two copies of postcss"
	if got, err := ReadConfigFile("/p/tailwind.config.js", readFiles(files)); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("two copies: %v, %v, want %s", got, err, want)
	}
}

// TestNodeErrors changes stylesheets, selectors and what is written on the console in ways
// that need an engine, or that are mistakes, at the place marked with §.
func TestNodeErrors(t *testing.T) {
	const (
		engine = " can't be read without a JavaScript engine"
		rule   = "const { rule, decl } = require('postcss'), a = rule({ selector: 'a' }), d = decl({ prop: 'b', value: 'c' })\n"
		css    = "const postcss = require('postcss')\n"
		parser = "const parser = require('postcss-selector-parser'), a = parser.className({ value: 'a' })\n"
	)
	for _, c := range []struct{ src, want string }{
		{rule + "a§.raws.between = ''", ".raws of a CSS node" + engine},
		{rule + "module.exports = { x: a§.source }", ".source of a CSS node" + engine},
		{rule + "a§.type = 'decl'", "this change to a CSS node" + engine},
		{rule + "a§.selector = 1", "this change to a CSS node" + engine},
		{rule + "a§.append(5)", ".append() with this for a CSS node" + engine},
		{rule + "a§.insertBefore(d, [])", ".insertBefore() of a CSS node with one that is not in it" + engine},
		{rule + "a§.removeChild(d)", ".removeChild() of a CSS node with one that is not in it" + engine},
		{rule + "a§.after(d)", "after() of a CSS node that is in no other"},
		{rule + "a§.walk(5)", ".walk() without a function" + engine},
		{rule + "§decl({ prop: 'b' })", "making a CSS node without its value" + engine},
		{rule + "a§.append(a)", ".append() that puts this CSS node here" + engine},
		{rule + "a.append(d)\na.nodes§.push(d)", "changing the list of nodes that a CSS node has" + engine},
		{rule + "a§.nodes = [a]", "this change to a CSS node" + engine},
		{rule + "a.append(d)\nrule({ selector: 'b' })§.nodes = a.nodes", "this change to a CSS node" + engine},
		{css + "postcss§.atRule({ params: 'a' })", "making a CSS node without its name" + engine},
		{css + "postcss.root()§.append({ type: 'decl' })", "making this CSS node" + engine},
		{css + "postcss§.Rule({ selector: 'a' })", "Class constructor Rule cannot be invoked without 'new'"},
		{css + "§new postcss.Document()", "new Document()" + engine},
		{css + "postcss§.parse('a { b: c')", "parse() of styles that are not valid"},
		{css + "postcss§.parse(5)", "postcss.parse() of this value" + engine},
		{css + "postcss§.plugin('a', () => {})", "postcss.plugin()" + engine},
		{css + "postcss§.fromJSON([])", "postcss.fromJSON()" + engine},
		{css + "§postcss([null])", "null is not a plugin of PostCSS"},
		{css + "§postcss({})", "this value is not a plugin of PostCSS"},
		{css + "postcss([])§.process('a {}', { map: {} })", "the option map of PostCSS" + engine},
		{css + "postcss([() => {}])§.process('a {', {}).css", "process() of styles that are not valid"},
		{css + "postcss([async () => {}]).process('a {}')§.css", "plugins of PostCSS that take their time only work with .then()"},
		{css + "postcss([{ postcssPlugin: 'a', Ruler() {} }]).process('a {}')§.css", "PostCSS has no event Ruler"},
		{css + "postcss([(root) => root§.rangeBy]).process('a {}').css", ".rangeBy of a CSS node" + engine},
		{css + "postcss([]).process('a {}')§.then(() => {})", ".then of a result of PostCSS" + engine},
		{css + "postcss([(root, r) => { r§.root = 5 }]).process('a {}').css", "this change to a result of PostCSS" + engine},
		{css + "postcss([])§.plugins = []", "this change to a processor of PostCSS" + engine},
		{css + "postcss([]).process('a {} /*# sourceMappingURL=a.map */')§.css", "the text of these styles" + engine},
		{css + "postcss([{ postcssPlugin: 'a', Rule(r) { r.nodes = r.nodes.slice(1); r.first§.remove() } }]).process('a { b: c; d: e }').css",
			".remove() after a change to the list of nodes that a CSS node has" + engine},
		{css + "postcss([{ postcssPlugin: 'a', AtRule(r) { r.walked = 1; r§.walked } }]).process('@a;').css", ".walked of a CSS node" + engine},
		{"require('postcss-js')§.async([])", "postcss-js.async()" + engine},
		{"require('postcss-js')§.objectify(5)", ".objectify() with this for a CSS node" + engine},
		{"require('postcss-js')§.parse([])", "styles that are not a plain object" + engine},
		{parser + "parser()§.astSync('a|b')", `a selector like "a|b"` + engine},
		{parser + "parser()§.astSync('a[')", "Cannot read properties of undefined (reading '0')"},
		{parser + "parser()§.process('a')", ".process of a processor of selectors" + engine},
		{parser + "§parser(5)", "postcss-selector-parser with this argument" + engine},
		{parser + "parser§.attribute({ attribute: 'a' })", "postcss-selector-parser.attribute()" + engine},
		{parser + "a§.type = 'tag'", "this change to a node of a selector" + engine},
		{parser + "module.exports = { x: parser.tag({ value: 'a' })§.raws }", ".raws of a node of a selector" + engine},

		{"module.exports = { x: §atob('a') }", "the text is not in base64"},
		{"module.exports = { x: §btoa('€') }", "btoa() has no code for a character of the text"},
		{"module.exports = { x: §decodeURIComponent('%') }", "URI malformed"},
		{"module.exports = { x: §escape('é') }", "escape()" + engine},
		{"module.exports = { x: Math§.sinh(1) }", "Math.sinh()" + engine},
		{"module.exports = { x: 1.5§.toPrecision(0) }", "toPrecision() needs a number from 1 to 100"},
		{"module.exports = { x: §structuredClone([() => 1]) }", "structuredClone() can't copy a function"},
		{"module.exports = { x: §structuredClone(new Map()) }", "structuredClone() of this value" + engine},
		{"new WeakMap()§.set('a', 1)", "a WeakMap or WeakSet only takes objects"},
		{"module.exports = { x: require('picocolors')§.createColors(true) }", "picocolors.createColors()" + engine},
	} {
		before, after, _ := strings.Cut(c.src, "§")
		read := func(p string) ([]byte, error) {
			if unixPaths(p) == "/p/tailwind.config.js" {
				return []byte(before + after), nil
			}
			return nil, os.ErrNotExist
		}
		_, err := ReadConfigFile("/p/tailwind.config.js", read)
		want := fmt.Sprintf("/p/tailwind.config.js:%d:%d: %s", strings.Count(before, "\n")+1, len(before)-strings.LastIndexByte(before, '\n'), c.want)
		if err == nil || unixPaths(err.Error()) != want {
			t.Errorf("%s\ngot  %v\nwant %s", c.src, err, want)
		}
	}
}
