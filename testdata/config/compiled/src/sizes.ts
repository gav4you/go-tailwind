export const small = '1px'
export const large = `${2 ** 3}px`
export const sizes = new Map([
  ['small', small],
  ['large', large],
])
export function names() {
  return Array.prototype.slice.call(sizes.keys()).concat(Array.from(sizes.keys()))
}
export const list = [...sizes.entries()].map(([key, value]) => `${key}: ${value}`)
