// Writes which file Tailwind's loader finds for an import, for the test of
// internal/jsmodule:
//
//   node make-module-cases.cjs > ../internal/jsmodule/testdata/find.json
const fs = require('fs')
const os = require('os')
const path = require('path')
const jiti = require('jiti/dist/jiti')

const pkg = (p) => JSON.stringify(p)
const files = {
  'package.json': pkg({ name: 'app', exports: { './theme': './src/theme.js', './hidden/*': null } }),
  'src/theme.js': '',
  'src/theme.json': '',
  'src/theme.ts': '',
  'src/data.json': '',
  'src/data.ts': '',
  'src/colors.ts': '',
  'src/esm.mjs': '',
  'src/sizes.mts': '',
  'src/both.js': '',
  'src/both/index.js': '',
  'src/brand.config.js': '',
  'src/notes.txt': '',
  'src/index.ts': '',
  'src/list/index.json': '',
  'src/list/index.ts': '',
  'src/typed/index.ts': '',
  'src/main/package.json': pkg({ main: 'lib/entry' }),
  'src/main/lib/entry.js': '',
  'src/main/index.js': '',
  'src/mainDir/package.json': pkg({ main: './lib' }),
  'src/mainDir/lib/index.js': '',
  'src/mainDir/lib/package.json': pkg({ main: 'other.js' }),
  'src/mainDir/lib/other.js': '',
  'src/mainGone/package.json': pkg({ main: 'gone.js' }),
  'src/mainGone/index.js': '',
  'src/noMain/package.json': pkg({ name: 'x' }),
  'src/noMain/index.js': '',
  'node_modules/plain.js': '',
  'node_modules/folder/index.js': '',
  'node_modules/classic/package.json': pkg({ main: 'src/index.js' }),
  'node_modules/classic/src/index.js': '',
  'node_modules/classic/preset.js': '',
  'node_modules/classic/theme/package.json': pkg({ main: 'dark.js' }),
  'node_modules/classic/theme/dark.js': '',
  'node_modules/classic/typed.ts': '',
  'node_modules/@scope/kit/package.json': pkg({ exports: './kit.js' }),
  'node_modules/@scope/kit/kit.js': '',
  'node_modules/@scope/kit/other.js': '',
  'node_modules/modern/package.json': pkg({
    main: 'old.js',
    exports: {
      '.': { types: './a.d.ts', import: './a.mjs', require: './a.cjs' },
      './nested': { node: { import: './b.mjs', default: './b.js' }, default: './c.js' },
      './list': [{ browser: './c.js' }, './b.js'],
      './files/*': './files/*.js',
      './files/deep/*': './deep/*.js',
      './files/secret': null,
      './any/*': './files/*',
      './gone': './gone.js',
      './package.json': './package.json',
    },
  }),
  ...Object.fromEntries(
    ['old.js', 'a.d.ts', 'a.mjs', 'a.cjs', 'b.mjs', 'b.js', 'c.js', 'files/x.js', 'files/secret.js', 'files/deep/y.js', 'deep/y.js', 'files/z.ts']
      .map((f) => ['node_modules/modern/' + f, ''])
  ),
  'src/node_modules/classic/package.json': pkg({}),
  'src/node_modules/classic/near.js': '',
  // What pnpm makes: packages are links, and have what they need next to them.
  'node_modules/.pnpm/linked@1/node_modules/linked/package.json': pkg({ main: 'index.js' }),
  'node_modules/.pnpm/linked@1/node_modules/linked/index.js': '',
  'node_modules/.pnpm/dep@1/node_modules/dep/index.js': '',
}
const links = {
  'node_modules/linked': '.pnpm/linked@1/node_modules/linked',
  'node_modules/.pnpm/linked@1/node_modules/dep': '../../dep@1/node_modules/dep',
  'src/link.js': 'theme.js',
}
const imports = {
  src: `./theme ./theme.js ./theme.json ./theme.ts ./data ./data.json ./colors ./colors.js ./esm ./sizes ./sizes.mjs ./both
    ./both/ ./brand.config ./notes.txt ./notes ./list ./typed ./typed/ . ./ .. ../ ../src ./main ./mainDir ./mainGone ./noMain ./gone
    ./link ./link.js app app/theme app/hidden/x app/other plain plain.js folder classic classic/preset classic/theme classic/typed
    classic/near classic/gone classic/package.json @scope/kit @scope/kit/other @scope @scope/none modern modern/nested modern/list
    modern/files/x modern/files/deep/y modern/files/secret modern/any/x.js modern/any/z modern/any/z.js modern/gone modern/old.js
    modern/package.json linked dep gone`,
  '': './src ./src/theme ./package ./package.json',
  'node_modules/classic/src': '.. ../preset classic modern plain',
  'node_modules/.pnpm/linked@1/node_modules/linked': 'dep linked classic',
}

const root = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'modules-')))
for (const [f, text] of Object.entries(files)) {
  fs.mkdirSync(path.dirname(path.join(root, f)), { recursive: true })
  fs.writeFileSync(path.join(root, f), text)
}
for (const [f, to] of Object.entries(links)) fs.symlinkSync(to, path.join(root, f))
const cases = []
for (const [dir, names] of Object.entries(imports)) {
  const filename = path.join(root, dir, 'from.ts')
  const load = jiti(filename, { cache: false }, { filename })
  for (const name of names.trim().split(/\s+/)) {
    let found = ''
    try {
      found = path.relative(root, load.resolve(name))
    } catch {}
    cases.push([dir, name, found])
  }
}
fs.rmSync(root, { recursive: true })
process.stdout.write(JSON.stringify({ files, links, cases }, null, 1).replace(/\[\n\s+(".*"),\n\s+(".*"),\n\s+(".*")\n\s+\]/g, '[$1, $2, $3]') + '\n')
