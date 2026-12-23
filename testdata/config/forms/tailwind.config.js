/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ['./index.html'],
  corePlugins: { preflight: false },
  plugins: [require('@tailwindcss/forms')],
}
