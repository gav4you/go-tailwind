module.exports = {
  content: ['./index.html'],
  theme: {
    extend: {
      colors: { brand: { DEFAULT: '#0f766e', soft: 'rgb(var(--soft) / <alpha-value>)' }, fn: ({ opacityValue = 'none' }) => `fn(${opacityValue})` },
      spacing: { 2.75: '0.6875rem', 'a/b': '3px' },
      ratio: { wide: 1.5, list: ['1px', '2px'] },
    },
  },
}
