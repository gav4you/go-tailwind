/** What to build. Paths start from the folder that the program runs in, `process.cwd()`. */
export interface BuildOptions {
  /** The input CSS. Without it and `css`, only Tailwind's own styles. */
  input?: string
  /** The text of the input CSS, in place of a file. Paths in it start from `input` if that is there too, and otherwise from `dir`. */
  css?: string
  /** The folder of the project, in which class names are looked for. The default is `process.cwd()`. */
  dir?: string
  /** The version of Tailwind, if the stylesheet doesn't tell it. */
  version?: 3 | 4
  /** The config for Tailwind 3, if it isn't in `dir`. */
  config?: string
  /** For Tailwind 3: the patterns of the files with class names, in place of those in the config. */
  content?: string[]
  /** Class names, in place of those in files. */
  classes?: string[]
  /** Make the stylesheet small, for production. */
  minify?: boolean
  /** Only rewrite new CSS for the browsers that Tailwind 4 supports. */
  optimize?: boolean
  /** Older browsers in which the stylesheet has to work as well, each with its oldest version: `['chrome 99', 'safari 15.4']`. */
  browsers?: string[]
  /** Return a source map too. Only for Tailwind 4. */
  sourceMap?: boolean
}

export interface BuildResult {
  css: string
  /** The source map as JSON, if `sourceMap` is set. */
  map?: string
  /** The files that were searched for class names. */
  files: string[]
  /** The other files that the stylesheet comes from: the input CSS, what it imports, the config and plugins. */
  inputs: string[]
  /** The version of Tailwind: 3 or 4. */
  version: 3 | 4
  warnings: string[]
}

/**
 * Builds a stylesheet, as the command `go4wind` does. With the same options, a later
 * call only does again what changed since the last one.
 *
 * For a mistake in a stylesheet, the error has its `file`, `line` and `column`.
 */
export function build(options?: BuildOptions): Promise<BuildResult>

/** Makes CSS small and rewrites what is new in it, as Tailwind 4 does for production. */
export function optimize(css: string, options?: { minify?: boolean; browsers?: string[] }): string

export interface CompileOptions {
  /** The folder of the stylesheet, from which the paths in it start. */
  base?: string
  /** The file of the stylesheet, for messages and source maps. */
  from?: string
  /** What to add for older browsers, with the bits of `Polyfills` in the package tailwindcss. The default is all. */
  polyfills?: number
  /** Change addresses in imported stylesheets so that they start from `base`. */
  rebaseUrls?: boolean
  /** Returns a stylesheet that this one imports. Without it, files are looked for as Tailwind's command does. */
  loadStylesheet?(id: string, base: string): Promise<{ path: string; base: string; content: string }>
  /** Returns the path of the file with a plugin or a config, and what it exports as `module`. That is only used if go4wind can't read the file itself. */
  loadModule?(id: string, base: string, resourceHint?: 'plugin' | 'config'): Promise<{ path: string; base?: string; module?: unknown }>
  /** Returns the path for a name, or nothing to have it looked for as usual. */
  resolve?(name: { kind: 'css' | 'js'; name: string; base: string }): Promise<string | undefined>
}

export interface Compiler {
  /** Where the stylesheet says to look for class names. */
  sources: { base: string; pattern: string; negated: boolean }[]
  root: { base: string; pattern: string } | 'none' | null
  /** What of Tailwind it uses, with the bits of `Features` in the package tailwindcss. */
  features: number
  /** The files that were read for it. */
  files: string[]
  warnings: string[]
  /** Returns the CSS for all class names that it was given so far. */
  build(classes: Iterable<string>): string
  /** Returns the source map of the last CSS. It needs `from`. */
  buildSourceMap(): SourceMap
}

/** A source map, before it is written as text. Lines start at 1 and columns at 0. */
export interface SourceMap {
  file: string | null
  sources: SourceFile[]
  mappings: {
    name: string | null
    /** Where the CSS comes from. */
    originalPosition: { source: SourceFile; line: number; column: number } | null
    generatedPosition: { line: number; column: number }
  }[]
}
export interface SourceFile {
  url: string | null
  content: string | null
  ignore: boolean
}

/** Returns the text of a `.map` file. */
export function writeSourceMap(map: SourceMap): string

/** A part of a stylesheet. */
export type AstNode =
  | { kind: 'rule'; selector: string; nodes: AstNode[] }
  | { kind: 'at-rule'; name: string; params: string; nodes: AstNode[] }
  | { kind: 'declaration'; property: string; value: string | undefined; important: boolean }
  | { kind: 'comment'; value: string }

/** Compiles a stylesheet for Tailwind 4, for programs that find the class names themselves. */
export function compile(css: string, options?: CompileOptions): Promise<Compiler>
/** The same for a stylesheet that is a list of its parts. Then `build` returns such a list too. */
export function compile(nodes: AstNode[], options?: CompileOptions): Promise<Omit<Compiler, 'build'> & { build(classes: Iterable<string>): AstNode[] }>

/** Loads the config or the plugin in a file as Tailwind 4 does, also in TypeScript. */
export function loadModule(file: string): Promise<unknown>

export interface DesignSystem {
  theme: {
    prefix: string | null
    size: number
    values: Map<string, { value: string; options: number }>
    keyframes: Set<AstNode>
    entries(): IterableIterator<[name: string, { value: string; options: number }]>
    get(names: string[]): string | null
    getKeyframes(): AstNode[]
    /** Returns the names in a namespace such as `--color`: `['red-500', …]`. */
    keysInNamespaces(namespaces: Iterable<string>): string[]
    namespace(namespace: string): Map<string | null, string>
    /** Returns the CSS for a name in one of the namespaces, such as `var(--color-red-500)`. */
    resolve(name: string | null, namespaces: string[], options?: number): string | null
    resolveValue(name: string | null, namespaces: string[]): string | null
    resolveWith(name: string, namespaces: string[], nested?: string[]): [css: string, nested: Record<string, string>] | null
  }
  getClassOrder(classes: string[]): [name: string, order: bigint | null][]
  getClassList(): [name: string, { modifiers: string[] }][]
  getVariants(): {
    name: string
    isArbitrary: boolean
    values: string[]
    hasDash: boolean
    selectors(options?: { value?: string; modifier?: string }): string[]
  }[]
  getVariantOrder(): Map<object, number>
  parseCandidate(name: string): any[]
  parseVariant(name: string): any
  printCandidate(candidate: object): string
  printVariant(variant: object): string
  compileAstNodes(candidate: object, flags?: number): { node: any; propertySort: { order: number[]; count: number } }[]
  resolveThemeValue(path: string, inline?: boolean): string | undefined
  canonicalizeCandidates(classes: string[], options?: { rem?: number; collapse?: boolean; logicalToPhysical?: boolean }): string[]
  candidatesToCss(classes: string[]): (string | null)[]
  candidatesToAst(classes: string[]): any[][]
  storage: Record<symbol, unknown>
}

/** Returns what a stylesheet for Tailwind 4 knows about classes, for editors, linters and the like. */
export function loadDesignSystem(css: string, options?: CompileOptions): Promise<DesignSystem>

export interface SourceEntry {
  base: string
  pattern: string
  negated?: boolean
}
export interface GlobEntry {
  base: string
  pattern: string
}
export interface ChangedContent {
  file?: string
  content?: string
  extension: string
}
export interface CandidateWithPosition {
  candidate: string
  position: number
}

/** Finds class names in files, as Tailwind 4 does. */
export class Scanner {
  constructor(options: { sources?: SourceEntry[] })
  /** Returns the class names in all files. */
  scan(): string[]
  /** Returns the class names in these files or texts that are new. */
  scanFiles(input: ChangedContent[]): string[]
  getCandidatesWithPositions(input: ChangedContent): CandidateWithPosition[]
  get files(): string[]
  get scannedFiles(): string[]
  get globs(): GlobEntry[]
  get normalizedSources(): GlobEntry[]
}
