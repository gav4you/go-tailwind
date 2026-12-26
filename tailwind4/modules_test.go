package tailwind4

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
)

// TestLoadModule has what the projects in testdata/tailwind4/projects can't
// have, because npm knows it in another way or not at all.
func TestLoadModule(t *testing.T) {
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		// Plugins by name, in a file that has no functions
		"named.json": `{
			"theme": { "colors": { "gray": { "300": "#ccc", "700": "#777" } } },
			"plugins": ["@tailwindcss/aspect-ratio", ["@tailwindcss/typography", { "className": "text" }]]
		}`,
		"unnamed.json": `{ "plugins": ["preline"] }`,
		// It uses the one that is written in Go
		"node_modules/@tailwindcss/aspect-ratio/index.js": "throw new Error('not this one')",
		"requires.cjs": "module.exports = { plugins: [require('@tailwindcss/aspect-ratio')] }",
		"async.mjs":    "const { a } = await import('./a.js')\nexport default { theme: { a } }",
		"promise.mjs":  "export default { theme: { extend: { spacing: async () => ({}) } } }",
		// In versions of Node that run this file, Tailwind crashes at all that a file
		// exports. With the others the theme has it.
		"all.ts":  "import * as colors from './part.js'\nexport default { theme: { extend: { colors } } }",
		"part.js": "export const brand = '#123'\nexport const DEFAULT = '#456'",
		// Only jiti finds colors.red, but Node ends before it runs the file
		"async-red.mjs": "import * as colors from 'tailwindcss/colors'\nconst f = async () => colors.red[500]\nf()\nexport default {}",
		"name.js":       "module.exports = { plugins: ['@tailwindcss/forms'] }",
		"options.js":    "module.exports = { plugins: [['preline', {}]] }",
		"presets.js":    "module.exports = { presets: [require('./empty.js'), undefined] }",
		"preset.js":     "module.exports = { presets: require('./empty.js') }",
		"files.js":      "module.exports = { content: ['a.html', 5] }",
		"empty.js":      "",
		"number.js":     "module.exports = 1",
	} {
		path := filepath.Join(folder, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for css, want := range map[string]string{
		`@config "./named.json";`:                    ".text-a\\:flex :is(:where(a)",
		`@config "./requires.cjs";`:                  "--tw-aspect-w: 1;",
		`@plugin "@tailwindcss/aspect-ratio";`:       "--tw-aspect-w: 1;",
		`@config "./unnamed.json";`:                  `error: There is no plugin "preline" in Go, only @tailwindcss/aspect-ratio, `,
		`@config "./async.mjs";`:                     "error: async.mjs:1:15: ",
		`@config "./promise.mjs";`:                   "error: a plugin has a promise where Tailwind needs a plain value",
		`@config "./all.ts";`:                        ".bg-brand {\n  background-color: #123;",
		`@config "./async-red.mjs";`:                 "error: async-red.mjs:2:33: tailwindcss/colors.red can't be read",
		`@config "./name.js";`:                       "error: Error in the config file/plugin/preset. The `plugins` key contains the text \"@tailwindcss/forms\" and not a plugin. The plugin itself is require(\"@tailwindcss/forms\").",
		`@config "./options.js";`:                    "error: Error in the config file/plugin/preset. The `plugins` key contains the text \"preline\" and not a plugin.",
		`@config "./presets.js";`:                    "error: Error in the config file/plugin/preset. The `presets` key contains something that is not a config: undefined",
		`@config "./preset.js";`:                     "error: Error in the config file/plugin/preset. The `presets` key must be a list.",
		`@config "./files.js";`:                      "error: Error in the config file/plugin/preset. The `content` key must be a list of files.",
		`@config "./number.js";`:                     "error: number.js: the file exports no config",
		`@plugin "./number.js";`:                     "error: number.js: the file exports no plugin",
		`@plugin "./named.json";`:                    "error: named.json: the file exports no plugin",
		`@config "./empty.js"; @tailwind utilities;`: ".flex {",
		`@config "./no.js";`:                         "error: Can't resolve './no.js' in '",
		`@plugin "preline";`:                         "error: Can't resolve 'preline' in '",
	} {
		var got string
		c, err := Compile(css+" @tailwind utilities;", Options{Base: folder, LoadModule: LoadModule})
		if err == nil {
			got, err = c.Build([]string{"aspect-w-1", "text-a:flex", "flex", "bg-brand"})
		}
		if err != nil {
			got = "error: " + strings.ReplaceAll(err.Error(), folder+string(filepath.Separator), "")
		}
		if !strings.Contains(got, want) {
			t.Errorf("%s:\n%s\nwant %s", css, got, want)
		}
		var needsEngine *tailwind.UnsupportedError
		if errors.As(err, &needsEngine) != strings.Contains(css, "async") {
			t.Errorf("%s: the error is a %T", css, err)
		}
	}
}

// TestDarkMode has the settings for dark: that a config can have, and what Tailwind
// makes of them. It passes over the wrong ones, some of them with a warning.
func TestDarkMode(t *testing.T) {
	const media = "@media (prefers-color-scheme: dark) {\n  .dark\\:flex {"
	for setting, want := range map[string]string{
		`"media"`:                             media,
		`"class"`:                             ".dark\\:flex:is(.dark *) {",
		`["class", ".night"]`:                 ".dark\\:flex:is(.night *) {",
		`"selector"`:                          ".dark\\:flex:where(.dark, .dark *) {",
		`["selector", ".night"]`:              ".dark\\:flex:where(.night, .night *) {",
		`["variant", "&:is(.night *)"]`:       ".dark\\:flex:is(.night *) {",
		`["variant", ["&.night", ".dark"]]`:   media,
		`["variant", { "&.night": "@slot" }]`: media,
		`["variant", 5]`:                      media,
		`["variant"]`:                         media,
		`[]`:                                  media,
	} {
		config := filepath.Join(t.TempDir(), "config.js")
		if err := os.WriteFile(config, []byte("module.exports = { darkMode: "+setting+" }"), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := Compile(`@config "./config.js"; @tailwind utilities;`, Options{Base: filepath.Dir(config), LoadModule: LoadModule})
		if err != nil {
			t.Fatal(err)
		}
		if css, err := c.Build([]string{"dark:flex"}); err != nil || !strings.Contains(css, want) {
			t.Errorf("%s: %v\n%s\nwant %s", setting, err, css, want)
		}
	}
}
