const plugin = require('tailwindcss/plugin')

// Rules that belong to more than one class, and utilities of more than one rule.
module.exports = {
  content: ['./index.html'],
  plugins: [
    plugin(({ addComponents, addUtilities }) => {
      addComponents({
        '.card': {
          padding: '1rem',
          '.title': { 'font-weight': '700' },
          '@media (hover: hover)': {
            '&:hover': { 'box-shadow': '0 1px 2px #0003' },
            '.badge:hover': { opacity: '1' },
          },
        },
        '.fold[open] > :where(.fold-body), .fold-open > :where(.fold-body)': { 'padding-bottom': '1rem' },
        '.row > :where(.cell)': { padding: '.5rem' },
      })
      addUtilities({
        '.theme-dark .surface': { 'background-color': '#1a202c' },
        '.theme-dark .ink': { color: '#eee' },
      })
    }),
  ],
}
