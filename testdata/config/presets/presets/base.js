module.exports = {
  prefix: '',
  presets: [{
    theme: { colors: { deep: '#111', shared: { 100: '#a00', 500: '#a05' } }, extend: { spacing: { deepest: '99px' } } },
  }],
  theme: {
    extend: {
      colors: { base: 'rebeccapurple', shared: { 100: '#c00', 900: '#900' } },
      height: { base: '10px' },
      fontSize: { md: ['1rem', '1.5'] },
    },
  },
  plugins: [({ addUtilities }) => addUtilities({ '.order-check': { content: '"base"' } })],
}
