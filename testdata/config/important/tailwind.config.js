module.exports = {
  important: true,
  content: ['./index.html'],
  plugins: [
    ({ addUtilities, addComponents }) => {
      addUtilities({ '.a': { color: 'red' } })
      addUtilities({ '.b': { color: 'red' } }, { respectImportant: false })
      addComponents({ '.c': { color: 'red' } })
      addComponents({ '.d': { color: 'red' } }, { respectImportant: true })
    },
  ],
}
