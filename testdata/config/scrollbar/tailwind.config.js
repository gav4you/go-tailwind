// tailwind-scrollbar with its options.
module.exports = {
  content: ['./index.html'],
  plugins: [require('tailwind-scrollbar')({ nocompatible: true, preferredStrategy: 'pseudoelements' })],
}
