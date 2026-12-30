package upgrade

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// recordedSheet is a stylesheet and what some of the tool's plugins for PostCSS make of it.
type recordedSheet struct {
	Test    string
	V3      *bool
	Plugins []struct {
		Name           string
		Design         *int
		UserConfig     json.RawMessage
		NewPrefix      string
		Layers         []string
		ConfigFilePath string
	}
	Input, Result string
}

// TestStylesheets runs the tests of Tailwind's upgrade tool for the changes to stylesheets.
func TestStylesheets(t *testing.T) {
	var data struct {
		Designs     []string
		Stylesheets []recordedSheet
	}
	read(t, "upgrade-parts", &data)

	none := func(f func(s *sheet)) func(s *sheet, o options) error {
		return func(s *sheet, _ options) error { f(s); return nil }
	}
	with := func(f func(s *sheet, o options)) func(s *sheet, o options) error {
		return func(s *sheet, o options) error { f(s, o); return nil }
	}
	steps := map[string]func(s *sheet, o options) error{
		"sortBuckets": none((*sheet).sortBuckets),
		"formatNodes": (*sheet).format,
		"@tailwindcss/upgrade/mark-pretty": none(func(s *sheet) {
			each(s.root, "tw-format", func(n *tailwind.Node) { mark(n).pretty = true })
		}),
		"migrateAtApply":            with((*sheet).changeApply),
		"migrateAtLayerUtilities":   (*sheet).makeUtilities,
		"migrateImport":             with((*sheet).nameFiles),
		"migrateMediaScreen":        with((*sheet).changeScreens),
		"migrateMissingLayers":      none((*sheet).addLayers),
		"migratePreflight":          with((*sheet).keepBorders),
		"migrateTailwindDirectives": with((*sheet).importTailwind),
		"migrateThemeToVar":         with((*sheet).changeTheme),
		"migrateVariantsDirective":  with((*sheet).changeVariants),
		"migrateContents":           (*sheet).change,
	}
	used := map[string]int{}
	for i, r := range data.Stylesheets {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			s := &sheet{file: "/project/test.css", root: tailwind.ParseCSS(r.Input)}
			for _, p := range r.Plugins {
				step := steps[p.Name]
				if step == nil {
					t.Fatalf("no step for %s", p.Name)
				}
				used[p.Name]++
				o := options{
					from3: r.V3 == nil || *r.V3, prefix: p.NewPrefix, config: p.ConfigFilePath, asTheTool: true,
					exists: func(path string) bool { return path == "/project/fixtures/test.css" },
				}
				if p.Design != nil {
					uo := tailwind4.UpgradeOptions{From3: o.from3}
					if string(p.UserConfig) != "null" && p.UserConfig != nil {
						o.hasConfig = true
						uo.Config = configOf(t, p.UserConfig)
						prefix, _ := uo.Config.Get("prefix")
						uo.Prefix, _ = prefix.(string)
					}
					c, err := tailwind4.Compile(data.Designs[*p.Design], tailwind4.Options{})
					if err != nil {
						t.Fatal(err)
					}
					o.u = c.Upgrader(uo)
				}
				for _, layer := range p.Layers {
					s.parents = append(s.parents, connection{&sheet{}, []string{layer}})
				}
				if err := step(s, o); err != nil {
					t.Fatal(err)
				}
			}
			if got := tailwind.Format(s.root); got != r.Result {
				t.Errorf("%s\n--- input\n%s\n--- got\n%s\n--- want\n%s", r.Test, r.Input, got, r.Result)
			}
		})
	}
	names := []string{}
	for name := range steps {
		if used[name] == 0 {
			t.Errorf("no test of %s", name)
		}
		names = append(names, fmt.Sprint(name, " ", used[name]))
	}
	slices.Sort(names)
	t.Log(names)
}

// configOf reads a config that is written as JSON.
func configOf(t *testing.T, text []byte) *tailwind.Obj {
	t.Helper()
	reader := &tailwind.JSReader{ReadFile: func(string) ([]byte, error) { return text, nil }}
	config, err := reader.Config("/config.json")
	if err != nil {
		t.Fatal(err)
	}
	return config
}
