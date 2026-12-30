// What make-command-fixtures.cjs, and the script of that name in tailwind4/, have
// in common: they record what Tailwind's own command does with many command lines.
// fuzz/commands.mjs does so with random ones.
const { spawnSync } = require('child_process')
const fs = require('fs')
const os = require('os')
const path = require('path')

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
  'imports.css': '@import "./web/in.css";\n.own { margin: 0px }\n',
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
  '-i in.css -oout.css',
  '-i in.css -o out.css --minify --minify',
  '-i in.css -o out.css --minify --no-minify',
  '-i in.css -o out.css --minify=false',
  '-i in.css -o out.css -- --minify',
  '-- -i in.css -o out.css',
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
  '-i in.css -o out.css --map',
  '--map -i in.css',
  '-i in.css -o out.css --map=out.css.map',
  '-i in.css -o css/out.css --map maps/out.css.map',
  '-i in.css --map maps/out.css.map',
  '--cwd web -i in.css -o css/out.css --map out.css.map',
  '-i in.css -o out.css --map --minify',
  '-i in.css -o out.css --map -',
  '-i in.css -o in.css',
  '-i missing.css -o out.css',
  '-o out.css -i',
  'biuld -i in.css -o out.css',
  // As in a shell, a file after < is standard input
  '-i - < in.css',
  '-i - -o out.css < in.css',
  '--input=- --output=out.css --minify < in.css',
  '-i - -o out.css --map < in.css',
  '--cwd web -i - -o out.css < web/in.css',
  '--cwd web -i - -o out.css < imports.css',
]

/** A path as on other systems. A drive comes after a slash, and in the JSON of a source map there are two backslashes for one. */
const slashed = (name) => (path.sep === '/' ? name : name.replace(/^[A-Z]:/, '/$&').replace(/\\+/g, '/'))

/**
 * Runs the command of one version in a new project, with these words and a file of the project as its standard
 * input. The command finds Tailwind's stylesheets in the folder modules. Returns what comes out.
 */
function run(version, command, modules, words, stdin) {
  const project = files(version)
  const folder = fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()), 'command-'))
  for (const [name, text] of Object.entries(project)) {
    fs.mkdirSync(path.dirname(path.join(folder, name)), { recursive: true })
    fs.writeFileSync(path.join(folder, name), text)
  }
  // A source map has the paths of the files, and can be in Base64. In one of a
  // minified stylesheet they do not start with a slash
  const readable = (text) => {
    text = text.replace(/(;base64,)([\w+/=]+)/g, (_, start, map) => start + Buffer.from(map, 'base64'))
    // On Windows Tailwind 4 writes the address of a map with backslashes too, as in ..\out.css.map
    if (path.sep === '\\') text = text.replace(/[A-Z]:\\[^"]+|sourceMappingURL=(?!data:).+/g, slashed)
    for (const [name, short] of [[folder, '/ROOT/'], [modules, '']]) {
      text = text.replaceAll(slashed(name) + '/', short).replaceAll(slashed(name).slice(1) + '/', short.slice(1))
    }
    return text
  }
  const env = { ...process.env, NODE_PATH: modules }
  const { status, stdout } = spawnSync(process.execPath, [command, ...words], { cwd: folder, env, encoding: 'utf8', input: project[stdin] })
  const written = {}
  for (const name of fs.readdirSync(folder, { recursive: true }).map(slashed).sort()) {
    const file = path.join(folder, name)
    if (!fs.statSync(file).isFile()) continue
    const text = fs.readFileSync(file, 'utf8')
    if (text !== project[name]) written[name] = readable(text)
  }
  fs.rmSync(folder, { recursive: true })
  return { failed: status !== 0, stdout: status === 0 ? readable(stdout) : '', files: written }
}

/** Runs each line, and saves what comes out. */
function record(version, command, modules) {
  const commands = lines.map((line) => {
    const [words, stdin] = line.split(' < ')
    return { line, ...run(version, command, modules, words.split(' '), stdin) }
  })
  const fixture = path.join(__dirname, `../testdata/commands/tailwind${version}.json`)
  fs.mkdirSync(path.dirname(fixture), { recursive: true })
  fs.writeFileSync(fixture, JSON.stringify({ project: files(version), commands }, null, '\t') + '\n')
  console.log(commands.length, 'command lines')
}

module.exports = { files, run, record }
