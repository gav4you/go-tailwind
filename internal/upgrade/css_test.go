package upgrade

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
					exists: func(path string) bool { return filepath.ToSlash(path) == "/project/fixtures/test.css" },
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

// TestRandomStylesheets compares all changes to a stylesheet with what the tool makes of it.
func TestRandomStylesheets(t *testing.T) {
	var data struct {
		Kinds []struct {
			Design    *string
			Config    json.RawMessage
			NewPrefix string
			Root, V4  bool
			Migration *struct {
				Sources []struct{ Base, Pattern string }
				Plugins []struct {
					Base, Path string
					Options    json.RawMessage
				}
				CSS string
			}
		}
		Layers [][]string
		Cases  [][4]json.RawMessage
	}
	read(t, cmp.Or(os.Getenv("UPGRADE_STYLESHEETS"), "upgrade-stylesheets"), &data)

	all := make([]options, len(data.Kinds))
	for i, kind := range data.Kinds {
		o := options{from3: !kind.V4, prefix: kind.NewPrefix, asTheTool: true, exists: func(string) bool { return false }}
		uo := tailwind4.UpgradeOptions{From3: o.from3}
		if kind.Config != nil {
			o.hasConfig, o.config = true, "/project/tailwind.config.js"
			uo.Config = configOf(t, kind.Config)
			prefix, _ := uo.Config.Get("prefix")
			uo.Prefix, _ = prefix.(string)
		}
		if kind.Design != nil {
			c, err := tailwind4.Compile(*kind.Design, tailwind4.Options{})
			if err != nil {
				t.Fatal(err)
			}
			o.u = c.Upgrader(uo)
		}
		if m := kind.Migration; m != nil {
			o.css = &configCSS{css: m.CSS}
			for _, source := range m.Sources {
				o.css.sources = append(o.css.sources, tailwind4.Source{Base: source.Base, Pattern: source.Pattern})
			}
			for _, p := range m.Plugins {
				values := plugin{path: p.Path, base: p.Base}
				if string(p.Options) != "null" {
					for name, value := range configOf(t, p.Options).All() {
						values.options = append(values.options, option{name, value})
					}
				}
				o.css.plugins = append(o.css.plugins, values)
			}
		}
		all[i] = o
	}

	failed, wrong := 0, 0
	for _, r := range data.Cases {
		var input string
		var kind, layers int
		var want *string
		for i, at := range []any{&input, &kind, &layers, &want} {
			unmarshal(t, r[i], at)
		}
		s := &sheet{file: "/project/css/app.css", isRoot: data.Kinds[kind].Root}
		if len(data.Layers[layers]) > 0 {
			s.parents = []connection{{&sheet{}, data.Layers[layers]}}
		}
		o := all[kind]
		var err error
		if s.root, err = parse(input); err == nil {
			err = s.change(o)
		}
		if err == nil {
			err = s.arrange(o)
		}
		got := ""
		if err == nil {
			got = tailwind.Format(s.root)
		}
		switch {
		case want == nil:
			if failed++; err == nil && testing.Verbose() {
				t.Logf("the tool fails, and this doesn't:\n%s", input)
			}
		case err != nil:
			t.Errorf("%v\n%s", err, input)
			wrong++
		case got != *want:
			t.Errorf("project %d, layers %v\n--- input\n%s\n--- got\n%s\n--- want\n%s", kind, data.Layers[layers], input, got, *want)
			wrong++
		}
		if wrong > 20 {
			t.Fatal("and more")
		}
	}
	t.Logf("%d stylesheets, the tool fails for %d", len(data.Cases), failed)
}
