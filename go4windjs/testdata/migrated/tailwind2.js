// testdata/config/tailwind2/tailwind.config.js:12: go4wind can't use defaultExtractor, so it is left out
// testdata/config/tailwind2/tailwind.config.js:14: go4wind can't use extractors, so they are left out
// A config as projects had them for Tailwind 2, with extractors in the options
// of purge.

module.exports = {
  mode: 'jit',
  purge: {
    enabled: process.env.NODE_ENV === 'production',
    content: ['./views/*.{html,svelte,pug}', { raw: 'float-left' }],
    options: {
      safelist: ['p-px', /^bg-/],
      // For the dots between class names.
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
