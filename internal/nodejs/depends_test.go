package nodejs

import (
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gav4you/go4wind/internal/jsmodule"
)

// TestDependsOn checks what a build that waits for changes is told about a config: the files
// that it imports, and the environment variables that it asks for.
func TestDependsOn(t *testing.T) {
	node := Node{cmp.Or(os.Getenv(Variable), "node")}
	if _, err := exec.LookPath(node[0]); err != nil {
		t.Skip("needs Node: ", err)
	}
	for _, test := range []struct {
		name      string
		files     map[string]string // the config has the name config
		want      []string
		variables []string
	}{{
		name: "require",
		files: map[string]string{
			"config.js":  "const { red } = require('./colors')\nmodule.exports = { red, brand: process.env.BRAND_1 }",
			"colors.js":  "exports.red = require('./red.json').red",
			"red.json":   `{"red": "#f00"}`,
			"unused.cjs": "",
		},
		want:      []string{"colors.js", "config.js", "red.json"},
		variables: []string{"BRAND_1"},
	}, {
		name: "import",
		files: map[string]string{
			"config.mjs":                        "import { red } from './colors.mjs'\nimport 'package'\nexport { brand } from './brand.mjs'\nexport default { red }",
			"colors.mjs":                        "import './config.mjs'\nexport const red = '#f00'",
			"brand.mjs":                         "const { BRAND_2, BRAND_3: other = '' } = process.env\nexport const brand = BRAND_2 + other",
			"node_modules/package.js":           "import '../unused.mjs'",
			"node_modules/package/a.mjs":        "",
			"node_modules/package/package.json": `{"type": "module", "exports": "./a.mjs"}`,
			"unused.mjs":                        "",
		},
		want:      []string{"brand.mjs", "colors.mjs", "config.mjs"},
		variables: []string{"BRAND_2", "BRAND_3"},
	}, {
		name: "TypeScript",
		files: map[string]string{
			"config.ts": "import { red } from './colors'\nimport type { Config } from './types'\nexport default { red, set: 'BRAND_4' in process.env } satisfies Config",
			"colors.ts": "export const red: string = process.env.BRAND_5 ?? '#f00'",
			"types.ts":  "export type Config = { red: string, set: boolean }",
		},
		want:      []string{"colors.ts", "config.ts"},
		variables: []string{"BRAND_4", "BRAND_5"},
	}} {
		t.Run(test.name, func(t *testing.T) {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			config := ""
			for name, text := range test.files {
				file := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				if name == "config"+filepath.Ext(name) {
					config = file
				}
			}
			before := jsmodule.Variables()
			var got []string
			_, err = node.runConfig(config, func(name string) ([]byte, error) {
				if rel, err := filepath.Rel(dir, name); err == nil && !slices.Contains(got, rel) {
					got = append(got, rel)
				}
				return os.ReadFile(name)
			})
			if err != nil {
				t.Fatal(err)
			}
			slices.Sort(got)
			if !slices.Equal(got, test.want) {
				t.Errorf("the config depends on %v, want %v", got, test.want)
			}
			asked := slices.DeleteFunc(jsmodule.Variables(), func(name string) bool { return slices.Contains(before, name) })
			slices.Sort(asked)
			for _, name := range test.variables {
				if !slices.Contains(asked, name) {
					t.Errorf("the config asks for %s, but only for %v it says so", name, asked)
				}
			}
			if len(asked) > len(test.variables)+3 {
				t.Errorf("too many variables: %v", asked)
			}
		})
	}
}
