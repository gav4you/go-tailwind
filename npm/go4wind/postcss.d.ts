import type { PluginCreator } from 'postcss'

declare namespace tailwindcss {
  interface PluginOptions {
    /** The folder of the project, if it isn't the working directory. */
    base?: string
    /** For Tailwind 3: the path of the config, if it isn't in that folder. */
    config?: string
    /** For Tailwind 4: whether to optimize and minify the CSS, or `{ minify: false }` to only optimize it. */
    optimize?: boolean | { minify?: boolean }
    /** For Tailwind 4: whether addresses in imported stylesheets are changed to start from this one. The default is `true`. */
    transformAssetUrls?: boolean
    /** The program, or a list of it and its arguments. The default is the one of this package. */
    command?: string | string[]
  }
}

/** The plugin for PostCSS, in place of `@tailwindcss/postcss` and of `tailwindcss` 3. */
declare const tailwindcss: PluginCreator<tailwindcss.PluginOptions | string>
export = tailwindcss
