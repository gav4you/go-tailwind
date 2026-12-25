// The part that the plugins for PostCSS and Vite and the loader for webpack share: it
// starts go4wind and asks it for stylesheets.

// The programs that are running, by command. Each ends with this process. Vite
// loads its config anew when that is edited, and this file too, but goes on with
// the same programs.
const programs = (globalThis[Symbol.for('go4wind')] ??= new Map())

// ask returns the answer to a request. The program can ask back for a file, which
// find has to look for.
function ask(command, request, find) {
  command = [].concat(command)
  const key = JSON.stringify(command)
  if (!programs.has(key)) {
    programs.set(key, start(command, () => programs.delete(key)))
  }
  return programs.get(key)(request, find)
}

// start runs a program and returns the function that asks it for a stylesheet.
function start([file, ...args], onEnd) {
  const child = spawn(file, [...args, '-stdio'], { stdio: ['pipe', 'pipe', 'inherit'], windowsHide: true })
  const waiting = new Map()
  let lastId = 0

  // The program keeps this process running only while there is an answer to
  // wait for. In Bun, stdin never does, and has no unref.
  for (const part of [child, child.stdin, child.stdout]) part.unref?.()

  let ended = false
  const end = (error) => {
    if (ended) return
    ended = true
    onEnd()
    for (const { reject } of waiting.values()) reject(error)
  }
  child.on('error', (error) => {
    end(error.code === 'ENOENT' ? new Error(notFound(file)) : error)
  })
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
          (found) => send({ id, found }),
          (error) => send({ id, error: error.message }),
        )
        continue
      }
      resolve(answer)
      waiting.delete(id)
    }
    if (waiting.size === 0) child.unref()
  })

  return (request, find) =>
    new Promise((resolve, reject) => {
      const id = ++lastId
      waiting.set(id, { resolve, reject, find })
      child.ref()
      send({ id, cwd: process.cwd(), ...request })
    })
}

const notFound = (file) => `go4wind: the program ${file} was not found. Install it with
  go install github.com/gav4you/go4wind/cmd/go4wind@latest
or say how to run it with the option \`command\`, such as ['go', 'tool', 'go4wind'].`
