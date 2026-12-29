import type { Config, PluginFn, PluginWithConfig, PluginWithOptions } from './types'

declare function createPlugin(handler: PluginFn, config?: Partial<Config>): PluginWithConfig
declare namespace createPlugin {
  var withOptions: <T>(pluginFunction: (options?: T) => PluginFn, configFunction?: (options?: T) => Partial<Config>) => PluginWithOptions<T>
}
export { createPlugin as default }
