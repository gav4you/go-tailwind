// Prints lightningcss's output (Turbopack's options, as in
// make-lightningcss-fixtures.cjs) for each argument, or for stdin when none:
//   node reference/lcss-oracle.cjs 'a{color:red}' ...
// A development aid for the Go port; nothing is written.
const { transform, browserslistToTargets, Features } = require('lightningcss');
const browserslist = require('browserslist');
const targets = browserslistToTargets(browserslist('chrome 111, edge 111, firefox 111, safari 16.4'));
const run = (css) => {
  try {
    return transform({ filename: 'input.css', code: Buffer.from(css), minify: true, errorRecovery: true,
      targets, include: Features.MediaRangeSyntax | Features.Nesting }).code.toString();
  } catch (e) { return 'ERROR: ' + (e.message || String(e)); }
};
const args = process.argv.slice(2);
if (args.length) for (const a of args) console.log(run(a));
else console.log(run(require('fs').readFileSync(0, 'utf8')));
