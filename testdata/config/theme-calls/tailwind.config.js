// Functions in the theme that give something else each time. Tailwind calls them each time
// that one of its own sections asks for the section they are in.
let steps = 0, tones = 0
const seen = []
module.exports = {
  content: ['./index.html'],
  corePlugins: { preflight: false },
  theme: {
    extend: {
      spacing: () => ({ step: `${++steps}px` }),
      colors: ({ theme }) => {
        tones++
        seen.push(theme('margin.step'), theme('padding.step'))
        return { tone: `rgb(${tones} ${seen.length} 0)`, last: seen[seen.length - 2] }
      },
      width: { own: '7px' },
      height: ({ theme }) => ({ like: theme('width.step'), also: theme('width.step') }),
      borderWidth: ({ theme }) => theme('spacing'),
      blur: { mix: ['1px', '2px'] },
      dropShadow: ({ theme }) => ({ mix: theme('backdropBlur.mix'), tone: `0 0 1px ${theme('borderColor.tone')}` }),
    },
  },
}
