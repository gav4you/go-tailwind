// @tailwindcss/line-clamp, although Tailwind has had its classes since 3.3.
module.exports = {
  content: ['./index.html'],
  theme: {
    extend: {
      lineClamp: { 9: '9' },
    },
  },
  plugins: [require('@tailwindcss/line-clamp')],
}
