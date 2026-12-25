const plugin = require('tailwindcss/plugin')

// What a plugin gets when it asks for a list or an object, and for its own default value when nothing is there.
module.exports = {
  content: ['./index.html'],
  corePlugins: [],
  none: [],
  theme: {
    empty: [],
    inside: { empty: [] },
    from: ({ theme }) => theme('inside'),
    list: ['a', 'b'],
    object: {},
  },
  plugins: [
    plugin(({ addUtilities, config, theme, variants }) => {
      const show = (name, ...values) => addUtilities({ [`.${name}`]: { content: JSON.stringify(values.map((v) => (v === undefined ? 'undefined' : v))) } })
      const called = (l) => [
        l.length, l.includes('a'), l.includes(undefined), l.indexOf('b'), l.map((x) => x + x), l.filter(Boolean), l.concat(1, l), l.slice(1), l.find((x) => x > 'a'), l.some(Boolean),
        l.every(Boolean), l.reduce((sum, x) => sum + x, ''), l.join('-'), `${l}`, [...l.entries()], Object.keys(l), Array.isArray(l), l.flat(), l.at(-1), [].concat(l, l), Array.from(l),
        [].slice.call(l, 1), Math.max.apply(null, l) < 0, Object.prototype.toString.call(l), l.constructor === Array, 0 in l, { ...l },
      ]
      show('lists-config', ...called(config('none')))
      show('lists-default', ...called(config('variants.x', [])))
      show('lists-empty', ...called(theme('empty')))
      show('lists-inside', ...called(theme('from.empty', ['a'])))
      show('lists-two', ...called(theme('list')))
      show('lists-variants', ...called(variants('x', ['a'])))

      const empty = theme('empty'), two = theme('list'), found = new Map([[empty, 'empty'], [two, 'two']])
      show('same-one', empty === empty, empty === theme('empty'), [1, empty].indexOf(empty), [empty].includes(theme('empty')), Object.is(empty, empty), found.get(empty), found.get(theme('list')))
      show('same-other', empty === config('none'), empty === two, empty === [], [[]].includes(empty), variants('x') === variants('x'), found.get(config('none')))
      switch (empty) {
        case config('none'): show('chosen', 'none'); break
        case theme('empty'): show('chosen', 'empty'); break
      }

      const object = {}, list = [], nested = { a: { b: 1 } }, make = () => 1
      show('own-theme', theme('no', object) === object, theme('no', list) === list, theme('no', nested) === nested, theme('object', object) === object, theme('no', make))
      show('own-config', config('no', object) === object, config('no', list) === list, config('no.a', nested).a === nested.a, config('none', list) === list, config('no', make) === make)
      theme('no', object).x = 1
      config('no', list).push(2, 3)
      theme('no', nested).a.b += 1
      show('own-changed', object, list, list.length, nested)
      show('own-text', theme('fontSize.no', ['1px', { lineHeight: 2 }]), theme('fontSize.no', []), theme('fontFamily.no', ['a', 'b']), theme('boxShadow.no', ['a', 'b']), theme('spacing.no', ['a', 'b']))
      show('simple', theme('no', 5), theme('no', ''), theme('no', null), theme('no'), config('no', false), config('no'))
    }),
  ],
}
