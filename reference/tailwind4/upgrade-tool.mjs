// Builds Tailwind's upgrade tool from a checkout, for the scripts that record what it does:
// upgrade.mjs and upgrade-projects.mjs.
//
// The checkout is of tailwindlabs/tailwindcss. go4wind already has the corrections that
// Tailwind made to the tool after 4.3.5, so it is made with
//   git clone https://github.com/tailwindlabs/tailwindcss && cd tailwindcss
//   git checkout v4.3.5
//   git cherry-pick bb212718 50fa2e81 9db5a3f1 388a9da6 97cd43bc c562ea3b d87e3328
// and then #20436, #20745 and #20807. From the next release of Tailwind on, that release is
// enough.
//
// The packages that only the tool needs are not in package.json here:
//   npm install --no-save @tailwindcss/upgrade@4.3.5
import esbuild from 'esbuild'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
export const modules = path.join(here, 'node_modules')
// Next to the packages, so that Node finds them
const work = path.join(modules, `.upgrade-${process.pid}`)

// Everything else of the tool is in the checkout
const external = [
  '@jridgewell/remapping', '@tailwindcss/oxide', 'dedent', 'enhanced-resolve', 'globby', 'jiti', 'lightningcss', 'magic-string', 'mri', 'picocolors',
  'postcss', 'postcss-import', 'postcss-selector-parser', 'prettier', 'semver', 'source-map-js', 'tree-sitter', 'tree-sitter-typescript',
]

// What the tool finds out about the computer that it runs on. The projects here have no
// packages of their own and are in no git repository, and nothing gets installed.
const replaced = {
  'version.ts': `const major = () => Number(globalThis.__major ?? process.env.TAILWIND_MAJOR ?? 3)
    export const isMajor = (version) => version === major()
    export const isGreaterThan = (version) => major() > version
    export const installedTailwindVersion = () => major() + '.0.0'
    export const expectedTailwindVersion = installedTailwindVersion`,
  'git.ts': `export const isRepoDirty = () => false
    export const gitRoot = () => null`,
  'packages.ts': `import fs from 'node:fs'
    export const pkg = (base) => ({
      manager: async () => 'npm',
      add: async () => {},
      remove: async () => {},
      has: async (name) => {
        try {
          const { dependencies, devDependencies } = JSON.parse(fs.readFileSync(base + '/package.json', 'utf8'))
          return Boolean(dependencies?.[name] ?? devDependencies?.[name])
        } catch {
          return false
        }
      },
    })`,
}

/** Bundles a file of the checkout, or a script about them, and returns where the result is. */
export async function build(checkout, name, entry, plugins = []) {
  const packages = path.resolve(checkout, 'packages')
  const outfile = path.join(work, `${name}.mjs`)
  await esbuild.build({
    ...entry,
    bundle: true, format: 'esm', platform: 'node', target: 'node22', outfile, logLevel: 'warning', external,
    alias: {
      tailwindcss: path.join(packages, 'tailwindcss/src/index.ts'),
      '@tailwindcss/node': path.join(packages, '@tailwindcss-node/src/index.ts'),
    },
    plugins: [...plugins, {
      name: 'computer',
      setup(build) {
        build.onResolve({ filter: /dist\/default-theme$/ }, () => ({ path: path.join(packages, 'tailwindcss/src/compat/default-theme.ts') }))
        build.onLoad({ filter: /tailwindcss-upgrade\/src\/utils\/(version|git|packages)\.ts$/ }, ({ path: file }) => ({ contents: replaced[path.basename(file)], loader: 'js' }))
      },
    }],
  })
  return outfile
}

/** Loads the tool's functions by the paths of their files in packages/@tailwindcss-upgrade/src. */
export async function load(checkout, exports) {
  const src = path.resolve(checkout, 'packages/@tailwindcss-upgrade/src')
  const contents = Object.entries(exports).map(([file, names]) => `export { ${names} } from ${JSON.stringify(file)}`).join('\n')
  return import(pathToFileURL(await build(checkout, 'functions', { stdin: { contents, resolveDir: src, loader: 'ts' } })))
}

/** Removes what was built. */
export const clean = () => fs.rmSync(work, { recursive: true, force: true })
