import typography from '@tailwindcss/typography'
import forms from '@tailwindcss/forms'

export default {
  content: ['./index.html'],
  theme: {
    typography: {
      DEFAULT: { css: { color: 'red', a: { color: 'blue', '&:hover': { color: 'green' } }, 'ul > li::marker': { color: 'red' } } },
      wide: { css: { maxWidth: '90ch' } },
    },
    typographyNote: 'a section of its own replaces the styles of the plugin',
  },
  corePlugins: { preflight: false },
  plugins: [typography({ className: 'wysiwyg', target: 'legacy' }), forms({ strategy: 'base' })],
}
