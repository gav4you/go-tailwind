// Writes what @csstools/css-calc makes of expressions such as "0.25rem * 4" to
// testdata/calc.json.gz, for the test of Evaluate in internal/intellisense. Tailwind's language
// server takes this package to say how large a class is, in the same way as here.
//
//   node make-calc-fixtures.mjs
import * as fs from 'node:fs'
import { gzipSync } from 'node:zlib'
import { calcFromComponentValues } from '@csstools/css-calc'
import { isFunctionNode, parseComponentValue } from '@csstools/css-parser-algorithms'
import { stringify, tokenize } from '@csstools/css-tokenizer'

// evaluate returns null for what is not a single value
function evaluate(expression) {
  const value = parseComponentValue(tokenize({ css: `calc(${expression})` }), {})
  if (!value) return null
  const node = calcFromComponentValues([[value]], { randomSeed: 1, precision: 6 })[0][0]
  if (isFunctionNode(node) && node.name[1] === 'calc(') return null
  return stringify(...node.tokens())
}

const expressions = [
  '0.25rem * 4',
  '0.25rem*4',
  '0.25rem * -4',
  '1.5 / 1',
  '100% - 1rem',
  '100% / 3',
  '2 / 3 * 100%',
  '1px',
  '+2px',
  '(1px)',
  '((1px + 2px) * 3)',
  'calc(1px + 2px) * 3',
  '1px + 2',
  '1px * 2px',
  '4 / 2px',
  '1px / 0',
  '1px / 0px',
  '1in + 1cm',
  '1px + 1in',
  '1turn - 90deg',
  '1s + 200ms',
  '1rem + 1em',
  '1rem + 16px',
  'var(--spacing) * 4',
  '1px+2px',
  '1px +2px',
  '1px + + 2px',
  '1px - -2px',
  '1px * -1',
  '-1 * 1px',
  '0 * -1px',
  '',
  ' ',
  '/* a */ 1px',
  '1px /* a */ + 1px',
  '1px 2px',
  '1px, 2px',
  '(1px',
  '1px)',
  '1PX + 1px',
  '1px + 1PX',
  'pi',
  'PI * 2',
  'e * 1px',
  'infinity',
  '-infinity * 1px',
  'NaN',
  '1e3px',
  '1e-7px',
  '0.1px + 0.2px',
  '1.0000004px * 1',
  '1.0000005px * 1',
  '1e21px * 1',
  '1fr * 2',
  '#fff',
  '"a"',
  'min()',
  'min(1px)',
  'min(1px, 2rem)',
  'max(1px, 2px, 3px)',
  'clamp(1px, 5px, 3px)',
  'clamp(none, 5px, 3px)',
  'round(1.5px, 1px)',
  'round(up, 1.2px, 1px)',
  'round(up, 7)',
  'mod(-5px, 3px)',
  'rem(-5px, 3px)',
  'abs(-1px)',
  'sign(-1px)',
  'sqrt(2)',
  'pow(2, 10)',
  'hypot(3px, 4px)',
  'exp(1)',
  'log(8, 2)',
  'sin(90deg)',
  'cos(1turn)',
  'tan(45deg)',
  'asin(1)',
  'acos(2)',
  'atan(1)',
  'atan2(1px, 1px)',
]

// Random ones, the same each time
let seed = 1
function random() {
  seed = (seed + 0x6d2b79f5) | 0
  let t = Math.imul(seed ^ (seed >>> 15), 1 | seed)
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296
}
const pick = (list) => list[Math.floor(random() * list.length)]
const NUMBERS = ['0', '1', '2', '3', '4', '0.25', '.5', '-1', '-0.5', '1.5', '100', '12', '7', '1e3', '0.875', '-3', '+2', '90', '270', '1.0']
const UNITS = ['', '', '', 'rem', 'rem', 'px', 'em', '%', 'deg', 'turn', 'rad', 'grad', 's', 'ms', 'in', 'cm', 'mm', 'q', 'pt', 'pc', 'hz', 'khz', 'vh', 'PX']
const WORDS = ['pi', 'e', 'infinity', '-infinity', 'NaN', 'var(--x)', 'none', 'foo']
const FUNCTIONS = {
  min: 2, max: 3, MIN: 2, clamp: 3, round: 2, mod: 2, rem: 2, abs: 1, sign: 1, sqrt: 1, pow: 2, hypot: 2, exp: 1, log: 2,
  sin: 1, cos: 1, tan: 1, asin: 1, acos: 1, atan: 1, atan2: 2, foo: 1,
}

function value(depth, unit) {
  const r = random()
  if (depth <= 0 || r < 0.5) return random() < 0.03 ? pick(WORDS) : pick(NUMBERS) + (random() < 0.75 ? unit : pick(UNITS))
  if (r < 0.65) return pick(['(', 'calc(']) + sum(depth - 1, unit) + ')'
  const name = pick(Object.keys(FUNCTIONS))
  let count = FUNCTIONS[name]
  if (name === 'log' && random() < 0.5) count--
  if (random() < 0.03) count++
  const args = Array.from({ length: count }, () => sum(depth - 1, unit))
  if (name === 'round' && random() < 0.6) {
    args.unshift(pick(['up', 'down', 'nearest', 'to-zero']))
    if (random() < 0.2) args.pop()
  }
  if (name === 'clamp' && random() < 0.3) args[pick([0, 2])] = 'none'
  return `${name}(${args.join(pick([', ', ',', ' , ']))})`
}
function sum(depth, unit) {
  let s = value(depth, unit)
  while (random() < 0.45) s += pick([' + ', ' - ', ' * ', ' * ', ' / ', '*', '/', ' +', '-', ' /* a */ * ']) + value(depth, random() < 0.4 ? '' : unit)
  return s
}
for (let i = 0; i < 4000; i++) expressions.push(sum(2, pick(UNITS)))

const packed = gzipSync(JSON.stringify(expressions.map((expression) => [expression, evaluate(expression)])), { level: 9 })
packed[9] = 0xff // the same on every system
fs.writeFileSync(new URL('../testdata/calc.json.gz', import.meta.url), packed)
