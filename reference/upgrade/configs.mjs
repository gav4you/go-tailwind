// Records what Tailwind's upgrade tool makes of random configs: the CSS for them or that they
// stay, and what it makes of class names in a project with such a config. The oracle for
// TestRandomConfigs in internal/upgrade.
//
// Run: cd reference/upgrade && npm ci && (cd .. && npm ci) && node configs.mjs <checkout> [count [seed [name]]]
//   <checkout>: a git checkout of tailwindlabs/tailwindcss, see tool.mjs
// Writes ../../testdata/tailwind4/upgrade-configs.json.gz.
import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'
import { fork } from 'node:child_process'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { stripVTControlCharacters } from 'node:util'
import { random, writeFixture } from '../tailwind4/lib.mjs'
import { bundle, here, VERSION, work } from './tool.mjs'

const checkout = process.argv[2]
if (!checkout) throw new Error('usage: node configs.mjs <tailwindcss checkout> [count [seed [name]]]')
const count = Number(process.argv[3] ?? 1000), seed = Number(process.argv[4] ?? 4711)
const src = path.resolve(checkout, 'packages/@tailwindcss-upgrade/src')
const processes = 4

// ---- Configs ----

let pick
const any = (list) => list[Math.floor(pick() * list.length)]
const some = (most, make) => Array.from({ length: Math.floor(pick() * (most + 1)) }, make)
const maybe = (chance, text) => (pick() < chance ? text : '')
const quote = (text) => (pick() < 0.7 ? `'${text.replaceAll("'", "\\'")}'` : JSON.stringify(text))

// Names such as A_b get lost in the tool: the class becomes h--a_b and the variable --height-A_b
const keys = ['a', 'b', 'brand', 'DEFAULT', 'x-y', 'superRed', 'superRED', '2xl', 'xs', 'sm', 'md', 'lg', '1/2', '0.5', '2.5', '4', '13', '128', 'w%', 'with space', 'ä', 'a_b', '-x', '50', '500', 'foo', 'bar', 'full', 'none', 'primary']
const key = (name) => (/^[a-z][a-z0-9]*$/i.test(name) && pick() < 0.8 ? name : quote(name))
const object = (names, value, most = 3) => {
  const all = [...new Set(some(most, () => any(names)))]
  return `{${all.map((name) => ` ${key(name)}: ${value(name)}`).join(',')}${all.length ? ' ' : ''}}`
}
const text = (list) => () => quote(any(list))
const size = () => any([text(['1rem', '3.25rem', '0.625rem', '32rem', '10px', '50%', '-1px', '0', '0px', 'calc(100% - 1rem)', 'var(--x)', 'auto', '0.5', '1.5', '100vh', '2']), () => any(['0', '1', '0.5', '10', '1.25'])])()
const color = () => any([
  text(['#123456', '#fff', 'red', 'rgb(1 2 3 / <alpha-value>)', 'rgb(var(--c)/<alpha-value>)', 'rgb(var(--c) /  <alpha-value>)', 'hsl(var(--x))', 'rgba(1, 2, 3, <alpha-value>)', 'currentColor', 'currentcolor', 'transparent', 'var(--x)', 'hsl(var(--x) / <alpha-value>) <alpha-value>', 'oklch(0.7 0.1 200)', 'color-mix(in srgb, red 50%, blue)']),
  text(['#0a0b0c', 'rgb(9 9 9)']),
])()
const colors = () => (pick() < 0.4 ? object(['50', '100', '500', 'DEFAULT', 'light', 'foreground', 'superRed', 'x-y'], () => (pick() < 0.1 ? object(['DEFAULT', 'a'], color) : color())) : color())
const lists = { family: ['Inter', 'sans-serif', '"Open Sans"', 'ui-monospace', 'Foo Bar', 'var(--font-x)'], shadow: ['0 0 1px red', 'inset 0 1px 0 0 rgb(0 0 0 / 5%)', '0 1px 2px var(--x)', 'none'] }
const fontSize = () => any([
  size, size, () => `[${size()}, ${size()}]`, () => `[${quote('14px')}, { lineHeight: ${size()}${maybe(0.5, `, letterSpacing: '-0.01em'`)}${maybe(0.3, ', fontWeight: 500')} }]`, () => `['1rem']`, () => `['1rem', { lineHeight: null }]`, () => `['1rem', {}]`,
])()
const family = () => any([
  () => `[${some(3, () => quote(any(lists.family))).join(', ')}]`, () => quote('Inter, sans-serif'), () => `[['Inter', 'sans-serif'], { fontFeatureSettings: ${quote('"cv11"')} }]`, () => `['Inter, sans-serif', { fontFeatureSettings: ${quote('"cv11", "ss01"')}, fontVariationSettings: ${quote('"opsz" 32')} }]`,
])()
const shadow = () => (pick() < 0.3 ? `[${some(2, () => quote(any(lists.shadow))).join(', ')}]` : quote(any(lists.shadow)))
const steps = () => object(['0%', '100%', 'from', 'to', '0%, 50%', '100%'], () => object(['transform', 'opacity', 'backgroundColor', '--x', 'WebkitTransform'], () => any([() => quote(any(['rotate(1turn)', '1', 'red', 'theme(colors.red.500)'])), () => any(['0', '1', '0.5'])])()), 3)
const animation = text(['spin 1s linear infinite', 'x 2s', 'foo var(--t, 1s) ease', 'none'])
const width = () => any([text(['640px', '40rem', '1000px', '1400px']), text(['640px', '1400px']), () => `{ min: ${quote(any(['640px', '900px']))} }`, () => any(['640', '1000'])])()
const container = () => {
  const parts = []
  if (pick() < 0.6) parts.push(`center: ${any(['true', 'true', 'false'])}`)
  if (pick() < 0.6) parts.push(`padding: ${any([text(['1rem', '2rem']), () => object(['DEFAULT', 'sm', 'lg', '2xl', 'foo'], text(['1rem', '3rem', '10px']), 4)])()}`)
  if (pick() < 0.4) parts.push(`screens: ${object(['sm', 'md', 'lg', '2xl', 'foo'], width)}`)
  return `{ ${parts.join(', ')} }`
}
const states = object.bind(null, ['a', 'x-y', 'grid', 'sort', 'foo'])
const special = {
  colors: () => object(keys, colors, 4),
  fontSize: () => object(keys, fontSize), fontFamily: () => object(['sans', 'mono', 'serif', 'x-y', 'heading', 'openSans'], family), boxShadow: () => object(keys, shadow), dropShadow: () => object(keys, shadow),
  keyframes: () => object(['spin', 'x', 'fooBar', 'x-y'], steps), animation: () => object(['spin', 'x', 'fooBar', 'x-y', 'DEFAULT'], animation), screens: () => object(['sm', 'md', 'lg', '2xl', 'foo', 'x-y', 'tabletBig'], width), container,
  aria: () => states((name) => quote(any([`${name}=true`, `${name}="true"`, 'sort=ascending', 'busy=true', 'x="y"']))), data: () => states((name) => quote(any([name, 'ui~="checked"', 'state=open', name]))),
  supports: () => states((name) => quote(any(['display: grid', `${name}: var(--tw)`, `(${name}: var(--tw))`, '(display: grid) and (not (display: x))', 'selector(:has(a))']))),
  opacity: () => object(['5', '15', '2.5', 'a', '50', '67'], () => any(["'0.15'", "'0.5'", '0.05', "'.67'", "'50%'", "'15'", '1', "'0.025'", '15'])),
  spacing: () => object(['1', '4', '13', '128', '4.5', '2.5', 'a', 'x-y', '0', 'px', '1/2', '18'], () => any([size, () => quote(any(['0.25rem', '1rem', '3.25rem', '32rem', '1.125rem', '0.625rem', '4.5rem', '16px']))])(), 5),
  content: () => object(['a', 'x-y'], text(["'x'", "\"'\"", 'attr(x)', '"→"'])), backgroundImage: () => object(['hero', 'x-y'], text(["url('/a.png')", 'linear-gradient(red, blue)', 'linear-gradient(to right, theme(colors.red.500), blue)'])),
  transitionTimingFunction: () => object(['DEFAULT', 'x-y', 'inOut'], text(['cubic-bezier(0.4, 0, 0.2, 1)', 'linear'])), transitionDuration: () => object(['DEFAULT', '2000', 'slow'], text(['2s', '150ms'])), transitionProperty: () => object(['DEFAULT', 'height', 'x-y'], text(['height', 'color, width'])),
  gridTemplateColumns: () => object(['16', 'main', 'x-y'], text(['repeat(16, minmax(0, 1fr))', '200px 1fr'])), aspectRatio: () => object(['4/3', 'x-y', 'video'], text(['4 / 3', '16/9'])), zIndex: () => object(['60', 'modal', '-1'], () => any(['60', "'100'", "'auto'"])),
}
const ofColors = /Color$|^(fill|stroke|gradientColorStops)$/
const source = createRequire(path.join(here, '../package.json'))
const sections = Object.keys(source('tailwindcss/defaultTheme'))
const paths = ['colors.red.500', 'spacing', 'colors', 'spacing.4', 'spacing[2.5]', 'fontSize.sm', 'fontFamily.sans', 'colors.blue', 'borderRadius.DEFAULT', 'screens', 'unknown.x', 'width', 'maxWidth.md', 'colors.brand', 'colors.brand.500', 'fontSize.lg[1].lineHeight', 'boxShadow.md']
const theme = () => `theme(${quote(any(paths))}${maybe(0.2, `, ${quote('1px')}`)})`
const plain = (name) => (special[name] ?? (ofColors.test(name) ? special.colors : () => object(keys, size)))()
const section = (name) => {
  const value = plain(name)
  if (pick() < 0.9 || name === 'screens' || name === 'keyframes') return value
  const more = `{ ...theme(${quote(any(ofColors.test(name) || name === 'colors' ? ['colors', 'colors.red', 'borderColor'] : ['spacing', 'width', 'fontSize', 'borderRadius']))}),${value.slice(1)}`
  return any([() => `({ theme }) => (${more})`, () => `(theme) => (${more})`, () => `({ theme }) => (${value.replace(/'[^',:{}\[\]"\\]*'(?=[ ,}])/, () => theme())})`, () => `theme => ({ x: ${theme()}, y: ${theme()} })`, () => (name === 'colors' ? `({ colors }) => ({ ...colors, x: colors.red[500] })` : `({ theme }) => theme('spacing')`)])()
}
const common = ['colors', 'spacing', 'fontSize', 'fontFamily', 'screens', 'keyframes', 'animation', 'container', 'boxShadow', 'borderRadius', 'aria', 'data', 'supports', 'opacity', 'borderColor', 'ringColor', 'ringWidth', 'borderWidth', 'outlineWidth', 'transitionDuration', 'maxWidth', 'lineHeight', 'letterSpacing', 'height', 'width', 'zIndex', 'backgroundImage', 'transitionProperty', 'transitionTimingFunction', 'containers', 'typography', 'blur', 'dropShadow']
const names = () => [...new Set(some(4, () => (pick() < 0.8 ? any(common.slice(0, pick() < 0.95 ? -4 : common.length)) : any(sections))))]
const themeObject = () => {
  const own = names().filter((name) => name !== 'extend'), extended = names()
  const parts = pick() < 0.5 ? own.map((name) => `${key(name)}: ${section(name)}`) : []
  if (pick() < 0.8) parts.splice(Math.floor(pick() * (parts.length + 1)), 0, `extend: {${extended.map((name) => `\n      ${key(name)}: ${section(name)},`).join('')}\n    }`)
  return `{\n${parts.map((part) => `    ${part},\n`).join('')}  }`
}
const darkMode = () => any([
  () => "'class'", () => "'media'", () => "'selector'", () => 'false', () => `['class']`, () => `['class', ${quote('[data-theme="dark"]')}]`, () => `['selector', '.night']`, () => `['variant', '&:not(.light *)']`, () => `['variant', ['@media (prefers-color-scheme: dark) { &:not(.light *) }', '&:is(.dark *)']]`, () => `['variant', ['&:is(.dark *)', '&:is(.night *)']]`, () => `['variant', '@media (prefers-color-scheme: dark) { &:not(.light *) }']`, () => `['variant', '.dark']`, () => `['variant', '.x']`, () => `['variant']`, () => `['media', '.x']`, () => "['class', ['.a', '.b']]",
])()
const patterns = ['./src/**/*.{html,js}', './src/**/*.html', 'src/**/*', './public/*.html', './**/*.html', './index.html', '!./src/x.html', './node_modules/lib/**/*.js', '../other/**/*.html', './dist/*.js', './src/*.txt', './nothing/**/*.php', './src/[b]/c.html', './**/*', './src/a.{html,php}', '.hidden/*.html', './templates/**/*.go', './src/big.svg', './styles/*.css', './src/package-lock.json']
const list = () => `[${some(3, () => quote(any(patterns))).join(', ')}]`
const content = () => any([list, list, list, () => `{ files: ${list()} }`, () => `{ relative: ${any(['true', 'false'])}, files: ${list()} }`, () => `{ files: ${list()}, extract: {} }`, () => `{ files: ${list()}, transform: { md: (x) => x } }`, () => `['./src/*.html', { raw: '<a class="flex">' }]`])()
const packages = ['@tailwindcss/typography', '@tailwindcss/forms', '@tailwindcss/container-queries', '@tailwindcss/aspect-ratio']
const option = () => any(["'class'", 'true', 'false', 'null', '1.5', "['a', 'b']", "['a', 1, true, null, 'b c']", '1e3'])
// With these the config stays. The tool leaves them out in place of that if there is another
// option, or if there is a `require()`. And a text with a `\\` loses a part
const badOption = () => any(['[]', '{ a: 1 }', 'undefined', 'x => x', '`a${1}`'])
const plugins = (imports) => `[${some(2, () => {
  const name = any(packages)
  const options = (bad) => (pick() < bad ? `({ className: ${badOption()} })` : `(${maybe(0.8, `{ ${['strategy', 'className', "'x-y'"].slice(Math.floor(pick() * 3)).map((name) => `${name}: ${any(['strategy', 'x']) === 'x' ? option() : quote(any(['class', 'base', 'prose']))}`).join(', ')} }`)})`)
  return any([
    () => `require(${quote(name)})`, () => `require(${quote(name)})`, () => `require(${quote(name)})${options(0)}`,
    () => { const local = `plugin${imports.length}`; imports.push([local, name]); return local + maybe(0.3, options(0.2)) },
    () => `require('./plugin.js')`, () => 'function ({ addUtilities }) {}', () => '{ handler() {} }',
  ].slice(0, pick() < 0.9 ? 5 : 7))()
}).join(', ')}]`
const flags = () => object(['hoverOnlyWhenSupported', 'respectDefaultRingColorOpacity', 'disableColorOpacityUtilitiesByDefault', 'relativeContentPathsByDefault', 'hoverOnlyWhenSupported', 'relativeContentPathsByDefault', ...(pick() < 0.1 ? ['foo'] : [])], () => any(['true', 'true', 'false']))

function config() {
  const imports = [], parts = []
  // The tool finds no plugins if their name is in quotes
  const add = (chance, name, make) => { if (pick() < chance) parts.push(`${name === 'plugins' ? name : key(name)}: ${make()}`) }
  add(0.7, 'content', content)
  add(0.4, 'darkMode', darkMode)
  add(0.15, 'prefix', () => quote(any(['tw-', 'tw', 'x_', '', 'TW-', 'my-app-', '123', 'a1-'])))
  add(0.95, 'theme', themeObject)
  add(0.03, 'corePlugins', () => any(['{ preflight: false }', '[]', "['margin']"]))
  add(0.05, 'future', () => (pick() < 0.1 ? "'all'" : flags()))
  add(0.02, 'experimental', () => any(["{ optimizeUniversalDefaults: true }", '{ generalizedModifiers: true }', "'all'", '{}']))
  add(0.02, 'presets', () => any(['[]', '[{ theme: { extend: { colors: { preset: "red" } } } }]']))
  add(0.015, 'important', () => any(['true', "'#app'", 'false']))
  add(0.015, 'safelist', () => any(["['flex']", '[{ pattern: /bg-/ }]']))
  add(0.01, 'separator', () => "'_'")
  add(0.5, 'plugins', () => plugins(imports))
  parts.sort(() => pick() - 0.5)
  const body = `{\n${parts.map((part) => `  ${part},\n`).join('')}}`
  const isModule = pick() < 0.5, extension = any(isModule ? ['js', 'mjs', 'ts', 'mts'] : ['js', 'cjs', 'cts'])
  const typed = extension.endsWith('ts') ? any(['', ' satisfies Config', ' as any', ' as Config']) : ''
  const lines = imports.map(([local, name]) => (isModule ? `import ${local} from ${quote(name)}` : `${any(['const', 'let', 'var'])} ${local} = require(${quote(name)})`))
  if (typed.includes('Config') && isModule) lines.unshift("import type { Config } from 'tailwindcss'")
  else if (typed.includes('Config')) lines.unshift('type Config = object')
  return [`tailwind.config.${extension}`, [...lines, '', `${isModule ? 'export default' : 'module.exports ='} ${body}${typed}`, ''].join('\n').trimStart()]
}

const utilities = ['bg', 'text', 'p', '-m', 'w', 'max-w', 'h', 'rounded', 'shadow', 'font', 'animate', 'border', 'ring', 'z', 'grid-cols', 'opacity', 'duration', 'ease', 'leading', 'tracking', 'from', 'blur', 'outline', 'divide', 'rounded-t', 'content', 'drop-shadow', 'transition', 'aspect', 'translate-x', 'fill', 'stroke', 'max-w-screen', 'gap', 'inset-x', 'flex']
const variants = ['hover', 'dark', 'sm', 'md', 'lg', '2xl', 'foo', 'x-y', 'aria-a', 'aria-x-y', 'data-foo', 'data-a', 'supports-grid', 'supports-foo', 'group-hover', 'max-md', 'group-aria-a', 'min-[3px]', '[&>a]', 'first', '*']
const fixed = ['flex', 'shadow', 'shadow-sm', 'rounded', 'rounded-sm', 'ring', 'outline-none', 'outline', 'container', 'group', 'peer/a', 'blur', 'flex-grow', 'text-sm', 'bg-gradient-to-r', '[color:red]', 'bg-[--x]', 'btn', 'p-[theme(spacing.4)]', 'bg-[theme(colors.brand.500)]', 'w-[theme(screens.md)]', 'text-[theme(fontSize.sm)]', 'font-[theme(fontFamily.x-y)]', 'max-w-[theme(screens.foo)]', 'border-[theme(borderColor.DEFAULT)]', 'm-[calc(100%-theme(spacing.13))]', 'space-x-4', 'prose', 'text-opacity-50', 'bg-red-500', 'p-4', 'p-13', 'p-2.5', 'w-128', 'mt-18']
const ofSections = { colors: ['bg', 'text', 'border', 'ring', 'from', 'fill', 'divide', 'accent', 'shadow'], spacing: ['p', '-m', 'w', 'h', 'gap', 'space-x', 'max-w', 'inset-x', 'translate-x'], fontSize: ['text'], fontFamily: ['font'], screens: ['max-w-screen'], animation: ['animate'], boxShadow: ['shadow'], borderRadius: ['rounded', 'rounded-t'], opacity: ['opacity', 'bg-red-500/'], borderColor: ['border', 'divide'], ringColor: ['ring'], ringWidth: ['ring'], borderWidth: ['border', 'border-x'], outlineWidth: ['outline'], transitionDuration: ['duration'], maxWidth: ['max-w'], lineHeight: ['leading', 'text-sm/'], letterSpacing: ['tracking'], height: ['h'], width: ['w'], zIndex: ['z'], backgroundImage: ['bg'], transitionProperty: ['transition'], transitionTimingFunction: ['ease'], blur: ['blur'], dropShadow: ['drop-shadow'], gridTemplateColumns: ['grid-cols'], aspectRatio: ['aspect'], content: ['content'] }
const className = (prefix, theme) => {
  const own = (name) => Object.keys(theme[name] ?? {}).filter((key) => key !== '__CSS_VALUES__')
  const known = Object.keys(theme).filter((name) => ofSections[name] && own(name).length)
  const ofTheme = () => {
    const name = any(known), first = any(own(name)), value = theme[name][first]
    const second = typeof value === 'object' && !Array.isArray(value) && value && Object.keys(value).length ? any(Object.keys(value)) : 'DEFAULT'
    return `${any(ofSections[name])}-${first === 'DEFAULT' ? '' : first}${second === 'DEFAULT' ? '' : `-${second}`}`.replace('/-', '/').replace(/-$/, '')
  }
  const base = pick() < 0.35 ? any(fixed) : known.length && pick() < 0.7 ? `${ofTheme()}${maybe(0.1, '/50')}` : `${any(utilities)}-${any(keys)}${maybe(0.15, `-${any(['50', '500', 'DEFAULT', 'foreground', 'superRed'])}`)}${maybe(0.1, any(['/50', '/[.5]', '/a', '/2.5', '/sm']))}`
  const name = base[0] === '-' ? `-${prefix}${base.slice(1)}` : `${prefix}${base}`
  return some(1.5, () => `${any(variants)}:`).join('') + maybe(0.05, '!') + name
}

// ---- What the tool makes of them ----

// Where it looks for files: a project in a repository, and something next to it
const files = ['index.html', 'src/a.html', 'src/x.html', 'src/a.php', 'src/b/c.html', 'src/b/d.js', 'src/n.txt', 'src/big.svg', 'src/package-lock.json', 'public/index.html', 'node_modules/lib/x.js', 'dist/app.js', '.hidden/x.html', 'templates/a.go', 'styles/app.css', '../other/x/y.html']

if (process.send) {
  const { prepareConfig, migrateJsConfig, migrateCandidate } = await import(process.argv[5])
  const project = process.argv[6]
  process.on('message', async ([from, to]) => {
    const records = []
    const { exit } = process, { write } = process.stderr, { warn } = console
    for (let i = from; i < to; i++) {
      pick = random(seed * 100003 + i)
      const [name, text] = config()
      const file = path.join(project, String(i), name)
      // Each of them is in a project of its own, because Node remembers what it has loaded
      fs.cpSync(path.join(project, 'template'), path.join(project, String(i), 'app'), { recursive: true, verbatimSymlinks: true })
      const base = path.join(project, String(i), 'app'), full = path.join(base, name)
      fs.cpSync(path.join(project, 'other'), path.join(project, String(i), 'other'), { recursive: true })
      fs.writeFileSync(full, text)
      const record = { name, text }
      let output = []
      try {
        process.exit = () => { throw new Error('exit') }
        process.stderr.write = (text) => output.push(text)
        console.warn = () => {}
        const { designSystem, userConfig, newPrefix, sources } = await prepareConfig(full, { base })
        record.prefix = newPrefix
        const old = userConfig.prefix ?? ''
        record.content = sources.map(({ pattern }) => pattern)
        const css = await migrateJsConfig(designSystem, full, base)
        if (css) for (const list of [css.sources, css.plugins]) for (const item of list) item.base = path.relative(base, item.base)
        record.css = css
        if (i % 10) continue // this takes a second or two for each config
        record.classes = Object.fromEntries(Array.from({ length: 50 }, () => className(pick() < 0.9 ? old : '', userConfig.theme)).map((name) => [name, name]))
        for (const name of Object.keys(record.classes)) record.classes[name] = await migrateCandidate(designSystem, userConfig, name).catch(() => null)
      } catch (error) {
        const said = stripVTControlCharacters(output.join('')).replace(/^\u2502(?: \u21b3)?/gm, '').replaceAll(base, '<base>').replace(/\s+/g, ' ').trim()
        record.error = error.message === 'exit' ? said : `${error.message} (it crashes)`
      } finally {
        process.exit = exit
        process.stderr.write = write
        console.warn = warn
        fs.rmSync(path.join(project, String(i)), { recursive: true })
        records.push(record)
      }
    }
    process.send(records)
  })
} else {
  const tool = pathToFileURL(await bundle({
    checkout, entry: 'configs', name: 'configs',
    plugins: [{
      name: 'entry',
      setup(build) {
        build.onResolve({ filter: /^configs$/ }, () => ({ path: 'configs', namespace: 'entry' }))
        build.onLoad({ filter: /.*/, namespace: 'entry' }, () => ({ loader: 'js', resolveDir: src, contents: `
          export { prepareConfig } from './codemods/template/prepare-config.ts'
          export { migrateJsConfig } from './codemods/config/migrate-js-config.ts'
          export { migrateCandidate } from './codemods/template/migrate.ts'
        ` }))
        build.onLoad({ filter: /utils\/version\.ts$/ }, () => ({ loader: 'js', contents: `
          export const isMajor = (version) => version === 3
          export const isGreaterThan = (version) => version < 3
        ` }))
      },
    }],
  }))
  const project = path.join(work, 'projects')
  for (const file of files) {
    const full = path.join(project, 'template', file)
    fs.mkdirSync(path.dirname(full), { recursive: true })
    fs.writeFileSync(full, 'flex')
  }
  fs.writeFileSync(path.join(project, 'template/.gitignore'), 'dist\n')
  fs.writeFileSync(path.join(project, 'template/plugin.js'), "module.exports = require('tailwindcss/plugin')(({ addUtilities }) => addUtilities({ '.x': { color: 'red' } }))\n")
  fs.mkdirSync(path.join(project, 'template/.git'))
  const modules = path.join(project, 'template/node_modules')
  fs.mkdirSync(path.join(modules, '@tailwindcss'), { recursive: true })
  for (const name of ['tailwindcss', ...packages]) fs.symlinkSync(path.join(here, '../node_modules', name), path.join(modules, name))

  const parts = []
  for (let from = 0; from < count; from += 25) parts.push([from, Math.min(from + 25, count)])
  const records = []
  // Each design system stays in memory, so a process ends after some parts.
  await Promise.all(Array.from({ length: processes }, () => new Promise((resolve, reject) => {
    const start = () => {
      if (!parts.length) return resolve()
      const child = fork(fileURLToPath(import.meta.url), [checkout, count, seed, tool.href, project], { stdio: ['ignore', 'inherit', 'inherit', 'ipc'] })
      let part, left = 4
      const next = () => {
        if (!left-- || !(part = parts.shift())) return child.disconnect()
        child.send(part)
      }
      child.on('message', (list) => { records.splice(0, 0, ...list.map((record, i) => [part[0] + i, record])); part = null; next() })
      child.on('exit', (code, signal) => part ? reject(new Error(`the process for ${part} ended with ${code ?? signal}`)) : start())
      child.on('error', reject)
      next()
    }
    start()
  })))
  const cases = records.sort(([a], [z]) => a - z).map(([, record]) => record)
  console.log(`${cases.length} configs, ${cases.filter((c) => c.error).length} failed, ${cases.filter((c) => c.css).length} moved, ${cases.filter((c) => c.css === null).length} stay`)
  if (process.env.ERRORS) for (const c of cases) if (c.error) console.log(c.error.split('\n')[0].slice(0, 200))
  writeFixture(process.argv[5] ?? 'upgrade-configs', { version: VERSION, files, cases })
}
