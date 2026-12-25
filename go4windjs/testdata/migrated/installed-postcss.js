// testdata/config/installed-postcss/tailwind.config.js:9: the plugin gives other CSS for !space-x-1, !underline, ![--a:b]
// testdata/config/installed-postcss/tailwind.config.js:25: the plugin gives other CSS for twice:space-x-1
// A project with the package postcss: a variant's container has nodes of that
// package, and the config adds others that it makes itself.

module.exports = {
  content: ['./index.html'],
  plugins: [
    ({ addVariant }) => {
      addVariant('supports-grid', '@supports (display: grid)')
    },
    ({ addUtilities, addVariant }) => {
      addVariant('twice', '.js &')
      addUtilities({
        '.box': {
          width: '1px',
          '&:hover': { height: '2px' },
          '@media print': { color: 'red' },
        },
      })
    },
  ],
}
