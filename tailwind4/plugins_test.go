package tailwind4

import (
	"testing"

	"github.com/gav4you/go-tailwind/tailwind"
)

// TestPlugins compares the official plugins with those of npm.
func TestPlugins(t *testing.T) {
	var data struct{ Cases []recorded }
	readRecorded(t, "../testdata/tailwind4/plugins.json.gz", &data)
	for _, r := range data.Cases {
		t.Run(r.Test, r.check)
	}
}

// TestRegisterPlugin uses a plugin that is written in Go. The result is that of
// the same plugin in JavaScript.
func TestRegisterPlugin(t *testing.T) {
	RegisterPlugin("test-bars", func(options *tailwind.Obj) (*tailwind.PluginDef, error) {
		return &tailwind.PluginDef{Handler: func(api *tailwind.PluginAPI) {
			width, ok := options.Get("width")
			if !ok {
				width = "1px"
			}
			api.AddUtilities(tailwind.NewObj(".bars", tailwind.NewObj("borderWidth", width)), nil)
			api.MatchUtilities([]tailwind.NamedUtility{{Name: "bar", Fn: func(value, modifier any) []*tailwind.Obj {
				return []*tailwind.Obj{tailwind.NewObj("--bar", value, "--modifier", modifier)}
			}}}, tailwind.MatchOptions{Values: tailwind.NewObj("one", "1"), Modifiers: "any"})
			api.AddVariant("barred", "&.barred")
		}}, nil
	})
	defer delete(plugins, "test-bars")

	c, err := Compile(`@plugin "test-bars" { width: 2px; } @tailwind utilities;`, Options{LoadModule: LoadModule})
	if err != nil {
		t.Fatal(err)
	}
	css, err := c.Build([]string{"barred:bars", "bar-one/x", "bar-[2]", "bar-two"})
	want := `/*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */
.bar-one\/x {
  --bar: 1;
  --modifier: x;
}
.bar-\[2\] {
  --bar: 2;
}
.barred\:bars.barred {
  border-width: 2px;
}
`
	if err != nil || css != want {
		t.Errorf("%v\n%s", err, difference(css, want))
	}
}
