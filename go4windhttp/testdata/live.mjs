// Runs live.js in a small model of a browser, for TestLiveScript: a page here is
// one run of the script, and a tab has a history and sessionStorage.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const script = readFileSync(new URL('../live.js', import.meta.url), 'utf8')

const storage = (stored, wait = () => {}) => ({
  getItem: (key) => (wait(), stored.get(key) ?? null),
  setItem: (key, value) => stored.set(key, value),
  removeItem: (key) => stored.delete(key),
})

class Tab {
  stored = new Map()
  storedForAll = new Map() // what all tabs share
  entries = 0
  time = 1e12
  timers = 0
  loads = 0 // how often a page loaded itself again
  answer = '<script src="live.0123456789ab.js" data-page="1">' // what the app has for the page now, null if the network fails, or undefined if it never ends
  cached // what the browser has kept for it
  busy = 0 // how long a page waits for what is in its storage
  vendor = '' // of the browser
  phone // the page is on this one, if it is on a phone: { isApple, line, rules }, with the rules of a stylesheet

  // open shows a page that the app made when its mark was that one. It can be the first
  // part of it, until page.end. A script such as htmx can then swap the body for that of
  // another page, with live.js in it again.
  open(address, mark, { type = 'navigate', redirectCount = 0, entry = ++this.entries, state = null, isPart = false } = {}) {
    const tab = this
    const asked = this.time
    this.time += 300
    const page = { address, mark, entry, notices: new Map(), timers: new Map(), connections: [], sheet: { cssRules: ['a{}'] }, link, swap, end }
    page.links = [link('head')]
    Object.defineProperty(page, 'says', { get: () => [...page.notices.keys()].map((n) => (n.style.display === 'none' ? '' : n.firstChild.data)).join() })
    const place = (name) => ({ append: (notice) => page.notices.set(notice, name) })
    const listeners = {}
    function listen(name, f) {
      const all = (listeners[name] ??= [])
      all.push(f)
      page[name] = (event) => all.forEach((f) => f(event))
    }
    // link makes a link to a stylesheet. The last one that the script made is page.styles.
    function link(parentNode, href = 'http://localhost/styles/app.1.css') {
      return {
        parentNode, href,
        get sheet() { return page.sheet },
        cloneNode: () => link(parentNode, href),
        after(l) { page.links.splice(page.links.indexOf(this) + 1, 0, page.styles = l) },
        remove() { page.links.splice(page.links.indexOf(this), 1) },
      }
    }
    const globals = {
      document: {
        currentScript: { src: 'http://localhost/styles/live.0123456789ab.js', dataset: { page: mark } },
        querySelectorAll: () => page.links,
        addEventListener: listen,
        createElement: () => ({
          style: {},
          setAttribute() {},
          append(data, button) { Object.assign(this, { firstChild: { data }, button }) },
          remove() { page.notices.delete(this) },
          get isConnected() { return page.notices.has(this) },
        }),
        documentElement: place('html'),
        get body() { return isPart ? null : place('body') },
        get readyState() { return isPart ? 'loading' : 'interactive' },
        scrollingElement: this.phone && { clientWidth: 390, scrollWidth: 390 },
        querySelector: () => ({ content: this.phone?.line ?? 'width=device-width' }),
        styleSheets: [{ cssRules: this.phone?.rules ?? [] }],
      },
      matchMedia: () => ({ matches: Boolean(this.phone) }),
      CSS: { supports: () => Boolean(this.phone?.isApple) },
      getComputedStyle: ({ size = 16 }) => ({ fontSize: `${size}px` }),
      Date: { now: () => tab.time },
      performance: { now: () => tab.time - asked, getEntriesByType: () => [{ type, redirectCount }] },
      sessionStorage: storage(tab.stored, () => (tab.time += tab.busy)),
      localStorage: storage(tab.storedForAll),
      history: { state },
      navigator: { vendor: this.vendor },
      screen: { width: 1280 },
      window: {
        stop() { page.stopped = true },
        navigation: {
          get currentEntry() { return this.entries()[page.entry - 1] },
          entries: () => Array.from({ length: tab.entries }, (_, index) => ({ index, key: `entry ${index + 1}` })),
          addEventListener: listen,
        },
        addEventListener: listen,
      },
      location: {
        get href() { return page.address },
        reload() {
          page.navigate({ navigationType: 'reload', destination: { url: page.address, sameDocument: false }, formData: null })
          page.gone = true
        },
      },
      fetch: async (_, { cache, signal }) => {
        const answer = (cache !== 'no-store' && tab.cached) || tab.answer
        if (answer === null) throw new TypeError('Failed to fetch')
        page.asks = signal
        return { type: 'basic', text: async () => answer ?? new Promise(() => {}) }
      },
      EventSource: class {
        static CLOSED = 2
        readyState = 0 // connecting
        constructor() { page.connections.push(this) }
        set onmessage(f) { page.message = f }
        close() { this.closed = true }
      },
      setTimeout: (f, ms) => (page.timers.set(++this.timers, { f, at: tab.time + ms }), this.timers),
      clearTimeout: (id) => page.timers.delete(id),
    }
    globals.top = globals.window
    const run = () => new Function(...Object.keys(globals), script)(...Object.values(globals))
    function end() {
      isPart = false
      page.DOMContentLoaded()
    }
    function swap() {
      for (const [notice, place] of page.notices) if (place === 'body') page.notices.delete(notice)
      run()
    }
    run()
    this.page = page
    return page
  }

  // tell gives the page the state of the app, after ms milliseconds, and says if it
  // loads itself again. The app makes it with the mark cached or the new one, or it is
  // lost, because something else happens just then.
  async tell(mark, file, { ms = 100, cached = mark, css = 'app.2.css', error = '', lost = false, isPart = false } = {}) {
    const page = this.page
    this.time += ms
    page.message({ data: JSON.stringify({ page: mark, file, css, error }) })
    await new Promise(setImmediate)
    if (!page.gone) return false
    page.gone = false
    if (lost) return true
    this.loads++
    this.open(page.address, cached, { type: 'reload', entry: page.entry, isPart })
    return true
  }

  // wait lets time pass in which the app says nothing.
  wait(ms) {
    this.time += ms
    for (const [id, { f, at }] of this.page.timers) {
      if (at > this.time) continue
      this.page.timers.delete(id)
      f()
    }
  }

  // send sends a form, without opening the answer.
  send(address) {
    this.page.navigate({ destination: { url: address, sameDocument: false }, formData: {} })
  }

  // press presses a link, without opening its page.
  press(address) {
    this.page.navigate({ destination: { url: address, sameDocument: false }, formData: null })
  }

  // jump presses a link to a place in the page. It can also be a step back, or
  // an address that a script gives the page.
  jump(address, { navigationType = 'push', hashChange = true, entry = ++this.entries } = {}) {
    this.page.navigate({ navigationType, hashChange, destination: { url: address, sameDocument: true }, formData: null })
    Object.assign(this.page, { address, entry })
    this.page.currententrychange({ navigationType })
  }
}

// field is a text field whose text has that size.
const field = (size, classes) => ({
  size, localName: 'input', type: 'text', isConnected: true,
  classList: Object.assign(classes.split(' '), { contains(name) { return this.includes(name) } }),
  closest(selector) { return /^(input|label)\b/.test(selector) ? this : null }, // it is in a label
  getAttribute: (name) => (name === 'class' ? classes : null),
})

const home = 'http://localhost/', order = 'http://localhost/order'
const tests = {
  async 'someone taps a field with small text on a phone'() {
    const tab = new Tab()
    const tap = (phone, field) => {
      tab.phone = phone
      tab.open(home, 'a.1').focusin({ target: field })
      return tab.page.says
    }
    const small = field(14, 'border text-sm')
    assert.match(tap({}, small), /because its text has 14 pixels and not 16:\n\n<input class="border text-sm">\n\nWith "text-base md:text-sm" in place of "text-sm"/)
    assert.match(tap({}, field(13.3333, 'border')), /has 13\.3 pixels .*\n\n<input class="border">\n\nWith "text-base" it stays/)
    assert.equal(tap({}, field(16, 'border')), '')
    assert.equal(tap({}, field(15.9, 'border')), '')
    assert.equal(tap({}, { ...small, type: 'datetime-local' }), '')
    assert.equal(tap(undefined, small), '')
    assert.equal(tap({ line: 'width=device-width, initial-scale=1, maximum-scale=1.0' }, small), '')
    assert.notEqual(tap({ line: 'width=device-width, initial-scale=1, maximum-scale=1.5' }, small), '')

    // daisyUI has a size only for iPhones there, and no other browser goes by that.
    const own = (selectorText) => [{
      selectorText,
      cssRules: [{ conditionText: '(-webkit-touch-callout: none)', cssRules: [{ selectorText: '&:focus', style: { cssText: '--font-size: 1rem;' } }] }],
    }]
    assert.equal(tap({ rules: own('input') }, small), '')
    assert.equal(tap({ rules: own('label') }, small), '')
    assert.notEqual(tap({ rules: own('textarea') }, small), '')
    assert.notEqual(tap({ rules: own('input'), isApple: true }, small), '')

    // It goes once the text is larger.
    small.size = 16
    await tab.tell('a.1', '')
    assert.equal(tab.page.says, '')
  },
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
    assert.match(tab.page.styles.href, /app\.2\.css$/)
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
    assert.match(answer.styles.href, /app\.2\.css$/)
    // Someone loads it again, and later comes back to it.
    tab.open(order, 'a.2', { type: 'reload', entry: answer.entry })
    assert.equal(await tab.tell('a.3', 'templates/order.html'), false)
    tab.open(home, 'a.3')
    assert.equal(await tab.tell('a.4', 'home.html'), true)
    tab.open(order, 'a.2', { type: 'back_forward', entry: answer.entry })
    assert.equal(await tab.tell('a.4', 'home.html'), false)
    // A link to the same address gives another page, at the same place in the history.
    tab.open(order, 'a.4', { entry: answer.entry })
    assert.equal(await tab.tell('a.5', 'home.html'), true)
  },
  async 'someone closes a message'() {
    const tab = new Tab()
    const page = tab.open(home, 'a.1')
    await tab.tell('a.1', '', { error: 'no such class' })
    page.notices.keys().next().value.button.onclick()
    assert.equal(page.says, '')
    await tab.tell('a.1', '', { error: 'no such class', css: 'app.3.css' })
    assert.equal(page.says, '')
    await tab.tell('a.1', '', { error: 'no such file' })
    assert.match(page.says, /no such file$/)
    await tab.tell('a.1', '')
    await tab.tell('a.1', '', { error: 'no such file' })
    assert.match(page.says, /no such file$/)
  },
  async 'the answer to a form, when the computer is busy'() {
    const tab = new Tab()
    tab.open(home, 'a.1')
    tab.send(order)
    tab.time += 1500
    tab.busy = 5000
    tab.open(order, 'a.1')
    assert.equal(await tab.tell('a.2', 'home.html'), false)
  },
  async 'a link inside the answer to a form'() {
    const tab = new Tab()
    tab.open(home, 'a.1')
    tab.jump(home + '#top')
    tab.send(order)
    const page = tab.open(order, 'a.1')
    tab.jump(order + '#top')
    tab.open(home, 'a.1')
    tab.open(page.address, 'a.1', { type: 'back_forward', entry: page.entry })
    assert.equal(await tab.tell('a.2', 'home.html'), false)
    tab.open(home + '#top', 'a.1', { type: 'back_forward', entry: 2 })
    assert.equal(await tab.tell('a.3', 'home.html'), true)
  },
  async 'a form that leads to another page'() {
    const tab = new Tab()
    tab.open(order, 'a.1')
    tab.send(order)
    tab.open(order, 'a.1', { redirectCount: 1 })
    assert.equal(await tab.tell('a.2', 'home.html'), true)
  },
  async 'someone goes back before the script of the answer has run, and then forward'() {
    const tab = new Tab()
    const page = tab.open(home, 'a.1')
    tab.send(order)
    const entry = ++tab.entries
    tab.open(home, 'a.1', { type: 'back_forward', entry: page.entry })
    tab.open(order, 'a.1', { type: 'back_forward', entry })
    assert.equal(await tab.tell('a.2', 'home.html'), false)
  },
  async 'a form that gives an error without the script'() {
    for (const [then, ms, options, loads] of [
      ['someone goes back', 300, { type: 'back_forward', entry: 1 }, true],
      ['someone opens the page once more', 4000, {}, true],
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
  async 'a file that changes with each page, and the page takes long'() {
    for (const [ms, there, loads] of [
      [3000, false, 10],
      [3000, true, 49],
      [11_000, false, 49], // someone saves files while a page never ends
    ]) {
      const tab = new Tab()
      tab.open(home, 'a.0', { isPart: true })
      for (let i = 1; i < 50; i++) {
        if (there) tab.page.end()
        await tab.tell(`a.${i}`, 'visits.txt', { ms, isPart: true })
      }
      assert.equal(tab.loads, loads, `${ms}, ${there}`)
    }
  },
  async 'someone saves files and uses the page'() {
    for (const [isTrusted, loads] of [
      [true, 49],
      [false, 10], // a script does that whenever the page loads
    ]) {
      const tab = new Tab()
      tab.open(home, 'a.0')
      for (let i = 1; i < 50; i++) {
        tab.page.click({ isTrusted })
        tab.wait(1000)
        await tab.tell(`a.${i}`, 'home.html')
      }
      assert.equal(tab.loads, loads)
    }
  },
  async 'an error in place of a page that is still coming'() {
    const tab = new Tab()
    const page = tab.open(home, 'a.1', { isPart: true })
    tab.answer = 'no such template'
    assert.equal(await tab.tell('a.2', 'home.html'), false)
    assert.match(page.says, /no such template$/)
  },
  async 'an error in place of the page'() {
    const tab = new Tab()
    const page = tab.open(home, 'a.1')
    tab.answer = 'no database'
    for (let i = 0; i < 3; i++) assert.equal(await tab.tell('a.2', 'home.html'), false)
    assert.match(page.says, /the app now answers:\n\nno database$/)
    assert.equal(page.styles, undefined) // the new ones may lack something that this page has
  },
  async 'an error in place of a page that the browser has kept'() {
    const tab = new Tab()
    const page = tab.open(home, 'a.1')
    tab.cached = tab.answer
    tab.answer = 'no database'
    assert.equal(await tab.tell('a.2', 'home.html'), false)
    assert.match(page.says, /no database$/)
  },
  async 'a page that never ends'() {
    const tab = new Tab()
    const page = tab.open(home, 'a.1', { isPart: true })
    tab.answer = undefined
    assert.equal(await tab.tell('a.2', 'home.html'), false)
    tab.wait(2000)
    await new Promise(setImmediate)
    assert.ok(page.gone && page.asks.aborted)
  },
  async 'the network fails'() {
    const tab = new Tab()
    tab.open(home, 'a.1')
    const { answer } = tab
    tab.answer = null
    assert.equal(await tab.tell('a.2', 'home.html'), false)
    tab.answer = answer
    assert.equal(await tab.tell('a.2', 'home.html'), true)
  },
  async 'someone is on the way to another page'() {
    const tab = new Tab()
    const page = tab.open(home, 'a.1')
    tab.jump(home + '#top')
    tab.press(order)
    assert.equal(await tab.tell('a.2', 'home.html', { ms: 3000 }), false)
    // It was a file to save. Then the next one is on the way.
    tab.press(order)
    tab.wait(2000)
    await new Promise(setImmediate)
    assert.ok(!page.gone)
    tab.wait(3000)
    await new Promise(setImmediate)
    assert.ok(page.gone)
  },
  async 'someone sends a form in this moment'() {
    for (const defaultPrevented of [false, true]) { // a script such as htmx prevents it
      const tab = new Tab()
      tab.open(home, 'a.1').submit({ defaultPrevented })
      assert.equal(await tab.tell('a.2', 'home.html'), defaultPrevented)
    }
  },
  async 'someone sends a form when the page has begun to load again'() {
    for (const vendor of ['Apple Computer, Inc.', 'Google Inc.', '']) {
      const tab = new Tab()
      tab.vendor = vendor
      const page = tab.open(home, 'a.1')
      page.submit({ defaultPrevented: false })
      assert.ok(!page.stopped)
      tab.wait(1000)
      assert.equal(await tab.tell('a.2', 'home.html', { lost: true }), true)
      page.submit({ defaultPrevented: true })
      assert.ok(!page.stopped)
      page.submit({ defaultPrevented: false })
      assert.equal(!!page.stopped, vendor.startsWith('Apple'))
      if (!page.stopped) continue
      // The answer can be a file to save. Then this page is still here, and old.
      assert.equal(await tab.tell('a.2', 'home.html'), false)
      tab.wait(1000)
      await new Promise(setImmediate)
      assert.ok(page.gone)
    }
  },
  async 'someone presses a link in this moment'() { // Safari
    const tab = new Tab()
    const page = tab.open(home, 'a.1')
    page.click({ isTrusted: true })
    assert.equal(await tab.tell('a.2', 'home.html'), false)
    tab.press(order)
    tab.wait(4000)
    await new Promise(setImmediate)
    assert.ok(!page.gone)
    // Or it was no link.
    const other = tab.open(home, 'a.1')
    other.click({ isTrusted: true })
    assert.equal(await tab.tell('a.2', 'home.html'), false)
    tab.wait(1000)
    await new Promise(setImmediate)
    assert.ok(other.gone)
  },
  async 'someone comes right back to a page that the browser has kept'() {
    const tab = new Tab()
    const page = tab.open(home, 'a.1')
    tab.press(order)
    page.pageshow()
    assert.equal(await tab.tell('a.2', 'home.html'), true)
  },
  async 'someone goes back inside a page that is about to load again'() {
    const tab = new Tab()
    tab.open(home, 'a.1')
    tab.jump(home + '#top')
    assert.equal(await tab.tell('a.2', 'home.html', { lost: true }), true)
    assert.equal(await tab.tell('a.2', 'home.html'), false) // the app can ask if someone wants to leave
    tab.jump(home)
    assert.equal(await tab.tell('a.2', 'home.html'), true)
    assert.equal(await tab.tell('a.2', 'home.html'), false)
  },
  async 'someone goes on just then, and comes back'() {
    const tab = new Tab()
    const page = tab.open(home, 'a.1')
    assert.equal(await tab.tell('a.2', 'home.html', { lost: true }), true)
    page.pageshow() // the browser has kept it
    assert.equal(await tab.tell('a.2', 'home.html', { lost: true }), true)
    tab.open(order, 'a.2')
    tab.open(home, 'a.1', { type: 'back_forward', entry: page.entry }) // or only what the app sent
    assert.equal(await tab.tell('a.2', 'home.html'), true)
  },
  async 'htmx puts the next page into this one'() {
    const tab = new Tab()
    const page = tab.open(home, 'a.1')
    await tab.tell('a.1', '', { error: 'no such class' })
    page.swap()
    assert.match(page.says, /no such class$/)
    assert.equal(page.connections.length, 1)
    await tab.tell('a.1', '')
    assert.equal(page.says, '')
  },
  async 'Turbo puts a page into one that could not load again'() {
    const tab = new Tab()
    const page = tab.open(home, 'a.1')
    const { answer } = tab
    tab.answer = 'no such template'
    assert.equal(await tab.tell('a.2', 'home.html'), false)
    page.swap() // with a page from before that
    assert.equal(page.says, '')
    assert.equal(await tab.tell('a.2', 'home.html'), false)
    assert.match(page.says, /no such template$/)
    page.swap()
    tab.answer = answer
    assert.equal(await tab.tell('a.2', 'home.html'), true)
  },
  async 'htmx puts a page into the answer to a form'() {
    const tab = new Tab()
    tab.open(home, 'a.1')
    tab.send(order)
    const page = tab.open(order, 'a.1')
    const { entry } = page
    tab.jump(home, { hashChange: false })
    assert.equal(await tab.tell('a.2', 'home.html', { lost: true }), true)
    tab.jump(order, { hashChange: false, navigationType: 'traverse', entry }) // back to the answer
    assert.equal(await tab.tell('a.3', 'home.html'), false)
    assert.match(page.says, /^home\.html changed\. This page answers a form/)
    // When a script has given the answer an address too, the browser asks for that.
    tab.jump(order, { hashChange: false, navigationType: 'replace', entry })
    assert.equal(await tab.tell('a.4', 'home.html', { lost: true }), true)
    tab.jump(home)
    tab.jump(order, { hashChange: false, navigationType: 'traverse', entry })
    assert.equal(await tab.tell('a.4', 'home.html'), true)
  },
  async 'htmx puts a page into the answer to a form, and the build failed too'() {
    const tab = new Tab()
    tab.open(home, 'a.1')
    tab.send(order)
    const page = tab.open(order, 'a.1')
    assert.equal(await tab.tell('a.2', 'home.html', { error: 'no such class' }), false)
    tab.jump(order + '#total') // this is still the same page
    assert.equal(await tab.tell('a.2', 'home.html'), false)
    assert.match(page.says, /This page answers a form/)
    assert.equal(await tab.tell('a.2', 'home.html', { error: 'no such class' }), false)
    assert.match(page.says, /no such class$/)
    tab.jump(order, { hashChange: false })
    page.swap()
    assert.equal(await tab.tell('a.2', 'home.html'), true)
  },
  async 'a link to the same place in the answer to a form, twice'() {
    const tab = new Tab()
    tab.open(home, 'a.1')
    tab.send(order)
    const page = tab.open(order, 'a.1')
    tab.jump(order + '#total')
    tab.jump(order + '#total', { hashChange: false, navigationType: 'replace', entry: page.entry })
    assert.equal(await tab.tell('a.2', 'home.html'), false)
  },
  async 'someone goes back to the answer to a form, to which Turbo gave an address'() {
    const tab = new Tab()
    tab.open(home, 'a.1')
    tab.send(order)
    const { entry } = tab.open(order, 'a.1')
    tab.open(home, 'a.1')
    tab.open(order, 'a.1', { type: 'back_forward', entry, state: { turbo: {} } })
    assert.equal(await tab.tell('a.2', 'home.html'), true)
  },
  async 'htmx puts the tags of a page without <head> into the body'() {
    const page = new Tab().open(home, 'a.1')
    page.links.push(page.link('body'))
    page.message({ data: JSON.stringify({ page: 'a.1', file: '', css: 'app.2.css', error: '' }) })
    for (const l of [...page.links]) l.onload?.()
    assert.deepEqual(page.links.map((l) => [l.parentNode, l.href.slice(-9)]), [['head', 'app.2.css'], ['body', 'app.2.css']])
  },
  async 'Turbo brings the stylesheet of an older page'() {
    const tab = new Tab()
    const page = tab.open(home, 'a.1')
    await tab.tell('a.1', '')
    page.styles.onload()
    const { styles } = page
    await tab.tell('a.1', '')
    assert.equal(page.styles, styles)
    page.links.push(page.link('head'))
    await tab.tell('a.1', '')
    await tab.tell('a.1', '') // the new link is still loading
    assert.equal(page.links.length, 3)
    page.styles.onload()
    assert.deepEqual(page.links.map((l) => l.href.slice(-9)), ['app.2.css'])
  },
  async 'htmx keeps pages for someone who goes back'() {
    const tab = new Tab()
    tab.open(home, 'a.1')
    for (const stored of [tab.stored, tab.storedForAll]) stored.set('htmx-history-cache', 'old pages')
    const kept = () => [tab.stored, tab.storedForAll].filter((stored) => stored.has('htmx-history-cache')).length
    await tab.tell('a.1', '')
    assert.equal(kept(), 2)
    await tab.tell('a.2', 'home.html')
    assert.equal(kept(), 0)
    // It can store the old page once more before the new one is there.
    const { entry } = tab.page
    assert.equal(await tab.tell('a.3', 'home.html', { lost: true }), true)
    tab.stored.set('htmx-history-cache', 'old pages')
    tab.open(home, 'a.3', { type: 'reload', entry })
    assert.equal(kept(), 0)
    // Someone can also load the page again, or open another one, before it does so itself.
    for (const type of ['reload', 'navigate']) {
      tab.stored.set('htmx-history-cache', 'pages')
      tab.open(home, 'a.3', { type })
      assert.equal(kept(), 1)
      tab.open(home, `a.4 ${type}`, { type })
      assert.equal(kept(), 0)
      tab.open(home, 'a.3', { type })
    }
  },
  async 'a stylesheet that did not load'() {
    const tab = new Tab()
    const page = tab.open(home, 'a.1')
    await tab.tell('a.1', '')
    const { styles } = page
    await tab.tell('a.1', '')
    assert.equal(page.styles, styles)
    styles.onerror()
    await tab.tell('a.1', '')
    assert.notEqual(page.styles, styles)
  },
  async 'the app ended before the page had its stylesheet'() {
    const locked = { get cssRules() { throw new Error('SecurityError') } }
    for (const sheet of [{ cssRules: [] }, locked]) {
      const tab = new Tab()
      const page = tab.open(home, 'a.1')
      page.sheet = null
      await tab.tell('a.1', '', { css: 'app.1.css' })
      assert.equal(page.styles, undefined) // it is still loading
      page.sheet = sheet
      await tab.tell('a.1', '', { css: 'app.1.css' })
      assert.match(page.styles.href, /app\.1\.css$/)
      const { styles } = page
      styles.onload()
      await tab.tell('a.1', '', { css: 'app.1.css' })
      assert.deepEqual(page.links, [styles]) // it can also be one without rules
    }
    const tab = new Tab()
    const page = tab.open(home, 'a.1')
    await tab.tell('a.1', '', { css: 'app.1.css' })
    assert.equal(page.styles, undefined) // this one had it
  },
  async 'a dead connection'() {
    const tab = new Tab()
    const { connections } = tab.open(home, 'a.1')
    for (let i = 0; i < 9; i++) {
      tab.wait(2000)
      await tab.tell('a.1', '')
    }
    assert.equal(connections.length, 1)
    tab.wait(6000)
    assert.deepEqual(connections.map((c) => c.closed), [true, undefined])
    tab.wait(6000) // the app is still away
    assert.deepEqual(connections.map((c) => c.closed), [true, true, undefined])
    assert.equal(await tab.tell('b.0', ''), true) // it was restarted
  },
  async 'the app is gone before it says anything'() {
    const tab = new Tab()
    const { connections } = tab.open(home, 'a.1')
    connections[0].onerror()
    tab.wait(1000)
    assert.deepEqual(connections.map((c) => c.closed), [true, undefined])
    await tab.tell('a.1', '') // from now on the browser connects again by itself
    connections[1].onerror()
    tab.wait(1000)
    assert.deepEqual(connections.map((c) => c.closed), [true, undefined])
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
