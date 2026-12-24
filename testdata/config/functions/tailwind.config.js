const defaultTheme = require('tailwindcss/defaultTheme')
const colors = require('tailwindcss/colors')

delete colors['lightBlue']
delete colors.warmGray

function withOpacity(variableName) {
  return ({ opacityVariable, opacityValue }) => {
    if (opacityValue !== undefined) {
      return `rgba(var(${variableName}), ${opacityValue})`
    }
    if (opacityVariable !== undefined) {
      return `rgba(var(${variableName}), var(${opacityVariable}, 1))`
    }
    return `rgb(var(${variableName}))`
  }
}

const rem = (px) => `${px / 16}rem`

module.exports = {
  content: ['./index.html'],
  theme: {
    colors: ({ colors }) => ({
      inherit: colors.inherit,
      white: colors.white,
      gray: colors.neutral,
      blue: { ...colors.blue, 550: '#2f6fed' },
      fn: withOpacity('--fn'),
      plain: () => 'rebeccapurple',
    }),
    spacing: {
      px: '1px',
      0: '0px',
      1: rem(4),
      2: rem(8),
      3: rem(12.5),
      ...defaultTheme.colors,
    },
    screens: { ...defaultTheme.screens, xs: '420px' },
    extend: {
      colors: (theme) => ({ edge: theme('spacing.1') === '0.25rem' ? '#abcdef' : 'red' }),
      width: ({ theme }) => ({ half: '50vw', ...theme('spacing'), wide: `calc(${theme('spacing.2')} * 3)` }),
      height: (theme, { negative }) => ({ ...negative(theme('spacing')), screen: '99vh' }),
      maxWidth: ({ theme, breakpoints }) => breakpoints(theme('screens')),
      margin: { auto: '7px' },
      boxShadow: ({ theme }) => ({
        tinted: `0 1px 2px ${theme('colors.blue.500 / 40%')}`,
        dotted: `0 1px 2px ${theme('colors.blue[500] / 0.5')}, 0 0 1px ${theme('colors.missing', '#000')}`,
      }),
      borderColor: ({ theme }) => ({ DEFAULT: theme('colors.gray.300', 'currentColor'), strong: theme('colors.gray.900') }),
      ringColor: { DEFAULT: '#123456' },
      typography: (theme) => ({ DEFAULT: { css: { color: theme('colors.gray.800') } } }),
      strokeWidth: () => ({ 3: '3px' }),
      gap: ({ theme: t }) => ({ '1/2': t('width.half') }),
      fill: undefined,
    },
  },
}
