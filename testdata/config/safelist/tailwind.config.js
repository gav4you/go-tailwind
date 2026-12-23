module.exports = {
  content: [{ raw: '<b class="p-1 md:p-2">' }, { raw: 'md:p-3', extension: 'txt' }, './index.html'],
  safelist: [
    'text-3xl lg:text-4xl',
    'bg-[url(/img.png)]',
    '',
    { pattern: /bg-(red|green)-(100|200)/, variants: ['lg', 'hover', 'dark:focus'] },
    { pattern: /^-?m[xy]?-(1|px)$/i },
    { pattern: /^!p-9$/ },
    { pattern: /^text-(?!red|blue).+-950\/25$/g },
    { pattern: /^from-red-/, variants: undefined },
    { pattern: /^(sr-only|btn)$/, variants: ['md'] },
  ],
  blocklist: ['p-2', 'md:p-3', 'bg-red-100'],
  theme: { colors: { red: { 100: '#fee', 200: '#fcc' }, green: { 100: '#efe', 950: '#010' }, blue: { 950: '#001' }, sky: { 950: '#012' } } },
  plugins: [({ addComponents }) => addComponents({ '.btn': { color: 'red' } })],
}
