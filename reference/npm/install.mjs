// Installs go4wind from the packages for npm into an empty folder, as somebody would do it, and
// uses each part once: the command, the functions, and Tailwind 3 with a config that needs Node.
// This is for systems where the other scripts here don't run, such as Windows.
//
//   go run ./tools/npm -version 1.2.0 -systems host -o /tmp/npm
//   node reference/npm/install.mjs /tmp/npm /tmp/installed
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { settingsFor, startRegistry } from './registry.mjs'

const [packages, folder] = process.argv.slice(2)
const files = {
  'package.json': '{ "private": true }',
  'index.html': '<p class="flex p-4 brand-3">Hi</p>\n',
  '4.css': "@import 'go4wind';\n",
  '3.css': '@tailwind utilities;\n',
  'tailwind.config.mjs': `import os from 'node:os'
export default {
  content: ['./*.html'],
  plugins: [({ matchUtilities }) => matchUtilities({ brand: (value) => ({ width: os.cpus().length ? value : 'auto' }) }, { values: { 3: '3px' } })],
}
`,
  'program.mjs': `import { build } from 'go4wind'
import { createRequire } from 'node:module'

const { css } = await build({ css: '@import "tailwindcss/utilities"', classes: ['grid'] })
const full = createRequire(import.meta.url)('tailwindcss/resolveConfig')({ content: [], theme: { extend: { width: ({ theme }) => ({ x: theme('spacing.4') }) } } })
console.log(css.includes('display: grid'), full.theme.width.x)
`,
}
fs.mkdirSync(folder, { recursive: true })
for (const [name, text] of Object.entries(files)) fs.writeFileSync(path.join(folder, name), text)
const { address, close } = await startRegistry(packages)
const hosts = '127.0.0.1,localhost'
const env = { ...process.env, ...settingsFor(address), NO_PROXY: hosts, no_proxy: hosts, npm_config_noproxy: hosts }

const run = (command) =>
  new Promise((resolve, reject) => {
    const child = spawn(command, { cwd: folder, env, shell: true, stdio: ['ignore', 'pipe', 'inherit'] })
    let output = ''
    child.stdout.on('data', (text) => (output += text))
    child.on('close', (code) => (code ? reject(new Error(`${command} ends with ${code}\n${output}`)) : resolve(output)))
  })

/** Runs a command, and requires a text in what it prints or in the file that it writes. */
async function check(command, text, file) {
  const output = await run(command)
  const found = file ? fs.readFileSync(path.join(folder, file), 'utf8') : output
  if (!found.includes(text)) throw new Error(`${command}: no ${JSON.stringify(text)} in\n${found}`)
  console.log(`right: ${command}`)
}

try {
  await run('npm install --ignore-scripts --no-audit --no-fund --prefer-online go4wind tailwindcss@npm:@go4wind/tailwindcss@3')
  await check('npx go4wind -version', 'Tailwind CSS 3.4.19 and 4.3.5')
  await check('npx go4wind -i 4.css -o out4.css', '.p-4', 'out4.css')
  await check('npx tailwindcss -i 3.css -o out3.css', 'width: 3px', 'out3.css')
  await check('node program.mjs', 'true 1rem')
} catch (error) {
  console.error(error.message)
  process.exitCode = 1
}
close()
