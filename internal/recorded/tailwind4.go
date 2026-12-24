package recorded

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go-tailwind/tailwind4"
)

// Tailwind4 returns what is recorded of the compiler of Tailwind 4 in the folder
// testdata, to build with package tailwind4. The tests of that package read the
// other recordings: the scanner's, and random stylesheets.
func Tailwind4(testdata string) ([]Suite, error) {
	type sheet struct{ ID, From, Base, Content string }
	type test struct {
		Test, CSS, Base, Error string
		Polyfills              *int
		JS                     bool
		Sheets                 []sheet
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
			// These need a JavaScript plugin, or something that only the package's
			// own test can do: other polyfills, or a stylesheet in place of one
			// that is built in.
			if t.JS || t.Polyfills != nil || slices.ContainsFunc(t.Sheets, func(s sheet) bool { return strings.HasPrefix(s.ID, "tailwindcss") }) {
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
				}})
			}
			name := file + ": " + t.Test
			if t.Error != "" || len(t.Builds) == 0 {
				own.Cases = append(own.Cases, Case{Name: name, Error: t.Error, Build: func() (string, error) {
					_, err := compile()
					return "", err
				}})
				continue
			}
			for i, b := range t.Builds {
				c := Case{Name: name, Want: b.CSS, Error: b.Error, Build: func() (css string, err error) {
					c, err := compile()
					for j := 0; err == nil && j <= i; j++ {
						css, err = c.Build(t.Builds[j].Candidates)
					}
					return css, err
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
