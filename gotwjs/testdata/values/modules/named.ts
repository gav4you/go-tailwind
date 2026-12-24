export const xl = 'named'
export function md() { return 'function' }
export { helper as sm, type Unused } from './more'
class Lg {}
export { Lg as lg }
export { md as default }
export * from './more'
export const { one, b: { c }, ...rest } = { one: 1, b: { c: 2 }, z: 3, y: 4 }
export type Name = string
export interface Unused {}
