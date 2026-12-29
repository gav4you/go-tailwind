// Talks to the program go4wind in a thread of its own, for functions that return their
// result at once. The other thread waits for it then, see sync.cjs.
'use strict'

const { workerData } = require('worker_threads')
const { ask, go4wind } = require('./service.cjs')

const { port, signal } = workerData
const questions = new Map() // to the other thread, by the number of the call

function tell(message) {
  port.postMessage(message)
  Atomics.add(signal, 0, 1)
  Atomics.notify(signal, 0)
}

port.on('message', async ({ id, request, found, error }) => {
  if (!request) {
    const { resolve, reject } = questions.get(id)
    return error === undefined ? resolve(found) : reject(new Error(error))
  }
  const find = (question) =>
    new Promise((resolve, reject) => {
      questions.set(id, { resolve, reject })
      tell({ id, question })
    })
  try {
    tell({ id, answer: await ask(go4wind, request, find) })
  } catch (error) {
    tell({ id, answer: { error: { reason: error.message } } })
  }
  questions.delete(id)
})
