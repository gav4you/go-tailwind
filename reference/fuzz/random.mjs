// What the scripts in this folder share: a seeded generator, and a way to run
// real tools on many cases at once.
import { fork } from 'node:child_process'
import fs from 'node:fs'
import { availableParallelism } from 'node:os'

/** Splits a text into words, and into lines. */
export const words = (s) => s.trim().split(/\s+/)
export const lines = (s) => s.trim().split('\n').map((l) => l.trim())

/** The paragraphs of a file, given by its URL, without the titles. */
export function paragraphs(file) {
  return fs.readFileSync(file, 'utf8').split(/\n{2,}/).filter((s) => !/^# /.test(s)).map((s) => s.trimEnd())
}

/** A small generator of numbers from 0 to 1 (mulberry32). */
export function numbers(seed) {
  return () => {
    seed = (seed + 0x6d2b79f5) | 0
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

/**
 * A generator and the choices that are made with it. Each case has one of its
 * own, so that it can be made again without the others.
 */
export function random(seed, index = 0) {
  const next = numbers(Math.imul(seed ^ 0x9e3779b9, 0x85ebca6b) ^ Math.imul(index + 1, 0xc2b2ae35))
  const r = {
    next,
    chance: (p) => next() < p,
    /** A whole number from 0 to max. */
    upTo: (max) => Math.floor(next() * (max + 1)),
    pick: (list) => list[Math.floor(next() * list.length)],
    /** A list of min to max results of make. */
    list: (min, max, make) => Array.from({ length: min + r.upTo(max - min) }, (_, i) => make(i)),
    /** Calls one of the functions in [[weight, function], ...]. */
    choose: (choices) => {
      let at = next() * choices.reduce((sum, [weight]) => sum + weight, 0)
      for (const [weight, make] of choices) if ((at -= weight) < 0) return make()
      return choices[0][1]()
    },
  }
  return r
}

const LIMIT = 5000 // milliseconds for one case

/**
 * Runs a script in several processes, which answer to the questions (see answer).
 * Returns the answers in order. One is undefined if the process gave none: some
 * input makes the real tools run forever, or crashes them.
 */
async function ask(script, args, questions, limit) {
  const results = new Array(questions.length)
  let next = 0
  const work = () =>
    new Promise((resolve) => {
      if (next >= questions.length) return resolve()
      const child = fork(script, ['answer', ...args], { stdio: ['ignore', 'ignore', 'ignore', 'ipc'], serialization: 'advanced' })
      let at, timer
      const give = () => {
        clearTimeout(timer)
        if (next >= questions.length) return child.disconnect()
        at = next++
        timer = setTimeout(() => child.kill('SIGKILL'), limit)
        child.send(questions[at])
      }
      child.on('message', (result) => {
        results[at] = result
        give()
      })
      child.on('exit', () => {
        clearTimeout(timer)
        resolve(work()) // goes on with a new one
      })
      give()
    })
  await Promise.all(Array.from({ length: availableParallelism() }, work))
  return results
}

/**
 * Runs the calling script again in several processes, which answer to the numbers
 * 0 to count - 1. Returns the answers in order, without those that are null or
 * missing.
 */
export async function runAll(script, args, count) {
  const results = await ask(script, args, Array.from({ length: count }, (_, i) => i), LIMIT)
  return results.filter((result) => result != null)
}

/**
 * Runs a script in several processes, which answer to the questions, until two of
 * them have given the same answer to each. It is for npm lightningcss, which makes
 * mistakes in one of 128 processes, see hunt.mjs.
 */
export async function runSurely(script, questions) {
  const results = new Array(questions.length)
  const answers = questions.map(() => new Set())
  let open = questions.map((_, i) => i)
  while (open.length) {
    const again = await ask(script, [], open.map((i) => questions[i]), 12 * LIMIT)
    open = open.filter((i, k) => {
      const text = JSON.stringify(again[k])
      const same = answers[i].has(text)
      if (same) results[i] = again[k]
      answers[i].add(text)
      return !same
    })
  }
  return results
}

/** The other side of them: answers each question with what make returns. */
export function answer(make) {
  process.on('message', async (question) => process.send((await make(question)) ?? null))
}
