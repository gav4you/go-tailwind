/** @type {import('tailwindcss').Config} */
module.exports = {
  darkMode: 'class',
  content: ['./src/**/*.{html,js}', '!./src/skip/**'],
  theme: {
    screens: { sm: '480px', md: '768px', '3xl': '1700px' },
    container: { center: true, padding: { DEFAULT: '1rem', md: '2rem' }, screens: { md: '700px' } },
    extend: {
      colors: {
        brand: { DEFAULT: '#0f766e', light: '#5eead4', 900: '#134e4a' },
        surface: 'rgb(var(--surface) / <alpha-value>)',
        ink: 'hsl(var(--ink))',
        glass: '#ffffff80',
      },
      spacing: { 13: '3.25rem', '4.5': '1.125rem', gutter: 'clamp(1rem, 2vw, 2rem)' },
      fontFamily: {
        sans: ['"Open Sans"', 'sans-serif'],
        display: [['Oswald', 'ui-serif'], { fontFeatureSettings: '"cv11"', fontVariationSettings: '"opsz" 32' }],
        mono: 'Menlo, monospace',
      },
      fontSize: { tiny: '0.6rem', huge: ['5rem', '1.1'], title: ['3rem', { lineHeight: '1', letterSpacing: '-0.02em', fontWeight: 700 }] },
      boxShadow: { deep: ['0 1px 2px #0003', '0 8px 24px rgb(0 0 0 / 0.2)'], none: 'none' },
      borderRadius: { '4xl': '2rem' },
      dropShadow: { deep: ['0 1px 2px #0003', '0 8px 8px #0002'] },
      zIndex: { 60: 60, 1: 1 },
      lineHeight: { 12: 3 },
      opacity: { 15: 0.15 },
      keyframes: { wiggle: { '0%, 100%': { transform: 'rotate(-3deg)' }, '50%': { transform: 'rotate(3deg)' } } },
      animation: { wiggle: 'wiggle 1s ease-in-out infinite', both: 'wiggle 1s, spin 2s linear' },
      backgroundImage: { hero: "url('/img/hero.png')" },
      gridTemplateColumns: { main: '200px minmax(0, 1fr)' },
      aria: { asc: 'sort="ascending"' },
      data: { active: 'state~="active"' },
      supports: { grid: 'display: grid' },
      transitionProperty: { size: ['width', 'height'] },
    },
  },
  plugins: [],
}
