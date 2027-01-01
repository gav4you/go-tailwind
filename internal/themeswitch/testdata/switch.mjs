// Runs switch.js in a small model of a browser, for TestScript.
import assert from 'node:assert/strict'

let script = ''
for await (const part of process.stdin) script += part

const camel = (name) => name.replace(/-(.)/g, (_, letter) => letter.toUpperCase())

// element makes one with the attributes, and with what the script needs of its type.
function element(name, attributes = {}, options) {
  const { type = name === 'button' ? 'submit' : undefined, value = '', class: classes = '' } = attributes
  const el = {
    attributes: { ...attributes }, type, value, options, checked: name === 'input' ? false : undefined, selectedIndex: -1, style: {},
    className: classes,
    dataset: Object.fromEntries(Object.entries(attributes).filter(([a]) => a.startsWith('data-')).map(([a, v]) => [camel(a.slice(5)), v])),
    classList: {
      remove: (name) => (el.className = el.className.split(' ').filter((c) => c && c !== name).join(' ')),
      add(name) {
        el.classList.remove(name)
        el.className = `${el.className} ${name}`.trim()
      },
    },
    getAttribute: (a) => el.attributes[a] ?? null,
    setAttribute: (a, v) => (el.attributes[a] = String(v)),
    matches: (selector) => selector.split(', ').some((s) => s === name || s === '[data-set-theme]' && 'setTheme' in el.dataset || s === `[role=${attributes.role}]`),
    closest: (selector) => (el.matches(selector) ? el : null),
  }
  return el
}
const button = (setTheme, more) => element('button', { 'data-set-theme': setTheme, ...more })
const input = (type, value) => element('input', { 'data-set-theme': '', type, value })
const select = (...values) => element('select', { 'data-set-theme': '' }, values.map((value) => ({ value })))

// Browser has what its pages share: the storage, and the setting of the system.
class Browser {
  stored = new Map()
  isBlocked = false
  isDark = false
  pages = []

  open(html = {}, controls = []) {
    const page = { root: element('html', html), controls: [], events: [], listeners: {} }
    const on = (name, f) => (page.listeners[name] ??= []).push(f)
    page.fire = (name, event = {}) => page.listeners[name]?.forEach((f) => f(event))
    const browser = this
    const storage = {
      getItem: (key) => browser.stored.get(key) ?? null,
      setItem: (key, value) => browser.keep(page, key, value),
      removeItem: (key) => browser.keep(page, key, null),
    }
    page.globals = {
      document: {
        documentElement: page.root,
        querySelectorAll: () => page.controls,
        addEventListener: on,
        dispatchEvent: (event) => page.events.push(event),
      },
      get localStorage() {
        if (browser.isBlocked) throw new Error('SecurityError')
        return storage
      },
      matchMedia: (query) => {
        assert.equal(query, '(prefers-color-scheme: dark)')
        return { get matches() { return browser.isDark }, addEventListener: (_, f) => on('system', f) }
      },
      addEventListener: on,
      CustomEvent: class { constructor(name, { detail }) { Object.assign(this, { name, ...detail }) } },
      MutationObserver: class { constructor(f) { on('added', f) } observe() {} },
    }
    page.run = () => new Function('globals', `with (globals) { ${script} }`)(page.globals)
    page.run()
    this.pages.push(page)
    page.add = (...added) => {
      page.controls.push(...added)
      page.fire('added', [{ addedNodes: [{}, ...added] }])
    }
    page.add(...controls)
    page.click = (control) => {
      const event = { target: control, preventDefault() { this.isPrevented = true } }
      if (control.type === 'checkbox' || control.type === 'radio') {
        control.checked = control.type === 'radio' || !control.checked
        page.fire('change', event)
      }
      page.fire('click', event)
      return event
    }
    page.pick = (control, index) => {
      control.selectedIndex = index
      control.value = control.options[index].value
      page.fire('change', { target: control })
    }
    Object.defineProperty(page, 'is', { get: () => [page.root.className, page.root.dataset.theme, page.root.dataset.themeChoice, page.root.style.colorScheme].join(' | ') })
    Object.defineProperty(page, 'marks', {
      get: () => page.controls.map((c) => (c.options ? c.selectedIndex : /checkbox|radio/.test(c.type) ? c.checked : c.attributes['aria-pressed'] ?? c.attributes['aria-checked'] ?? '-')).join(' '),
    })
    return page
  }

  // keep changes the storage, which the other pages hear of.
  keep(from, key, value) {
    if (value === null) this.stored.delete(key)
    else this.stored.set(key, value)
    for (const page of this.pages) if (page !== from) page.fire('storage', { key })
  }

  turn(isDark) {
    this.isDark = isDark
    for (const page of this.pages) page.fire('system')
  }
}

const tests = {
  'the system decides until somebody chooses'() {
    const browser = new Browser()
    const controls = [button('light'), button('dark'), button('system')]
    const page = browser.open({ class: 'h-full' }, controls)
    assert.equal(page.is, 'h-full light | light | system | light')
    assert.equal(page.marks, 'false false true')
    browser.turn(true)
    assert.equal(page.is, 'h-full dark | dark | system | dark')
    page.click(controls[0])
    assert.equal(page.is, 'h-full light | light | light | light')
    assert.equal(page.marks, 'true false false')
    assert.equal(browser.stored.get('theme'), 'light')
    assert.equal(browser.open().is, 'light | light | light | light')
    page.click(controls[2])
    assert.equal(page.is, 'h-full dark | dark | system | dark')
    assert.equal(browser.stored.size, 0)
    page.click(controls[1])
    browser.turn(false)
    assert.equal(page.is, 'h-full dark | dark | dark | dark')
  },
  'a button for both forgets the choice where the system says the same'() {
    const browser = new Browser()
    const controls = [button('light,dark'), input('checkbox', 'dark')]
    const page = browser.open({}, controls)
    assert.equal(page.marks, 'false false')
    for (const control of controls) {
      page.click(control)
      assert.equal(page.is, 'dark | dark | dark | dark')
      assert.equal(page.marks, 'true true')
      page.click(control)
      assert.equal(page.is, 'light | light | system | light')
      assert.equal(browser.stored.size, 0)
    }
    browser.turn(true)
    assert.equal(page.marks, 'true true')
    page.click(controls[0])
    assert.equal(page.is, 'light | light | light | light')
    browser.turn(false)
    browser.turn(true)
    assert.equal(page.is, 'light | light | light | light')
    page.click(controls[1])
    page.add(button('system'), button('dark'))
    assert.equal(page.marks, 'true true true false') // the last one is for whoever wants it dark at day too
  },
  'three in turn'() {
    const browser = new Browser()
    const control = button('light,dark,system')
    const page = browser.open({}, [control])
    const seen = Array.from({ length: 4 }, () => (page.click(control), page.root.dataset.themeChoice))
    assert.deepEqual(seen, ['light', 'dark', 'system', 'light'])
    assert.equal(page.marks, '-')
  },
  'all kinds of controls'() {
    const page = new Browser().open({}, [input('radio', 'light'), input('radio', 'dark'), select('', 'light', 'dark'), button('dark', { role: 'menuitemradio' }), element('a', { 'data-set-theme': 'dark' })])
    assert.equal(page.marks, 'false false 0 false -')
    page.click(page.controls[1])
    assert.equal(page.marks, 'false true 2 true -')
    page.pick(page.controls[2], 1)
    assert.equal(page.marks, 'true false 1 false -')
    assert.equal(page.click(page.controls[4]).isPrevented, true)
    assert.equal(page.marks, 'false true 2 true -')
    assert.equal(page.click(page.controls[0]).isPrevented, undefined)
    assert.equal(page.controls[3].attributes['aria-pressed'], undefined) // it is no button any more
  },
  'a part of the page that comes later'() {
    const page = new Browser().open({}, [button('dark')])
    page.click(page.controls[0])
    page.controls.push(button('light,dark'))
    page.fire('added', [{ addedNodes: [{ closest: () => null, querySelector: () => null }] }])
    assert.equal(page.marks, 'true -')
    page.fire('added', [{ addedNodes: [{ closest: () => null, querySelector: () => page.controls[1] }] }])
    assert.equal(page.marks, 'true true')
  },
  'only light and dark, without the system'() {
    const browser = new Browser()
    browser.isDark = true
    const page = browser.open({}, [button('light'), button('dark'), select('light', 'dark'), button('dark,light'), button('ocean,forest')])
    assert.equal(page.marks, 'false true 1 true false')
    page.click(page.controls[4])
    assert.equal(page.root.dataset.themeChoice, 'ocean')
    page.click(page.controls[4])
    assert.equal(page.marks, 'false false 1 false true')
  },
  'themes with names'() {
    const browser = new Browser()
    const controls = [select('', 'cupcake', 'dracula', 'ocean', 'night dark'), input('checkbox', 'ocean')]
    const page = browser.open({ 'data-light-theme': 'cupcake', 'data-dark-theme': 'dracula' }, controls)
    assert.equal(page.is, 'light | cupcake | system | light')
    page.pick(controls[0], 2)
    assert.equal(page.is, 'dark | dracula | dark | dark')
    assert.equal(page.marks, '2 false')
    page.pick(controls[0], 3)
    assert.equal(page.is, 'light | ocean | ocean | ') // its own CSS says what the scroll bars are
    assert.equal(page.marks, '3 true')
    page.pick(controls[0], 4)
    assert.equal(page.is, 'dark | night | night | dark')
    assert.equal(browser.stored.get('theme'), 'night dark')
    page.click(controls[1])
    assert.equal(page.is, 'light | ocean | ocean | ')
    page.click(controls[1])
    assert.equal(page.is, 'light | cupcake | system | light')
    browser.turn(true)
    assert.equal(page.is, 'dark | dracula | system | dark')
    page.pick(controls[0], 1)
    assert.equal(page.is, 'light | cupcake | light | light')
  },
  'colors, and light or dark besides'() {
    const controls = [button('ocean *'), button('forest *'), button('* light,* dark'), input('checkbox', '* dark')]
    const page = new Browser().open({}, controls)
    page.click(controls[0])
    page.click(controls[2])
    assert.equal(page.is, 'dark | ocean | ocean | dark')
    assert.equal(page.marks, 'true false true true')
    page.click(controls[1])
    assert.equal(page.is, 'dark | forest | forest | dark')
    page.add(button('forest'), button('dark'))
    assert.equal(page.marks, 'false true true true true false')
    page.click(controls[3])
    assert.equal(page.is, 'light | forest | forest | light')
  },
  'a page with a theme of its own'() {
    const browser = new Browser()
    const controls = [button('light,dark'), button('system')]
    for (const html of [{ class: 'dark' }, { 'data-theme': 'dark' }]) {
      const page = browser.open(html, controls)
      assert.equal(page.is, 'dark | dark | dark | dark')
      page.click(controls[1])
      assert.equal(page.is, 'light | light | system | light')
      assert.equal(browser.stored.get('theme'), 'system')
      page.click(controls[0])
      assert.equal(page.is, 'dark | dark | dark | dark')
      assert.equal(browser.stored.size, 0)
    }
    assert.equal(browser.open({ class: 'dark', 'data-theme': 'classic' }).is, 'dark | classic | classic | dark')
    assert.equal(browser.open({ class: 'dark:bg-black font-light' }).is, 'dark:bg-black font-light light | light | system | light')
  },
  'other tabs, and a page that comes back'() {
    const browser = new Browser()
    const [one, two] = [browser.open({}, [button('dark')]), browser.open({}, [button('light,dark')])]
    one.click(one.controls[0])
    assert.equal(two.is, 'dark | dark | dark | dark')
    assert.equal(two.marks, 'true')
    assert.deepEqual(two.events.map(({ name, theme, dark }) => [name, theme, dark]), [['themechange', 'dark', true]])
    browser.stored.set('theme', 'light') // while the page is not there
    two.fire('pageshow')
    assert.equal(two.is, 'light | light | light | light')
    two.fire('pageshow')
    assert.equal(two.events.length, 2)
    browser.stored.clear()
    two.fire('storage', { key: null })
    assert.equal(two.root.dataset.themeChoice, 'system')
    browser.stored.set('theme', 'dark')
    two.fire('storage', { key: 'other' })
    assert.equal(two.root.dataset.themeChoice, 'system')
  },
  'a key of its own, and what else can be there'() {
    const browser = new Browser()
    browser.stored.set('theme', 'dark').set('shop', 'light')
    assert.equal(browser.open({ 'data-theme-key': 'shop' }).root.dataset.themeChoice, 'light')
    for (const [text, is] of [['auto', 'system'], ['system', 'system'], ['{"mode":"dark"}', 'system'], ['', 'system'], ['ocean', 'ocean']]) {
      browser.stored.set('theme', text)
      assert.equal(browser.open().root.dataset.themeChoice, is, text)
    }
  },
  'a browser that keeps nothing'() {
    const browser = new Browser()
    browser.isBlocked = true
    const page = browser.open({}, [button('dark')])
    page.click(page.controls[0])
    page.fire('pageshow')
    assert.equal(page.is, 'dark | dark | dark | dark')
    assert.equal(browser.open().is, 'light | light | system | light')
  },
  'the script is there twice'() {
    const page = new Browser().open({}, [button('light,dark')])
    page.run()
    page.click(page.controls[0])
    assert.equal(page.is, 'dark | dark | dark | dark')
  },
  'something else on the page'() {
    const page = new Browser().open({}, [button('dark')])
    const other = element('button')
    assert.equal(page.click(other).isPrevented, undefined)
    page.fire('click', { target: {} }) // the document
    page.fire('change', { target: {} })
    assert.equal(page.root.dataset.themeChoice, 'system')
  },
}
for (const [name, test] of Object.entries(tests)) {
  try {
    test()
  } catch (error) {
    error.message = `${name}: ${error.message}`
    throw error
  }
}
