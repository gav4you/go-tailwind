// Functions in the theme that a plugin calls itself, with other arguments than Tailwind's.
module.exports = {
  content: ['./index.html'],
  corePlugins: { preflight: false },
  theme: {
    glow: {
      soft: (blur) => `0 0 ${blur}px currentColor`,
      hard: (blur, times = 3) => `0 0 ${blur * times}px currentColor`,
    },
    ratio: { base: 4, half() { return this.base / 2 } },
    change: { wide: (styles) => { if (styles.gap) styles.width = '100%'; return styles } },
    extend: {
      colors: { brand: ({ opacityValue = 1 }) => `rgb(1 2 3 / ${opacityValue})` },
    },
  },
  plugins: [
    ({ addUtilities, matchUtilities, theme }) => {
      matchUtilities({ glow: (value) => ({ boxShadow: value(2), filter: `drop-shadow(${value(2, 5)})` }) }, { values: theme('glow') })
      matchUtilities(
        { twice: (value) => ({ width: value(2), content: value({ opacityValue: 3 }) }) },
        { values: { number: (n) => (typeof n === 'number' ? n * 7 : JSON.stringify(n)), list: function (...all) { return `${all.length} ${typeof this}` } } },
      )
      const styles = { gap: 0.5 }, same = theme('change').wide(styles) === styles
      addUtilities({
        '.panel': {
          ...styles,
          height: theme('ratio').half(),
          color: theme('colors').brand({ opacityValue: 0.3 }),
          borderColor: theme('colors.brand'),
          '--same': String(same),
          '--each': String([1, 2].map(theme('glow').hard)),
          '--null': theme('glow').soft(null),
          '--none': theme('glow').soft(),
        },
      })
    },
  ],
}
