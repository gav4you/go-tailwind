package recorded

import (
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/gav4you/go4wind/tailwind"
)

const configFile = "tailwind.config.js"

// ReadConfig reads a config file, as tailwind.ReadConfigFile does.
type ReadConfig func(name string, readFile func(string) ([]byte, error)) (*tailwind.Obj, error)

// Tailwind3 returns what is recorded of Tailwind 3 in the folder testdata, to
// build with package tailwind.
func Tailwind3(testdata string, readConfig ReadConfig) ([]Suite, error) {
	build := func(config, css string) (string, error) {
		readFile := func(name string) ([]byte, error) {
			if filepath.Base(name) != configFile { // of a package, that isn't installed
				return nil, fs.ErrNotExist
			}
			return []byte("module.exports = " + config), nil
		}
		user, err := readConfig(configFile, readFile)
		if err != nil {
			return "", err
		}
		cfg, err := tailwind.ResolveConfigFile(configFile, user)
		if err != nil {
			return "", err
		}
		return tailwind.BuildWith(cfg, css, nil, tailwind.Options{PostCSS: true})
	}

	var tests struct {
		Cases []struct{ Test, Config, CSS, Want, Error string }
	}
	if err := read(filepath.Join(testdata, "tailwind3/tests.json.gz"), tailwind.Version, &tests); err != nil {
		return nil, err
	}
	own := Suite{Name: OwnTests}
	for _, t := range tests.Cases {
		own.Cases = append(own.Cases, Case{
			Name: t.Test, Want: t.Want, Error: t.Error, Gap: gaps3[t.Test],
			Build: func() (string, error) { return build(t.Config, t.CSS) },
		})
	}

	var classes classLists
	if err := read(filepath.Join(testdata, "tailwind3/classes.json.gz"), tailwind.Version, &classes); err != nil {
		return nil, err
	}
	suites := []Suite{own}
	for _, list := range classes.Lists {
		// A config whose content is the list, as make-class-fixtures.cjs has it
		config := `{ content: [{ raw: ` + quote(strings.Join(list.Classes, "\n")) + ` }], corePlugins: { preflight: false } }`
		suites = append(suites, Suite{Name: "Class names: " + list.Name, Cases: []Case{{
			Name: list.Name, Classes: list.Classes, Want: list.CSS,
			Build: func() (string, error) { return build(config, "@tailwind utilities;") },
		}}})
	}
	return suites, nil
}
