package tailwind

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestBrowserslist compares the browsers that queries select, and the prefixes
// in projects with a browserslist config, with those of Tailwind's autoprefixer.
func TestBrowserslist(t *testing.T) {
	var recorded struct {
		Now     int64
		Queries []struct {
			Queries, Browsers []string
			Error             string
		}
		Projects []struct {
			Name, Input, Stdin, CSS, Error string
			Files, Env                     map[string]string
		}
	}
	readJSON(t, "../testdata/browserslist.json", &recorded)
	cfg := fixtureConfig{}.load(t)
	now = func() time.Time { return time.UnixMilli(recorded.Now) }
	t.Cleanup(func() { now = time.Now })
	for _, c := range recorded.Queries {
		got, err := trySelect(c.Queries)
		if c.Error != "" {
			if err == nil || err.Error() != "browserslist: "+c.Error {
				t.Errorf("%q\n got error %v\nwant %s", c.Queries, err, c.Error)
			}
		} else if err != nil || !slices.Equal(got, c.Browsers) {
			t.Errorf("%q\n got %q %v\nwant %q", c.Queries, got, err, c.Browsers)
		}
	}
	for _, p := range recorded.Projects {
		t.Run(p.Name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			for name, text := range p.Files {
				if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range []string{"BROWSERSLIST", "BROWSERSLIST_CONFIG", "BROWSERSLIST_ENV", "NODE_ENV"} {
				t.Setenv(name, p.Env[name])
			}
			var warnings []string
			opts := Options{Autoprefixer: true, From: filepath.FromSlash(p.Input), Warn: func(m string) { warnings = append(warnings, m) }}
			got, err := BuildWith(cfg, p.Files[p.Input]+p.Stdin, nil, opts)
			if p.Error != "" {
				if err == nil || !strings.Contains(filepath.ToSlash(strings.ReplaceAll(err.Error(), dir, "")), p.Error) {
					t.Fatalf("got error %v, want %s", err, p.Error)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != p.CSS {
				t.Errorf("got\n%s\nwant\n%s", got, p.CSS)
			}
			if broken := p.Name == "a package.json that is not JSON"; broken != (len(warnings) > 0) {
				t.Errorf("warnings: %q", warnings)
			}
		})
	}
}

// TestBrowserslistUnsupported tries the queries that need data which is not in
// the package. A build must not go on with other browsers.
func TestBrowserslistUnsupported(t *testing.T) {
	for _, q := range []string{"> 1% in US", ">= 5% in alt-as", "> 1% in my stats", "cover 90% in DE", "supports es6-module", "fully supports flexbox",
		"extends browserslist-config-mycompany", "electron 30", "electron >= 20", "electron 20 - 30", "last 2 electron versions", "last 2 electron major versions", "browserslist config"} {
		if got, err := trySelect([]string{"defaults", q}); err == nil || !strings.Contains(err.Error(), "`"+q+"` is not supported") {
			t.Errorf("%s: got %q, error %v", q, got, err)
		}
	}
}

func trySelect(queries []string) (browsers []string, err error) {
	defer catchBuildError(&err)
	return selectBrowsers(queries), nil
}
