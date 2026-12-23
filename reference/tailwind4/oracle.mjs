// Runs npm tailwindcss over a list of cases and adds the results to them. Some
// stylesheets make Tailwind run forever, so the work is done in threads that
// can be stopped.
//
// A case is {css, base, sheets: [{id, from, base, content}], builds: [{candidates}]}.
// It gets `error`, or `features`, `root`, `sources` and the `css` of each build.
import { availableParallelism } from 'node:os'
import { fileURLToPath } from 'node:url'
import { Worker, isMainThread, parentPort } from 'node:worker_threads'
import { compile } from 'tailwindcss'
import { loadStylesheet } from './lib.mjs'

const LIMIT = 4000 // milliseconds for one case

async function run(c) {
  const load = async (id, base) => {
    const sheet = c.sheets?.find((s) => s.id === id && s.from === base)
    return sheet ? { path: id, ...sheet } : loadStylesheet(id)
  }
  try {
    const compiled = await compile(c.css, { base: c.base, loadStylesheet: load })
    c.features = compiled.features
    c.root = compiled.root
    c.sources = compiled.sources
    for (const b of c.builds) b.css = compiled.build(b.candidates)
  } catch (e) {
    c.error = e.message
    // Not an answer but a crash, for example "Cannot read properties of undefined"
    if (/^(Type|Range|Reference|Syntax)Error$/.test(e.constructor.name)) c.crash = true
  }
  return c
}

/** Returns the cases with their results, without those that Tailwind has no answer to. */
export async function runAll(cases) {
  const results = new Array(cases.length)
  let next = 0
  const thread = () =>
    new Promise((resolve) => {
      if (next >= cases.length) return resolve()
      const worker = new Worker(fileURLToPath(import.meta.url))
      let at, timer
      const stop = async () => {
        clearTimeout(timer)
        await worker.terminate()
        resolve(thread()) // goes on with a new one
      }
      const give = () => {
        clearTimeout(timer)
        if (next >= cases.length) return worker.terminate().then(resolve)
        at = next++
        timer = setTimeout(stop, LIMIT)
        worker.postMessage(cases[at])
      }
      worker.on('message', (result) => {
        if (!result.crash) results[at] = result
        give()
      })
      worker.on('error', stop)
      give()
    })
  await Promise.all(Array.from({ length: Math.min(availableParallelism(), 8) }, thread))
  return results.filter(Boolean)
}

if (!isMainThread) {
  console.warn = () => {}
  parentPort.on('message', async (c) => parentPort.postMessage(await run(c)))
}
