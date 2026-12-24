module.exports = {
  important: '#app',
  darkMode: 'class',
  content: ['./index.html'],
  plugins: [
    ({ addUtilities, addComponents, addVariant }) => {
      addUtilities({ '.a, .a b': { color: 'red' }, '.x .y': { color: 'red' }, '.u::before': { top: 0 } })
      addUtilities({ '.b': { color: 'red' } }, { respectImportant: false })
      addComponents({ '.c': { color: 'red' } })
      addVariant('within', '.within &')
    },
  ],
}
