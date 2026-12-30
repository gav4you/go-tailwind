export interface Options {
  /** The folder of the project. The default is `root` of Bun, `absWorkingDir` of esbuild, or the working directory. */
  base?: string
  /** Whether to optimize and minify the CSS, or `{ minify: false }` to only optimize it. Bun minifies it by itself. */
  optimize?: boolean | { minify?: boolean }
  /** The program, or a list of it and its arguments. The default is the one of this package. */
  command?: string | string[]
}

/** A plugin for the bundler of Bun and for esbuild. */
export interface Plugin {
  name: string
  setup(build: any): void | Promise<void>
}

/** Makes the plugin with options. */
export function withOptions(options?: Options): Plugin

/** The plugin, in place of `bun-plugin-tailwind`. */
declare const tailwind: Plugin
export default tailwind
