module.exports = {
  prefix: 'tw-',
  content: ['./index.html'],
  darkMode: 'class',
  theme: { extend: { animation: { zoom: 'zoom 1s' }, keyframes: { zoom: { to: { scale: 2 } } } } },
  plugins: [
    function ({ addUtilities, addComponents, matchUtilities, addVariant, prefix, theme }) {
      addComponents({ '.btn': { color: 'red', '&:hover': { color: 'blue' } }, '.btn.active': { color: 'green' } })
      addUtilities({ '.skew-10deg': { transform: 'skewY(-10deg)' }, '.raw': { top: 0 } }, { respectPrefix: true })
      addUtilities({ '.unprefixed': { left: 0 } }, { respectPrefix: false })
      addUtilities({ [prefix('.twice .deep')]: { right: 0 } }, { respectPrefix: false })
      matchUtilities({ tab: (value) => ({ tabSize: value }) }, { values: { 4: '4' }, supportsNegativeValues: true })
      addVariant('parent', '.parent &')
    },
  ],
}
