import type { AstNode, CompileOptions as Go4windOptions, Compiler, DesignSystem } from 'go4wind'
import type { Config } from './types'

export type { Config, DesignSystem }

export declare const enum Features {
  None = 0,
  AtApply = 1,
  AtImport = 2,
  JsPluginCompat = 4,
  ThemeFunction = 8,
  Utilities = 16,
  Variants = 32,
  AtTheme = 64,
}

export declare const enum Polyfills {
  None = 0,
  AtProperty = 1,
  ColorMix = 2,
  All = 3,
}

export type CompileOptions = Pick<Go4windOptions, 'base' | 'from' | 'polyfills' | 'loadStylesheet' | 'loadModule'>

export declare function compile(css: string, options?: CompileOptions): Promise<Compiler>
export declare function compileAst(nodes: AstNode[], options?: CompileOptions): Promise<Omit<Compiler, 'build'> & { build(candidates: string[]): AstNode[] }>
export declare function __unstable__loadDesignSystem(css: string, options?: CompileOptions): Promise<DesignSystem>

/** Throws an error: the plugin for PostCSS is `@tailwindcss/postcss`. */
declare function tailwindcss(): never
export default tailwindcss
