module.exports = {
  content: ['./index.html'],
  corePlugins: false,
  plugins: [({ addUtilities }) => addUtilities({ '.only': { top: 0 } })],
}
