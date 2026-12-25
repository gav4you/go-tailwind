// Runs live.js in a small model of a browser, for TestLiveScript: a page here is
// one run of the script, and a tab has a history and sessionStorage.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const script = readFileSync(new URL('../live.js', import.meta.url), 'utf8')

class Tab {
  stored = new Map()
  entries = 0
  time = 1e12
  loads = 0 // how often a page loaded itself again

  // open shows a page that the app made when its mark was that one.
  open(address, mark, { type = 'navigate', redirectCount = 0, entry = ++this.entries } = {}) {
    const tab = this
    const asked = this.time
    this.time += 300
    const page = { address, mark, entry, says: '' }
    const link = { href: 'http://localhost/styles/app.1.css', cloneNode: () => ({ remove() {} }), after: (l) => (page.styles = l.href) }
    const globals = {
      document: {
        currentScript: { src: 'http://localhost/styles/live.js', dataset: { page: mark } },
        querySelectorAll: () => [link],
        addEventListener() {},
        createElement: () => ({ style: {}, setAttribute() {}, remove: () => (page.says = '') }),
        body: { append: (notice) => (page.says = notice.textContent) },
      },
      Date: { now: () => tab.time },
      performance: { now: () => tab.time - asked, getEntriesByType: () => [{ type, redirectCount }] },
      sessionStorage: {
        getItem: (key) => tab.stored.get(key) ?? null,
        setItem: (key, value) => tab.stored.set(key, value),
        removeItem: (key) => tab.stored.delete(key),
      },
      window: { navigation: { currentEntry: { id: `entry ${entry}` }, addEventListener: (_, f) => (page.navigate = f) } },
      location: { href: address, reload: () => (page.gone = true) },
      fetch: async () => ({ type: 'basic', text: async () => '<script src="live.js" data-page="1">' }),
      EventSource: class { set onmessage(f) { page.message = f } },
    }
    new Function(...Object.keys(globals), script)(...Object.values(globals))
    this.page = page
    return page
  }

  // tell gives the page the state of the app, after ms milliseconds. If it
  // loads itself again, the app makes it with the mark cached or the new one.
  async tell(mark, file, { ms = 100, cached = mark } = {}) {
    const page = this.page
    this.time += ms
    page.message({ data: JSON.stringify({ page: mark, file, css: 'app.2.css', error: '' }) })
    await new Promise(setImmediate)
    if (!page.gone) return false
    this.loads++
    this.open(page.address, cached, { type: 'reload', entry: page.entry })
    return true
  }

  // send sends a form, without opening the answer.
  send(address) {
    this.page.navigate({ destination: { url: address }, formData: {} })
  }
}

const home = 'http://localhost/', order = 'http://localhost/order'
const tests = {
  async 'a template changed'() {
    const tab = new Tab()
    tab.open(home, 'a.1')
    assert.equal(await tab.tell('a.1', ''), false)
    assert.equal(await tab.tell('a.2', 'home.html'), true)
    assert.equal(await tab.tell('a.2', 'home.html'), false)
    assert.equal(tab.page.says, '')
  },
  async 'a page from a cache does not load for ever'() {
    const tab = new Tab()
    tab.open(home, 'a.1')
    assert.equal(await tab.tell('a.2', 'home.html', { cached: 'a.1' }), true)
    assert.equal(await tab.tell('a.2', 'home.html', { cached: 'a.1' }), false)
    assert.match(tab.page.styles, /app\.2\.css$/)
    assert.equal(await tab.tell('a.3', 'home.html'), true)
  },
  async 'back to a page from before a change'() { // issue 156
    const tab = new Tab()
    const first = tab.open(home, 'a.1')
    tab.open(order, 'a.1')
    assert.equal(await tab.tell('a.2', 'home.html'), true)
    tab.open(home, 'a.1', { type: 'back_forward', entry: first.entry })
    assert.equal(await tab.tell('a.2', 'home.html'), true)
  },
  async 'the answer to a form'() { // issue 157
    const tab = new Tab()
    tab.open(order, 'a.1')
    tab.send(order)
    const answer = tab.open(order, 'a.1')
    assert.equal(await tab.tell('a.2', 'templates/order.html'), false)
    assert.match(answer.says, /^templates\/order\.html changed\. This page answers a form/)
    assert.match(answer.styles, /app\.2\.css$/)
    // Someone loads it again, and later comes back to it.
    tab.open(order, 'a.2', { type: 'reload', entry: answer.entry })
    assert.equal(await tab.tell('a.3', 'templates/order.html'), false)
    tab.open(home, 'a.3')
    assert.equal(await tab.tell('a.4', 'home.html'), true)
    tab.open(order, 'a.2', { type: 'back_forward', entry: answer.entry })
    assert.equal(await tab.tell('a.4', 'home.html'), false)
    // A link to the same address gives another page.
    tab.open(order, 'a.4')
    assert.equal(await tab.tell('a.5', 'home.html'), true)
  },
  async 'a form that leads to another page'() {
    const tab = new Tab()
    tab.open(order, 'a.1')
    tab.send(order)
    tab.open(order, 'a.1', { redirectCount: 1 })
    assert.equal(await tab.tell('a.2', 'home.html'), true)
  },
  async 'a form that gives an error without the script'() {
    for (const [then, ms, options, loads] of [
      ['someone goes back', 300, { type: 'back_forward', entry: 1 }, true],
      ['someone opens the page once more', 2000, {}, true],
      ['someone loads the answer once more', 5000, { type: 'reload', entry: 2 }, false],
    ]) {
      const tab = new Tab()
      tab.open(order, 'a.1')
      tab.send(order)
      tab.time += ms
      tab.open(order, 'a.1', options)
      assert.equal(await tab.tell('a.2', 'home.html'), loads, then)
    }
  },
  async 'a file that changes with each page'() { // issue 155
    const tab = new Tab()
    tab.open(home, 'a.0')
    for (let i = 1; i < 50; i++) await tab.tell(`a.${i}`, 'visits.txt')
    assert.equal(tab.loads, 10)
    assert.match(tab.page.says, /^visits\.txt changes whenever a page loads/)
    // It does not count for the next page either, but a template does.
    tab.open(order, 'a.50')
    assert.equal(await tab.tell('a.51', 'visits.txt'), false)
    assert.equal(await tab.tell('a.52', 'order.html'), true)
    assert.equal(await tab.tell('a.53', 'visits.txt'), false)
    // Once someone has loaded the page, it counts again.
    tab.open(order, 'a.53', { type: 'reload' })
    assert.equal(await tab.tell('a.54', 'visits.txt'), true)
  },
  async 'someone who saves often'() {
    const tab = new Tab()
    tab.open(home, 'a.0')
    for (let i = 1; i < 50; i++) await tab.tell(`a.${i}`, 'home.html', { ms: i % 9 ? 800 : 2500 })
    assert.equal(tab.loads, 49)
  },
}

for (const [name, test] of Object.entries(tests)) {
  await test().catch((err) => {
    console.log(`${name}: ${err.stack}`)
    process.exitCode = 1
  })
}
