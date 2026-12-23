module.exports = {
  content: ['./index.html'],
  theme: {
    screens: {
      sm: { min: '640px', max: '767px' },
      md: [{ min: '668px', max: '767px' }, { min: '868px' }],
      lg: { max: '1023px' },
      portrait2: { raw: '(orientation: portrait)' },
      xl: '1280px',
      em: { min: '80em' },
    },
  },
}
