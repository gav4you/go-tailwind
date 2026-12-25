// Functions in the theme that a plugin calls itself, with other arguments than Tailwind's.
module.exports = {
  content: ['./index.html'],
  corePlugins: { preflight: false },
  theme: {
    glow: {
      soft: (blur) => `0 0 ${blur}px currentColor`,
      hard: (blur, times = 3) => `0 0 ${blur * times}px currentColor`,
    },
    extend: {
      colors: { brand: ({ opacityValue = 1 }) => `rgb(1 2 3 / ${opacityValue})` },
    },
  },
  plugins: [
    ({ addUtilities, matchUtilities, theme }) => {
      matchUtilities({ glow: (value) => ({ boxShadow: value(2), filter: `drop-shadow(${value(2, 5)})` }) }, { values: theme('glow') })
      addUtilities({
        '.panel': {
          color: theme('colors').brand({ opacityValue: 0.3 }),
          borderColor: theme('colors.brand'),
          '--null': theme('glow').soft(null),
          '--none': theme('glow').soft(),
        },
      })
    },
  ],
}
