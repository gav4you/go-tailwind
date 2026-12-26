// Stylesheets written by hand: what a project uses, and what is easy to get
// wrong. `test` says what each one is for.

const example = (test, css, ...builds) => ({
  test,
  css,
  base: '/base',
  sheets: [
    { id: './buttons.css', from: '/base', base: '/base/ui', content: '@import "./icons.css" screen; .btn { @apply rounded-lg px-4 py-2; }' },
    { id: './icons.css', from: '/base/ui', base: '/base/ui', content: '.icon { width: --spacing(4); } @source "./icons";' },
  ],
  builds: (builds.length ? builds : ['']).map((b) => ({ candidates: b.split(/\s+/).filter(Boolean) })),
})

export const EXAMPLES = [
  example('a project', `
    @import "tailwindcss" source("../src");
    @import "./buttons.css" layer(components);
    @source "../node_modules/ui";
    @source not "../src/old";
    @source inline("{hover:,}bg-brand-{100..300..100}");
    @custom-variant dark (&:where(.dark, .dark *));
    @custom-variant pressed { &[aria-pressed="true"] { @slot; } }
    @theme {
      --color-brand-100: oklch(95% 0.05 250);
      --color-brand-200: oklch(85% 0.1 250);
      --font-display: "Satoshi", sans-serif;
      --breakpoint-3xl: 120rem;
      --animate-wiggle: wiggle 1s ease-in-out infinite;
      @keyframes wiggle { 0%, 100% { transform: rotate(-3deg); } 50% { transform: rotate(3deg); } }
    }
    @utility tab-* { tab-size: --value(--tab-size-*, integer, [integer]); }
    @utility card { border-radius: var(--radius-xl); &:hover { box-shadow: --alpha(var(--color-black) / 10%) 0 1px 2px; } }
    @layer base { a { color: var(--color-brand-200); @variant dark { color: --theme(--color-brand-100); } } }
    .prose { font-size: theme(fontSize.lg); @media (width >= theme(--breakpoint-md)) { padding: --spacing(8); } }
  `,
    'flex items-center gap-4 p-4 text-brand-200 dark:text-brand-100 3xl:grid-cols-3 font-display animate-wiggle tab-4 tab-[8] card nope',
    'pressed:bg-brand-200/50 md:hover:underline group-hover:opacity-50 space-x-2 before:content-["x"] sm:max-w-md'),
  example('a prefix and important', `
    @import "tailwindcss" prefix(tw) important;
    @theme { --color-brand: #123456; }
    .a { @apply tw:flex tw:hover:text-brand; color: var(--tw-color-brand); }
  `, 'tw:p-4 tw:bg-brand/50 tw:md:hover:flex p-4 tw:group-hover:flex tw:animate-spin'),
  example('kinds of theme', `
    @theme inline { --color-a: var(--my-a); --font-a: var(--my-font); }
    @theme static { --color-b: blue; --color-c: green; }
    @theme reference { --color-d: red; }
    @theme default { --color-b: gray; --color-e: pink; }
    @tailwind utilities;
  `, 'text-a text-b text-d bg-e/50 font-a'),
  example('a theme that starts from nothing', `
    @import "tailwindcss";
    @theme { --*: initial; --spacing: 4px; --color-white: #fff; --text-base: 1rem; --text-base--line-height: 1.5; }
  `, 'p-4 text-white text-black text-base text-lg rounded-lg md:flex'),
  example('functions', `
    @theme { --color-red: oklch(60% 0.2 20); --spacing: 0.25rem; --x: --spacing(3); --breakpoint-md: 48rem; }
    .a {
      color: --alpha(var(--color-red) / 50%);
      background: --theme(--color-red / 25%);
      margin: --spacing(1.5) calc(--spacing(2) * -1);
      padding: --theme(--nope, 1px);
      border-color: --theme(--color-red inline);
      fill: theme(colors.red / 10%);
      width: theme(width.1/2);
      font-family: theme('fontFamily.sans');
    }
    @media (width >= --theme(--breakpoint-md)) { .a { color: red; } }
    @container (width < theme(screens.md)) { .a { color: red; } }
    @tailwind utilities;
  `, 'bg-[--alpha(var(--color-red)/20%)] m-[--spacing(5)] w-[theme(spacing.4)] text-[theme(colors.red/50%)]'),
  example('functional utilities', `
    @theme { --spacing: 1px; --color-red: red; --text-xs: 12px; --text-xs--line-height: 1.5; }
    @utility size-to-* { width: --value(--spacing-*, [length]); width: --spacing(--value(number)); height: --modifier(integer, [length]); }
    @utility ratio-* { aspect-ratio: --value(ratio); --r: --value('a', "b"); }
    @utility tint-* { color: --value(--color-*, [color]); color: --alpha(--value(--color-*) / --modifier([percentage])); }
    @utility type-* { font-size: --value(--text-*); line-height: --value(--text-*--line-height); }
    @tailwind utilities;
  `, 'size-to-4 size-to-1.5/2 size-to-[3px]/[4px] size-to-x ratio-16/9 ratio-a ratio-b ratio-c tint-red tint-red/[5%] tint-[blue] tint-1 type-xs'),
  example('nesting', `
    .a, .b {
      color: red;
      & > .c { color: red; }
      .d & { color: red; }
      &:hover, &:focus { @media print { color: red; } color: blue; }
      &::before { &:hover { color: red; } }
      @supports (display: grid) { &.e { display: grid; .f { color: red; } } }
      > .g { + .h { color: red; } }
      :is(&, .i) { color: red; }
      color: green;
    }
    @scope (.j) { & { color: red; } :scope > .k { color: red; } .l { &:hover { color: red; } } }
  `),
  example('@apply', `
    @theme { --spacing: 1px; --color-red: red; --breakpoint-md: 48rem; }
    @utility both { @apply p-2 underline; }
    .a { @apply md:hover:both text-red/50!; margin: 0; @apply [color:blue] before:flex; }
    .b { @apply p-2 !important; .c { @apply group-hover:underline; } }
    @tailwind utilities;
  `, 'both md:both'),
  example('@apply of utilities that are empty: only the first @tailwind utilities stays', `
    @tailwind utilities;
    @utility empty { @tailwind utilities; }
    @utility unset-* { margin: --value(integer) --modifier(integer); }
    @utility both { @apply focus:empty unset-1; }
    .a { @apply empty hover:empty!; color: red; }
    .b { @apply both; color: red; }
  `, 'empty unset-1 unset-1/2 both flex'),
  example('several builds', '@import "tailwindcss";', 'flex', 'flex p-4', 'nope', 'text-red-500 --color-blue-500', '', 'animate-spin'),
  example('reference', '@reference "tailwindcss"; .a { @apply text-red-500 animate-spin; }', 'flex'),
  example('sources', `
    @tailwind utilities source(none);
    @source "./a/**/*.html"; @source not './b'; @source inline("p-{1..5} {a,b{c,d}}"); @source not inline("p-3");
  `, 'p-2 p-3 [a:b]'),
  example('backslashes before a space and before !important', String.raw`
    .a { --b: \\\ ; --c: \\ ; --d: \\\\\ ; --e: x\\\!important; color: red\\!important; }
    @tailwind utilities;
  `),
  example('comments with a licence', `
    /*! The licence of this file. */
    @tailwind utilities;
    .a { /*! Of this rule: */ color: red; /* gone */ }
    /*!*/ .b { color: red; } /*!x*/
  `, 'flex'),
  example('signs after a math function', '@tailwind utilities;', 'w-[calc(1px+2px)+3px] [mask:calc(1px+2px)_a-b] [grid-area:min(1,2)/a-b/max(1,2)*3]'),
  example('numbers that JavaScript reads as hexadecimal', `
    @theme { --color-red: red; }
    .a { color: --theme(--color-red / 0x1); fill: --theme(--color-red / 0b10); stroke: --theme(--color-red / 0o7); top: --theme(--color-red / 0xg); }
    @tailwind utilities;
  `, 'font-stretch-0x64% font-stretch-0b1100100% font-stretch-0o144% font-stretch-0XC8% font-stretch-0x31% font-stretch-0b2% font-stretch-0x% bg-red/0x32'),

  // Tailwind 4.3.5 gets these wrong, and so does this port
  example('the second of two equal at-rules loses all but its first declaration',
    '@page { margin: 1cm; widows: 2; } @page { size: A4; orphans: 3; marks: crop; }'),
  example('a rule goes with the unused theme in its layer', '@layer theme { @theme { --color-red: red; } .foo { color: red; } } @tailwind utilities;', 'flex'),
  example('empty keyframes take the last node with them', `
    @theme { --animate-foo: foo 1s; --animate-bar: bar 1s; @keyframes bar { to { opacity: 0; } } @keyframes foo {} }
    @tailwind utilities;
  `, 'animate-foo animate-bar'),
  example('no fallback for color-mix() outside a rule', '@theme { --color-red: red; } @page { color: --alpha(var(--color-red) / 50%); } .a { color: --alpha(var(--color-red) / 50%); }'),
  example('a fallback for color-mix() only in the first of two slots', `
    @theme { --color-red: red; }
    @custom-variant twice { @slot; @slot; }
    .a { @variant twice { color: --alpha(var(--color-red) / 50%); background: --alpha(var(--color-red) / 20%); margin: 0; } }
    @tailwind utilities;
  `, 'twice:text-red/50'),
  example('a body on @tailwind utilities stays until there is a utility', '@tailwind utilities { color: red; }', '', 'nope', 'flex'),
  example('a selector is taken for an at-rule when its * before an @ is dropped', `
    .a { *@b(c) & { color: red; } *@b(c) & { top: 0; } }
    .b { @apply [*@media(b)_&]:flex; }
    @tailwind utilities;
  `, '[*@a:where(b)_&]:flex hover:[*@a_&]:flex in-[.x]:[*@a(b)_&]:flex'),
  example('what is in the place of a bracket is lost', '@custom-variant foo &:hoveré; @custom-variant bar [&:focus😀; @tailwind utilities;', 'foo:flex bar:flex'),
  example('a source map has only the last place of a rule that is in several places', `
    @custom-variant blue { @scope (.blue) { @slot; } }
    .a { @variant not-hover { @apply flex; } }
    .b { @variant not-hover { @variant blue, focus { color: red; } } }
    @tailwind utilities;
  `),
  example('a utility in a variant', `
    @custom-variant blue { @utility foo { color: red; } }
    @custom-variant green { @media print { @utility foo { color: red; } } }
    .a { @variant blue { color: red; } b { @variant blue { color: red; } top: 1px; } }
    .b { @variant green { color: red; } }
    @media print { .c { @variant blue { color: red; } } }
    @tailwind utilities;
  `, 'blue:flex green:flex foo'),
  example('a line separator', '.a::before { content: "\u2028\\u2029\u2029"; } @tailwind utilities;'),

  // Mistakes
  ...[
    '.a { color: red', '.a { color: red; } }', '.a { color red; }', '.a { content: "x; }', '@theme { .a { color: red; } }', '@theme { color: red; }',
    '@theme foo { --a: b; }', '@theme { --color-*: red; }', '.a { @apply nope; }', '.a { @apply nope:flex; }', '.a { @apply; }',
    '@tailwind utilities; @utility empty { @tailwind utilities; } .a { @apply nope:empty; }',
    '@utility a { @apply b; } @utility b { @apply a; } @tailwind utilities;', '@utility A { color: red; }', '@utility a {}', '@utility a-*-b { color: red; }',
    '.a { @utility b { color: red; } }', '@custom-variant a;', '@custom-variant a_ (&:hover);', '@custom-variant a (&:hover) { @slot; }', '.a { @custom-variant b (&:hover); }',
    '@custom-variant a { @variant b { @slot; } } @custom-variant b { @variant a { @slot; } } .c { @variant a { color: red; } }',
    '.a { @variant nope { color: red; } }', '.a { @variant { color: red; } }', '@source "./a" {}', '@source ./a;', '.a { @source "./a"; }', '@source inline("a{1..5..0}");', '@source inline("a{b");',
    '@import "nope.css"; .a { color red }', '@import "tailwindcss" prefix(A);', '@import "a.css" supports(b) layer(c);', '@tailwind utilities source("./a" "./b");',
    '.a { color: --alpha(red); }', '.a { color: --alpha(red / 50%, 1); }', '.a { margin: --spacing(); }', '.a { margin: --spacing(1); }', '@theme { --spacing: 1px; } .a { margin: --spacing(1, 2); }',
    '.a { color: --theme(color-red); }', '.a { color: --theme(--color-red); }', '.a { color: theme(--color-red); }', '.a { color: theme(colors.red.500); }', ".a { color: theme('colors.red.500'); }",
    '.a { color: theme(); }', '@import "tailwindcss/theme"; .a { color: theme(colors.red); }', '@import "tailwindcss/theme"; .a { color: theme(colors[red); }', '@import "tailwindcss/theme"; .a { color: theme(fontSize.nope); }',
    '.a { @apply nope 500 01 7 text-xs; }', '@import "nope.css"é;', '@import "nope.css"😀;', '@media prefix(tw)é { @theme { --a: b; } }', '@media theme(static)😀 { @theme { --a: b; } }',
  ].map((css) => example('a mistake', css, 'flex')),

  // Tailwind reads all imports at the same time, so of several mistakes it shows
  // the one that is the fewest imports away
  ...[
    { './a.css': '@import "./a.css";', './b.css': '@import "./c.css";', './c.css': '.c { color red; }' },
    { './a.css': '@import "./d.css";', './b.css': '.b { color red; }' },
    { './a.css': '@import "./c.css"; @import "./d.css";', './b.css': '@import "./c.css" nope(;', './c.css': '.c { color: red' },
    { './a.css': '@import "./c.css";', './b.css': '@import "./d.css";', './c.css': '.c { color: red; } }' },
  ].map((sheets) => ({
    ...example('several mistakes in imported stylesheets', '@import "./a.css"; @import "./b.css"; .d { @apply nope; }'),
    sheets: Object.entries(sheets).map(([id, content]) => ({ id, from: '/base', base: '/base', content })),
  })),
]
