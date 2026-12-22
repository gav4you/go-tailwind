import { fileURLToPath } from 'node:url'
import path from 'node:path'
export const name = path.basename(fileURLToPath(import.meta.url))
export const dir = path.basename(path.dirname(fileURLToPath(new URL('.', import.meta.url))))
export const before = 1
