const themes = require('daisyui/src/theming/themes')

/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ['./index.html'],
  corePlugins: { preflight: false },
  theme: {
    extend: {
      colors: { primary: '#123456', brand: 'oklch(var(--p) / <alpha-value>)' },
      borderRadius: { btn: '3px' },
    },
  },
  plugins: [require('@tailwindcss/typography'), require('daisyui')],
  daisyui: {
    logs: false,
    darkTheme: 'evening',
    themes: [
      'light',
      {
        mine: {
          primary: '#a991f7',
          secondary: '#f6d860',
          accent: 'rgb(55, 205, 190)',
          neutral: 'hsl(219 14% 28%)',
          'base-100': '#ffffff',
          '--rounded-box': '2rem',
          '--animation-btn': 0.5,
          '--tab-radius': '0',
          extra: '1px',
        },
      },
      {
        evening: {
          'color-scheme': 'dark',
          primary: 'color(display-p3 0.4 0.2 0.9)',
          info: 'lab(50% 40 -20)',
          'info-content': 'white',
          'base-200': 'oklch(20% 0.02 500)',
          '.btn': { 'border-width': '3px', '&:hover': { color: 'red' } },
        },
        bare: { primary: 'teal' },
        empty: {},
        variables: { 'base-100': 'rgb(none 0 0)', '--b1': '1% 2 3', 'base-content': 'oklch(0.5 0.1 -30)', '--bc': 'last' },
      },
      { light: { ...themes['light'], primary: 'blue', 'primary-focus': 'mediumblue' } },
      { sweet: { ...themes.cupcake, '--rounded-btn': '1px' } },
      { broken: { primary: 'notacolour', secondary: '#fff' } },
      'dracula',
      'dusk',
    ],
  },
}
