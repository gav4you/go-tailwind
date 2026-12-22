module.exports = {
  presets: [require('./presets/base'), require('./presets/fn.js')],
  content: { files: ['./*.html'] },
  darkMode: ['selector', '.night'],
  theme: {
    extend: {
      colors: { app: '#00f', shared: { 500: '#0b0' } },
      fontSize: { md: ['1.05rem', { lineHeight: '1.6' }] },
      height: ({ theme }) => ({ app: theme('colors.app') === '#00f' ? '11px' : '12px' }),
    },
  },
  plugins: [({ addUtilities }) => addUtilities({ '.order-check': { content: '"app"' } })],
}
