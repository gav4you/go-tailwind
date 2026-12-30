// The part that the plugins for PostCSS and Vite and the loader for webpack share: it
// starts go4wind and asks it for stylesheets.

// The command that wrote this file, as this project runs it.
const go4wind = 'go4wind'

// The programs that were started, by command. Each ends with this process. Vite
// loads its config anew when that is edited, and this file too, but goes on with
// the same programs.
const programs = (globalThis[Symbol.for('go4wind')] ??= new Map())

// ask returns the answer to a request. The program can ask back for a file, which
// find has to look for.
async function ask(command, request, find) {
  command = [].concat(command)
  const key = JSON.stringify(command)
  if (!programs.has(key)) {
    programs.set(key, start(command, () => programs.delete(key)))
  }
  try {
    return await programs.get(key)(request, find)
  } catch (error) {
    if (error.code !== 'ENOENT') throw error
    const at = command[0] === 'go' ? command.indexOf('tool') : -1
    if (at < 0) throw new Error(notFound(command[0]))
    // A Docker image for Node has no Go, but it can have the tool itself
    return ask(command.slice(at + 1), request, find)
  }
}

// environment returns all variables. Turbopack makes a stylesheet again when one of those has
// changed that a plugin has asked for, so this doesn't ask for them.
function environment() {
  const env = {}
  for (const name of Object.keys(process.env)) env[name] = Object.getOwnPropertyDescriptor(process.env, name)?.value
  return env
}

// start runs a program and returns the function that asks it for a stylesheet.
function start([file, ...args], onEnd) {
  // A config or plugin that is a program runs in Node, in this one's version
  const env = process.versions.deno ? process.env : { GO4WIND_NODE: process.execPath, ...environment() }
  const child = spawn(file, [...args, '-stdio'], { stdio: ['pipe', 'pipe', 'inherit'], windowsHide: true, env })
  const waiting = new Map()
  let lastId = 0

  // Node waits for the program only while there is an answer to come. In Bun,
  // nothing waits for stdin, and it has no unref. In Deno, that is an error if the
  // program was not found.
  const isThere = child.pid !== undefined
  if (isThere) for (const part of [child, child.stdin, child.stdout]) part.unref?.()

  let ended = false
  const end = (error) => {
    if (ended) return
    ended = true
    onEnd()
    for (const { reject } of waiting.values()) reject(error)
  }
  child.on('error', end)
  child.on('close', (code, signal) => {
    end(new Error(`go4wind: ${[file, ...args].join(' ')} -stdio ended (${signal || `exit code ${code}`})`))
  })
  child.stdin.on('error', () => {}) // it ended, which 'close' tells

  const send = (message) => child.stdin.write(JSON.stringify(message) + '\n')
  let rest = ''
  child.stdout.setEncoding('utf8')
  child.stdout.on('data', (text) => {
    const lines = text.split('\n')
    lines[0] = rest + lines[0]
    rest = lines.pop()
    for (const line of lines) {
      const answer = JSON.parse(line)
      const { id } = answer
      const { resolve, find } = waiting.get(id)
      if (answer.find) {
        find(answer.find).then(
          (found) => send(typeof found === 'object' ? { id, ...found } : { id, found }),
          (error) => send({ id, error: error.message }),
        )
        continue
      }
      for (const name of answer.variables ?? []) process.env[name] // a config has asked for them
      resolve(answer)
      waiting.delete(id)
    }
    if (waiting.size === 0) child.unref()
  })

  return (request, find) =>
    new Promise((resolve, reject) => {
      const id = ++lastId
      waiting.set(id, { resolve, reject, find })
      if (isThere) child.ref()
      send({ id, cwd: process.cwd(), ...request })
    })
}

const notFound = (file) => `go4wind: the program ${file} was not found. Install it with
  go install github.com/gav4you/go4wind/${file === 'go4windjs' ? 'go4windjs/cmd/go4windjs' : 'cmd/go4wind'}@latest
or say how to run it with the option \`command\`, such as ['go', 'tool', 'go4wind'].
For Docker images and hosts such as Vercel: https://github.com/gav4you/go4wind/blob/main/docs/front-ends.md#in-a-dockerfile`
