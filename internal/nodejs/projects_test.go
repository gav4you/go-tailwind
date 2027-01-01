package nodejs_test

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/cssdiff"
	"github.com/gav4you/go4wind/internal/nodejs"
	"github.com/gav4you/go4wind/internal/recorded"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

func readConfig(node nodejs.Node) func(string, func(string) ([]byte, error)) (*tailwind.Obj, error) {
	return func(name string, _ func(string) ([]byte, error)) (*tailwind.Obj, error) {
		file, err := filepath.Abs(name)
		if err != nil {
			return nil, err
		}
		return nodejs.ReadAll(node, file, nil)
	}
}

// TestRandomProjects builds the random projects for Tailwind 3 with their configs run in Node.
func TestRandomProjects(t *testing.T) {
	node := nodejs.NodeWith(t, "GO4WIND_TEST_MODULES3")
	var data struct {
		Cases []struct {
			Name, Config, CSS, Extension, Content string
			PostCSS                               *string
			Error                                 string
		}
	}
	f, err := os.Open("../../testdata/random/tailwind3.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(z).Decode(&data); err != nil {
		t.Fatal(err)
	}
	for _, p := range data.Cases {
		if p.Config == "" || p.PostCSS == nil && p.Error == "" || nodejs.ChangesTheme(p.Name) {
			continue
		}
		if p.Name == "908-928" || p.Name == "18100-391" || p.Name == "96004-917" { // a plugin puts new nodes into rule.nodes that have no parent, which Tailwind passes over
			continue
		}
		t.Run(p.Name, func(t *testing.T) {
			t.Parallel()
			dir, page := t.TempDir(), "index."+p.Extension
			for name, text := range map[string]string{"tailwind.config.js": strings.Replace(p.Config, "./index.html", "./"+page, 1), "input.css": p.CSS, page: p.Content} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			res, err := go4wind.Build(go4wind.Options{Dir: dir, Input: filepath.Join(dir, "input.css"), Content: []string{"./" + page}, ReadConfig: readConfig(node), Pipeline: go4wind.PostCSS})
			switch {
			case (err != nil) != (p.PostCSS == nil):
				t.Errorf("%v\nwant %s\n%s\n%s", err, p.Error, p.Config, p.CSS)
			case err == nil && res.CSS != *p.PostCSS:
				r := cssdiff.Compare(*p.PostCSS, res.CSS)
				t.Errorf("%s\n%s\n%s\n%s", r.Summary(), r.Report(3), p.Config, p.CSS)
			}
		})
	}
}

// TestConfigFiles builds the projects with config files for Tailwind 3.
func TestConfigFiles(t *testing.T) {
	node := nodejs.NodeWith(t, "GO4WIND_TEST_MODULES3")
	for _, root := range []string{"../../go4windjs/testdata/config", "../../testdata/config"} {
		files, _ := filepath.Glob(root + "/*/expected.css")
		for _, file := range files {
			dir := filepath.Dir(file)
			if nodejs.ChangesTheme(filepath.Base(dir)) {
				continue
			}
			t.Run(filepath.Base(dir), func(t *testing.T) {
				want, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				t.Chdir(dir)
				configs, _ := filepath.Glob("tailwind.config.*")
				more, _ := filepath.Glob("config/tailwind.config.*")
				o := go4wind.Options{ReadConfig: readConfig(node), ConfigPath: append(configs, more...)[0], Input: "input.css"}
				if _, err := os.Stat(o.Input); err != nil {
					o.Input = "../input.css"
				}
				res, err := go4wind.Build(o)
				if err != nil {
					t.Fatal(err)
				}
				if res.CSS != string(want) {
					r := cssdiff.Compare(string(want), res.CSS)
					t.Errorf("%s\n%s", r.Summary(), r.Report(5))
				}
			})
		}
	}
}

// TestPackages builds stylesheets for Tailwind 4 with plugins from npm.
func TestPackages(t *testing.T) {
	node := nodejs.NodeWith(t, "GO4WIND_TEST_MODULES4")
	cases, err := recorded.Packages("../../testdata", os.Getenv("GO4WIND_TEST_MODULES4"), func(r tailwind4.ModuleRequest) (tailwind4.Module, error) { return nodejs.LoadAll(node, r) })
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) { c.Test(t) })
	}
}
