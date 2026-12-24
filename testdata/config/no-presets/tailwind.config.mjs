import { createRequire } from 'node:module'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __filename = fileURLToPath(import.meta.url)
const __dirname = path.dirname(__filename)
const require = createRequire(import.meta.url)
const own = createRequire(__filename)

export default {
  presets: [],
  content: [path.join(__dirname, 'index.html')],
  theme: {
    colors: { ink: '#111', package: require('tailwindcss/colors').black, plugin: typeof own('tailwindcss/plugin') === 'function' ? '#222' : '#333' },
    spacing: { 1: '4px' },
    padding: ({ theme }) => theme('spacing'),
    extend: { margin: { 1: '5px' } },
  },
  corePlugins: ['padding', 'margin', 'textColor', 'textOpacity', 'display'],
}
