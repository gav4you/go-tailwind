package tailwind4

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
)

func Example() {
	c, err := Compile(`
		@theme { --color-brand: oklch(60% 0.2 250); --breakpoint-md: 48rem; }
		@tailwind utilities;
	`, Options{})
	if err != nil {
		fmt.Println(err)
		return
	}
	css, err := c.Build([]string{"flex", "md:hover:text-brand", "not-a-utility"})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Print(css)
	// Output:
	// /*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */
	// :root, :host {
	//   --color-brand: oklch(60% 0.2 250);
	// }
	// .flex {
	//   display: flex;
	// }
	// @media (width >= 48rem) {
	//   @media (hover: hover) {
	//     .md\:hover\:text-brand:hover {
	//       color: var(--color-brand);
	//     }
	//   }
	// }
}

func TestLoadStylesheet(t *testing.T) {
	var asked []string
	load := func(id, base string) (Stylesheet, error) {
		asked = append(asked, id+" from "+base)
		switch id {
		case "./ui.css":
			return Stylesheet{Content: `@import "./button.css"; @source "./views";`, Base: "/app/ui"}, nil
		case "./button.css":
			return Stylesheet{Content: `.btn { @apply flex; }`, Base: "/app/ui"}, nil
		}
		return Stylesheet{}, errors.ErrUnsupported
	}
	c, err := Compile(`@import "tailwindcss" source("./src"); @import "./ui.css";`, Options{Base: "/app", LoadStylesheet: load})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(asked, ", "); got != "./ui.css from /app, ./button.css from /app/ui" {
		t.Errorf("asked for %s", got)
	}
	if got := fmt.Sprintln(c.Sources(), c.Root().Base, c.Root().Pattern); got != "[{/app/ui ./views false}] /app ./src\n" {
		t.Errorf("sources and root: %s", got)
	}
	if css, err := c.Build(nil); err != nil || !strings.Contains(css, ".btn {\n  display: flex;\n}") {
		t.Errorf("%v\n%s", err, css)
	}

	// The error of the function itself comes back, with the place of the import. It is
	// asked once for each stylesheet.
	asked = nil
	_, err = Compile("@import './ui.css';\n@import './nope.css';", Options{LoadStylesheet: load, From: "a.css"})
	if wrong := (*Error)(nil); !errors.Is(err, errors.ErrUnsupported) || err.Error() != errors.ErrUnsupported.Error() || !errors.As(err, &wrong) || wrong.Place.Start != 20 {
		t.Errorf("error: %v", err)
	}
	if got := strings.Join(asked, ", "); got != "./ui.css from , ./button.css from /app/ui, ./nope.css from " {
		t.Errorf("before the error it asked for %s", got)
	}
}

func TestErrors(t *testing.T) {
	// What Tailwind makes of these is not what a user needs: it never ends, it
	// crashes, or it speaks of its JavaScript API
	for css, want := range map[string]string{
		`@theme { --color-a: theme(--color-a); }`:                           "Cannot resolve `theme(--color-a)`, because it refers to itself in the theme.",
		`@theme { --color-a: --theme(--color-a inline); }`:                  "Cannot resolve `--theme(--color-a inline)`, because it refers to itself in the theme.",
		`@theme inline { --spacing: --spacing(2); } .a { b: --spacing(1) }`: "Cannot resolve `--spacing(2)`, because it refers to itself in the theme.",
		`@plugin "@tailwindcss/typography";`:                                "No `LoadModule` option to load `@plugin \"@tailwindcss/typography\"` with",
		`@config "./tailwind.config.js";`:                                   "No `LoadModule` option to load `@config \"./tailwind.config.js\"` with",
		`@import "./a.css";`:                                                "No `LoadStylesheet` option to import `./a.css` with",
	} {
		_, err := Compile(css, Options{})
		var mistake *Error
		if !errors.As(err, &mistake) || mistake.Message != want {
			t.Errorf("%s\ngot  %v\nwant %s", css, err, want)
		}
	}
}

// A LoadModule function can make mistakes.
func TestLoadModuleErrors(t *testing.T) {
	nothing := func(ModuleRequest) (Module, error) { return Module{}, nil }
	failing := func(ModuleRequest) (Module, error) { return Module{}, errors.ErrUnsupported }
	for css, want := range map[string]string{
		`@plugin "a";`:           `The module "a" is not a plugin`,
		`@plugin "a" { b: c; }`:  `The module "a" is not a plugin`,
		`@config "a";`:           `The module "a" is not a config`,
		`@plugin "a" { b: {}; }`: "", // not only an error of the module
	} {
		if _, err := Compile(css, Options{LoadModule: nothing}); err == nil || want != "" && err.Error() != want {
			t.Errorf("%s: %v, want %s", css, err, want)
		}
		if _, err := Compile(css, Options{LoadModule: failing}); want != "" && !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: %v", css, err)
		}
	}
}

// TestBeforeModules: before a plugin is loaded, a program hears where to look for class
// names. A config can add to that.
func TestBeforeModules(t *testing.T) {
	config := tailwind.NewObj("content", []any{"./more/*.html"})
	for css, want := range map[string]string{
		"@plugin 'a'; @tailwind utilities;":                                              "<nil> []; a",
		"@tailwind utilities; @source './a'; @plugin 'a'; @source not 'b'; @plugin 'b';": "<nil> [{/app ./a false} {/app b true}]; a b",
		"@tailwind utilities source('./src'); @plugin 'a';":                              "&{false /app ./src <nil>} []; a",
		"@tailwind utilities source(none); @config 'c'; @source 'a';":                    "&{true   <nil>} [{/app a false}]; c",
		"@plugin 'a'; .a { @apply flex }":                                                "a", // no class name makes anything
		"@tailwind utilities; @source 'a';":                                              "",
	} {
		var calls []string
		var before []Source
		c, err := Compile(css, Options{Base: "/app", BeforeModules: func(root *Root, sources []Source) {
			calls, before = append(calls, fmt.Sprintf("%v %v;", root, sources)), sources
		}, LoadModule: func(r ModuleRequest) (Module, error) {
			if calls = append(calls, r.ID); r.Kind == ConfigModule {
				return Module{Base: "/app", Config: config}, nil
			}
			return Module{Plugin: &tailwind.PluginDef{}}, nil
		}})
		if got := strings.Join(calls, " "); err != nil || got != want {
			t.Errorf("%s: %s, want %s, error %v", css, got, want, err)
		} else if after := c.Sources(); before != nil && !slices.Equal(after[:len(before)], before) || strings.Contains(css, "@config") != (len(after) > strings.Count(css, "@source")) {
			t.Errorf("%s: the sources are %v", css, after)
		}
	}
}

// banner is the first line of a stylesheet that has something of Tailwind.
const banner = "/*! tailwindcss v" + Version + " | MIT License | https://tailwindcss.com */\n"

func TestOddStylesheets(t *testing.T) {
	// The answers are those of Tailwind 4.3.5
	for css, want := range map[string]string{
		// Without anything of Tailwind a stylesheet stays as it is
		`a{b:c}`: `a{b:c}`,
		``:       ``,
		// A rule without a selector
		`{ &:hover { @apply flex } } @utility flex2 { a: b }`: "",
		// A variable without a name
		`@tailwind utilities; a { --: 1px; top: 0 } b { --:1 }`: ".flex {\n  display: flex;\n}\na {\n  --: 1px;\n  top: 0;\n}\nb {\n  --: 1;\n}\n",
		// One that is registered in the middle of other rules stays there
		`@tailwind utilities; a { @media print { @property --x { syntax: '*'; inherits: false; initial-value: 1 } } }`: ".flex {\n  display: flex;\n}\n" +
			"@media print {\n  a {\n    @property --x {\n      syntax: '*';\n      inherits: false;\n      initial-value: 1;\n    }\n  }\n}\n",
	} {
		c, err := Compile(css, Options{})
		if err != nil {
			t.Errorf("%s: %v", css, err)
			continue
		}
		if got, err := c.Build([]string{"flex"}); err != nil || want != "" && strings.TrimPrefix(got, banner) != want {
			t.Errorf("%s: %q, %v", css, got, err)
		}
	}
}

// TestVariablesLater: a stylesheet that is built again has the variables that were named
// since, in the order of the theme, and keeps all that were ever named.
func TestVariablesLater(t *testing.T) {
	c, err := Compile("@theme { --color-red: red; --color-blue: blue; } @tailwind utilities;", Options{})
	if err != nil {
		t.Fatal(err)
	}
	const flex, both = ".flex {\n  display: flex;\n}\n", ":root, :host {\n  --color-red: red;\n  --color-blue: blue;\n}\n"
	for _, step := range []struct{ classes, want string }{
		{"flex", flex},
		{"flex --color-red", ":root, :host {\n  --color-red: red;\n}\n" + flex},
		{"flex --color-red --color-blue", both + flex},
		{"--color-blue", both + flex},
	} {
		if got, err := c.Build(strings.Fields(step.classes)); err != nil || strings.TrimPrefix(got, banner) != step.want {
			t.Errorf("%s: %v\n%s", step.classes, err, got)
		}
	}
}

// TestParallel compiles in several goroutines, for the race detector.
func TestParallel(t *testing.T) {
	var all sync.WaitGroup
	results := make([]string, 8)
	for i := range results {
		all.Add(1)
		go func() {
			defer all.Done()
			c, err := Compile(`@import "tailwindcss"; .a { @apply text-red-500; b: theme(spacing.4); }`, Options{})
			if err != nil {
				results[i] = err.Error()
				return
			}
			results[i], _ = c.Build([]string{"flex", "bg-blue-500/50", "group-hover:p-4", "shadow-lg"})
		}()
	}
	all.Wait()
	for _, css := range results {
		if css != results[0] || !strings.Contains(css, ".flex") {
			t.Fatal(difference(css, results[0]))
		}
	}
}

// FuzzCompile looks for input that makes the compiler crash or never end.
func FuzzCompile(f *testing.F) {
	var data struct{ Cases []recorded }
	readRecorded(f, "../testdata/tailwind4/stylesheets.json.gz", &data)
	for _, r := range data.Cases {
		if len(r.CSS) < 1500 && len(r.Builds) > 0 {
			f.Add(r.CSS, strings.Join(r.Builds[0].Candidates, " "))
		}
	}
	f.Fuzz(func(t *testing.T, css, classes string) {
		if strings.Contains(css, "..") {
			t.Skip("a range such as {1..999999999} takes long, as it should")
		}
		c, err := Compile(css, Options{LoadStylesheet: func(id, base string) (Stylesheet, error) {
			return Stylesheet{Content: ".imported { color: red; }"}, nil
		}})
		if err == nil {
			_, _ = c.Build(strings.Fields(classes))
		}
	})
}
