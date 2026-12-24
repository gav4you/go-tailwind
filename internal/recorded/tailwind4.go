package recorded

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go-tailwind/tailwind"
	"github.com/gav4you/go-tailwind/tailwind4"
)

// LoadModule loads a plugin or a config, as tailwind4.LoadModule does.
type LoadModule func(tailwind4.ModuleRequest) (tailwind4.Module, error)

// Tailwind4 returns what is recorded of the compiler of Tailwind 4 in the folder
// testdata, to build with package tailwind4. The tests of that package read the
// other recordings: the scanner's, and random stylesheets.
func Tailwind4(testdata string, load LoadModule) ([]Suite, error) {
	type sheet struct{ ID, From, Base, Content string }
	type test struct {
		Test, CSS, Base, Error string
		Polyfills              *int
		JS                     bool
		Sheets                 []sheet
		Modules                []module
		Builds                 []struct {
			Candidates []string
			CSS, Error string
		}
	}
	var tests struct{ Files map[string][]test }
	if err := read(filepath.Join(testdata, "tailwind4/upstream.json.gz"), tailwind4.Version, &tests); err != nil {
		return nil, err
	}
	own := Suite{Name: OwnTests}
	for _, file := range slices.Sorted(maps.Keys(tests.Files)) {
		for _, t := range tests.Files[file] {
			// These need the functions of the test, or something that only the
			// package's own test can do: other polyfills, a stylesheet in place of
			// one that is built in, no way to load a plugin, a function as config.
			if t.JS || t.Polyfills != nil || slices.ContainsFunc(t.Sheets, func(s sheet) bool { return strings.HasPrefix(s.ID, "tailwindcss") }) ||
				strings.HasPrefix(t.Error, "No `loadModule` function") || slices.ContainsFunc(t.Modules, module.isOddConfig) {
				continue
			}
			compile := func() (*tailwind4.Compiler, error) {
				return tailwind4.Compile(t.CSS, tailwind4.Options{Base: t.Base, LoadStylesheet: func(id, base string) (tailwind4.Stylesheet, error) {
					for _, s := range t.Sheets {
						if s.ID == id && s.From == base {
							return tailwind4.Stylesheet{Content: s.Content, Base: s.Base}, nil
						}
					}
					return tailwind4.Stylesheet{}, fmt.Errorf("no stylesheet %s", id)
				}, LoadModule: func(r tailwind4.ModuleRequest) (tailwind4.Module, error) {
					for _, m := range t.Modules {
						if m.Kind == r.Kind && m.ID == r.ID && m.From == r.Base {
							return m.load(load)
						}
					}
					return tailwind4.LoadModule(r)
				}})
			}
			name := file + ": " + t.Test
			if t.Error != "" || len(t.Builds) == 0 {
				own.Cases = append(own.Cases, Case{Name: name, Error: t.Error, Build: func() (string, error) {
					_, err := compile()
					return "", withoutFolder(err)
				}})
				continue
			}
			for i, b := range t.Builds {
				c := Case{Name: name, Want: b.CSS, Error: b.Error, Build: func() (css string, err error) {
					c, err := compile()
					for j := 0; err == nil && j <= i; j++ {
						css, err = c.Build(t.Builds[j].Candidates)
					}
					return css, withoutFolder(err)
				}}
				if i > 0 {
					c.Name += fmt.Sprintf(" (build %d)", i+1)
				}
				own.Cases = append(own.Cases, c)
			}
		}
	}

	var classes classLists
	if err := read(filepath.Join(testdata, "tailwind4/classes.json.gz"), tailwind4.Version, &classes); err != nil {
		return nil, err
	}
	suites := []Suite{own}
	for _, list := range classes.Lists {
		suites = append(suites, Suite{Name: "Class names: " + list.Name, Cases: []Case{{
			Name: list.Name, Classes: list.Classes, Want: list.CSS,
			Build: func() (string, error) {
				c, err := tailwind4.Compile(`@import "tailwindcss";`, tailwind4.Options{})
				if err != nil {
					return "", err
				}
				return c.Build(list.Classes)
			},
		}}})
	}
	return suites, nil
}

// module is a plugin or config of a test.
type module struct {
	Kind                   tailwind4.ModuleKind
	ID, From, Base, Source string
}

// isOddConfig reports whether it is a config that is not an object.
func (m module) isOddConfig() bool {
	return m.Kind == tailwind4.ConfigModule && !strings.Contains(m.Source, "module.exports = {")
}

// load loads the module from a file, which has a name that sameError knows.
func (m module) load(load LoadModule) (loaded tailwind4.Module, err error) {
	folder, err := os.MkdirTemp("", "recorded")
	if err != nil {
		return loaded, err
	}
	defer os.RemoveAll(folder)
	file := filepath.Join(folder, configFile)
	if err := os.WriteFile(file, []byte(m.Source), 0o644); err != nil {
		return loaded, err
	}
	loaded, err = load(tailwind4.ModuleRequest{Kind: m.Kind, ID: file, Base: folder})
	loaded.Base = m.Base
	return loaded, err
}

// withoutFolder takes the folder away before the name of a module.
func withoutFolder(err error) error {
	var unread *tailwind.UnsupportedError
	if err == nil || errors.As(err, &unread) {
		return err
	}
	if _, place, ok := strings.Cut(err.Error(), string(filepath.Separator)+configFile+":"); ok {
		return errors.New(configFile + ":" + place)
	}
	return err
}
