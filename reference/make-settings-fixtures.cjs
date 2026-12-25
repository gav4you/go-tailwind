// Fixtures for config settings that change every rule or bring classes of
// their own: prefix, important as a selector, safelist patterns, colours
// written as functions and raw content. And for the warning when no class
// gets into the stylesheet.
// Run: node make-settings-fixtures.cjs [cases] [patterns] [wide] [unused]   (default: all four)
//   writes ../testdata/settings/cases.json     [{name, config, css, want | error}]
//            config is export-config.cjs's JSON, with only the theme sections
//            that differ from ../testdata/default-resolved-config.json; want is
//            what postcss([tailwindcss(config)]) makes of css
//          ../testdata/settings/patterns.json  {inputs, patterns: [[source, flags, answers]]}
//            what RegExp.prototype.test says for each input (1 or 0)
//          ../testdata/settings/wide.json      [{name, config, prefixed, bytes, sha256}]
//            the same as cases for every utility, or for every variant
//            (../testdata/templ-variants/variants.templ), too large to keep
//          ../testdata/settings/unused.json    [{css, config, warns}]
//            whether it warns that it found no utilities
const fs = require('fs'), path = require('path'), crypto = require('crypto');
const postcss = require('postcss'), tailwindcss = require('tailwindcss');
const resolveConfig = require('tailwindcss/resolveConfig');
const { splitAtTopLevelOnly } = require('tailwindcss/lib/util/splitAtTopLevelOnly');
const log = require('tailwindcss/lib/util/log').default;
const { exportConfig } = require('./export-config.cjs');
const version = JSON.parse(fs.readFileSync(require.resolve('tailwindcss/package.json'), 'utf8')).version;
if (version !== require('./package.json').dependencies.tailwindcss) throw new Error('run npm ci first');
const testdata = path.join(__dirname, '..', 'testdata'), dir = path.join(testdata, 'settings');
const defaults = JSON.parse(fs.readFileSync(path.join(testdata, 'default-resolved-config.json'), 'utf8'));

const css = '@tailwind components;\n@tailwind utilities;\n';
const raw = (text, extension) => [{ raw: text, ...(extension && { extension }) }];

// ---- prefix and important ----

const mixed = (p) => [`${p}flex flex ${p}container hover:${p}underline ${p}top-1.5 ${p}bg-red-500/50 ${p}bg-[#123] ${p}w-[13px]`,
  `-${p}mt-2 ${p}-mt-2 md:-${p}mt-4 md:${p}-mt-4 -${p}top-[3px] ${p}-top-[4px] -${p}translate-x-px`,
  `!${p}p-1 ${p}!p-1 hover:!${p}p-2 !-${p}mb-1 [mask-type:alpha] hover:[mask-type:alpha] ![mask-type:luminance]`,
  `${p}space-x-2 ${p}divide-y ${p}divide-red-500 ${p}placeholder-red-500 placeholder:${p}italic before:${p}content-['x'] file:${p}p-1`,
  `group-hover:${p}p-3 group-hover/item:${p}p-4 peer-focus:${p}p-5 peer-checked/box:${p}p-6 group-[.is-open]:${p}p-7 has-[:checked]:${p}p-8`,
  `${p}animate-spin ${p}ring-2 ${p}from-red-500 ${p}grid-cols-[1fr_2fr] ${p}sr-only *:${p}p-9 [&_p]:${p}mt-1 dark:${p}text-white`,
  `dark:group-hover:${p}p-10 before:hover:${p}p-11 md:dark:${p}p-12 ${p}decoration-[3px] first-letter:${p}p-1 marker:${p}p-2`].join('\n');
const apply = (p) => `@tailwind utilities;\n.btn {\n  @apply ${p}flex hover:${p}bg-red-500 -${p}mt-2 md:!${p}p-2 before:${p}block dark:${p}p-1 group-hover:${p}p-3 ${p}space-x-1;\n}\n#app .x, .y > a {\n  @apply ${p}underline focus:${p}p-1;\n}\n`;

// ---- colours written as functions ----

const colors = {
  // as in Tailwind's own documentation, and its older form
  docs: ({ opacityValue }) => opacityValue === undefined ? 'rgb(var(--c))' : `rgb(var(--c) / ${opacityValue})`,
  older: ({ opacityVariable, opacityValue }) => {
    if (opacityValue !== undefined) return `rgba(var(--c), ${opacityValue})`;
    if (opacityVariable !== undefined) return `rgba(var(--c), var(${opacityVariable}, 1))`;
    return 'rgb(var(--c))';
  },
  nested: { DEFAULT: ({ opacityValue = 1 }) => `hsl(1 2% 3% / ${opacityValue})`, deep: ({ opacityValue }) => `rgb(1 2 3 / ${opacityValue})` },
  truthy: ({ opacityValue }) => opacityValue ? `rgb(1 2 3 / ${opacityValue})` : 'rgb(1 2 3)',
  variable: ({ opacityVariable, opacityValue }) => opacityVariable ? `rgba(var(--c), var(${opacityVariable}))` : opacityValue ? `rgba(var(--c), ${opacityValue})` : 'rgb(var(--c))',
  // tells numbers from other opacities, like a popular component library's plugin
  numeric: ({ opacityVariable, opacityValue }) => {
    if (!isNaN(+opacityValue)) return `hsl(var(--n) / ${opacityValue})`;
    if (opacityVariable) return `hsl(var(--n) / var(--n-opacity, var(${opacityVariable})))`;
    return 'hsl(var(--n) / var(--n-opacity, 1))';
  },
  computed: ({ opacityValue }) => `color-mix(in srgb, var(--c) ${opacityValue * 100}%, transparent)`,
  constant: () => '#123456',
  sometimes: ({ opacityValue }) => { if (opacityValue !== undefined) return `rgb(4 5 6 / ${opacityValue})`; },
  string: 'rgb(var(--s) / <alpha-value>)',
};
const colorUtilities = ['bg', 'text', 'border', 'border-t', 'border-x', 'divide', 'placeholder', 'ring', 'ring-offset', 'from', 'via', 'to',
  'fill', 'stroke', 'shadow', 'outline', 'accent', 'caret', 'decoration'];
const colorNames = ['docs', 'older', 'nested', 'nested-deep', 'truthy', 'variable', 'numeric', 'computed', 'constant', 'sometimes', 'string'];
const colorClasses = colorNames.flatMap((n) => [
  ...colorUtilities.flatMap((u) => [`${u}-${n}`, `${u}-${n}/50`]),
  `bg-${n}/0`, `bg-${n}/15`, `bg-${n}/100`, `hover:text-${n}/50`,
  `bg-${n}/[var(--o)]`, `bg-${n}/[50%]`,
  ...(n === 'computed' ? [] : [`bg-${n}/[0.33]`, `from-${n}/[.7]`])]).join('\n'); // go4wind can't compute these
const opacity = { 0: 0, 15: 0.15, 25: '0.25', 50: '0.5', 100: '1' };
const colorCSS = colorNames.map((n) => [n, n === 'nested' ? 'nested.DEFAULT' : n.replace('-', '.')]).map(([n, p]) => `.${n} {
  color: theme('colors.${p}');
  background: theme(colors.${p} / 50%);
  border-color: theme(backgroundColor.${p} / 25%);
  box-shadow: 0 0 1px theme(borderColor.${p}), 0 0 2px theme('textColor.${p} / var(--o)');
}
`).join('');

// ---- lists in the theme, whose values have their numbers as names ----

const lists = {
  spacing: ['0', '4px', 8], colors: ['red', '#00f', 'rgb(1 2 3)', { DEFAULT: 'lime', dark: ['green'] }], opacity: ['0', '.5'],
  lineHeight: ['1', '1.5'], fontWeight: [300, '450'], borderRadius: ['0', '3px'], borderWidth: ['0', '3px'], zIndex: ['0', '10'],
  blur: ['0', '3px'], dropShadow: ['0 0 1px red', ['0 1px red', '0 2px blue']], rotate: ['0deg', '7deg'], lineClamp: ['1', '9'],
  gridTemplateColumns: ['1fr', '1fr 2fr'], transitionDuration: ['1s', '2s'], gradientColorStopPositions: ['0%', '7%'],
  supports: ['a: b', 'display: grid'], data: ['a', 'b="c"'], aria: ['a="b"', 'c="d"'],
};
const listClasses = `p-0 p-1 p-2 p-3 -m-1 gap-1 w-1 -inset-2 space-x-1 border-spacing-1 text-1 text-1/50 text-2/1 border-t-1 from-1 to-2 ring-1 fill-3
  fill-3-dark-0 text-3-dark bg-0 bg-1 leading-1 text-sm/1 opacity-1 bg-opacity-1 border-1/1 font-0 font-1 rounded-1 rounded-t-1 border-1 divide-x-1 z-1 -z-1
  blur-1 backdrop-blur-1 drop-shadow-0 drop-shadow-1 rotate-1 -rotate-1 line-clamp-1 grid-cols-1 duration-1 via-1 supports-1:p-1 data-1:p-1 group-aria-1:p-1`;
const listCSS = css + 'a {\n  margin: theme(spacing.1) theme("spacing[2]");\n  color: theme(colors.1 / 50%);\n  @apply p-1 text-2;\n}\n';

const cases = [
  { name: 'prefix', config: { prefix: 'tw-', content: raw(mixed('tw-')) } },
  { name: 'prefix-without-dash', config: { prefix: 'x', content: raw(mixed('x')) } },
  { name: 'prefix-dark-class', config: { prefix: 'tw-', darkMode: 'class', content: raw(mixed('tw-')) } },
  { name: 'prefix-dark-selector', config: { prefix: 'tw-', darkMode: ['selector', '[data-mode="dark"] .night'], content: raw(mixed('tw-')) } },
  { name: 'prefix-separator', config: { prefix: 'tw-', separator: '_', content: raw('tw-flex hover_tw-flex md_-tw-mt-2 group-hover_tw--mt-2 hover:tw-p-1') } },
  { name: 'prefix-apply', config: { prefix: 'tw-', content: raw('tw-btn btn') }, css: apply('tw-') },
  { name: 'prefix-apply-missing', config: { prefix: 'tw-', content: raw('') }, css: '.a {\n  @apply flex;\n}\n' },
  { name: 'prefix-apply-group', config: { prefix: 'tw-', content: raw('') }, css: '.a {\n  @apply tw-group;\n}\n' },
  { name: 'prefix-animation', config: { prefix: 'tw-', content: raw('tw-animate-both tw-animate-spin tw-animate-other'),
    theme: { animation: { both: 'spin 1s linear, fade 2s', spin: 'spin 1s', other: 'other 1s' }, keyframes: { spin: { to: { rotate: '1turn' } }, fade: { '0%, 50%': { opacity: 0 } } } } } },
  { name: 'important-selector', config: { important: '#app', content: raw(mixed('')) } },
  { name: 'important-dark-class', config: { important: '#app', darkMode: 'class', content: raw(mixed('')) } },
  { name: 'important-long-selector', config: { important: '.a > .b:not(.c)', content: raw(mixed('')) } },
  { name: 'important-empty', config: { important: '', content: raw('flex hover:flex space-x-1') } },
  { name: 'important-apply', config: { important: '#app', darkMode: 'class', content: raw('btn flex') }, css: apply('') },
  { name: 'important-and-prefix', config: { important: '#app', prefix: 'tw-', darkMode: 'class', content: raw(mixed('tw-')) } },
  { name: 'important-and-prefix-apply', config: { important: '#app', prefix: 'tw-', content: raw('tw-btn') }, css: apply('tw-') },
  { name: 'important-true-and-prefix', config: { important: true, prefix: 'tw-', content: raw(mixed('tw-')) } },

  { name: 'safelist-strings', config: { content: raw(''), safelist: ['p-1 p-2', 'hover:flex', "content-['a_b']", '<b class="m-1">', '', null, 'm-2\nm-3'] } },
  { name: 'safelist-pattern', config: { content: raw(''), safelist: ['text-center', { pattern: /^bg-(red|green)-(100|200)$/, variants: ['lg', 'hover', 'focus', 'lg:hover'] }, { pattern: /from-lime-(5|9)00\/5/, variants: ['dark'] }] } },
  { name: 'safelist-negative', config: { content: raw(''), safelist: [{ pattern: /^-?m[tb]-(1|px)$/ }, { pattern: /^-inset-x-1$/, variants: ['md'] }, { pattern: /^--mt-1$/ }] } },
  { name: 'safelist-important', config: { content: raw(''), safelist: [{ pattern: /^!p-1$/ }, { pattern: /^!(line-through|-mt-1|container)$/, variants: ['md'] }, { pattern: /^underline$/ }] } },
  { name: 'safelist-opacity', config: { content: raw(''), safelist: [{ pattern: /^(text|ring)-red-500\/(50|75)$/, variants: ['hover'] }] } },
  { name: 'safelist-flags', config: { content: raw(''), safelist: [{ pattern: /^BG-RED-100$/i }, { pattern: /p-2$/g, variants: ['hover'] }, { pattern: /flex/y }, { pattern: /^.idden$/s }, { pattern: /^m-1$/u }] } },
  { name: 'safelist-lookaround', config: { content: raw(''), safelist: [{ pattern: /^-?m(?![xytblrse]-)-(?=\d)[^./]*(?<!\d\d)$/ }, { pattern: /^(?<a>\w)\w+-\k<a>\w+$|^([a-z]{4,})-.*\2/ }] } },
  { name: 'safelist-prefix', config: { prefix: 'tw-', content: raw(''), safelist: [{ pattern: /^-?tw--?mt-1$/ }, { pattern: /^tw-bg-red-100$/, variants: ['hover'] }, { pattern: /^flex$/ }, 'tw-grid block'] } },
  { name: 'safelist-components', config: { content: raw(''), safelist: [{ pattern: /^container$/, variants: ['md'] }] } },
  { name: 'safelist-separator', config: { separator: '_', content: raw(''), safelist: [{ pattern: /^flex$/, variants: ['hover', 'md_focus', 'lg:focus'] }] } },
  { name: 'safelist-blocklist', config: { content: raw(''), blocklist: ['p-1', 'hover:p-2'], safelist: [{ pattern: /^p-[123]$/, variants: ['hover'] }] } },
  { name: 'safelist-every-rule', css: '@tailwind base;\n@tailwind components;\n@tailwind utilities;\n@tailwind variants;\n', config: { content: raw(''), corePlugins: ['preflight', 'display', 'space', 'container'], safelist: [{ pattern: /^[*]$|^hidden|^space-x-1$/, variants: ['hover', 'md'] }] } },
  { name: 'safelist-ignored', config: { content: raw(''), safelist: [/^p-1$/, { pattern: /^nothing$/ }, 'p-2'] } },
  { name: 'safelist-custom-values', config: { content: raw(''), safelist: [{ pattern: /^(-?m|p)-(big|a\.b|\/x)|^text-brand/ }],
    theme: { spacing: { big: '10rem', 'a.b': '2rem', '/x': '3rem' }, colors: { brand: { DEFAULT: '#123', '-1': '#456' } }, opacity: { half: '.5', 0: 0 } } } },

  { name: 'raw-content', config: { content: [...raw('<div class="flex p-3 md:hover:underline"></div>\r\n<p class="m-1.5 w-[calc(1px+2px)]">'), ...raw('<p class:font-bold={x} class:italic>\nclass:p-1', 'svelte'),
    ...raw('<p class:line-through>', 'vue'), ...raw(''), ...raw('content-["a_b"]', 'js')] } },
  { name: 'raw-content-in-files', config: { content: { files: raw('flex'), relative: true } } },

  { name: 'color-functions', config: { content: raw(colorClasses), theme: { colors, opacity } } },
  { name: 'color-functions-in-css', css: colorCSS, config: { content: raw(''), theme: { colors, opacity } } },
  { name: 'color-functions-without-opacity', config: { content: raw(colorClasses), theme: { colors, opacity },
    corePlugins: { backgroundOpacity: false, textOpacity: false, borderOpacity: false, divideOpacity: false, placeholderOpacity: false, ringOpacity: false } } },
  ...Object.entries({ function: colors.docs, computed: colors.computed, 'alpha-value': colors.string }).map(([name, color]) => ({
    name: 'color-default-' + name, css: '@tailwind base;\n@tailwind utilities;\n',
    config: { content: raw('ring border'), corePlugins: ['preflight', 'ringWidth', 'borderWidth'], theme: { colors: {}, opacity, ringColor: { DEFAULT: color }, ringOffsetColor: { DEFAULT: color }, borderColor: { DEFAULT: color } } } })),
  { name: 'color-default-respected', css: '@tailwind base;\n@tailwind utilities;\n',
    config: { content: raw('ring'), corePlugins: ['ringWidth'], future: { respectDefaultRingColorOpacity: true }, theme: { colors: {}, ringColor: { DEFAULT: colors.docs } } } },

  { name: 'theme-lists', css: listCSS, config: { content: raw(listClasses), theme: lists } },
  { name: 'theme-lists-extend', css: listCSS, config: { content: raw(listClasses + ' p-4 bg-red-500 shadow-1 animate-1'), theme: { extend: { ...lists, boxShadow: ['none', '0 1px red'], animation: ['none', 'a 1s'] } } } },
  { name: 'theme-lists-safelist', config: { content: raw(''), theme: { spacing: lists.spacing, colors: lists.colors }, safelist: [{ pattern: /^-?m-|^fill-/ }] } },
  { name: 'theme-fraction-in-brackets', css: 'a {\n  width: theme("width[1/2]");\n  margin: theme("spacing[1/2]");\n}\n', config: { content: raw('') } },
  { name: 'theme-list-without-key', css: 'a {\n  margin: theme(spacing.9);\n}\n', config: { content: raw(''), theme: { spacing: lists.spacing } } },
  { name: 'theme-list-as-text', config: { content: raw('shadow-1'), theme: { boxShadow: ['none', '0 1px red'] } } },
  { name: 'theme-text', config: { content: raw('rounded'), theme: { borderRadius: '4px' } } },
  { name: 'variant-ends-with-backslash', config: { content: raw('[&\\]:flex hover:[&.a\\]:flex [@media_x\\]:flex [&\\\\]:flex') } },
];

// ---- regular expressions ----

const inputs = ['bg-red-500', 'bg-red-50', 'bg-red-500/50', 'BG-RED-500', 'hover:bg-red-500', '-mt-1.5', '--mt-1', '!p-4', 'tw-flex', 'tw--mt-2', 'w-1/2', 'grid-cols-12',
  'space-x-2', '', '*', 'a', 'aa', 'aba', 'abab', 'x{2}', 'text-[color:var(--x)]', 'from-10%', 'a b', 'a\nb', 'é', 'É', 'ſ', '\u212a', 'k', '🚀', '\\', ']', '_', '0', 'aA', 'éÉ', 'k\u212a'];
const patterns = [/./, /^.$/, /^.$/s, /^.$/u, /^..$/, /.*/, /(?:)/, /^$/, /^bg-(red|green)-\d+$/, /bg-/, /^bg-.*0$/, /^BG-/i, /^[^b]/, /[^b]$/i, /red|p-4|^a+$/, /^(a|ab)(ba|b)?$/,
  /^-?-?mt-/, /^\W/, /^\W/i, /^\W/iu, /^\w/iu, /\w$/, /^[\w-]+$/, /^[\w:/.-]+$/, /\d\/\d/, /\D$/, /\s/, /^\S+$/, /\bred\b/, /\Bed\B/, /\b$/, /^[^]$/, /[]/, /[\]]/, /[\\]/, /^\\$/, /\*/, /[*]/, /^[a-c]+$/, /^[A-C]+$/i,
  /x{2}/, /x\{2\}/, /x{2,/, /a{2}/, /^a{1,}$/, /^a{0,1}$/, /a{2,3}?/, /^(?:ab){2}$/, /^(ab)*$/, /^(ab)+?$/, /(a)(b)\1\2/, /^(.)(.).*\2\1$/, /(?<x>a)b\k<x>/, /\k/, /^(.)\1$/, /^(.)\1$/i, /^(?<x>.)\k<x>$/iu, /^(?=.*red)(?!.*\/)/, /(?!^)-/,
  /(?<=bg-)red/, /(?<!bg-)red/, /(?<=^|:)bg/, /(?<!-)-(?!-)/, /^(?=(a))/, /(?=a)*b/, /\x61/, /\u0061/, /[\u0061-\u0063]/, /\x6/, /\u00e9/, /\u00e9/i, /\u00e9/iu, /s/i, /s/iu, /k/i, /k/iu, /\u212a/i, /\u017f/iu, /🚀/, /^[🚀]$/,
  /^b/m, /a$/m, /a$/, /^a.b$/, /^a.b$/s, /red/y, /bg/y, /bg/g, /bg/d, /\cj/, /[\cJ]/, /\n/, /[\b]/, /\0/, /\//, /[/]/, /%$/, /\[.*\]/, /^[-a]+$/, /^[a-]+$/, /[a\-z]/, /[\w-:]/, /[\s\S]/, /^[^\s\S]/, /(|a)b/, /(a?)*b/, /^(?:a|ab)+$/, /]/, /}/, /{/, /a|/, /|a/, /()/];
const answers = (re) => inputs.map((s) => { re.lastIndex = 0; return re.test(s) ? 1 : 0; }).join('');

// ---- everything at once ----

const classes = [...fs.readFileSync(path.join(testdata, 'templ-variants', 'variants.templ'), 'utf8').matchAll(/class="([^"]*)"/g)]
  .flatMap((m) => m[1].replace(/&quot;/g, '"').split(' '));
const prefixed = (cls, prefix) => {
  const parts = splitAtTopLevelOnly(cls, ':'), [, bang, minus, utility] = /^(!?)(-?)(.*)$/.exec(parts.pop());
  return [...parts, bang + (utility.startsWith('[') ? utility : minus + prefix + utility)].join(':');
};
const wide = [
  // without the opacity forms of all but one colour, nine tenths of the classes
  { name: 'utilities', config: { prefix: 'tw-', important: '#app', content: raw(''), safelist: [{ pattern: /^[^/]*$|-(\d|1[01])\/\d+$|red-500\/50$/ }] } },
  ...[{ prefix: 'tw-' }, { important: '#app' }, { prefix: 'tw-', important: '.a > .b', darkMode: 'class' }]
    .map((config, i) => ({ name: 'variants-' + ['prefix', 'important', 'both'][i], prefixed: config.prefix ?? '', config })),
];

// ---- stylesheets that ask for classes and get none ----

const layers = '@tailwind components;\n@tailwind utilities;\n@layer ';
const unused = [
  ['@tailwind utilities;', ''], ['@tailwind utilities;', 'flex'], ['@tailwind utilities;', 'md:flex'], ['@tailwind utilities;', '[color:red]'],
  ['@tailwind utilities;', 'nothing'], ['@tailwind utilities;', '', { safelist: ['flex'] }], ['@tailwind utilities;', 'flex', { corePlugins: [] }],
  ['@tailwind base;', ''], ['@tailwind components;', 'flex'], [css, 'container'], [css, 'md:container'], [css + '@tailwind variants;', 'md:flex'],
  ['@tailwind utilities; .a { color: red }', 'a'], ['@tailwind utilities; .a { @apply flex }', 'a'],
  [layers + 'utilities { .a { color: red } }', ''], [layers + 'utilities { .a { color: red } }', 'a'], [layers + 'utilities { .a { color: red } }', 'md:a'],
  [layers + 'utilities { a { color: red } }', ''], [layers + 'utilities { @media print { .a { color: red } } }', 'a'],
  [layers + 'components { .a { color: red } }', 'a'], [layers + 'components { .a { color: red } }', 'md:a'],
].map(([css, classes, config]) => ({ css, config: { ...config, content: raw(classes) } }));

// ---- output ----

const run = async (config, input) => (await postcss([tailwindcss(config)]).process(input, { from: undefined })).css;
// The export without the theme sections of the default config.
const exported = (config) => {
  const out = JSON.parse(exportConfig(resolveConfig(config)));
  for (const k of Object.keys(out.theme)) if (JSON.stringify(out.theme[k]) === JSON.stringify(defaults.theme[k])) delete out.theme[k];
  if (Object.keys(out.corePlugins).length === resolveConfig({ content: [] }).corePlugins.length) delete out.corePlugins;
  return out;
};
const lines = (list) => '[\n' + list.map((x) => ' ' + JSON.stringify(x)).join(',\n') + '\n]\n';

const parts = process.argv.slice(2);
const write = async (part, make) => {
  if (parts.length && !parts.includes(part)) return;
  const text = await make();
  fs.writeFileSync(path.join(dir, part + '.json'), text);
  console.log(part + '.json', text.length, 'bytes');
};
(async () => {
  fs.mkdirSync(dir, { recursive: true });
  await write('cases', async () => {
    const out = [];
    for (const c of cases) {
      const input = c.css ?? css, item = { name: c.name, config: exported(c.config), css: input };
      try { item.want = await run(c.config, input); } catch (e) { item.error = e.message.replace('tailwindcss: ', ''); }
      out.push(item);
    }
    return lines(out);
  });
  await write('patterns', () => '{"inputs": ' + JSON.stringify(inputs) + ',\n"patterns": ' + lines(patterns.map((re) => [re.source, re.flags, answers(re)])).trim() + '}\n');
  await write('wide', async () => {
    const out = [];
    for (const { name, prefixed: prefix, config } of wide) {
      const content = prefix === undefined ? config.content : raw(classes.map((c) => prefixed(c, prefix)).join('\n'));
      const got = await run({ ...config, content }, '@tailwind base;\n@tailwind components;\n@tailwind utilities;\n');
      out.push({ name, config: exported({ ...config, content: raw('') }), ...(prefix !== undefined && { prefixed: prefix }),
        bytes: Buffer.byteLength(got), sha256: crypto.createHash('sha256').update(got).digest('hex') });
    }
    return lines(out);
  });
  await write('unused', async () => {
    const out = [];
    for (const { css, config } of unused) {
      const item = { css, config: exported(config), warns: false };
      log.warn = (key, [message]) => { item.warns ||= message.startsWith('No utility classes were detected'); };
      await run(config, css);
      out.push(item);
    }
    return lines(out);
  });
})().catch((e) => { console.error(e); process.exit(1); });
