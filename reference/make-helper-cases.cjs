// Records what the helpers inside of Tailwind 3.4.19 that plugins load give, for
// ../testdata/helpers.json: [module, name, arguments, result or { error }].
// Run: node make-helper-cases.cjs
const fs = require('fs'), path = require('path')

const cases = {
  'featureFlags flagEnabled': [[{}, 'hoverOnlyWhenSupported'], [{ future: 'all' }, 'hoverOnlyWhenSupported'], [{ future: { hoverOnlyWhenSupported: true } }, 'hoverOnlyWhenSupported'],
    [{}, 'generalizedModifiers'], [{ experimental: { generalizedModifiers: false } }, 'generalizedModifiers'], [{ experimental: 'all' }, 'optimizeUniversalDefaults'], [{ future: 'all' }, 'nope']],
  'util/color parseColor': [...['#fff', '#12345678', 'rgb(1 2 3 / .5)', 'rgba(1, 2, 3, 50%)', 'red', 'hsl(1deg 2% 3%)', 'hsl(var(--x))', 'transparent', 'nope', '', 'rgb(1 2)'].map((c) => [c]), [null], [5], ['rgb(var(--x))', { loose: true }]],
  'util/color formatColor': [[{ mode: 'rgb', color: ['1', '2', '3'] }], [{ mode: 'rgba', color: ['1', '2', '3'], alpha: 0.5 }], [{ mode: 'hsl', color: ['1', '2%', '3%'], alpha: '0.5' }]],
  'util/escapeClassName default': ['a/b', '1x', 'md:p-1.5', '[a,b]', '-1', 'é', ''].map((c) => [c]),
  'util/flattenColorPalette default': [[{ a: { DEFAULT: 1, b: { c: 2, DEFAULT: 3 } }, d: 'e' }], [{}], [null]],
  'util/nameClass default': [['a', 'DEFAULT'], ['a', '-1/2'], ['a', '-'], ['a', '/x'], ['a', '1.5'], ['a', '-DEFAULT']],
  'util/nameClass asClass': [['a,b'], ['x']],
  'util/nameClass formatClass': [['a', '-'], ['a', 'b']],
  'util/parseBoxShadowValue parseBoxShadowValue': ['0 0 1px red, inset 1px 2px rgb(0 0 0 / 0.1)', 'none', '1px', 'inset 1px 2px 3px 4px 5px red blue', 'unset', ''].map((s) => [s]),
  'util/parseBoxShadowValue formatBoxShadowValue': [[[{ valid: true, x: '1px', y: '2px', color: 'red', keyword: 'inset' }, { valid: false, raw: 'none' }]], [[]]],
  'util/prefixSelector default': [['tw-', '.a .-b:hover > .c'], ['tw-', '.a .-b', true], ['', '.a'], ['tw-', ':is(.a, #b)']],
  'util/splitAtTopLevelOnly splitAtTopLevelOnly': [['a,(b,c),d', ','], ['', ','], ['a--b', '--'], ['a\\,b,c', ',']],
  'util/toColorValue default': [['red'], [[1]], [null], [{ a: 1 }]],
  'util/toPath toPath': [['a.b[c.d].e'], [['a', 'b']], ['a[b'], ['']],
  'util/withAlphaVariable default': [[{ color: '#fff', property: 'color', variable: '--x' }], [{ color: 'red', property: ['a', 'b'], variable: '--x' }], [{ color: 'rgb(1 2 3 / 0.5)', property: 'color', variable: '--x' }], [{ color: 'nope', property: 'color', variable: '--x' }]],
  'util/withAlphaVariable withAlphaValue': [['red', 0.5, 'd'], ['x', 0.5, 'd'], ['#123456', 'var(--a)'], ['hsl(1 2% 3%)', '1']],
}
const recorded = []
for (const [of, all] of Object.entries(cases)) {
  const [file, name] = of.split(' ')
  const f = require('tailwindcss/lib/' + file)[name]
  for (const args of all) {
    let want
    try {
      want = f(...args)
    } catch (error) {
      want = { error: error.message }
    }
    recorded.push(['tailwindcss/lib/' + file, name, args, want ?? null])
  }
}
fs.writeFileSync(path.join(__dirname, '../testdata/helpers.json'), '[\n' + recorded.map((c) => JSON.stringify(c)).join(',\n') + '\n]\n')
console.log(recorded.length, 'calls')
