package recorded

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/gav4you/go4wind/tailwind"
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
		cases[i] = Case{Name: fmt.Sprint(i), Files: p.Files, Want: p.Want, Error: p.Error, Build: func() (string, error) {
			folder, err := writeProject(p.Files)
			if err != nil {
				return "", err
			}
			defer os.RemoveAll(folder)
			c, err := tailwind4.Compile(p.CSS, tailwind4.Options{Base: folder, LoadModule: load})
			if err != nil {
				return "", err
			}
			return c.Build(data.Candidates)
		}}
	}
	return cases, nil
}

// Loading3 returns projects whose config for Tailwind 3 imports other files, recorded by
// reference/fuzz/loading3.mjs. What is compared is the spacing in the theme, as JSON: it shows
// what each import gives. The variable TAILWIND3_LOADING can name another recording.
//
// As in [Loading], it only counts that there is an error. A project that only later versions
// of Node load has no spacing, but must be without an error.
func Loading3(testdata string, readConfig ReadConfig) ([]Case, error) {
	path := os.Getenv("TAILWIND3_LOADING")
	if path == "" {
		path = filepath.Join(testdata, "random/loading3.json.gz")
	}
	var data struct {
		Projects []struct {
			Config, Want, Error string
			Newer               bool // only later versions of Node load it
			Files               map[string]string
		}
	}
	if err := read(path, tailwind.Version, &data); err != nil {
		return nil, err
	}
	cases := make([]Case, len(data.Projects))
	for i, p := range data.Projects {
		cases[i] = Case{Name: fmt.Sprint(i), Files: p.Files, Want: p.Want, Error: p.Error, Build: func() (string, error) {
			folder, err := writeProject(p.Files)
			if err != nil {
				return "", err
			}
			defer os.RemoveAll(folder)
			name := filepath.Join(folder, p.Config)
			user, err := readConfig(name, nil)
			if err != nil {
				return "", err
			}
			cfg, err := tailwind.ResolveConfigFile(name, user)
			if err != nil || p.Newer {
				return "", err
			}
			spacing, _ := cfg.Theme.Get("spacing")
			text, err := json.Marshal(defined(spacing))
			return string(text), err
		}}
	}
	return cases, nil
}

// defined returns a value without what is undefined in its objects, which JSON leaves out.
func defined(v any) any {
	o, ok := v.(*tailwind.Obj)
	if !ok {
		return v
	}
	all := tailwind.NewObj()
	for name, v := range o.All() {
		if v != nil {
			all.Set(name, defined(v))
		}
	}
	return all
}

// writeProject writes files to a new folder.
func writeProject(files map[string]string) (folder string, err error) {
	folder, err = os.MkdirTemp("", "loading")
	for name, text := range files {
		file := filepath.Join(folder, filepath.FromSlash(name))
		if err == nil {
			err = os.MkdirAll(filepath.Dir(file), 0o755)
		}
		if err == nil {
			err = os.WriteFile(file, []byte(text), 0o644)
		}
	}
	return folder, err
}

var pluginName = regexp.MustCompile(`@plugin "(.+?)"`)

// Packages returns the stylesheets for Tailwind 4 with plugins
// (reference/tailwind4/plugins.mjs) that need no others than those installed in
// the folder modules.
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
	if err := read(filepath.Join(testdata, "tailwind4/plugins.json.gz"), tailwind4.Version, &data); err != nil {
		return nil, err
	}
	var cases []Case
	for _, c := range data.Cases {
		installed := !slices.ContainsFunc(pluginName.FindAllStringSubmatch(c.CSS, -1), func(m []string) bool {
			_, err := os.Stat(filepath.Join(modules, "node_modules", m[1]))
			return err != nil
		})
		if !installed {
			continue
		}
		cases = append(cases, Case{Name: c.Test, Want: c.Builds[0].CSS, Error: c.Error, Build: func() (string, error) {
			compiled, err := tailwind4.Compile(c.CSS, tailwind4.Options{Base: modules, LoadModule: load})
			if err != nil {
				return "", err
			}
			return compiled.Build(c.Builds[0].Candidates)
		}})
	}
	return cases, nil
}
