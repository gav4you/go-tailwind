// testdata/config/postcss-nodes/tailwind.config.js:9: the plugin gives other CSS for parsed, supports-hover:space-x-1 > :not([hidden]) ~ :not([hidden]), supports-hover:space-x-1 and 6 more
// testdata/config/postcss-nodes/tailwind.config.js:53: the plugin gives other CSS for sheet, @media print > h1
// testdata/config/postcss-nodes/tailwind.config.js:54: the plugin gives other CSS for !unused, hover:unused
// Plugins that work with PostCSS's nodes instead of objects.

module.exports = {
  content: ['./index.html'],
  plugins: [
    ({ addBase, addComponents, addUtilities, addVariant }) => {
      addVariant('supports-hover', '@media (hover: hover) { &:hover }')
      addVariant('important2', '&')
      addVariant('doubled', '&::before')
      addVariant('logged', '&:nth-child(1)')
      addUtilities({
        '.made': {
          order: '-1',
          color: 'red',
          display: 'block',
          margin: '0 auto',
          'z-index': '1 !important',
        },
      })
      addComponents([
        { '.parsed': { top: '0', '&:hover': {} } },
        {
          '@media screen and (color)': {
            '.parsed': { top: '2px' },
            '.also': { right: '0' },
          },
        },
      ])
      addBase({
        ':root': {
          '--nodes': '"rule!0 decl0 rule0 atrule!1 rule1 decl-1 rule1 decl-1"',
          '--text': '"100:6function"',
        },
      })
    },
    // Whole stylesheets, which are not split into utilities.
    ({ addBase }) => {
      addBase({
        '.sheet': { color: 'red', '&:hover': { color: 'blue' } },
        '@media print': { h1: { '--x': '1' } },
        '@font-face': { 'font-family': 'A', src: 'url(a.woff)' },
      })
    },
    ({ addComponents }) => {
      addComponents([
        { '.unused': { '@apply flex': {} } },
        { '.unused': { top: '0 !important' } },
        { '.object': { top: '1px' } },
      ])
    },
  ],
}
