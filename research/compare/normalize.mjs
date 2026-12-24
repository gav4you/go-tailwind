// Rewrites the stylesheets of some builds in one and the same way, so that
// only real differences are left between programs that format their CSS
// differently: no nesting, the same spelling of colours and numbers, no
// comments. It is the optimizer that Tailwind 4 itself uses, with its settings.
//
//	node compare/normalize.mjs DIR TOOL...
//
// DIR/out/TOOL/* goes to DIR/out/TOOL.normal/*.
import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'

const [root, ...tools] = process.argv.slice(2)
const { transform, Features } = createRequire(path.resolve(root, 'package.json'))('lightningcss')

const once = (code) =>
  transform({
    filename: 'input.css',
    code,
    minify: true,
    nonStandard: { deepSelectorCombinator: true },
    include: Features.Nesting | Features.MediaQueries,
    exclude: Features.LogicalProperties | Features.DirSelector | Features.LightDark,
    targets: { safari: (16 << 16) | (4 << 8), ios_saf: (16 << 16) | (4 << 8), firefox: 128 << 16, chrome: 111 << 16 },
    errorRecovery: true,
  }).code

const pretty = (code) => transform({ filename: 'input.css', code, errorRecovery: true }).code

for (const tool of tools) {
  const from = path.join(root, 'out', tool)
  const to = from + '.normal'
  fs.mkdirSync(to, { recursive: true })
  let failed = 0
  for (const name of fs.readdirSync(from)) {
    try {
      // Twice, as Tailwind does: the first pass can put equal rules side by side.
      // Some write what is not text, and everyone names their own version.
      const css = Buffer.from(fs.readFileSync(path.join(from, name), 'utf8').replace(/\/\*! tailwindcss v.*?\*\//s, ''))
      fs.writeFileSync(path.join(to, name), pretty(once(once(css))))
    } catch (error) {
      failed++
      fs.writeFileSync(path.join(to, name), fs.readFileSync(path.join(from, name)))
      console.log(`${tool}/${name}: ${error.message}`)
    }
  }
  console.log(`${tool}: ${failed} could not be read`)
}
