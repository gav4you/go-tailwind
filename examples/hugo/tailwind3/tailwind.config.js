/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ['./layouts/**/*.html', './content/**/*.{md,html}'],
  theme: {
    extend: {
      colors: { leaf: '#2f7d4f' },
    },
  },
  plugins: [require('@tailwindcss/typography')],
}
