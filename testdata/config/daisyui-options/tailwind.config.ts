import type { Config } from 'tailwindcss'
import daisyui from 'daisyui'
import themes from 'daisyui/src/theming/themes'

const { primary, neutral } = themes.night

export default {
  content: ['./index.html'],
  prefix: 'tw-',
  important: '#app',
  darkMode: ['selector', '[data-theme="night"]'],
  corePlugins: { preflight: false },
  plugins: [daisyui],
  daisyui: {
    themes: [{ day: { primary, neutral, 'base-100': 'hsl(0 0% 98%)' } }, 'night', 'winter'],
    darkTheme: false,
    themeRoot: ':host',
    prefix: 'd-',
    base: false,
    utils: false,
  },
} satisfies Config
