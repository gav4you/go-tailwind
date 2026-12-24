"use strict";Object.defineProperty(exports, "__esModule", {value: true}); function _nullishCoalesce(lhs, rhsFn) { if (lhs != null) { return lhs; } else { return rhsFn(); } }

const mix = (hex, share) => {
  const parts = _nullishCoalesce(hex.replace(/^#/, '').match(/../g), () => ( []))
  const [r = 0, g = 0, b = 0] = parts.map((part) => Math.round(parseInt(part, 16) * (1 - share) + 255 * share))
  return `rgb(${r} ${g} ${b})`
}

 function makeShades(colors, ...more) {
  const [share = 0.5] = more
  return Object.fromEntries(Object.entries(colors).map(([name, color]) => [name, { color, light: mix(color, share) }]))
} exports.default = makeShades;

 function darkest(colors) {
  let found
  let sum = Infinity
  for (const key in colors) {
    const total = (colors[key].match(/[\da-f]{2}/gi) || []).reduce((all, part) => all + parseInt(part, 16), 0)
    if (total < sum) [found, sum] = [key, total]
  }
  return found
} exports.darkest = darkest;
