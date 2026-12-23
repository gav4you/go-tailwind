// What a file exports from others goes where it first imports them.
import './dir/file'
export const first = 1
export * from './module'
export { fromTs as renamed } from './dir/file'
export * as cjs from './cjs'
export { one as again } from './module'
export const last = 2
