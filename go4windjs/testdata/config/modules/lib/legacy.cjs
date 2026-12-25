Object.defineProperty(exports, '__esModule', { value: true })
exports.colors = { legacy: '#abcdef' }
exports.default = function ({ addComponents, e }) {
  addComponents({ [`.${e('legacy/1:2')}`]: { color: 'red' } })
}
