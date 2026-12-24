package recorded

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gav4you/go4wind/tailwind4"
)

// Loading returns projects for Tailwind 4 whose plugin or config imports other
// files, recorded by reference/tailwind4/loading.mjs: the CSS shows what each
// import gives. The variable TAILWIND4_LOADING can name another recording.
//
// The messages of errors are those of Node, so what counts is that there is one.
func Loading(testdata string, load LoadModule) ([]Case, error) {
	path := os.Getenv("TAILWIND4_LOADING")
	if path == "" {
		path = filepath.Join(testdata, "tailwind4/loading.json.gz")
	}
	var data struct {
		Candidates []string
		Projects   []struct {
			CSS, Want, Error string
			Files            map[string]string
		}
	}
	if err := read(path, tailwind4.Version, &data); err != nil {
		return nil, err
	}
	cases := make([]Case, len(data.Projects))
	for i, p := range data.Projects {
		cases[i] = Case{Name: fmt.Sprint(i), Want: p.Want, Error: p.Error, Build: func() (string, error) {
			folder, err := os.MkdirTemp("", "loading")
			if err != nil {
				return "", err
			}
			defer os.RemoveAll(folder)
			for name, text := range p.Files {
				file := filepath.Join(folder, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					return "", err
				}
				if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
					return "", err
				}
			}
			c, err := tailwind4.Compile(p.CSS, tailwind4.Options{Base: folder, LoadModule: load})
			if err != nil {
				return "", err
			}
			return c.Build(data.Candidates)
		}}
	}
	return cases, nil
}

// Packages returns stylesheets for Tailwind 4 that use the npm packages in the
// folder modules (reference/tailwind4/plugins.mjs).
func Packages(testdata, modules string, load LoadModule) ([]Case, error) {
	var data struct {
		Cases []struct {
			Test, CSS, Error string
			Builds           []struct {
				Candidates []string
				CSS        string
			}
		}
	}
	if err := read(filepath.Join(testdata, "tailwind4/packages.json.gz"), tailwind4.Version, &data); err != nil {
		return nil, err
	}
	cases := make([]Case, len(data.Cases))
	for i, c := range data.Cases {
		cases[i] = Case{Name: c.Test, Want: c.Builds[0].CSS, Error: c.Error, Build: func() (string, error) {
			compiled, err := tailwind4.Compile(c.CSS, tailwind4.Options{Base: modules, LoadModule: load})
			if err != nil {
				return "", err
			}
			return compiled.Build(c.Builds[0].Candidates)
		}}
	}
	return cases, nil
}
