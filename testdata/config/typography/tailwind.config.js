const defaultTheme = require('tailwindcss/defaultTheme')

module.exports = {
  content: ['./index.html'],
  darkMode: 'class',
  theme: {
    extend: {
      fontFamily: { sans: ['Inter', ...defaultTheme.fontFamily.sans] },
      typography: ({ theme }) => ({
        DEFAULT: {
          css: {
            maxWidth: '70ch',
            '--tw-prose-body': theme('colors.stone.700'),
            color: 'var(--tw-prose-body)',
            a: { textDecoration: 'none', '&:hover': { color: theme('colors.blue.600') }, fontWeight: 600 },
            'code::before': { content: 'none' },
            'code::after': { content: 'none' },
            'h2::before, h3::before': { content: '"#"', color: theme('colors.gray.400') },
            'blockquote::before, figure': { quotes: 'none' },
            'li::marker, dt': { color: 'red' },
            '> ul > li > *:last-child': { marginBottom: 0 },
            pre: null,
            hr: false,
          },
        },
        brand: { css: { '--tw-prose-links': theme('colors.teal[600]'), '--tw-prose-headings': theme('colors.teal.900') } },
        lists: {
          css: [
            { color: 'red', ul: { padding: 0, li: { margin: 0 } }, outline: ['1px solid', '2px solid'] },
            { ul: { padding: '1px', li: { color: 'blue' } }, outline: ['3px solid'] },
            { ul: { '> li': { gap: '2px' } } },
          ],
        },
        empty: {},
      }),
    },
  },
  plugins: [require('@tailwindcss/typography')],
}
