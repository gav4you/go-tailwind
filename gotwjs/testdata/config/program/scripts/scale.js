'use strict'
exports.round = (n, digits = 3) => Math.round(n * 10 ** digits) / 10 ** digits

exports.scale = ({ steps, from, ratio }) => {
  const sizes = {}
  let power = from
  for (const step of steps) {
    const size = ratio ** power++
    sizes[step] = [size + 'rem', { lineHeight: String(size > 1.4 ? 1.2 : 1.5) }]
  }
  return sizes
}

const parse = (hex) => {
  const n = parseInt(hex.slice(1), 16)
  return [n >> 16, (n >> 8) & 255, n & 255]
}

exports.mix = function (a, b, weight) {
  const [from, to] = [a, b].map(parse)
  return '#' + from.map((c, i) => Math.round(c + (to[i] - c) * weight).toString(16).padStart(2, '0')).join('')
}
