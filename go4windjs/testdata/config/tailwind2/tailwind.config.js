// A config as projects had them for Tailwind 2, with extractors in the options
// of purge.
const words = (content) => content.match(/[^<>"'`\s]*[^<>"'`\s:]/g) || []

module.exports = {
  mode: 'jit',
  purge: {
    enabled: process.env.NODE_ENV === 'production',
    content: ['./views/*.{html,svelte,pug}', { raw: 'float-left' }],
    options: {
      safelist: ['p-px', /^bg-/],
      defaultExtractor: (content) => [...words(content), ...(content.match(/(?<=class:)[^=>\/\s]*/g) || [])],
      // For the dots between class names.
      extractors: [
        { extractor: (content) => words(content).flatMap((word) => word.split(/[.(]/)), extensions: ['pug', 'jade'] },
      ],
      keyframes: true,
    },
  },
  darkMode: false, // or 'media' or 'class'
  theme: {
    extend: { colors: { brand: '#0f766e' } },
  },
  variants: {
    extend: { opacity: ['disabled'] },
  },
  plugins: [],
}
