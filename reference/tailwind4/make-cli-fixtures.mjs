// Records what npm @tailwindcss/cli does, so that the Go tests need no Node:
//   projects/*.txtar   the stylesheets that it makes of these projects
//   imports.json.gz    the files that `@import` and `@plugin` find in many projects
//   loading.json.gz    the CSS for projects whose plugin or config imports files
// and in examples/hugo/testdata:
//   tailwind4.css      the stylesheet that it makes of the site in that example
//
// A project is a text with files: a line `-- src/app.css --` comes before each.
// The text above them can have lines with options for the command, such as
// `input: src/app.css`, `dir: web` (its --cwd) and `flag: --minify`. This script
// puts the result at the end, as want.css or, when the command fails, as the file
// error.
//
// Run: cd reference/tailwind4 && npm ci && node make-cli-fixtures.mjs
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import * as imports from './imports.mjs'
import { root as tailwindcss, writeFixture } from './lib.mjs'
import * as loading from './loading.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))
const modules = path.dirname(tailwindcss)
const command = path.join(modules, '@tailwindcss/cli/dist/index.mjs')

/** Runs the command in a project and returns the project with the result. */
export function build(text) {
  const [head, ...parts] = text.split(/^-- (.+) --\n/m)
  const options = Object.fromEntries([...head.matchAll(/^(input|dir|flag): (.+)$/gm)].map(([, key, value]) => [key, value]))
  const folder = fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()), 'tw4-project-'))
  const root = path.join(folder, 'project')
  fs.mkdirSync(root)
  text = head
  for (let i = 0; i < parts.length; i += 2) {
    const [name, content] = [parts[i], parts[i + 1]]
    if (name === 'want.css' || name === 'error') continue // from last time
    text += `-- ${name} --\n${content}`
    fs.mkdirSync(path.dirname(path.join(root, name)), { recursive: true })
    fs.writeFileSync(path.join(root, name), content)
  }

  const output = path.join(folder, 'want.css')
  const args = [command, '--output', output, '--cwd', path.join(root, options.dir ?? '')]
  if (options.input) args.push('--input', path.join(root, options.input))
  if (options.flag) args.push(options.flag)
  const env = { ...process.env, NODE_PATH: modules } // it finds Tailwind there
  const { status, stderr } = spawnSync(process.execPath, args, { cwd: root, env, encoding: 'utf8' })
  if (status === 0) {
    text += `-- want.css --\n${fs.readFileSync(output, 'utf8')}`
  } else {
    // The message has colors, and a │ before each line
    const lines = [...stderr.replace(/\x1b\[\d+m/g, '').matchAll(/^│ (.*)$/gm)].map(([, line]) => line)
    if (lines.length === 0) throw new Error(stderr)
    text += `-- error --\n${lines.join('\n').replace('Error: ', '').replaceAll(root, '/ROOT')}\n`
  }
  fs.rmSync(folder, { recursive: true })
  return text
}

const projects = path.join(here, '../../testdata/tailwind4/projects')
for (const name of fs.readdirSync(projects)) {
  const file = path.join(projects, name)
  fs.writeFileSync(file, build(fs.readFileSync(file, 'utf8')))
  console.log(name)
}

const loaded = await loading.record([...loading.EXAMPLES, ...loading.TABLE, ...loading.randomProjects(200, 1, { tries: true })])
loaded.projects.push(...(await loading.recordOrdered(150, 1)))
writeFixture('loading', loaded)

const hugo = path.join(here, '../../examples/hugo'), site = path.join(hugo, 'site')
const args = [command, '--input', path.join(site, 'assets/css/main.css'), '--output', path.join(hugo, 'testdata/tailwind4.css'), '--cwd', site]
const { status, stderr } = spawnSync(process.execPath, args, { env: { ...process.env, NODE_PATH: modules }, encoding: 'utf8' })
if (status !== 0) throw new Error(stderr)
console.log('examples/hugo')

const found = []
const all = [...imports.EXAMPLES, ...imports.randomProjects(300, 1), ...imports.withPlugins([...imports.EXAMPLES, ...imports.randomProjects(100, 2)], 1)]
for (const project of all) found.push(await imports.resolveImports(project))
writeFixture('imports', { projects: found })
