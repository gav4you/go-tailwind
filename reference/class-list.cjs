// Every class and variant that Tailwind 3 names, from the lists its
// editor extension completes with (getClassList and getVariants of the
// context), under two configs. TestClassList and TestVariants in tailwind/
// hold the counts and digests printed here.
// Run: cd reference && node class-list.cjs [dir]
//   With dir it also writes the lists there, one name a line, to compare.
const fs = require('fs'), path = require('path'), crypto = require('crypto');
const resolveConfig = require('tailwindcss/resolveConfig');
const { createContext } = require('tailwindcss/lib/lib/setupContextUtils');
if (require('tailwindcss/package.json').version !== require('./package.json').dependencies.tailwindcss) throw new Error('run npm ci first');

const configs = { default: {}, prefix: { prefix: 'tw-', separator: '_' } };
for (const [name, config] of Object.entries(configs)) {
  const ctx = createContext(resolveConfig({ content: [{ raw: '' }], theme: {}, plugins: [], ...config }));
  const variants = ctx.getVariants().flatMap((v) => [
    ...(v.isArbitrary ? [v.name + '-[]'] : v.values.length ? [] : [v.name]),
    ...v.values.map((value) => v.name + (v.hasDash ? '-' : '') + value),
  ]);
  const lists = { classes: ctx.getClassList().map(String).filter((c) => c !== '*'), variants };
  for (const [kind, list] of Object.entries(lists)) {
    const text = [...new Set(list)].sort().join('\n') + '\n';
    console.log(name, kind, text.split('\n').length - 1, crypto.createHash('sha256').update(text).digest('hex'));
    if (process.argv[2]) fs.writeFileSync(path.join(process.argv[2], `${name}-${kind}.txt`), text);
  }
}
