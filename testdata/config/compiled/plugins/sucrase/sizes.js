"use strict";Object.defineProperty(exports, "__esModule", {value: true}); const small = '1px'; exports.small = small
 const large = `${2 ** 3}px`; exports.large = large
 const sizes = new Map([
  ['small', exports.small],
  ['large', exports.large],
]); exports.sizes = sizes
 function names() {
  return Array.prototype.slice.call(exports.sizes.keys()).concat(Array.from(exports.sizes.keys()))
} exports.names = names;
 const list = [...exports.sizes.entries()].map(([key, value]) => `${key}: ${value}`); exports.list = list
