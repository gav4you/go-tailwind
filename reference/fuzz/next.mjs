let targets
/** What Next 16 does with a stylesheet after Tailwind, with npm lightningcss, without a byte order mark: see ../make-shipped.cjs. */
export function nextMinify({ transform, browserslistToTargets, Features }, css) {
  targets ??= browserslistToTargets(['chrome 111', 'edge 111', 'firefox 111', 'safari 16.4'])
  return transform({ filename: 'input.css', code: Buffer.from(css.replace(/^\ufeff/, '')), minify: true, errorRecovery: true, targets,
    include: Features.MediaRangeSyntax | Features.Nesting }).code.toString()
}
