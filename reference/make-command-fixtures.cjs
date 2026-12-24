// Records what the commands of tailwindcss 3 and @tailwindcss/cli 4 do with many
// command lines, in ../testdata/commands.json. TestCommands in cmd/gotw gives the
// same ones to gotw.
//
// Run: npm ci && (cd tailwind4 && npm ci) && node make-command-fixtures.cjs
const { spawnSync } = require('child_process')
const fs = require('fs')
const os = require('os')
const path = require('path')

const modules4 = path.join(__dirname, 'tailwind4/node_modules')
const commands = {
  3: path.join(__dirname, 'node_modules/tailwindcss/lib/cli.js'),
  4: path.join(modules4, '@tailwindcss/cli/dist/index.mjs'),
}

// The project that the commands run in. The two versions have different
// stylesheets.
const input = {
  3: '@tailwind utilities;\n.box { margin: 0px; user-select: none; color: theme("colors.brand", red) }\n',
  4: '@import "tailwindcss/utilities";\n@theme { --color-brand: #663399; }\n.box { margin: 0px; .in & { user-select: none; } }\n',
}
const files = (version) => ({
  'in.css': input[version],
  'page.html': '<p class="flex">',
  'other.html': '<p class="grid">',
  'tailwind.config.js': `module.exports = { content: ['./page.html'] }`,
  'other.config.js': `module.exports = { content: ['./page.html'], theme: { extend: { colors: { brand: '#663399' } } } }`,
  'web/in.css': input[version].replaceAll('box', 'web'),
  'web/page.html': '<p class="block">',
})

const lines = [
  '-i in.css -o out.css',
  '--input in.css --output out.css',
  '--input=in.css --output=out.css',
  '--output ./css/new/out.css --input ./in.css',
  '-i in.css',
  '-i in.css -o -',
  'build -i in.css -o out.css',
  '-i in.css -o out.css build',
  '-i in.css build -o out.css -m',
  'build -m --input in.css -o out.css',
  'build in.css -o out.css',
  'build -o out.css in.css --minify',
  'in.css -o out.css',
  '-i in.css -o out.css -m',
  '--minify -i in.css -o out.css',
  '-mi in.css -o out.css',
  '-i in.css -mo out.css',
  '-i in.css -o out.css --minify --minify',
  '-i in.css -i web/in.css -o out.css',
  '-i in.css -o out.css --optimize',
  '-i in.css -o out.css --optimize --minify',
  '-c other.config.js -i in.css -o out.css',
  '--config other.config.js -i in.css -o out.css',
  '--config=./other.config.js -i in.css -o out.css',
  '--content ./other.html -i in.css -o out.css',
  '--content=./other.html,./page.html -i in.css -o out.css',
  '--content ./other.html --content ./page.html -i in.css -o out.css',
  '-i in.css --content other.html page.html -o out.css',
  '--purge ./other.html -i in.css -o out.css',
  '-i in.css -o out.css --no-autoprefixer',
  '-i in.css -o out.css --postcss',
  '-i in.css -o out.css --silent',
  '-i in.css -o out.css --poll',
  '-i in.css -o out.css --poll=100',
  '-i in.css -o out.css --clean',
  '--clean -i in.css -o out.css -v --jit',
  '--verbose=yes -i in.css -o out.css',
  '--cwd web -i in.css -o out.css',
  '-i in.css -o in.css',
  '-i missing.css -o out.css',
  '-o out.css -i',
  'biuld -i in.css -o out.css',
]

const recorded = []
for (const version of [3, 4]) {
  for (const line of lines) {
    const args = line.split(' ')
    const folder = fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()), 'command-'))
    const before = files(version)
    for (const [name, text] of Object.entries(before)) {
      fs.mkdirSync(path.dirname(path.join(folder, name)), { recursive: true })
      fs.writeFileSync(path.join(folder, name), text)
    }
    const env = { ...process.env, NODE_PATH: version === 4 ? modules4 : '' }
    const { status, stdout } = spawnSync(process.execPath, [commands[version], ...args], { cwd: folder, env, encoding: 'utf8' })
    const written = {}
    for (const name of fs.readdirSync(folder, { recursive: true }).sort()) {
      const file = path.join(folder, name)
      if (!fs.statSync(file).isFile()) continue
      const text = fs.readFileSync(file, 'utf8')
      if (text !== before[name]) written[name] = text
    }
    recorded.push({ tailwind: version, line, failed: status !== 0, stdout: status === 0 ? stdout : '', files: written })
    fs.rmSync(folder, { recursive: true })
  }
}
const fixture = { projects: { 3: files(3), 4: files(4) }, commands: recorded }
fs.writeFileSync(path.join(__dirname, '../testdata/commands.json'), JSON.stringify(fixture, null, '\t') + '\n')
console.log(recorded.length, 'command lines')
