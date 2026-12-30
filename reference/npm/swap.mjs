// Puts the packages of go4wind in the place of Tailwind's in a package.json, the way that
// docs/node.md says. Nothing else in a project changes.
const OURS = ['tailwindcss', 'vite', 'postcss', 'webpack', 'turbopack', 'cli', 'node', 'oxide']
const BUN = 'bun-plugin-tailwind' // which has a version of its own
const nameOf = (name) => (name === 'tailwindcss' || name === BUN ? name : name.replace('@tailwindcss/', ''))
const isOurs = (name) => name === 'tailwindcss' || name === BUN || (name.startsWith('@tailwindcss/') && OURS.includes(nameOf(name)))

/**
 * Returns the package.json with go4wind in it. versions are those of the stand-ins, 4 and 3.
 * manager is the package manager, because each has a field of its own for the packages that
 * others bring along.
 */
export function swap(about, versions, manager = 'npm') {
  about = structuredClone(about)
  const major = /(^|[^\d.])3(\.|$)/.test((about.dependencies?.tailwindcss ?? about.devDependencies?.tailwindcss ?? '4').replace(/^npm:.*@/, '')) ? 3 : 4
  const alias = (name) => `npm:@go4wind/${nameOf(name)}@${name === 'tailwindcss' ? versions[major] : name === BUN ? '0.1.2' : versions[4]}`
  for (const kind of ['dependencies', 'devDependencies']) {
    for (const name of Object.keys(about[kind] ?? {})) if (isOurs(name)) about[kind][name] = alias(name)
  }
  const all = Object.fromEntries(['tailwindcss', ...(major === 4 ? OURS.slice(1).map((name) => `@tailwindcss/${name}`) : [])].map((name) => [name, alias(name)]))
  return pin(about, all, manager)
}

/** Sets the version of packages, also where another package brings them along. */
export function pin(about, all, manager = 'npm') {
  if (manager === 'yarn') about.resolutions = { ...about.resolutions, ...all }
  else if (manager === 'pnpm') about.pnpm = { ...about.pnpm, overrides: { ...about.pnpm?.overrides, ...all } }
  else about.overrides = { ...about.overrides, ...all }
  return about
}
