import type { AstNode, Compiler, DesignSystem, SourceMap as DecodedSourceMap } from 'go4wind'
import type { Polyfills } from 'tailwindcss'

export { Features, Polyfills } from 'tailwindcss'

export type Resolver = (id: string, base: string) => Promise<string | false | undefined>

export interface CompileOptions {
  base: string
  from?: string
  onDependency: (path: string) => void
  shouldRewriteUrls?: boolean
  polyfills?: Polyfills
  customCssResolver?: Resolver
  customJsResolver?: Resolver
}

export interface SourceMap {
  readonly raw: string
  readonly inline: string
  comment(url: string): string
}

export declare const env: { DEBUG: boolean }
export declare function compile(css: string, options: CompileOptions): Promise<Compiler>
export declare function compileAst(nodes: AstNode[], options: CompileOptions): Promise<Omit<Compiler, 'build'> & { build(candidates: string[]): AstNode[] }>
export declare function __unstable__loadDesignSystem(css: string, options: { base: string }): Promise<DesignSystem>
export declare function loadModule(id: string, base: string, onDependency: (path: string) => void, customJsResolver?: Resolver): Promise<{ path: string; base: string; module: any }>
export declare function optimize(input: string, options?: { file?: string; minify?: boolean; map?: string }): { code: string; map: string | undefined }
export declare function rewriteUrlsInAst(options: { ast: AstNode[]; base: (node: AstNode) => string | null; root: string }): Promise<void>
export declare function normalizePath(path: string): string
export declare function toSourceMap(map: string | DecodedSourceMap): SourceMap
export declare class Instrumentation implements Disposable {
  constructor(shouldReport?: boolean, defaultFlush?: (message: string) => undefined)
  hit(label: string): void
  start(label: string): void
  end(label: string): void
  span<T>(label: string, fn: () => T): T
  reset(): void
  report(flush?: (message: string) => undefined): void
  [Symbol.dispose](): void
}
