import type { LoaderContext } from 'webpack'

declare namespace loader {
  interface LoaderOptions {
    /** The folder of the project, if it isn't the working directory. */
    base?: string
    /** Whether to optimize and minify the CSS, or `{ minify: false }` to only optimize it. */
    optimize?: boolean | { minify?: boolean }
    /** The program, or a list of it and its arguments. The default is the one of this package. */
    command?: string | string[]
  }
  /** The plugin for Rsbuild, in place of `@rsbuild/plugin-tailwindcss`. */
  function pluginTailwindcss(options?: LoaderOptions): { name: string; setup(api: any): void }
}

/** The loader for webpack, Rspack and Turbopack, in place of `@tailwindcss/webpack` and `@tailwindcss/turbopack`. */
declare function loader(this: LoaderContext<loader.LoaderOptions>, css: string): void
export = loader
