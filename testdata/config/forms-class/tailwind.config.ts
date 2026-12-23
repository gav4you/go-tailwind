import type { Config } from 'tailwindcss'
import forms from '@tailwindcss/forms'

// The plugin's colours come from the theme: one with a variable, which an
// image cannot use, and one with a name shorter than its code.
export default {
  content: ['../forms/index.html'],
  theme: {
    extend: {
      colors: {
        gray: { 500: 'rgb(var(--gray) / <alpha-value>)' },
        blue: { 600: '#FF6347' },
      },
      spacing: { 2: '9px', 3: '13px' },
    },
  },
  corePlugins: { preflight: false },
  plugins: [forms({ strategy: 'class' })],
} satisfies Config
