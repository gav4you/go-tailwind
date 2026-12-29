import type { AcceptedPlugin, PluginCreator } from 'postcss'

/** Takes rules out of other rules, as in Sass or with another plugin that you name. */
declare const nesting: PluginCreator<AcceptedPlugin | string | Record<string, never>>
export = nesting
