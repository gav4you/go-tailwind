// Writes stylesheets in another way than the scripts that make random ones: with
// other white space, the line ends of Windows or a byte order mark, and half of
// them with damage.

const SPACE = ['', ' ', ' ', ' ', '\n', '\r\n', '\t', '\f', '  ', '/**/ ']
const DAMAGE = [
  ...['\r', '\r\n', '\n', '\t', '\f', '\0', '\ufeff', '\u2028', '\u00a0', 'é', '😀', ' ', '  ', '\\', '\\\n', '\\\r\n', '\\26 '],
  ...['"', "'", '`', '(', ')', '[', ']', '{', '}', '{}', ';', ';;', ':', ',', '.', '&', '#', '%', '-', '_', '0', 'a', '~', '|', '*', '+', '>', '=', '$', '?', '^', '!'],
  ...['/*', '*/', '/**/', '/* c */', '/*! c */', '/*;*/', '//', '<!--', '-->', '!important', '--', '--x:', '--x:{', '--x: {a:b}', 'url(', 'url(a;b)'],
]

/**
 * Returns the function that does it to a stylesheet. next is a random generator,
 * which gives numbers from 0 to 1, and rules has what else can get into any place,
 * for example parts of Tailwind's own rules.
 */
export function rewriter(next, rules) {
  const int = (n) => Math.floor(next() * n)
  const pick = (list) => list[int(list.length)]
  const chance = (p) => next() < p
  const damage = [...DAMAGE, ...rules]
  return (css) => {
    if (chance(0.4)) css = css.replace(/\s+/g, () => pick(SPACE))
    else if (chance(0.3)) css = css.replace(/\s*([{};:])\s*/g, '$1')
    if (chance(0.5)) {
      for (let times = 1 + int(2); times > 0; times--) {
        const n = next()
        const i = int(css.length + 1)
        const from = int(css.length + 1)
        if (n < 0.55) css = css.slice(0, i) + pick(damage) + css.slice(i)
        else if (n < 0.65) css = css.slice(0, i) + pick(damage) + css.slice(i + 1 + int(2))
        else if (n < 0.85) css = css.slice(0, i) + css.slice(i + 1 + int(3))
        else if (n < 0.95) css = css.slice(0, i) + css.slice(from, from + int(30)) + css.slice(i)
        else css = css.slice(0, i)
      }
    }
    const n = next()
    if (n < 0.2) css = css.replaceAll('\n', '\r\n')
    else if (n < 0.25) css = css.replaceAll('\n', () => pick(['\n', '\r\n', '\r', '\f']))
    if (chance(0.1)) css = '\ufeff' + css
    return css.toWellFormed() // A file has no halves of characters
  }
}
