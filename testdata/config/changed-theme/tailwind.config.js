// Plugins that change the theme, the settings of the config, and the values that they gave to
// their utilities. With Tailwind 3 they get the objects of the theme themselves, so all that comes
// after a change has it: other plugins, Tailwind's own utilities and theme() in a stylesheet.
const spacing = { 1: '1px', 2: '2px', 3: '3px' }
const tabs = { small: '2', large: '8' }, names = { wide: 'w' }
const safelist = ['p-2', { pattern: /^gap-/ }]
const night = ['class', '.night']

module.exports = {
  content: ['./index.html'],
  corePlugins: { preflight: false },
  darkMode: night,
  safelist,
  blocklist: ['m-1'],
  theme: {
    spacing,
    gap: spacing,
    colors: { red: '#ff0000', brand: { 100: '#000100', DEFAULT: '#aabbcc' } },
    fontSize: { base: ['16px', { lineHeight: '24px' }], pair: ['10px', '12px'] },
    screens: { sm: '640px', lg: '1024px' },
    extend: {
      colors: { ink: '#111111' },
      borderRadius: { own: '5px' },
      boxShadow: { two: ['0 0 1px red', '0 0 2px blue'] },
    },
  },
  plugins: [
    function changesTheTheme({ theme, config, addUtilities }) {
      const before = theme('spacing')
      before.own = '7px'
      delete theme('spacing')[3]
      theme('colors').mine = '#112233'
      theme('colors').brand[200] = '#000200'
      delete theme('colors').red
      theme('fontSize').base[0] = '17px'
      theme('fontSize').base[1].lineHeight = '25px'
      theme('boxShadow').two.push('0 0 3px green')
      theme('screens').md = '800px'
      Object.assign(theme('borderRadius'), { more: '6px', own: '9px' })
      config('theme.opacity').third = '0.33'
      config().theme.zIndex = { top: '99' }
      addUtilities({
        '.same': { '--same': [before === spacing, theme('gap') === spacing, theme('padding') === spacing, theme('spacing') === before].join(' ') },
        '.names': { '--names': Object.keys(theme('spacing')).concat(Object.keys(spacing)).join(' ') },
      })
    },
    function seesIt({ theme, addUtilities }) {
      addUtilities({
        '.after': {
          color: theme('colors.mine'),
          background: "theme('colors.brand.200')",
          borderColor: theme('colors.red', 'none'),
          top: theme('spacing.own'),
          font: JSON.stringify(theme('fontSize.base')),
        },
      })
    },
    function changesItsValues({ theme, matchUtilities }) {
      matchUtilities({ tab: (value, { modifier }) => ({ tabSize: value, '--name': modifier }) }, { values: tabs, modifiers: names })
      tabs.late = '16'
      delete tabs.small
      names.thin = 't'
      matchUtilities({ stick: (value) => ({ top: value, bottom: value }) }, { values: theme('spacing') })
      theme('spacing').last = '70px'
    },
    function changesTheSettings({ config }) {
      safelist.push('underline')
      config('safelist').push('italic')
      night[1] = '.late'
    },
    function changesTheValuesOfAnother() {
      tabs.other = '32'
    },
  ],
}
