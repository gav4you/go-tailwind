const plugin = require('tailwindcss/plugin')

module.exports = plugin(function rotateX({ addUtilities, matchUtilities, theme }) {
  addUtilities({
    '.rotate-y-180': { transform: 'rotateY(180deg)' },
    '.preserve-3d': { transformStyle: 'preserve-3d' },
  })
  matchUtilities({ perspective: (value) => ({ perspective: value }) }, { values: theme('perspective') })
}, {
  theme: { perspective: { near: '100px', far: '900px' }, extend: { perspective: { mid: '500px' } } },
})
