// Calls functions of the program go4wind and waits for the result, where a program can't
// wait with `await`. Only another thread can hear the answer meanwhile (worker.cjs).
'use strict'

const { MessageChannel, Worker, receiveMessageOnPort } = require('worker_threads')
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
  const { resolve, reject, find } = waiting.get(id)
  if (question) {
    find(question).then(
      (found) => port.postMessage({ id, found }),
      (error) => port.postMessage({ id, error: error.message }),
    )
    return
  }
  waiting.delete(id)
  if (waiting.size === 0) port.unref()
  if (answer.error) reject(fail(answer.error))
  else resolve(answer.result)
}

// call returns a promise. The program can ask back for a file, which find looks for.
exports.call = (call, args, find) =>
  new Promise((resolve, reject) => {
    if (!port) start()
    const id = ++last
    waiting.set(id, { resolve, reject, find })
    port.ref()
    port.postMessage({ id, request: { call, args } })
  })

// callSync returns the result.
exports.callSync = (call, args) => {
  if (!port) start()
  const id = ++last
  port.postMessage({ id, request: { call, args } })
  for (;;) {
    const seen = Atomics.load(signal, 0)
    const { message } = receiveMessageOnPort(port) ?? {}
    if (!message) {
      Atomics.wait(signal, 0, seen)
    } else if (message.id !== id) {
      setImmediate(receive, message) // for a call that waits with await
    } else if (message.answer.error) {
      throw fail(message.answer.error)
    } else {
      return message.answer.result
    }
  }
}
