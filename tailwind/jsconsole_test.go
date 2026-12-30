package tailwind

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestConsole compares what a config writes with what Node writes for it.
func TestConsole(t *testing.T) {
	const config = `
const plugin = require('chatty')
const f = function named() {}
console.log('hello', 1, 1.5, true, null, undefined)
console.log({ a: 1, 'b-c': 'it\'s', d: [1, 2, 3], e: { f: { g: { h: 1 } } }, i: () => 1, j: f })
console.log(['a', ['b', ['c', ['d']]]], {}, [], [[]], Symbol(), function () {}, /a+/g)
console.log('%s is %d years, %O, 100%', 'Ann', 42, [1], 'more')
console.log({ fontFamily: { sans: ['Inter', 'ui-sans-serif', 'system-ui', 'sans-serif'], mono: ['Menlo'] }, colors: { brand: '#f00', other: '#00ff00', third: '#123456' } })
console.info(new Error('no').message, 'x\ny', ['x\ny'], [])
console.debug('100%', 5)
console.dir({ a: 1 }, { depth: 0 })
console.log()
module.exports = { content: [], plugins: [plugin, ({ theme }) => { console.log('in a plugin', theme('spacing.1')) }] }
`
	const want = `hello 1 1.5 true null undefined
{
  a: 1,
  'b-c': "it's",
  d: [ 1, 2, 3 ],
  e: { f: { g: [Object] } },
  i: [Function: i],
  j: [Function: named]
}
[ 'a', [ 'b', [ 'c', [Array] ] ] ] {} [] [ [] ] Symbol() [Function (anonymous)] /a+/g
Ann is 42 years, [ 1 ], 100% more
{
  fontFamily: {
    sans: [ 'Inter', 'ui-sans-serif', 'system-ui', 'sans-serif' ],
    mono: [ 'Menlo' ]
  },
  colors: { brand: '#f00', other: '#00ff00', third: '#123456' }
}
no x
y [ 'x\ny' ] []
100% 5
{ a: 1 }

in a plugin 0.25rem
`
	var out strings.Builder
	Console = &out
	defer func() { Console = nil }()
	files := map[string]string{
		"tailwind.config.js":               config,
		"node_modules/chatty/package.json": `{"main": "main.js"}`,
		"node_modules/chatty/main.js":      "console.log('thanks')\nmodule.exports = () => { console.log('thanks again') }",
		"stops.config.js":                  "console.log('not said')\nmodule.exports = { content: [], x: require('child_process').execSync('ls') }",
	}
	read := func(name string) ([]byte, error) {
		for file, text := range files {
			if strings.HasSuffix(filepath.ToSlash(name), "/"+file) {
				return []byte(text), nil
			}
		}
		return nil, fs.ErrNotExist
	}
	user, err := ReadConfigFile("tailwind.config.js", read)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ResolveConfig(user)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Build(cfg, "@tailwind utilities;", nil); err != nil {
		t.Fatal(err)
	}
	if out.String() != want {
		t.Errorf("got\n%s\nwant\n%s", out.String(), want)
	}
	out.Reset()
	if _, err := ReadConfigFile("stops.config.js", read); err == nil || out.String() != "" {
		t.Errorf("%v, %q", err, out.String())
	}
}
