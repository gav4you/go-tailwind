// Says what a browser makes of pieces of a page. TestInBrowser, in go4wind/inbrowser_test.go,
// puts this into a page behind its question, and reads the answer from what is left of that.

const { css, other, width, look, groups, sheets } = JSON.parse(document.querySelector('script').textContent)
const long = 'longword '.repeat(400).trim() // some 29,000 pixels

/** Makes an empty page in a frame, which can have any width. */
function newPage() {
  const frame = document.createElement('iframe')
  frame.style.cssText = `width: ${width}px; height: 900px; border: 0`
  document.body.append(frame)
  frame.contentDocument.write('<!doctype html><body>')
  return frame
}

// The pieces are in this one
const { contentDocument: page, contentWindow: view } = newPage()

const sheetOf = (text) => {
  const sheet = new view.CSSStyleSheet()
  sheet.replaceSync(text)
  return sheet
}
page.adoptedStyleSheets = [sheetOf(css)]
const properties = [...view.getComputedStyle(page.body)].filter((name) => !name.startsWith('--'))

/** Returns each property of an element and of all that is in it, but for what nobody can see. */
function styles(root) {
  const all = new Map()
  const elements = [root, ...root.querySelectorAll('*')]
  elements.forEach((e, i) => {
    for (const pseudo of i ? [''] : ['', '::before', '::after', '::placeholder', '::marker']) {
      const style = view.getComputedStyle(e, pseudo || null)
      for (const name of properties) {
        let value = style.getPropertyValue(name)
        const [, side] = /^(border-.*|outline|column-rule)-(?:color|style)$/.exec(name) ?? []
        if (side && style.getPropertyValue(`${side}-width`) === '0px') value = ''
        if (name.startsWith('transition-') && style.transitionProperty === 'none') value = ''
        if (name.startsWith('mask-') && style.maskImage === 'none') value = ''
        all.set(`${i ? `the ${i}. element in it, <${e.localName}>` : `the <${e.localName}>${pseudo}`}: ${name}`, value)
      }
    }
  })
  return all
}

/** Says what is different in the second one, or nothing. */
function changes(a, b) {
  const all = []
  for (const [name, value] of a) if (b.get(name) !== value) all.push(`${name} is ${value}, and ${b.get(name)} there`)
  return all.slice(0, 3).join('; ')
}

/** Says of some elements whether one sees all of them, some or none. */
function seen(elements) {
  const all = elements.map((e) => {
    if (!e.getClientRects().length || view.getComputedStyle(e).visibility !== 'visible') return false
    for (let up = e; up; up = up.parentElement) if (view.getComputedStyle(up).opacity === '0') return false
    return true
  })
  return all.every(Boolean) ? 'all' : all.some(Boolean) ? 'some' : 'none'
}

/** Returns what one presses: the element with data-target, or what is in it. */
function targets(section) {
  const pressed = 'button, a, input, select, summary'
  const target = section.querySelector('[data-target]')
  return target.matches(pressed) ? [target] : [...target.querySelectorAll(pressed)]
}

/** Returns how an element is drawn. An outline without a width or a color is none. */
function drawn(e) {
  const style = view.getComputedStyle(e)
  const isClear = (color) => /^transparent$|, 0\)$|\/ 0\)$/.test(color)
  const all = new Map()
  for (const name of properties) if (!/^(outline|transition|animation|z-index|perspective-origin|transform-origin|box-shadow)/.test(name)) all.set(name, style.getPropertyValue(name))
  const hasOutline = style.outlineStyle !== 'none' && style.outlineWidth !== '0px' && !isClear(style.outlineColor)
  all.set('outline', hasOutline ? `${style.outlineStyle} ${style.outlineWidth} ${style.outlineColor} ${style.outlineOffset}` : 'none')
  const shadows = style.boxShadow.split(/,(?![^(]*\))/).filter((one) => !/, 0\)|\/ 0\)| 0px 0px 0px 0px/.test(one))
  all.set('box-shadow', shadows.join().trim())
  return all
}

// What a question can ask about each piece of a group
const looks = {
  /** Says for each piece but the first what looks different in the first. */
  styles([first, ...others]) {
    if ([...first.firstElementChild.classList].some(isUnknown)) return ['', ...others.map(() => '')]
    const all = styles(first.firstElementChild)
    return ['', ...others.map((section) => changes(all, styles(section.firstElementChild)))]
  },

  /** Names the classes with a rule of which the browser understands nothing. */
  unknown: (sections) => sections.map((section) => [...section.firstElementChild.classList].filter(isUnknown).join(' ')),

  /** Says whether the long text is cut off. */
  text: (sections) => sections.map((section) => {
    const walker = page.createTreeWalker(section, NodeFilter.SHOW_TEXT)
    while (walker.nextNode() && !walker.currentNode.data.includes(long));
    const e = walker.currentNode.parentElement
    if (!e.getClientRects().length) return 'hidden'
    for (let up = e; up !== section; up = up.parentElement) {
      const { left, width } = up.getBoundingClientRect()
      if (left > 3000 || width > 3000) return 'too long'
    }
    return e.scrollWidth > e.clientWidth + 1 && view.getComputedStyle(e).textOverflow === 'ellipsis' ? 'cut off' : 'too long'
  }),

  /** Says whether one sees what can be pressed. */
  seen: (sections) => sections.map((section) => seen(targets(section))),

  /** And when the keyboard is at it, if that can get there. */
  'seen with the focus': (sections) => sections.map((section) => {
    const all = targets(section).map((e) => {
      e.focus()
      return page.activeElement === e ? seen([e]) : ''
    }).filter(Boolean)
    page.activeElement?.blur()
    return !all.length ? 'out of reach' : all.every((one) => one === 'all') ? 'all' : all.includes('all') ? 'some' : 'none'
  }),

  /** Says what changes when the keyboard gets to the element with data-target. */
  focus: (sections) => sections.map((section) => {
    const target = section.querySelector('[data-target]'), all = []
    for (let e = target; e !== section; e = e.parentElement) all.push(e)
    const before = all.map(drawn)
    target.focus()
    const text = all.map((e, i) => changes(before[i], drawn(e))).filter(Boolean).join('; ')
    const isVisible = target.matches(':focus-visible')
    page.activeElement?.blur()
    return isVisible ? text : 'the keyboard is not there'
  }),
}

/** Puts the pieces of some groups into the page and looks at them. */
function lookAt(some) {
  page.body.innerHTML = some.flat().map((html) => `<section style="display: flow-root; position: relative">${html.replace('{{ .Name }}', long)}</section>`).join('')
  const sections = [...page.body.children]
  return some.map((group) => looks[look](sections.splice(0, group.length)))
}

/**
 * Names the first thing that looks different in a shadow root. That is in a page of its own,
 * because the rules for `@property` of a page count in all shadow roots of it.
 */
function lookInShadowRoot() {
  const other = newPage().contentDocument
  other.body.style.margin = 0 // nobody takes that away in there
  const root = other.body.appendChild(other.createElement('div')).attachShadow({ mode: 'open' })
  root.innerHTML = '<style></style><div></div>'
  root.firstChild.textContent = css
  const places = [page.body.appendChild(page.createElement('div')), root.lastChild]
  const difference = (e, there) => {
    for (const pseudo of ['', '::before', '::after']) {
      const [style, style2] = [e, there].map((one) => view.getComputedStyle(one, pseudo || null))
      const name = properties.find((name) => style.getPropertyValue(name) !== style2.getPropertyValue(name))
      if (name) return `<${e.localName}>${pseudo}: ${name} is ${style.getPropertyValue(name)}, and ${style2.getPropertyValue(name)} there`
    }
    for (let i = 0; i < e.children.length; i++) {
      const text = difference(e.children[i], there.children[i])
      if (text) return text
    }
    return ''
  }
  return groups.map((group) => {
    for (const place of places) place.innerHTML = group.join('')
    return group.map((_, i) => difference(...places.map((place) => place.children[i])))
  })
}

/** Names all that the other stylesheet changes about the first element of each piece. */
function lookWithOther() {
  const there = newPage()
  const places = [[page, view], [there.contentDocument, there.contentWindow]].map(([page, view]) => {
    const sheet = page.head.appendChild(page.createElement('style'))
    sheet.textContent = view === there.contentWindow ? other : css
    return page.body.appendChild(page.createElement('div'))
  })
  page.adoptedStyleSheets = []
  return groups.map((group) => group.map((html) => {
    const all = places.map((place) => {
      place.setHTMLUnsafe(html) // that can have a shadow root
      const all = new Map(), view = place.ownerDocument.defaultView
      for (const pseudo of ['', '::before', '::after', '::file-selector-button', '::placeholder']) {
        const style = view.getComputedStyle(place.firstElementChild, pseudo || null)
        for (const name of properties) all.set(pseudo + name, style.getPropertyValue(name))
      }
      return all
    })
    const names = [...all[0].keys()].filter((name) => all[0].get(name) !== all[1].get(name))
    return names.map((name) => `${name}: ${all[0].get(name)} -> ${all[1].get(name)}`).join('; ')
  }))
}

/** Says of a whole page whether the element with data-target ever sticks when somebody scrolls. */
function lookAtSticky(html) {
  const { documentElement, body } = new DOMParser().parseFromString(html, 'text/html')
  page.documentElement.className = documentElement.className
  page.body.className = body.className
  page.body.innerHTML = body.innerHTML
  const e = page.querySelector('[data-target]')
  if (!e.getClientRects().length) return 'hidden'
  if (view.getComputedStyle(e).position !== 'sticky') return 'not sticky'
  // It sticks if it gets closer to what is next to it, or further from that
  const next = e.nextElementSibling ?? e.previousElementSibling
  const distance = () => next.getBoundingClientRect().top - e.getBoundingClientRect().top
  let answer = 'nothing scrolls'
  for (let up = e.parentElement; up; up = up.parentElement) {
    const isPage = up === page.scrollingElement, most = up.scrollHeight - up.clientHeight
    const { overflowY } = view.getComputedStyle(up)
    if (most < 100 || !isPage && !/auto|scroll/.test(overflowY)) continue // the long text is longer than that
    if (isPage && [up, page.body].some((one) => view.getComputedStyle(one).overflowY === 'hidden')) continue
    const all = new Set()
    for (let i = 0; i <= 8; i++) {
      up.scrollTop = most * i / 8
      all.add(Math.round(distance()))
    }
    if (answer !== 'sticks') answer = all.size > 1 ? 'sticks' : 'never sticks'
    up.scrollTop = most / 2
  }
  view.scrollTo(0, 0)
  return answer
}

/** Says of a whole page where the colors that go by the theme are not those that classes such as dark:text-black give. */
function lookAtThemes(html) {
  const { documentElement, body } = new DOMParser().parseFromString(html, 'text/html')
  for (const { name } of [...page.documentElement.attributes]) page.documentElement.removeAttribute(name)
  for (const { name, value } of documentElement.attributes) page.documentElement.setAttribute(name, value)
  page.body.innerHTML = body.innerHTML
  const elements = [...page.body.querySelectorAll('*')]
  for (const [i, e] of elements.entries()) {
    const style = view.getComputedStyle(e), color = style.color
    const all = { background: style.backgroundColor, outline: style.outlineColor, shadow: style.textShadow, 'shadow of ::before': view.getComputedStyle(e, '::before').textShadow }
    for (const [name, value] of Object.entries(all)) if (!value.includes(color)) return `the ${i + 1}. element has the color ${color}, and its ${name} is ${value}`
  }
  return ''
}

/** Says whether two values are the same but for what a browser rounds, 1/64 of a pixel. */
function isAlmost(name, a, b) {
  if (a === b) return true
  const number = /-?\d+(\.\d+)?(e-?\d+)?/g, [n, m] = [a, b].map((value) => value.match(number) ?? [])
  // The size of a page has the sum of what is in it
  const most = /size$|^(width|height|top|left|bottom|right)$|^inset|origin$/.test(name) ? 1e-3 : 1e-4
  return a.replace(number, 0) === b.replace(number, 0) && n.every((value, i) => Math.abs(value - m[i]) < 0.04 + Math.abs(value) * most)
}

/**
 * Says of whole pages where they look different with another stylesheet, which is the first of a
 * group. That can have `--is-in` for all that is in a part of the page, and then [data-first]
 * stands for the page. This compares the base styles for a part of the page only with those that
 * the browser itself keeps there. For 'texts', a value can be rounded in another way.
 */
function lookAtParts([other, ...pages]) {
  const frame = newPage(), { document: page2 } = frame.contentWindow
  page2.head.append(Object.assign(page2.createElement('style'), { textContent: other }))
  const styleOf = (e, pseudo) => e.ownerDocument.defaultView.getComputedStyle(e, pseudo)
  const isIn = (e) => !!e && styleOf(e).getPropertyValue('--is-in') !== ''
  const isSame = look === 'texts' ? isAlmost : (name, a, b) => a === b
  // What goes by the size of others comes last, because the cause is somewhere else then
  const bySize = (name) => /size$|^(width|height|top|left|bottom|right)$|^inset|origin$/.test(name)
  const some = [...properties.filter((name) => !bySize(name)), ...properties.filter(bySize)]
  return ['', ...pages.map((html) => {
    const { body } = new DOMParser().parseFromString(html, 'application/xhtml+xml') // which moves nothing
    const [all, all2] = [page, page2].map((one) => {
      one.body.replaceChildren(...[...body.childNodes].map((node) => one.importNode(node, true)))
      return [one.documentElement, one.body, ...one.body.querySelectorAll('*')]
    })
    for (const e of all2) e.toggleAttribute('data-first', isIn(e) && !isIn(e.parentElement))
    let answer = '', at = some.length
    const compare = (i, pseudo, names) => {
      const [style, style2] = [all[i], all2[i]].map((one) => styleOf(one, pseudo || null))
      const n = names.findIndex((name) => !isSame(name, style.getPropertyValue(name), style2.getPropertyValue(name))), name = names[n]
      if (n >= 0 && n < at) [at, answer] = [n, `the ${i}. element, <${all[i].localName} class="${all[i].className}">${pseudo}: ${name} is ${style.getPropertyValue(name)}, and ${style2.getPropertyValue(name)} there`]
    }
    for (const [i, e] of all.entries()) {
      compare(i, '', some)
      for (const pseudo of ['::before', '::after', '::backdrop']) compare(i, pseudo, ['content', 'box-sizing', 'margin-top', 'padding-top', 'border-top-style'])
      if (getComputedStyle(e).display === 'list-item') compare(i, '::marker', ['content', 'color', 'font-weight', 'font-size'])
      if (e.placeholder) compare(i, '::placeholder', some)
      if (e.type === 'file') compare(i, '::file-selector-button', some)
    }
    return answer
  })]
}

/** Says what a color looks like on black, and how much one can see through it: 63,60,187,255. */
function lookAtColor(color) {
  const context = Object.assign(document.createElement('canvas'), { width: 1, height: 1 }).getContext('2d', { willReadFrequently: true })
  document.body.style.color = ''
  document.body.style.color = color
  if (!document.body.style.color) return ''
  context.fillStyle = getComputedStyle(document.body).color
  context.fillRect(0, 0, 1, 1)
  const [r, g, b, alpha] = context.getImageData(0, 0, 1, 1).data
  return [r, g, b].map((v) => Math.round(v * alpha / 255)) + ',' + alpha
}

/**
 * Names the lists and date fields of a whole page in which nobody can see what the browser draws.
 * A number in brackets is that of an element in which nobody can read a text. A page says itself
 * which stylesheet it has, and what comes behind that.
 */
function lookAtScheme(html) {
  const { documentElement, body } = new DOMParser().parseFromString(html, 'text/html')
  for (const [to, from] of [[page.documentElement, documentElement], [page.body, body]]) {
    for (const { name } of [...to.attributes]) to.removeAttribute(name)
    for (const { name, value } of from.attributes) to.setAttribute(name, value)
  }
  const { sheet, more = '', near } = documentElement.dataset // the limits are 2 for a text and 3 for an icon, or nearly so
  sheets[sheet] = typeof sheets[sheet] === 'string' ? sheetOf(sheets[sheet]) : sheets[sheet]
  page.adoptedStyleSheets = [sheets[sheet], sheetOf(more)]
  page.body.innerHTML = body.innerHTML
  const isDark = (e) => {
    const { colorScheme } = view.getComputedStyle(e)
    return /dark/.test(colorScheme) && (!/light/.test(colorScheme) || view.matchMedia('(prefers-color-scheme: dark)').matches)
  }
  const context = document.createElement('canvas').getContext('2d', { willReadFrequently: true })
  const mixed = (colors) => { // the last one is on top
    for (const color of colors) {
      context.fillStyle = color
      context.fillRect(0, 0, 1, 1)
    }
    return [...context.getImageData(0, 0, 1, 1).data]
  }
  const light = (color) => {
    const [r, g, b] = color.map((v) => v / 255 <= 0.04045 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4)
    return 0.2126 * r + 0.7152 * g + 0.0722 * b
  }
  const contrast = (backs, color) => {
    const [a, b] = [light(mixed(backs)), light(mixed([...backs, color]))]
    return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
  }
  const back = (e) => view.getComputedStyle(e).backgroundColor
  // What is behind a list, and behind a page. These are measured in windows of Chrome and Edge,
  // where a list is on white in any case before version 158
  const base = (e) => isDark(e) ? 'rgb(18, 18, 18)' : 'white'
  return [...page.querySelectorAll('[data-n]')].map((e) => {
    const around = [base(page.documentElement)], unseen = []
    for (let up = e; up; up = up.parentElement) around.splice(1, 0, back(up))
    if (contrast(around, view.getComputedStyle(e).color) < 2 * near) unseen.push(`[${e.dataset.n}]`)
    if (e.disabled || e.readOnly) return unseen // it has no icon, and no list opens
    if (e.localName === 'select') {
      const inGroup = (option) => option.parentElement === e ? [] : [back(option.parentElement)]
      if ([...e.options].some((option) => ['white', base(e)].some((under) =>
        contrast([under, back(e), ...inGroup(option), back(option)], view.getComputedStyle(option).color) < 2 * near))) unseen.push(e.dataset.n)
    }
    if (/date|time|month|week/.test(e.type) && contrast(around, isDark(e) ? 'white' : 'black') < 3 * near) unseen.push(e.dataset.n)
    return unseen
  }).flat().join(' ')
}

/** The same as lookAt for lists of classes, with the rules for them in the order of the list. */
function lookAtLists() {
  const own = sheetOf('')
  page.adoptedStyleSheets = [sheetOf(others.join('\n')), own]
  const sample = (list) => {
    own.replaceSync(list.split(' ').flatMap((name) => rules.get('.' + CSS.escape(name)) ?? []).join('\n'))
    page.body.innerHTML = `<section style="width: 600px; height: 400px; position: relative">
      <div class="${list}">text <span>one</span><b>two</b><i>three</i></div>
      <input placeholder="p" class="${list}"><ul class="${list}"><li>a</li><li>b</li></ul></section>`
    return styles(page.body.firstElementChild)
  }
  return groups.map(([all, ...others]) => {
    if (all.split(' ').some(isUnknown)) return ['', ...others.map(() => '')]
    const first = sample(all)
    return ['', ...others.map((list) => changes(first, sample(list)))]
  })
}

/**
 * Returns the rules of a stylesheet for each class, with the at-rules around them, and all
 * others. unknown has the classes with a rule of which the browser understands nothing.
 */
function rulesOf(sheet) {
  const rules = new Map(), others = [], unknown = new Set()
  const walk = (list, before, after) => {
    for (const rule of list) {
      const text = before + rule.cssText + after
      const [name] = /^\.(?:\\[\da-f]{1,6}\s?|\\.|[\w-]|[^\x00-\x7f])+/i.exec(rule.selectorText ?? '') ?? []
      if (name) {
        rules.set(name, [...rules.get(name) ?? [], text])
        if (!rule.style.length && !rule.cssRules.length) unknown.add(name)
      } else if (rule instanceof view.CSSGroupingRule && !rule.selectorText) walk(rule.cssRules, before + rule.cssText.slice(0, rule.cssText.indexOf('{') + 1), '}' + after)
      else others.push(text)
    }
  }
  walk(sheet.cssRules, '', '')
  return { rules, others, unknown }
}

const { rules, others, unknown } = rulesOf(sheetOf(css))
// What such a class takes away from others, it does not in this browser
const isUnknown = (name) => unknown.has('.' + CSS.escape(name))

/**
 * Says for each piece of a group but the first whether it is drawn in another way than that.
 * What is a little further down in an image can look a little different, so the pieces of a
 * group are in the same place of one image each.
 */
async function lookAtPixels() {
  const answers = []
  for (let i = 0; i < groups.length; i += 50) {
    const some = groups.slice(i, i + 50), first = await pixels(some.map((group) => group[0]))
    answers.push(...some.map(() => ['']))
    for (let k = 1; k < some[0].length; k++) {
      const others = await pixels(some.map((group) => group[k]))
      others.forEach((all, n) => answers[i + n].push(all.every((value, at) => value === first[n][at]) ? '' : 'it is drawn in another way'))
    }
  }
  return answers
}

/** Returns the pixels of pieces of HTML, which are below each other in an image. */
async function pixels(pieces) {
  const width = 300, height = 80
  const { body } = document.implementation.createHTMLDocument('')
  body.append(Object.assign(document.createElement('style'), { textContent: css }))
  pieces.forEach((innerHTML, i) => {
    const piece = Object.assign(document.createElement('div'), { innerHTML })
    piece.style.cssText = `position: absolute; left: 20px; top: ${i * height + 20}px; width: 200px; height: 0`
    body.append(piece)
  })
  const image = new Image()
  image.src = 'data:image/svg+xml,' + encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${pieces.length * height}">
    <foreignObject width="100%" height="100%">${new XMLSerializer().serializeToString(body)}</foreignObject></svg>`)
  await image.decode()
  const canvas = Object.assign(document.createElement('canvas'), { width, height: pieces.length * height })
  const context = canvas.getContext('2d', { willReadFrequently: true })
  context.drawImage(image, 0, 0)
  return pieces.map((_, i) => new Uint32Array(context.getImageData(0, i * height, width, height).data.buffer))
}

/**
 * Says which declarations of a class the browser throws away, once variables have their values.
 * A group has the class and its declarations as they are in the stylesheet, because what a
 * browser can't read is not in its own rules any more.
 */
function lookAtDeclarations() {
  const isTaken = (property, value) => view.CSS.supports(property, value) && (!/^(transition-property|will-change)$/.test(property) ||
    value.split(',').every((name) => /^(all|none|auto|contents|scroll-position)$/.test(name.trim()) || view.CSS.supports(name.trim(), 'inherit')))
  return groups.map(([name, ...declarations]) => {
    const e = page.createElement('p')
    e.className = name
    e.innerHTML = '<i></i><i></i>' // for divide-x and the like
    page.body.replaceChildren(e)
    const styles = [e, ...e.children].map((one) => view.getComputedStyle(one))
    return ['', ...declarations.map((declaration) => {
      const [, property, value] = /^(.*?):(.*)$/s.exec(declaration), whole = withValues(value, styles)
      return property[0] === '-' || isTaken(property, whole) ? '' : `${property}: ${whole}`
    })]
  })
}

/** Says which of the values each property takes. The first of an answer is the property. */
function lookAtProperties() {
  const names = Object.keys(Object.getOwnPropertyDescriptors(page.body.style)).concat(Object.keys(page.body.style))
  const all = new Set([...names, ...properties].map((name) => name.replace(/[A-Z]/g, (letter) => '-' + letter.toLowerCase())))
  return [...all].filter((name) => view.CSS.supports(name, 'inherit')).map((name) => [name, ...groups[0].filter((value) => view.CSS.supports(name, value))])
}

/** Puts the values of variables in. */
function withValues(value, styles) {
  for (let start; (start = value.lastIndexOf('var(')) >= 0;) {
    let end = start + 3, depth = 0
    do depth += { '(': 1, ')': -1 }[value[end++]] ?? 0
    while (depth)
    const [name, ...fallback] = value.slice(start + 4, end - 1).split(',')
    const [found = fallback.join()] = styles.map((style) => style.getPropertyValue(name.trim())).filter(Boolean)
    value = value.slice(0, start) + found + value.slice(end)
  }
  return value
}

function answer() {
  if (look === 'declarations') return lookAtDeclarations()
  if (look === 'properties') return lookAtProperties()
  if (look === 'lists') return lookAtLists()
  if (look === 'pixels') return lookAtPixels()
  if (look === 'shadow root') return lookInShadowRoot()
  if (look === 'other stylesheet') return lookWithOther()
  if (look === 'sticky') return groups.map((group) => group.map(lookAtSticky))
  if (look === 'themes') return groups.map((group) => group.map(lookAtThemes))
  if (look === 'colors') return groups.map((group) => group.map(lookAtColor))
  if (look === 'parts' || look === 'texts') return groups.map(lookAtParts)
  if (look === 'scheme') return groups.map((group) => group.map(lookAtScheme))
  const answers = []
  for (let i = 0; i < groups.length; i += 50) answers.push(...lookAt(groups.slice(i, i + 50)))
  return answers
}

// Only in a window with the focus can the keyboard be at something, and it gets that a moment
// after it opens. As long as the page in the frame is not closed, the browser waits for it
// before it prints this one.
let tries = 0
async function start() {
  if (!document.hasFocus() && tries++ < 1000) return setTimeout(start, 10)
  let result
  try {
    result = { answers: await answer() }
  } catch (error) {
    result = { error: error.stack }
  }
  document.documentElement.innerHTML = '<pre></pre>'
  document.querySelector('pre').textContent = JSON.stringify(result)
}
start()
