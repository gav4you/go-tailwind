// Records what Tailwind's upgrade tool changes in random texts, in which class names are
// next to what tells whether they are class names: quotes, attributes, operators, styles.
// The oracle for TestTexts in internal/upgrade.
//
// Run: cd reference/upgrade && npm ci && node texts.mjs <checkout>
//   <checkout>: a git checkout of tailwindlabs/tailwindcss, see tool.mjs
// Writes ../../testdata/tailwind4/upgrade-texts.json.gz.
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { random, writeFixture } from '../tailwind4/lib.mjs'
import { bundle, here } from './tool.mjs'

const checkout = process.argv[2]
if (!checkout) throw new Error('usage: node texts.mjs <tailwindcss checkout>')
const src = path.resolve(checkout, 'packages/@tailwindcss-upgrade/src')

const { migrateContents, load, installed } = await import(pathToFileURL(await bundle({
  checkout, entry: 'texts', name: 'texts',
  plugins: [{
    name: 'entry',
    setup(build) {
      build.onResolve({ filter: /^texts$/ }, () => ({ path: 'texts', namespace: 'entry' }))
      build.onLoad({ filter: /.*/, namespace: 'entry' }, () => ({ loader: 'js', resolveDir: src, contents: `
        export { default as migrateContents } from './codemods/template/migrate.ts'
        export { __unstable__loadDesignSystem as load } from '@tailwindcss/node'
        export { installed } from './utils/version.ts'
      ` }))
      build.onLoad({ filter: /utils\/version\.ts$/ }, () => ({ loader: 'js', contents: `
        export const installed = { version: 3 }
        export const isMajor = (version) => installed.version === version
        export const isGreaterThan = (version) => installed.version > version
      ` }))
    },
  }],
})))

const names = ['shadow', 'border', 'rounded', 'blur', 'ring', 'outline', '!border', 'flex', 'outline-none', 'flex-grow', 'flex-shrink-0', 'hover:shadow', 'shadow-sm', 'group-[]:flex', '[color:_red]', 'tw__flex', 'shadow/50', '!flex', 'flex!', 'overflow-ellipsis', 'bg-[--x]']
const pieces = [
  '"', "'", '`', '"', "'", ' ', ' ', ' ', ' ', '\n', '\n', '\t', '(', ')', '{', '}', '[', ']', ',', ';', ':', '=', '==', '===', '!=', '=>', '>=', '<=', '<', '>', '?', '&&', '||', '.', '\\', '\u00a0', '😀',
  'class="', "class='", 'className="', 'className={"', ':class="', 'CLASS="', 'v-if="', 'x-if="', 'title="', 'variant', 'variant=', 'variant="', "variant='", 'variant={', 'variant: ', 'variant: {', 'variant: "', 'variant === "', 'data-variant="',
  'invariant="', '$variant = "', 'const variant = active ? "', 'variants: { variant: { default: "', 'placeholder="', 'placeholder={"', "emit('", "$emit('", "omit('", "addEventListener('", 'wire:click="', 'wire:', 'style="', ':style="', 'style = "', '<div ', '</div>', '<p style="',
  '<style>', '</style>', '<style lang="scss">', '.foo {', 'color: ', 'w-1/2 ', 'cn("', 'clsx("', '/>', '// ', 'active ? "', ' : "', 'x.', ' (', '" + ', '"}', "')", '",', '" ',
]
const pick = random(4711)
const any = (list) => list[Math.floor(pick() * list.length)]
const texts = [...new Set(Array.from({ length: 6000 }, () => Array.from({ length: 3 + Math.floor(pick() * 22) }, () => (pick() < 0.3 ? any(names) + any(['', '', ' ', '"', "'", ': ', '.', '('])  : any(pieces))).join('')))]

const records = []
for (const version of [4, 3]) {
  installed.version = version
  const design = await load('@import "tailwindcss";', { base: here }) // it remembers what became of each name
  const results = []
  for (const text of texts) {
    try {
      const now = await migrateContents(design, null, text, 'html')
      results.push(now === text ? 0 : now)
    } catch (error) {
      results.push(null) // `<style` at the end of a text
    }
  }
  records.push({ version, results })
  console.log(version, results.filter((r) => r).length, 'of', texts.length, 'changed,', results.filter((r) => r === null).length, 'failed')
}
writeFixture('upgrade-texts', { texts, records })
