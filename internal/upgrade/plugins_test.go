package upgrade

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/jsread"
)

// readRecorded reads a file that reference/tailwind4/upgrade.mjs has written.
func readRecorded(t *testing.T, into any) {
	t.Helper()
	f, err := os.Open("../../testdata/tailwind4/upgrade.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(z).Decode(into); err != nil {
		t.Fatal(err)
	}
}

// plain returns an option as it is in JSON.
func plain(value any) any {
	switch v := value.(type) {
	case Word:
		return string(v)
	case jsread.Null, *jsread.Null:
		return nil
	case []any:
		list := make([]any, len(v))
		for i := range v {
			list[i] = plain(v[i])
		}
		return list
	}
	return value
}

// TestReadSourceUpstream compares with Tailwind's upgrade tool, for the configs in its tests.
// Where that gives up, one of the plugins here is something else.
func TestReadSourceUpstream(t *testing.T) {
	var data struct {
		Plugins []struct {
			Text    string
			Plugins [][2]any
		}
	}
	readRecorded(t, &data)
	for _, c := range data.Plugins {
		got := ReadSource("tailwind.config.ts", c.Text)
		if c.Plugins == nil {
			isOther := slices.ContainsFunc(got.Plugins, func(p Plugin) bool { return p.IsOther })
			if !isOther && !strings.Contains(c.Text, "* as plugin") { // which is all of a module, and can be read here
				t.Errorf("%s\ngot %+v", c.Text, got.Plugins)
			}
			continue
		}
		var plugins [][2]any
		for i, p := range got.Plugins {
			if p.IsText {
				// Tailwind 3 does nothing with a text, and Tailwind's tool loads it as a plugin
				plugins = append(plugins, c.Plugins[i])
				continue
			}
			if p.IsOther {
				t.Errorf("%s\n%s can't be moved", c.Text, p.Name)
			}
			var options any
			if len(p.Options) > 0 {
				all := map[string]any{}
				for _, o := range p.Options {
					all[o.Name] = plain(o.Value)
				}
				options = all
			}
			plugins = append(plugins, [2]any{p.Name, options})
		}
		if len(plugins)+len(c.Plugins) > 0 && !reflect.DeepEqual(plugins, c.Plugins) {
			t.Errorf("%s\ngot  %v\nwant %v", c.Text, plugins, c.Plugins)
		}
	}
}
