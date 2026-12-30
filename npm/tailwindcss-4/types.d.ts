// The types of configs and plugins in JavaScript, as in the package tailwindcss 4 (MIT,
// Copyright Tailwind Labs, Inc.)

export interface NamedUtilityValue {
  kind: 'named'
  value: string
  fraction: string | null
}

export interface PluginUtils {
  theme: (keypath: string, defaultValue?: any) => any
  colors: Record<string, any>
}

export type ResolvableTo<T> = T | ((utils: PluginUtils) => T)
export type ThemeValue = ResolvableTo<Record<string, unknown>> | null | undefined
export type ThemeConfig = Record<string, ThemeValue> & { extend?: Record<string, ThemeValue> }
export type ContentFile = string | { raw: string; extension?: string }
export type DarkModeStrategy = false | 'media' | 'class' | ['class', string] | 'selector' | ['selector', string] | ['variant', string | string[]]

export interface Config {
  presets?: Config[]
  theme?: ThemeConfig
  plugins?: PluginsConfig
  content?: ContentFile[] | { relative?: boolean; files: ContentFile[] }
  darkMode?: DarkModeStrategy
  prefix?: string
  blocklist?: string[]
  important?: boolean | string
  future?: 'all' | Record<string, boolean>
  experimental?: 'all' | Record<string, boolean>
}

export type CssInJs = { [key: string]: string | string[] | CssInJs | CssInJs[] }
type Modifier = { modifier: string | null }
type Values = Record<string, string> & { __BARE_VALUE__?: (value: NamedUtilityValue) => string | undefined }

export interface PluginAPI {
  addBase(base: CssInJs): void
  addVariant(name: string, variant: string | string[] | CssInJs): void
  matchVariant<T = string>(
    name: string,
    cb: (value: T | string, extra: Modifier) => string | string[],
    options?: { values?: Record<string, T>; sort?(a: { value: T | string } & Modifier, b: { value: T | string } & Modifier): number },
  ): void
  addUtilities(utilities: Record<string, CssInJs | CssInJs[]> | Record<string, CssInJs | CssInJs[]>[], options?: {}): void
  matchUtilities(
    utilities: Record<string, (value: string, extra: Modifier) => CssInJs | CssInJs[]>,
    options?: Partial<{ type: string | string[]; supportsNegativeValues: boolean; values: Values; modifiers: 'any' | Record<string, string> }>,
  ): void
  addComponents(utilities: Record<string, CssInJs> | Record<string, CssInJs>[], options?: {}): void
  matchComponents(
    utilities: Record<string, (value: string, extra: Modifier) => CssInJs>,
    options?: Partial<{ type: string | string[]; supportsNegativeValues: boolean; values: Values; modifiers: 'any' | Record<string, string> }>,
  ): void
  theme(path: string, defaultValue?: any): any
  config(path?: string, defaultValue?: any): any
  prefix(className: string): string
}

export type PluginFn = (api: PluginAPI) => void
export type PluginWithConfig = { handler: PluginFn; config?: Config }
export type PluginWithOptions<T> = { (options?: T): PluginWithConfig; __isOptionsFunction: true }
export type Plugin = PluginFn | PluginWithConfig | PluginWithOptions<any>
export type PluginsConfig = Plugin[]
