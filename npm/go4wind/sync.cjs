// Calls functions of the program go4wind and waits for the result, where a program can't
// wait with `await`. Only another thread can hear the answer meanwhile (worker.cjs).
'use strict'

const { MessageChannel, Worker, receiveMessageOnPort } = require('worker_threads')
const { createRequire } = require('module')
const path = require('path')
const { Link } = require('./link.cjs')
const { fail } = require('./service.cjs')

let port, signal
const waiting = new Map() // by the number of the call
let last = 0

function start() {
  const { port1, port2 } = new MessageChannel()
  signal = new Int32Array(new SharedArrayBuffer(4))
  const worker = new Worker(require.resolve('./worker.cjs'), { workerData: { port: port2, signal }, transferList: [port2], execArgv: [] })
  worker.unref()
  worker.on('error', (error) => {
    for (const { reject } of waiting.values()) reject(error)
    waiting.clear()
    port = undefined
  })
  port = port1
  port.on('message', receive)
  port.unref()
}

function receive({ id, answer, question }) {
  const { resolve, reject, find, isWhole } = waiting.get(id)
  if (question?.kind === 'call') return answerCall(id, question)
  if (question) {
    find(question).then(
      (found) => port.postMessage({ id, found }),
      (error) => port.postMessage({ id, error: error.message }),
    )
    return
  }
  waiting.delete(id)
  if (waiting.size === 0) port.unref()
  if (isWhole) resolve(answer)
  else if (answer.error) reject(fail(answer.error))
  else resolve(answer.result)
}

// next waits for the next message about a call.
const early = [] // messages that came while something else was waited for
function next(id) {
  const at = early.findIndex((message) => message.id === id)
  if (at >= 0) return early.splice(at, 1)[0]
  for (;;) {
    const seen = Atomics.load(signal, 0)
    const { message } = receiveMessageOnPort(port) ?? {}
    if (!message) Atomics.wait(signal, 0, seen)
    else if (message.id === id) return message
    else if (waiting.has(message.id)) setImmediate(receive, message) // for a call that waits with await
    else early.push(message)
  }
}

const begin = (request, more) =>
  new Promise((resolve, reject) => {
    if (!port) start()
    const id = ++last
    waiting.set(id, { resolve, reject, ...more })
    port.ref()
    port.postMessage({ id, request })
  })

// call returns a promise. The program can ask back for a file, which find looks for.
exports.call = (call, args, find) => begin({ call, args }, { find })

// request is the same for a stylesheet, and gives the whole answer with its error.
exports.request = (request) => begin(request, { isWhole: true })

// callSync returns the result.
const callSync = (call, args) => {
  if (!port) start()
  const id = ++last
  port.postMessage({ id, request: { call, args } })
  for (;;) {
    const { answer, question } = next(id)
    if (question) answerCall(id, question)
    else if (answer.error) throw fail(answer.error)
    else return answer.result
  }
}
exports.callSync = callSync

// loaderAsk is how the loader of configs asks go4wind to find and compile a file.
exports.loaderAsk = (version) => (message) => {
  const answer = callSync('load', { version, message })
  if (answer.error) throw fail(answer.error)
  return answer
}

// ---- Functions of this program that go4wind calls

const links = new Map() // by number, as long as something of them is used

function answerCall(id, question) {
  const link = links.get(question.link)?.deref()
  const message = link ? link.answer(id, question.message) : { error: { reason: 'this function is gone' } }
  port.postMessage({ id, found: { message } })
}

// A plugin or a config that this program has, as go4wind sees it. go is its number there.
class GivenLink extends Link {
  number = links.size + 1
  go
  #call // the one that go4wind waits for now

  constructor() {
    super((message) => this.#exchange(message), createRequire(path.join(process.cwd(), 'any.js')))
    while (links.has(this.number)) this.number++
    links.set(this.number, new WeakRef(this))
  }

  answer(id, message) {
    const around = this.#call
    this.#call = id
    try {
      return this.run(message)
    } finally {
      this.#call = around
    }
  }

  #exchange(message) {
    if (this.#call === undefined) {
      if (this.go === undefined) throw new Error('go4wind: this function works only while a plugin runs')
      return callSync('link', { id: this.go, message })
    }
    const id = this.#call
    port.postMessage({ id, found: { message } })
    const { question } = next(id)
    if (!question) throw new Error('go4wind has stopped this call')
    return question.message
  }
}
exports.GivenLink = GivenLink

// Nothing tells when a program is done with something but the memory of Node
const gone = new FinalizationRegistry(({ ids, link }) => {
  links.delete(link)
  for (const id of ids) exports.call('release', { id }).catch(() => {})
})
// release makes go4wind forget what has these numbers when a program no longer has the object.
exports.release = (object, ids, link) => gone.register(object, { ids, link })
