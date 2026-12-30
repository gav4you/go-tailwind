import type { Plugin } from 'vite'

export interface PluginOptions {
  /** Whether to optimize and minify the CSS of a production build, or `{ minify: false }` to only optimize it. */
  optimize?: boolean | { minify?: boolean }
  /** The program, or a list of it and its arguments. The default is the one of this package. */
  command?: string | string[]
}

/** The plugin for Vite, in place of `@tailwindcss/vite`. */
export default function tailwindcss(options?: PluginOptions): Plugin
