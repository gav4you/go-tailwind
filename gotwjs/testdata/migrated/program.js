// A config that is a program: it reads files, loops, and works out its values
// with scripts of its own.

/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ['./pages/about.html', './pages/index.html'],
  darkMode: ['class', '[data-mode="dark"]'],
  theme: {
    screens: {
      sm: '640px',
      'h-sm': { raw: '(min-height: 480px)' },
      md: '768px',
      'h-md': { raw: '(min-height: 576px)' },
      lg: '1024px',
      'h-lg': { raw: '(min-height: 768px)' },
      xl: '1280px',
      'h-xl': { raw: '(min-height: 960px)' },
      '2xl': '1536px',
      'h-2xl': { raw: '(min-height: 1152px)' },
    },
    fontSize: {
      xs: ['0.6944444444444445rem', { lineHeight: '1.5' }],
      sm: ['0.8333333333333334rem', { lineHeight: '1.5' }],
      base: ['1rem', { lineHeight: '1.5' }],
      lg: ['1.2rem', { lineHeight: '1.5' }],
      xl: ['1.44rem', { lineHeight: '1.2' }],
      '2xl': ['1.7279999999999998rem', { lineHeight: '1.2' }],
      '3xl': ['1.875rem', { lineHeight: '2.25rem' }],
      '4xl': ['2.25rem', { lineHeight: '2.5rem' }],
      '5xl': ['3rem', { lineHeight: '1' }],
      '6xl': ['3.75rem', { lineHeight: '1' }],
      '7xl': ['4.5rem', { lineHeight: '1' }],
      '8xl': ['6rem', { lineHeight: '1' }],
      '9xl': ['8rem', { lineHeight: '1' }],
    },
    extend: {
      colors: {
        brand: {
          50: '#eef6ff',
          100: '#daebff',
          500: '#498cf7',
          900: '#4f6998',
          1000: '#4b5974',
        },
        accent: ({ opacityValue }) => opacityValue === undefined
          ? 'rgb(var(--accent))'
          : `rgb(var(--accent) / ${opacityValue})`,
        strongest: '#4b5974',
        'muted-text': '#64748b',
      },
      spacing: {
        'step-1': '0.35rem',
        'step-2': '0.7rem',
        'step-3': '1.05rem',
        'step-4': '1.4rem',
        'step-6': '2.1rem',
        gutter: 'calc(4px + 1rem)',
      },
      boxShadow: {
        stacked: '0 1px 2px rgb(0 0 0 / 0.10), 0 4px 8px rgb(0 0 0 / 0.07)',
      },
      gridTemplateColumns: {
        13: 'repeat(13, minmax(0, 1fr))',
        14: 'repeat(14, minmax(0, 1fr))',
      },
      zIndex: { 100: '100', 200: '200', 300: '300' },
      borderRadius: { card: '1.25rem' },
    },
  },
}
