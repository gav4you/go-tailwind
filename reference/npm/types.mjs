// Checks two programs in TypeScript, one for each version of Tailwind, against Tailwind's
// packages and those of go4wind, in the ways that TypeScript finds packages. With go4wind there
// can be no error that is not there with Tailwind's.
//
//   go run ./tools/npm -version 1.2.0 -systems host -o /tmp/npm
//   node reference/npm/types.mjs /tmp/npm /tmp/types
import { spawn, spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { settingsFor, startRegistry } from './registry.mjs'
import { swap } from './swap.mjs'

const [packages, folder] = process.argv.slice(2)
const NEEDS = { typescript: '^5.9.0', '@types/node': '^24.0.0', postcss: '^8.0.0' }
const four = `import { compile, type Config } from 'tailwindcss'
import colors from 'tailwindcss/colors'
import theme from 'tailwindcss/defaultTheme'
import flatten from 'tailwindcss/lib/util/flattenColorPalette'
import plugin, { type PluginAPI, type PluginCreator, type PluginUtils, type ThemeConfig } from 'tailwindcss/plugin'
import postcss from '@tailwindcss/postcss'
import vite from '@tailwindcss/vite'
import { compile as compileInNode, optimize, Features, __unstable__loadDesignSystem } from '@tailwindcss/node'
import { Scanner } from '@tailwindcss/oxide'
import { defineConfig } from 'vite'

export const extend: ThemeConfig = {
  colors: { brand: colors.red[500], sky: colors.sky },
  fontFamily: { a: theme.fontFamily.sans.join() },
  width: ({ theme }: PluginUtils) => theme('spacing'),
}
export const config = {
  content: ['./a.html'],
  darkMode: 'class',
  theme: { extend },
  plugins: [
    plugin(({ addUtilities, matchUtilities, matchVariant, theme, addVariant }) => {
      addUtilities({ '.a': { color: 'red', '&:hover': { color: 'blue' } } })
      matchUtilities({ b: (value, { modifier }) => ({ width: value, x: modifier ?? '' }) }, { values: theme('spacing'), type: 'length' })
      matchVariant('c', (value, { modifier }) => [\`&:is(\${value})\`, \`\${modifier}\`], { values: { a: 'a' } })
      addVariant('d', ['&:hover', '&:focus'])
    }),
  ],
} satisfies Config
export const withOptions = plugin.withOptions<{ a?: string }>((options = {}) => ({ addBase }) => addBase({ a: { color: options.a ?? 'red' } }), () => ({ theme: {} }))
export const creator: PluginCreator = (api: PluginAPI) => api.addComponents({ '.b': { color: 'red' } })
export const flat: string[] = Object.values(flatten(colors))

export default defineConfig({
  plugins: [vite({ optimize: { minify: true } })],
  css: { postcss: { plugins: [postcss({ base: '.', optimize: false })] } },
})

export async function main() {
  const { build, sources, root } = await compile('@tailwind utilities', { base: '/', loadStylesheet: async (id, base) => ({ path: id, base, content: '' }) })
  const css: string = build(['flex'])
  const found: string[] = new Scanner({ sources: [...sources, { base: '.', pattern: '**/*', negated: false }] }).scan()
  const compiler = await compileInNode('', { base: '.', onDependency: (path) => void path.length })
  if (compiler.features & Features.Utilities) optimize(compiler.build(found), { minify: true }).code.length
  const system = await __unstable__loadDesignSystem('', { base: '.' })
  const order: [string, bigint | null][] = system.getClassOrder(['flex'])
  return [css, order, root === 'none' || root?.pattern, system.candidatesToCss(['a'])]
}
`
const three = `import tailwindcss, { type Config } from 'tailwindcss'
import colors from 'tailwindcss/colors'
import defaultConfig from 'tailwindcss/defaultConfig'
import theme from 'tailwindcss/defaultTheme'
import loadConfig from 'tailwindcss/loadConfig'
import plugin from 'tailwindcss/plugin'
import resolveConfig from 'tailwindcss/resolveConfig'
import type { CustomThemeConfig, OptionalConfig, PluginAPI, PluginCreator } from 'tailwindcss/types/config'
import postcss from 'postcss'

const config = {
  content: ['./a.html'],
  darkMode: ['class', '.dark'],
  theme: { extend: { colors: { brand: colors.red[500] }, fontFamily: { a: theme.fontFamily.sans } } },
  plugins: [
    plugin(({ addUtilities, matchUtilities, theme, addVariant, e }) => {
      addUtilities({ ['.' + e('a/b')]: { color: 'red' } })
      matchUtilities({ b: (value, { modifier }) => ({ width: value, x: modifier }) }, { values: theme('spacing'), type: 'length' })
      addVariant('c', '&:hover')
    }),
  ],
} satisfies Config
const full = resolveConfig(config)
const values: string[] = [full.theme.colors.brand, full.theme.screens.md]
const creator: PluginCreator = (api: PluginAPI) => api.addComponents({})
const more: Partial<CustomThemeConfig> & Partial<OptionalConfig> = {}
export default [postcss([tailwindcss(config)]), values, creator, more, defaultConfig.content, loadConfig('./x')]
`
const programs = {
  4: { source: four, needs: { ...NEEDS, vite: '^7.0.0', tailwindcss: '4.3.5', ...Object.fromEntries(['vite', 'postcss', 'node', 'oxide'].map((name) => [`@tailwindcss/${name}`, '4.3.5'])) } },
  3: { source: three, needs: { ...NEEDS, tailwindcss: '3.4.19' } },
}
// How TypeScript finds a package, and whether the program is an ES module
const ways = { bundler: ['es2022', 'bundler', 'module'], 'ES module in Node': ['nodenext', 'nodenext', 'module'], 'CommonJS in Node': ['nodenext', 'nodenext', 'commonjs'] }

const { address, close } = await startRegistry(packages)
const hosts = '127.0.0.1,localhost'
const env = { ...process.env, ...settingsFor(address), NO_PROXY: hosts, no_proxy: hosts, npm_config_noproxy: hosts }
const run = (command, args, cwd) =>
  new Promise((resolve) => {
    let output = ''
    const child = spawn(command, args, { cwd, env, stdio: ['ignore', 'pipe', 'pipe'] })
    for (const stream of [child.stdout, child.stderr]) stream.on('data', (text) => (output += text))
    child.on('close', (code) => resolve({ code, output }))
  })

let bad = 0
const theirs = new Map() // errors
for (const [version, { source, needs }] of Object.entries(programs)) {
  for (const kind of ['tailwind', 'go4wind']) {
    const dir = path.resolve(folder, version, kind)
    fs.mkdirSync(dir, { recursive: true })
    const about = { private: true, type: 'module', dependencies: needs }
    const packageJSON = kind === 'go4wind' ? swap(about, { 3: '3.4.19', 4: '4.3.5' }) : about
    fs.writeFileSync(path.join(dir, 'package.json'), JSON.stringify(packageJSON, null, 2))
    fs.rmSync(path.join(dir, 'package-lock.json'), { force: true })
    if (kind === 'go4wind') fs.rmSync(path.join(dir, 'node_modules'), { recursive: true, force: true })
    const { code, output } = await run('npm', ['install', '--ignore-scripts', '--no-audit', '--no-fund', '--prefer-online', '--loglevel=error'], dir)
    if (code) throw new Error(output)
    fs.writeFileSync(path.join(dir, 'program.ts'), source)
    for (const [way, [module, moduleResolution, type]] of Object.entries(ways)) {
      fs.writeFileSync(path.join(dir, 'package.json'), JSON.stringify({ ...packageJSON, type }, null, 2))
      const compilerOptions = { strict: true, module, moduleResolution, target: 'es2022', lib: ['esnext', 'dom'], esModuleInterop: true, noEmit: true, skipLibCheck: kind === 'tailwind' || version === '4', types: ['node'] }
      fs.writeFileSync(path.join(dir, 'tsconfig.json'), JSON.stringify({ compilerOptions, files: ['program.ts'] }, null, 2))
      const { stdout } = spawnSync('node_modules/.bin/tsc', ['-p', '.'], { cwd: dir, encoding: 'utf8' })
      const errors = stdout.split('\n').filter(Boolean)
      if (kind === 'tailwind') {
        theirs.set(version + way, errors)
        continue
      }
      const more = errors.filter((error) => !theirs.get(version + way).includes(error))
      if (more.length) bad++
      console.log(`${more.length ? 'ERRORS' : 'right '} Tailwind ${version}, ${way}: ${errors.length} errors, and ${theirs.get(version + way).length} with Tailwind's`)
      for (const error of more) console.log(`  ${error}`)
    }
  }
}
close()
process.exitCode = bad ? 1 : 0
