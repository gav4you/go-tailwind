import { b } from './cycle-b'
export const cycle = () => ['a', b()]
export const name = 'a'
