// A real browser, for the walks through front ends that a dev server has open: Chrome, or what
// BROWSER names, which must be made from Chromium.
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'
import { remove } from './node-builds.mjs'

const BROWSERS = {
  darwin: '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  win32: 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
}

/** Starts a browser, and returns a function that opens a page in it. */
export async function startBrowser() {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'browser-'))
  const args = ['--headless=new', '--no-first-run', '--disable-gpu', '--remote-debugging-port=0', `--user-data-dir=${folder}`, 'about:blank']
  if (process.getuid?.() === 0) args.push('--no-sandbox')
  const child = spawn(process.env.BROWSER || BROWSERS[process.platform] || 'google-chrome', args, { stdio: ['ignore', 'ignore', 'pipe'] })
  const address = await new Promise((resolve, reject) => {
    let text = ''
    child.stderr.on('data', (more) => {
      const found = (text += more).match(/ws:\/\/\S+/)
      if (found) resolve(found[0])
    })
    child.on('error', reject)
    child.on('exit', () => reject(new Error(`the browser ended: ${text}`)))
  })
  const socket = new WebSocket(address)
  await new Promise((resolve) => (socket.onopen = resolve))
  const waiting = new Map()
  let last = 0
  socket.onmessage = ({ data }) => {
    const { id, result, error } = JSON.parse(data)
    const { resolve, reject } = waiting.get(id) ?? {}
    waiting.delete(id)
    if (error) reject?.(new Error(error.message))
    else resolve?.(result)
  }
  const send = (method, params = {}, sessionId) =>
    new Promise((resolve, reject) => {
      waiting.set(++last, { resolve, reject })
      socket.send(JSON.stringify({ id: last, method, params, sessionId }))
    })
  const open = async (url) => {
    const { targetId } = await send('Target.createTarget', { url, newWindow: true })
    const { sessionId } = await send('Target.attachToTarget', { targetId, flatten: true })
    return {
      async load() {
        // Chrome refuses it while another page comes
        while (!(await send('Page.reload', {}, sessionId).then(() => true, () => sleep(5)))) {}
      },
      close: () => send('Target.closeTarget', { targetId }),
      /** Runs an expression in the page. That gives nothing while another page comes. */
      async run(expression) {
        const { result, exceptionDetails } = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true }, sessionId).catch(() => ({}))
        if (exceptionDetails) throw new Error(exceptionDetails.exception?.description ?? exceptionDetails.text)
        return result?.value
      },
    }
  }
  const close = async () => {
    child.removeAllListeners('exit')
    child.kill()
    await once(child, 'exit')
    remove(folder)
  }
  return { open, close }
}

/** An expression for the rules of a stylesheet as a browser writes them. Svelte adds a class to selectors. */
export const rulesOf = (css) => `(() => {
  const sheet = new CSSStyleSheet()
  sheet.replaceSync(${JSON.stringify(css)})
  return [...sheet.cssRules].map((r) => r.cssText).join('\\n').replace(/\\.svelte-\\w+/g, '')
})()`
