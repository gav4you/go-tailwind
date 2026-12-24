package tailwind

// Custom @layer blocks: ports of tailwindcss 3.4.17 (MIT)
// src/lib/normalizeTailwindDirectives.js and of collectLayerPlugins and
// extractVariantAtRules in src/lib/setupContextUtils.js.

// tailwindImports are the @import params Tailwind reads as @tailwind
// directives itself, whatever runs before it.
var tailwindImports = map[string]string{
	"tailwindcss/base":       "base",
	"tailwindcss/components": "components",
	"tailwindcss/utilities":  "utilities",
	"tailwindcss/screens":    "variants",
	"tailwindcss/variants":   "variants",
}

// normalizeTailwindDirectives turns @import "tailwindcss/base" and its
// siblings into @tailwind directives, and refuses a @layer whose @tailwind
// directive is missing.
func (c *Context) normalizeTailwindDirectives(root *Node) {
	directives := map[string]bool{}
	var layers []*Node
	root.WalkAtRules(func(n *Node) {
		if n.Name == "import" {
			if q := len(n.Params) - 1; q > 0 && (n.Params[0] == '"' || n.Params[0] == '\'') && n.Params[q] == n.Params[0] {
				if layer, ok := tailwindImports[n.Params[1:q]]; ok {
					n.Name, n.Params = "tailwind", layer
				}
			}
		}
		switch n.Name {
		case "tailwind":
			if n.Params == "screens" {
				n.Params = "variants"
			}
			directives[n.Params] = true
		case "layer":
			layers = append(layers, n)
		case "responsive", "variants":
			c.warnAt(n, "The `@%s` directive has been deprecated in Tailwind CSS v3.0. Use `@layer utilities` or `@layer components` instead.", n.Name)
			layers = append(layers, n)
		}
	})
	for _, n := range layers {
		if n.Name != "layer" {
			if !directives["utilities"] {
				n.fail("`@%s` is used but `@tailwind utilities` is missing.", n.Name)
			}
			continue
		}
		switch n.Params {
		case "base", "components", "utilities":
			if !directives[n.Params] {
				n.fail("`@layer %s` is used but no matching `@tailwind %s` directive is present.", n.Params, n.Params)
			}
		}
	}
}

// collectLayerPlugins takes the @layer base, components and utilities blocks
// out of the sheet, wherever they are, and returns their children as plugins:
// from then on they are generated, sorted, varied and applied like the rules
// a plugin adds. Other @layer rules are native cascade layers and stay.
func collectLayerPlugins(root *Node) []Plugin {
	for _, n := range root.Nodes {
		if n.Type == AtRuleNode && (n.Name == "responsive" || n.Name == "variants") {
			n.Name, n.Params = "layer", "utilities"
		}
	}
	var plugins []Plugin
	root.WalkAtRules(func(layer *Node) {
		if layer.Name != "layer" {
			return
		}
		extractVariantAtRules(layer)
		var add func(api *PluginAPI, n *Node)
		switch layer.Params {
		case "base":
			add = func(api *PluginAPI, n *Node) { api.AddBase(n) }
		case "components":
			add = func(api *PluginAPI, n *Node) {
				api.AddComponents(n, &UtilOptions{PreserveSource: true})
			}
		case "utilities":
			add = func(api *PluginAPI, n *Node) {
				api.AddUtilities(n, &UtilOptions{RespectImportant: true, PreserveSource: true})
			}
		default:
			return
		}
		if !layer.HasBody {
			// Tailwind stops here too, with "layerRule.nodes is not iterable".
			layer.fail("`@layer %s` needs a block: Tailwind's own layers cannot be declared with a statement.", layer.Params)
		}
		for _, n := range layer.Nodes {
			plugins = append(plugins, func(api *PluginAPI) { add(api, n) })
		}
		layer.Remove()
	})
	return plugins
}

// extractVariantAtRules unwraps the deprecated @responsive and @variants
// blocks inside a layer.
func extractVariantAtRules(node *Node) {
	node.WalkAtRules(func(n *Node) {
		if n.Name == "responsive" || n.Name == "variants" {
			extractVariantAtRules(n)
			n.Parent.InsertBefore(n, append([]*Node{}, n.Nodes...)...)
			n.Remove()
		}
	})
}
