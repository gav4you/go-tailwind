import type { Config } from 'tailwindcss'
import defaultTheme from 'tailwindcss/defaultTheme'
import animate from 'tailwindcss-animate'
import containerQueries from '@tailwindcss/container-queries'

const config = {
  darkMode: ['class'],
  content: ['./*.html'],
  corePlugins: { aspectRatio: false },
  theme: {
    container: { center: true, padding: '2rem', screens: { '2xl': '1400px' } },
    extend: {
      colors: {
        border: 'hsl(var(--border))',
        primary: { DEFAULT: 'hsl(var(--primary))', foreground: 'hsl(var(--primary-foreground))' },
      },
      borderRadius: { lg: 'var(--radius)', md: 'calc(var(--radius) - 2px)' },
      containers: { '2xs': '16rem' },
      transitionDelay: { 400: '400ms' },
      fontFamily: { sans: ['Inter', ...defaultTheme.fontFamily.sans] },
      keyframes: {
        'accordion-down': { from: { height: '0' }, to: { height: 'var(--radix-accordion-content-height)' } },
      },
      animation: { 'accordion-down': 'accordion-down 0.2s ease-out' },
    },
  },
  plugins: [
    animate,
    containerQueries,
    require('@tailwindcss/aspect-ratio'),
    require('@tailwindcss/line-clamp'),
    require('flowbite/plugin')({ charts: true }),
  ],
} satisfies Config

export default config
