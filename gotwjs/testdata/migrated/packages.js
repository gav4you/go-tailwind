// Plugins from npm (testdata/node_modules has two), options that are functions,
// and Tailwind's own helpers.
const plugin = require('tailwindcss/plugin')
const toColorValue = require('tailwindcss/lib/util/toColorValue').default
const svgToDataUri = require('mini-svg-data-uri')

const base = { content: [], theme: { extend: { colors: { deep: { sea: { DEFAULT: '#013', 50: '#cde' } } }, spacing: { 128: '32rem' } } } }

module.exports = {
  presets: [base],
  content: ['./index.html'],
  prefix: 'x-',
  theme: {
    extend: {
      keyframes: (utils) => ({
        slide: { from: { transform: `translateX(${utils.theme('spacing.128')})` }, to: { transform: 'none' } },
      }),
      animation: { slide: 'slide 1s ease-in' },
      animationDelay: { long: '36ms' },
      containers: { card: '23.5rem' },
      backgroundImage: { dot: `url("${svgToDataUri('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><circle cx="2" cy="2" r="1" fill="#013"/></svg>')}")` },
      typography: ({ theme }) => ({
        DEFAULT: { css: { maxWidth: '70ch', a: { color: theme('colors.deep.sea.DEFAULT'), '&:hover': { color: toColorValue(({ opacityValue }) => `rgb(0 0 0 / ${opacityValue ?? 1})`) } } } },
      }),
    },
  },
  plugins: [
    // tailwindcss-animate 1.0.7 (MIT)
    plugin(
      ({ addUtilities, matchUtilities, theme }) => {
        addUtilities({
          '@keyframes enter': theme('keyframes.enter'),
          '@keyframes exit': theme('keyframes.exit'),
          '.animate-in': {
            animationName: 'enter',
            animationDuration: '150ms',
            '--tw-enter-opacity': 'initial',
            '--tw-enter-scale': 'initial',
            '--tw-enter-rotate': 'initial',
            '--tw-enter-translate-x': 'initial',
            '--tw-enter-translate-y': 'initial',
          },
          '.animate-out': {
            animationName: 'exit',
            animationDuration: '150ms',
            '--tw-exit-opacity': 'initial',
            '--tw-exit-scale': 'initial',
            '--tw-exit-rotate': 'initial',
            '--tw-exit-translate-x': 'initial',
            '--tw-exit-translate-y': 'initial',
          },
        })
        matchUtilities(
          {
            'fade-in': (value) => ({ '--tw-enter-opacity': value }),
            'fade-out': (value) => ({ '--tw-exit-opacity': value }),
          },
          { values: theme('animationOpacity') },
        )
        matchUtilities(
          {
            'zoom-in': (value) => ({ '--tw-enter-scale': value }),
            'zoom-out': (value) => ({ '--tw-exit-scale': value }),
          },
          { values: theme('animationScale') },
        )
        matchUtilities(
          {
            'spin-in': (value) => ({ '--tw-enter-rotate': value }),
            'spin-out': (value) => ({ '--tw-exit-rotate': value }),
          },
          { values: theme('animationRotate') },
        )
        matchUtilities(
          {
            'slide-in-from-top': (value) => ({
              '--tw-enter-translate-y': `-${value}`,
            }),
            'slide-in-from-bottom': (value) => ({
              '--tw-enter-translate-y': value,
            }),
            'slide-in-from-left': (value) => ({
              '--tw-enter-translate-x': `-${value}`,
            }),
            'slide-in-from-right': (value) => ({
              '--tw-enter-translate-x': value,
            }),
            'slide-out-to-top': (value) => ({
              '--tw-exit-translate-y': `-${value}`,
            }),
            'slide-out-to-bottom': (value) => ({
              '--tw-exit-translate-y': value,
            }),
            'slide-out-to-left': (value) => ({
              '--tw-exit-translate-x': `-${value}`,
            }),
            'slide-out-to-right': (value) => ({ '--tw-exit-translate-x': value }),
          },
          { values: theme('animationTranslate') },
        )
        matchUtilities(
          { duration: (value) => ({ animationDuration: value }) },
          {
            values: {
              0: '0s',
              75: '75ms',
              100: '100ms',
              150: '150ms',
              200: '200ms',
              300: '300ms',
              500: '500ms',
              700: '700ms',
              1000: '1000ms',
            },
          },
        )
        matchUtilities(
          { delay: (value) => ({ animationDelay: value }) },
          { values: theme('animationDelay') },
        )
        matchUtilities(
          { ease: (value) => ({ animationTimingFunction: value }) },
          {
            values: {
              linear: 'linear',
              in: 'cubic-bezier(0.4, 0, 1, 1)',
              out: 'cubic-bezier(0, 0, 0.2, 1)',
              'in-out': 'cubic-bezier(0.4, 0, 0.2, 1)',
            },
          },
        )
        addUtilities({
          '.running': { animationPlayState: 'running' },
          '.paused': { animationPlayState: 'paused' },
        })
        matchUtilities(
          { 'fill-mode': (value) => ({ animationFillMode: value }) },
          { values: theme('animationFillMode') },
        )
        matchUtilities(
          { direction: (value) => ({ animationDirection: value }) },
          { values: theme('animationDirection') },
        )
        matchUtilities(
          { repeat: (value) => ({ animationIterationCount: value }) },
          { values: theme('animationRepeat') },
        )
      },
      {
        theme: {
          extend: {
            animationDelay: ({ theme }) => ({
              ...theme("transitionDelay"),
            }),
            animationDuration: ({ theme }) => ({
              0: "0ms",
              ...theme("transitionDuration"),
            }),
            animationTimingFunction: ({ theme }) => ({
              ...theme("transitionTimingFunction"),
            }),
            animationFillMode: {
              none: 'none',
              forwards: 'forwards',
              backwards: 'backwards',
              both: 'both',
            },
            animationDirection: {
              normal: 'normal',
              reverse: 'reverse',
              alternate: 'alternate',
              'alternate-reverse': 'alternate-reverse',
            },
            animationOpacity: ({ theme }) => ({
              DEFAULT: 0,
              ...theme("opacity"),
            }),
            animationTranslate: ({ theme }) => ({
              DEFAULT: "100%",
              ...theme("translate"),
            }),
            animationScale: ({ theme }) => ({
              DEFAULT: 0,
              ...theme("scale"),
            }),
            animationRotate: ({ theme }) => ({
              DEFAULT: "30deg",
              ...theme("rotate"),
            }),
            animationRepeat: { 0: '0', 1: '1', infinite: 'infinite' },
            keyframes: {
              enter: {
                from: {
                  opacity: 'var(--tw-enter-opacity, 1)',
                  transform: 'translate3d(var(--tw-enter-translate-x, 0), var(--tw-enter-translate-y, 0), 0) scale3d(var(--tw-enter-scale, 1), var(--tw-enter-scale, 1), var(--tw-enter-scale, 1)) rotate(var(--tw-enter-rotate, 0))',
                },
              },
              exit: {
                to: {
                  opacity: 'var(--tw-exit-opacity, 1)',
                  transform: 'translate3d(var(--tw-exit-translate-x, 0), var(--tw-exit-translate-y, 0), 0) scale3d(var(--tw-exit-scale, 1), var(--tw-exit-scale, 1), var(--tw-exit-scale, 1)) rotate(var(--tw-exit-rotate, 0))',
                },
              },
            },
          },
        },
      },
    ),
    // @tailwindcss/container-queries 0.1.1 (MIT)
    plugin(
      ({ matchUtilities, matchVariant, theme }) => {
        matchUtilities(
          {
            '@container': (value, { modifier }) => ({
              'container-type': value,
              'container-name': modifier,
            }),
          },
          {
            values: { DEFAULT: 'inline-size', normal: 'normal' },
            modifiers: 'any',
          },
        )
        matchVariant(
          '@',
          (value, { modifier }) => parseFloat(value) >= 0 && String(parseFloat(value)) !== value
            ? `@container ${modifier ?? ''} (min-width: ${value})`
            : [],
          {
            values: theme('containers'),
            sort: (a, z) => parseFloat(a.value) - parseFloat(z.value) || (z.modifier ? 1 : 0) - (a.modifier ? 1 : 0),
          },
        )
      },
      {
        theme: {
          containers: {
            xs: '20rem',
            sm: '24rem',
            md: '28rem',
            lg: '32rem',
            xl: '36rem',
            '2xl': '42rem',
            '3xl': '48rem',
            '4xl': '56rem',
            '5xl': '64rem',
            '6xl': '72rem',
            '7xl': '80rem',
          },
        },
      },
    ),
    require('@tailwindcss/forms')({ strategy: 'class' }),
    require('@tailwindcss/typography')({ className: 'article' }),
    ({ addBase }) => {
      addBase({
        ':root': { '--deep-sea-50': '204 221 238', '--deep-sea': '0 17 51' },
      })
    },
  ],
}
