export default {
  presets: [],
  content: ['./index.html'],
  theme: {
    colors: { ink: '#111' },
    spacing: { 1: '4px' },
    padding: ({ theme }) => theme('spacing'),
    extend: { margin: { 1: '5px' } },
  },
  corePlugins: ['padding', 'margin', 'textColor', 'textOpacity', 'display'],
}
