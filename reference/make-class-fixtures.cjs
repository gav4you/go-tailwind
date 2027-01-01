// Records what npm tailwindcss 3 makes of unusual class names: every utility
// that takes a value in brackets with each of VALUES, some with each of
// MODIFIERS, every variant that takes a value with those of its kind, and some
// of each with SIGNS. Many are not valid, and the engine has to ignore the same
// ones.
//
// Run: cd reference && npm ci && node make-class-fixtures.cjs
// Writes ../testdata/tailwind3/classes.json.gz: {version, lists: [{name, classes, css}]}
const fs = require('fs'), path = require('path');
const { gzipSync } = require('zlib');
const postcss = require('postcss');
const tailwind = require('tailwindcss');
const resolveConfig = require('tailwindcss/resolveConfig');
const { createContext } = require('tailwindcss/lib/lib/setupContextUtils');
const { generateRules } = require('tailwindcss/lib/lib/generateRules');
const { version } = require('tailwindcss/package.json');

const words = (s) => s.split(/\s+/).filter(Boolean);

const VALUES = words(String.raw`[10px] [1.5rem] [50%] [12.5%] [0] [1] [-5px] [+3] [.5] [1.50] [1e3px] [10PX] [45deg] [0.5turn] [200ms] [1.5s] [2fr] [300dpi]
  [16/9] [16_/_9] [1/2] [red] [RED] [#fff] [#0088cc] [#08c8] [#0088CC80] [rgb(1_2_3)] [rgb(1,2,3)] [rgba(1,2,3,.5)] [hsl(1_2%_3%/50%)] [rgb(1_2_3/var(--a))]
  [oklch(0.5_0.1_180)] [color-mix(in_srgb,red,blue)] [light-dark(red,blue)] [currentcolor] [transparent] [inherit]
  [var(--x)] [var(--x,10px)] [var(--x,)] [var(--x,_)] [var(--my_var)] [--x] [color:var(--x)] [length:var(--x)] [percentage:var(--x)] [size:var(--x)] [position:var(--x)]
  [image:var(--x)] [url:var(--x)] [number:var(--x)] [integer:var(--x)] [angle:var(--x)] [family-name:var(--x)] [generic-name:var(--x)]
  [absolute-size:var(--x)] [relative-size:var(--x)] [line-width:var(--x)] [shadow:var(--x)] [any:var(--x)] [foo:var(--x)] [length:10px] [color:red] [--x:var(--y)]
  [url(foo.png)] [url('a_b.png')] [url(https://a.b/c_d.png)] [linear-gradient(to_right,red,blue)] [image-set('a.png'_1x)] [thin] [medium] [large] [larger] [xx-small]
  [center] [top_left] [center_top_1rem] [50%_50%] [0_0_10px_red] [inset_0_1px_red] [0_1px_2px_rgb(0_0_0/0.5),0_0_#fff] [10px_20px] [1_2_3] [auto_1fr] [minmax(0,1fr)_auto]
  [[full-start]_1fr_[full-end]] [repeat(auto-fit,minmax(150px,1fr))] [fit-content(10px)] [span_2] [span_2_/_span_3] [none] [auto] [all] [opacity,transform]
  [calc(1px+2px)] [calc(1px_+_2px)] [calc(100%-1rem)] [calc(var(--a)*-1)] [calc(100%-var(--a)-1px)] [calc((1px+2px)*3)] [calc(1px+(2px-var(--b-c)))] [calc(1.5e-2*1px)]
  [calc(100%/3-1rem*2)] [calc(var(--a,_1px+2px)/2)] [calc(100%-theme(spacing.4))] [calc(env(safe-area-inset-top)+1rem)] [calc(sibling-index()*1rem)] [calc(max-content+1px)]
  [min(1px,2px)] [max(1px,2px)] [min(100%-2rem,60ch)] [max(1px-2px,-3px)] [clamp(1px,2vw,3px)] [clamp(1px,2vw+1px,3px)] [clamp(-3px,-2vw-1px,+3px)]
  [round(up,1px,2px)] [round(var(--a)-1px,2px)] [mod(5,3)] [sin(45deg)] [hypot(3px,4px)] [pow(2,3)] [exp(1-2)] [anchor-size(width)] [calc-size(auto,size-1px)]
  [theme(spacing.4)] [theme(colors.red.500)] [theme(colors.red.500/50%)] [theme(spacing.unknown)] [cubic-bezier(0.4,0,0.2,1)] [steps(4,end)] [spin_1s_linear_infinite]
  ['hello_world'] ["x"] ['a\_b'] [a\_b] [a,b] [Arial] ["Open_Sans"] [Open_Sans,sans-serif] [600] [1000] [attr(data-x)] [e] [pi]
  [] [_] [_10px_] [10px;color:red] [10px}] [)] [(] [[a]] [a]b] [!important] [10px!important] [https://a.b] [a:b]`);

const MODIFIERS = words(`0 1 5 25 50 100 101 12.5 foo sm 7 [0.5] [.5] [50%] [12.34%] [1] [13px] [1.5] [var(--o)] [var(--o,1)] [--o] [] [foo_bar] [calc(1-0.5)] [theme(opacity.50)]`);

// The values of variants, by what the variants do with them
const SELECTORS = words(`[&:hover] [.is-x] [:hover] [&.a] [&_p] [.a_&] [&>img] [p] [&_p,&_a] [a,b] [&:hover,&:focus] [:is(a,b)] [::before] [&::before] [&>*] [*] [&] [:not(&)]
  [&:nth-child(3)] [:nth-child(3)] [&[data-x]] [[data-x]] [&[data-x='a_b']] [.a\\_b_&] [&:not(:first-child)] [&:has(>_img)] [+img] [~img] [>img] [div:hover_&] [] [_]
  [&_&] [&:hover_&] [&&] [&_&_p] [&:is(.a_&)] [&[data-x='&']_&] ['&_&'] [&_'/*'] ["&_/*"] [:merge(.a)_&] [:merge_&]`);
const AT_RULES = words(`[@media_print] [@media(width>1px)] [@supports(display:grid)] [@media(min-width:1px){&:hover}] [@media_(min-width:1px)_and_(max-width:2px)] [@supports_not_(display:grid)]`);
const ATTRIBUTES = words(`[checked] [sort=x] [state=open] [state='open'] [state="open"] [a=b_c] [a='b_c'] [x-y=z] [foo] [foo~='a'] [foo^=a] [size=1_i] [size='1'_i] [n=1] [a=] []`);
const CONDITIONS = words(`[display:grid] [display:_grid] [grid] [--x] [--x:1] [selector(a:not(.b))] [selector(A_>_B)] [not(foo:bar)] [not_(display:grid)] [(display:grid)] [(foo:bar)and(bar:baz)]
  [(foo:bar)_and_(bar:baz)] [(foo:bar)or(bar:baz)] [(a:b)_and_(c:d)_or(e:f)] [font-format(opentype)] [font-tech(color-COLRv1)] [transform-origin:5%_5%] [width:calc(1px+2px)] [] [_]`);
const SIZES = words(`[600px] [40rem] [10.5rem] [0] [600] [-1px] [calc(1px+2px)] [var(--x)] [theme(screens.sm)] [60ch] [] [_]`);

// Signs that end a rule, a string or the class early, or that would if nothing checked them
const SIGNS = words(String.raw`\ \\ red\ red\\ \65 re\d \] \]red {} {red} {a:b} { } red} }red ; ;; red;blue red;top:0 ' 'a 'a' a'b 'a\' 'a\\' " "a\" "a\\" ( ) (a a) () \( \)
  url( url(a url(a) url(a\) url('a url('a') url(a'b) url(a(b) url(a{b) url(a),url(/*) url(a),url(b;c) ,URL(a;b) -url(a;b) url(_a;b) /* */ /**/ a/*b*/c /*b //a @a a@b @media{} # #a #{a} ! !a a!b : :: a: :a a:b a:b:c , ,, a, < > a<b & a&b = a=b % $a ~a ^a |a * ? + -
  http://a https://a:80/b https://a:b http://[::1] ftp://a.b mailto:a@b data:a,b 1:2 --a:b a.b:c é ☃ 🙂 \☃ a\_b`);

// Left out, for the engine does not do the same: Tailwind makes [data-] of data-[+], and .group, of group-[()]
const NO_SELECTOR = /^(data-\[[+>$~^]|(group-\[|\[&)(\(\)|\|))/;

process.env.JEST_WORKER_ID = '1'; // then Tailwind prints no warnings
const context = createContext(resolveConfig({ content: [{ raw: '' }] }));
// Tailwind stops at a few classes, such as [&{]:flex
const builds = (c) => { try { return generateRules(new Set([c]), context); } catch { return false; } };
const types = (rules) => rules.flatMap(([meta]) => meta.options?.types ?? []).map(({ type }) => type);
const utilities = [...context.candidateRuleMap].filter(([, rules]) => types(rules).length).map(([name]) => name);
const colors = [...context.candidateRuleMap].filter(([, rules]) => types(rules).includes('color')).map(([name]) => name);
const variants = context.getVariants().filter((v) => v.isArbitrary).flatMap(({ name }) => {
  const kind = name.replace(/^(group|peer)-/, '');
  const values = { aria: ATTRIBUTES, data: ATTRIBUTES, supports: CONDITIONS, min: SIZES, max: SIZES }[kind] ?? SELECTORS;
  return values.map((v) => `${name}-${v}`);
});

const lists = [
  { name: 'utilities with unusual values', classes: utilities.flatMap((u) => VALUES.map((v) => `${u}-${v}`)) },
  {
    name: 'utilities with modifiers',
    classes: [...colors.flatMap((u) => ['red-500', 'inherit', '[#fff]', '[color:var(--x)]', '[var(--x)]'].map((v) => `${u}-${v}`)), 'text-lg', 'text-[10px]', 'p-4', 'flex']
      .flatMap((u) => MODIFIERS.map((m) => `${u}/${m}`)),
  },
  {
    name: 'variants with unusual values',
    classes: [...SELECTORS, ...AT_RULES, ...variants].flatMap((v) => [`${v}:flex`, `${v}/foo:underline`, `hover:${v}:p-4`]),
  },
  {
    name: 'signs with a meaning in CSS',
    classes: SIGNS.flatMap((s) => [
      `[color:${s}]`, `[--x:${s}]`, `[${s}:red]`, `w-[${s}]`, `bg-[${s}]`, `text-[color:${s}]`, `content-[${s}]`, `grid-cols-[${s}]`, `font-[${s}]`, `p-${s}`, `bg-red-500/[${s}]`,
      `[&${s}]:flex`, `[@media_${s}]:flex`, `[@supports(${s})]:flex`, `data-[${s}]:flex`, `supports-[${s}]:flex`, `min-[${s}]:flex`, `group-[${s}]:flex`, `hover/${s}:flex`,
    ]).filter((c) => builds(c) && !NO_SELECTOR.test(c)),
  },
];

(async () => {
  for (const list of lists) {
    const config = { content: [{ raw: list.classes.join('\n') }], corePlugins: { preflight: false } };
    list.css = (await postcss(tailwind(config)).process('@tailwind utilities;', { from: undefined })).css;
    console.log(`${list.name}: ${list.classes.length} classes, ${list.css.length} bytes of CSS`);
  }
  const packed = gzipSync(JSON.stringify({ version, lists }), { level: 9 });
  packed[9] = 0xff; // the system it was made on, which is not part of the data
  const out = path.join(__dirname, '../testdata/tailwind3/classes.json.gz');
  fs.mkdirSync(path.dirname(out), { recursive: true });
  fs.writeFileSync(out, packed);
})();
