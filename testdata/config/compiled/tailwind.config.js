// The plugin in src/ as packages on npm have it: made into CommonJS by one of the
// compilers that plugins are published with. A folder has a file for each of src/,
// and the others are bundles. What the compilers write for exports and imports is
// different in each, and so is what they turn new syntax into.
const plugins = {
  esbuild: require('./plugins/esbuild'), // 0.28.2, as tsup and tsdown's older versions use it
  esbuild14: require('./plugins/esbuild14-min'), // 0.14.54, minified
  tsc: require('./plugins/tsc-2020/ribbon'), // TypeScript 5.9.3
  'tsc-es5': require('./plugins/tsc-es5/ribbon'), // with downlevelIteration
  swc: require('./plugins/swc-2020/ribbon'), // @swc/core 1.16.32
  babel: require('./plugins/babel7-es5-min/ribbon'), // Babel 7 with preset-env for Internet Explorer 11, minified
  sucrase: require('./plugins/sucrase/ribbon'), // 3.35.1
  rollup: require('./plugins/rollup4'), // 4.71.1
  'rollup-umd': require('./plugins/rollup2-umd'), // 2.80.0
  rolldown: require('./plugins/rolldown-min'), // 1.6.0, minified
  vite: require('./plugins/vite'), // 6.4.6, as a library
  webpack: require('./plugins/webpack'), // 5.114.3
  'webpack-umd': require('./plugins/webpack-umd'), // for browsers with ES5
}
const colors = { b: '#fff', extra: '#336699' }

const classes = 'ribbon-top ribbon-bottom hover:ribbon-info ribbon-alarm ribbon-extra ribbon-gap-4 ribbon-gap-none ribbon-gap-[3px]'
const seen = (ribbon) => ({
  names: Object.keys(ribbon),
  own: Object.getOwnPropertyNames(ribbon),
  how: Object.keys(ribbon).map((name) => Object.keys(Object.getOwnPropertyDescriptor(ribbon, name))),
  tag: Object.prototype.toString.call(ribbon),
  kinds: ['small', 'default', 'shades'].map((name) => typeof ribbon[name]),
  values: [ribbon.name, ribbon.small, ribbon.large, ribbon.Side.Top, Object.keys(ribbon.Side)],
  lists: [ribbon.list, ribbon.names(), [...ribbon.sizes.keys()]],
  shades: [ribbon.darkest(colors), Object.values(ribbon.shades(colors, 0.1)).map(({ color, light }) => color + light)],
  uses: ribbon.uses, // counted when the plugin runs: each time that something reads it, it is the newest number
})

module.exports = {
  content: [{ raw: Object.keys(plugins).flatMap((name) => [classes.replaceAll('ribbon-', `${name}-`), ...Object.keys(seen(plugins[name])).map((what) => `content-${name}-${what}`)]).join(' ') + ' sided:p-ribbon text-ribbon' }],
  corePlugins: { preflight: false },
  plugins: Object.entries(plugins).map(([prefix, ribbon]) => ribbon.default({ prefix, colors, size: { small: ribbon.small } })),
  theme: {
    extend: {
      content: Object.fromEntries(Object.entries(plugins).flatMap(([name, ribbon]) => Object.entries(seen(ribbon)).map(([what, value]) => [`${name}-${what}`, `'${value}'`]))),
    },
  },
}
