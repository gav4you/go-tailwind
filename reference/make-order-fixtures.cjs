// Records the order that Tailwind 3 has for class names, which Prettier's plugin and editors
// sort by, for configs that change it: random lists of the class names that Tailwind suggests,
// with variants, and of names that are not Tailwind's.
// Run: cd reference && npm ci && node make-order-fixtures.cjs
// Writes ../testdata/class-order/tailwind3.json.gz:
//   {cases: [{config, lists: [[names, order], …]}]}
//   Order has a number for each name: its place among the others in the list, or -1 for a name
//   that Tailwind doesn't know.
// For other lists, as many for each config as the first number says:
//   node make-order-fixtures.cjs 1000 7 /tmp/lists.json.gz
//   GO4WIND_CLASS_ORDER=/tmp/lists.json.gz go test ./tailwind -run TestClassOrder
const fs = require('fs'), path = require('path'), zlib = require('zlib');
const resolveConfig = require('tailwindcss/resolveConfig');
const { createContext } = require('tailwindcss/lib/lib/setupContextUtils');
const { version } = require('tailwindcss/package.json');
if (version !== require('./package.json').dependencies.tailwindcss) throw new Error('run npm ci first');

const [count = 40, seed = 1] = process.argv.slice(2, 4).map(Number);
const to = process.argv[4] ?? path.join(__dirname, '../testdata/class-order/tailwind3.json.gz');

const PLUGIN = `({ addBase, addComponents, addUtilities, addVariant, matchComponents, matchUtilities, matchVariant, theme }) => {
    addBase({ h1: { margin: 0 } });
    addComponents({ '.btn': { padding: '1px' }, '.btn-lg:hover .btn': { padding: '2px' }, '.card, .panel': { margin: '1px' } });
    addUtilities({ '.own': { color: 'red' }, '.own-two': { color: 'red', '&:hover': { margin: '1px' } }, '.p-4': { padding: '9px' } });
    matchUtilities({ tab: (v) => ({ 'tab-size': v }), 'tab-x': (v) => ({ 'tab-size': v, margin: v, padding: v }) }, { values: { 2: '2', 4: '4', big: '16' }, supportsNegativeValues: true });
    matchComponents({ box: (v) => ({ width: v, height: v }) }, { values: theme('spacing') });
    addUtilities({ '.late': { zoom: 1 } });
    addVariant('open', ['&[open]', '.open &']);
    addVariant('print-wide', '@media print and (min-width: 9in)');
    matchVariant('at', (v) => \`@media (min-width: \${v})\`, { values: { wide: '90rem', narrow: '20rem', mid: '40rem' }, sort: (a, b) => parseInt(a.value) - parseInt(b.value) });
    matchVariant('near', (v, { modifier }) => \`.near-\${v}\${modifier ? '-' + modifier : ''} &\`, { values: { a: 'a', b: 'b' } });
  }`;

const CONFIGS = [
  '{ content: [] }',
  "{ content: [], prefix: 'tw-', separator: '_', important: true, darkMode: 'class' }",
  "{ content: [], important: '#app', darkMode: ['class', '[data-mode=\"dark\"]'] }",
  "{ content: [], prefix: 'x-', darkMode: ['selector', '.night'] }",
  "{ content: [], darkMode: ['variant', ['&:is(.dark *)', '@media { &:not(.light *) }']], future: { hoverOnlyWhenSupported: true } }",
  `{
  content: [],
  theme: {
    screens: { sm: '640px', md: { max: '700px' }, lg: { raw: 'print' }, xl: [{ min: '1px', max: '2px' }, { min: '3px' }], wide: { min: '1200px' } },
    supports: { grid: 'display: grid' }, data: { on: 'on~="1"' }, aria: { asc: 'sort="ascending"' },
    extend: { spacing: { 13: '3.25rem', '1/7': '14%' }, colors: { brand: { DEFAULT: 'red', 500: 'blue' } }, fontSize: { tiny: ['1px', '2px'] } },
  },
}`,
  `{ content: [], plugins: [${PLUGIN}] }`,
  `{ content: [], prefix: 'q-', important: true, corePlugins: { container: false, float: false }, plugins: [${PLUGIN}] }`,
  "{ content: [], corePlugins: ['padding', 'margin', 'display', 'textColor', 'fontSize'], theme: { extend: { padding: { 99: '99px' } } } }",
  "{ content: [], plugins: [require('@tailwindcss/forms'), require('@tailwindcss/typography'), require('@tailwindcss/aspect-ratio'), require('@tailwindcss/container-queries'), require('tailwindcss-animate')] }",
  "{ content: [], plugins: [require('@tailwindcss/typography')({ className: 'text' }), require('daisyui')], daisyui: { logs: false } }",
];

let state = seed;
const random = (n) => { // mulberry32
  state = (state + 0x6d2b79f5) | 0;
  let t = Math.imul(state ^ (state >>> 15), 1 | state);
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
  return Math.floor((((t ^ (t >>> 14)) >>> 0) / 4294967296) * n);
};
const pick = (list) => list[random(list.length)];

const cases = CONFIGS.map((text) => {
  const config = resolveConfig(new Function('require', `return ${text}`)(require));
  const context = createContext(config);
  const { prefix, separator } = context.tailwindConfig;
  const classes = context.getClassList().map(String).filter((name) => name !== '*');
  const variants = context.getVariants().flatMap((v) => [
    ...(v.isArbitrary ? [] : v.values.length ? [] : [v.name]),
    ...v.values.map((value) => v.name + (v.hasDash ? '-' : '') + value),
  ]);
  const others = [
    'group', 'peer', 'dark', '.dark', '.night', '[data-mode="dark"]', 'own', 'btn', 'card', 'panel', 'js-x', 'unknown', '...', '…',
    ...['group', 'peer', 'dark', 'group/a', 'p-[3px]', '-m-[3px]', 'text-[red]', 'text-[3px]', 'bg-red-500/[.3]', 'w-[calc(1px+2px)]', 'container'].map((name) => prefix + name),
    '[color:red]', '[color:blue]', '[--a:b]', '[mask-type:luminance]', '!', '!p-1',
  ];
  const strange = ['[&>p]', '[@media_print]', '[&:nth-child(3)]', 'min-[9px]', 'max-[99px]', 'data-[x]', 'supports-[gap]', 'group-hover/a', 'nope', 'aria-[sort=x]', 'has-[a]', 'peer-data-[x]/b'];
  const name = () => {
    let name = random(7) ? pick(classes) : pick(others);
    if (!random(12) && !name.startsWith('!')) name = '!' + name;
    for (let n = [0, 0, 0, 1, 1, 2, 3][random(7)]; n > 0; n--) name = (random(4) ? pick(variants) : pick(strange)) + separator + name;
    return name;
  };
  const lists = Array.from({ length: count }, () => {
    const names = Array.from({ length: 2 + random(20) }, name);
    if (!random(6)) names.push(pick(names));
    return names;
  });
  // Tailwind counts names such as [color:red] as it meets them. A build meets them in
  // alphabetical order.
  context.getClassOrder([...new Set(lists.flat())].sort());
  return {
    config: text,
    lists: lists.map((names) => {
      const places = context.getClassOrder(names).map(([, place]) => place);
      const known = [...new Set(places.filter((place) => place !== null))].sort((a, b) => (a < b ? -1 : 1));
      return [names.join(' '), places.map((place) => known.indexOf(place)).join(' ')];
    }),
  };
});

const packed = zlib.gzipSync(JSON.stringify({ version, cases }), { level: 9 });
packed[9] = 0xff; // the system it was made on, which is not part of the data
fs.mkdirSync(path.dirname(to), { recursive: true });
fs.writeFileSync(to, packed);
console.log(cases.length, 'configs,', cases.reduce((sum, c) => sum + c.lists.length, 0), 'lists,', packed.length, 'bytes');
