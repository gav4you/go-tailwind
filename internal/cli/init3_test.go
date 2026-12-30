package cli

import (
	"bytes"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/tailwind"
)

// The files that the init of tailwindcss 3.4.19 writes. reference/npm/commands.mjs compares them.
const (
	config3 = "/** @type {import('tailwindcss').Config} */\nmodule.exports = {\n  content: [],\n  theme: {\n    extend: {},\n  },\n  plugins: [],\n}\n\n"
	post3   = "module.exports = {\n  plugins: {\n    tailwindcss: {},\n    autoprefixer: {},\n  },\n}\n"
)

func TestInit3(t *testing.T) {
	esm := strings.NewReplacer("module.exports =", "export default")
	ts := "import type { Config } from 'tailwindcss'\n\nexport default " + strings.TrimSuffix(strings.SplitN(config3, "= ", 2)[1], "\n\n") + " satisfies Config\n\n"
	created := "\nCreated Tailwind CSS config file: tailwind.config.js\n"
	for _, test := range []struct {
		args   string
		before map[string]string
		stdout string
		after  map[string]string
	}{
		{"", nil, created, map[string]string{"tailwind.config.js": config3}},
		{"-p", nil, created + "Created PostCSS config file: postcss.config.js\n", map[string]string{"tailwind.config.js": config3, "postcss.config.js": post3}},
		{"--esm", nil, created, map[string]string{"tailwind.config.js": esm.Replace(config3)}},
		{"--postcss", map[string]string{"package.json": `{ "type": "module" }`}, created + "Created PostCSS config file: postcss.config.js\n",
			map[string]string{"tailwind.config.js": esm.Replace(config3), "postcss.config.js": esm.Replace(post3)}},
		{"--ts", nil, "\nCreated Tailwind CSS config file: tailwind.config.ts\n", map[string]string{"tailwind.config.ts": ts}},
		{"other.cjs", nil, "\nCreated Tailwind CSS config file: other.cjs\n", map[string]string{"other.cjs": config3}},
		{"-p", map[string]string{"tailwind.config.js": "a", "postcss.config.js": "b"}, "\ntailwind.config.js already exists.\npostcss.config.js already exists.\n", nil},
	} {
		t.Run(test.args, func(t *testing.T) {
			t.Chdir(t.TempDir())
			for name, text := range test.before {
				if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			var stdout, stderr bytes.Buffer
			if status := runInit3(strings.Fields(test.args), &stdout, &stderr); status != 0 || stderr.Len() > 0 || stdout.String() != test.stdout {
				t.Errorf("status %d, %q, %s", status, stdout.String(), stderr.String())
			}
			want := maps.Clone(test.before)
			if want == nil {
				want = map[string]string{}
			}
			maps.Copy(want, test.after)
			entries, _ := os.ReadDir(".")
			for _, e := range entries {
				if text, _ := os.ReadFile(e.Name()); string(text) != want[e.Name()] {
					t.Errorf("%s:\n%s", e.Name(), text)
				}
				delete(want, e.Name())
			}
			if len(want) > 0 {
				t.Errorf("not there: %q", slices.Collect(maps.Keys(want)))
			}
		})
	}
}

// TestInit3Full writes all default values, which change nothing.
func TestInit3Full(t *testing.T) {
	for _, args := range [][]string{{"--full"}, {"-f", "--esm"}, {"-f", "--ts"}} {
		t.Chdir(t.TempDir())
		var stdout, stderr bytes.Buffer
		if status := runInit3(args, &stdout, &stderr); status != 0 {
			t.Fatal(stderr.String())
		}
		classes := []string{"p-4", "bg-red-500/50", "md:grid-cols-3", "font-sans", "animate-spin", "aria-busy:hidden", "shadow-lg"}
		config, err := tailwind.LoadConfigFile(slices.Collect(maps.Keys(filesIn(t)))[0], nil)
		if err != nil {
			t.Fatal(err)
		}
		css := "@tailwind base; @tailwind components; @tailwind utilities"
		got, err := tailwind.Build(config, css, classes)
		plain, err2 := tailwind.ResolveConfig(nil)
		if err != nil || err2 != nil {
			t.Fatal(err, err2)
		}
		if want, _ := tailwind.Build(plain, css, classes); got != want || !strings.Contains(got, ".shadow-lg") {
			t.Errorf("%q: other CSS with all default values", args)
		}
	}
}

func filesIn(t *testing.T) map[string]bool {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name()] = true
	}
	return names
}

func TestInit3Misused(t *testing.T) {
	t.Chdir(t.TempDir())
	var stdout, stderr bytes.Buffer
	if status := runInit3([]string{"-h"}, &stdout, &stderr); status != 0 || !strings.Contains(stdout.String(), "-esm") || len(filesIn(t)) > 0 {
		t.Errorf("status %d: %s", status, stdout.String())
	}
	if status := runInit3([]string{"--nothing"}, &stdout, &stderr); status != 0 || !strings.Contains(stderr.String(), "ignoring --nothing, because there is no such option") {
		t.Errorf("status %d: %s", status, stderr.String())
	}
	if status := runInit3([]string{"no/folder.js"}, &stdout, &stderr); status != 1 {
		t.Errorf("status %d: %s", status, stderr.String())
	}
	if status := runInit3([]string{"--esm=no"}, &stdout, &stderr); status != 2 {
		t.Errorf("status %d: %s", status, stderr.String())
	}
}

// TestOwnPlugins says which plugins of the project the command of Tailwind 3 takes.
func TestOwnPlugins(t *testing.T) {
	t.Setenv("GO4WIND_AUTOPREFIXER", "a.js")
	t.Setenv("GO4WIND_CSSNANO", "c.js")
	if files, _, _ := ownPlugins(go4wind.Options{Minify: true}); files != nil {
		t.Errorf("without the package tailwindcss: %q", files)
	}
	t.Setenv(standsFor, "tailwindcss@3")
	for _, test := range []struct {
		o    go4wind.Options
		want string
	}{
		{go4wind.Options{}, "a.js"},
		{go4wind.Options{Minify: true}, "a.js c.js"},
		{go4wind.Options{Minify: true, NoAutoprefixer: true}, "c.js"},
		{go4wind.Options{NoAutoprefixer: true}, ""},
	} {
		files, prefixes, minifies := ownPlugins(test.o)
		if got := strings.Join(files, " "); got != test.want || prefixes != strings.Contains(got, "a.js") || minifies != strings.Contains(got, "c.js") {
			t.Errorf("%+v: %q, %v, %v", test.o, files, prefixes, minifies)
		}
	}
}
