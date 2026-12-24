package tailwind

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/cssdiff"
)

// Tests for config settings that change every rule or bring classes of their
// own: prefix, important as a selector, safelist patterns, colours written as
// functions and raw content. And for the warning when no class gets into the
// stylesheet. reference/make-settings-fixtures.cjs wrote testdata/settings with
// real Tailwind 3.

// settingsConfig loads a fixture's config, an export without the theme
// sections of the default one.
func settingsConfig(t *testing.T, config json.RawMessage) *Config {
	t.Helper()
	parse := func(b []byte) map[string]json.RawMessage {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	b, err := os.ReadFile("../testdata/default-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	full, theme := parse(config), parse(parse(b)["theme"])
	for k, v := range parse(full["theme"]) {
		theme[k] = v
	}
	if full["theme"], err = json.Marshal(theme); err == nil {
		b, err = json.Marshal(full)
	}
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadResolvedConfig(b)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func readSettings(t *testing.T, name string, v any) {
	t.Helper()
	b, err := os.ReadFile("../testdata/settings/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

func TestSettings(t *testing.T) {
	var cases []struct {
		Name             string
		Config           json.RawMessage
		CSS, Want, Error string
	}
	readSettings(t, "cases.json", &cases)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			got, err := BuildWith(settingsConfig(t, c.Config), c.CSS, nil, Options{PostCSS: true})
			if c.Error != "" {
				if err == nil {
					t.Fatalf("want error %q, got none", c.Error)
				}
				message, _, _ := strings.Cut(err.Error(), "\n") // a second line is advice of ours
				if !strings.Contains(c.Error, message) {
					t.Fatalf("want error %q, got %v", c.Error, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != c.Want {
				r := cssdiff.Compare(c.Want, got)
				t.Errorf("%s\n%s", r.Summary(), r.Report(10))
			}
		})
	}
}

// TestNoUtilities: a stylesheet that asks for classes and gets none brings a
// warning in every build, where Tailwind gives it.
func TestNoUtilities(t *testing.T) {
	var cases []struct {
		CSS    string
		Config json.RawMessage
		Warns  bool
	}
	readSettings(t, "unused.json", &cases)
	for i, c := range cases {
		var warnings []string
		b := NewBuilder(settingsConfig(t, c.Config), c.CSS, Options{Warn: func(w string) { warnings = append(warnings, w) }})
		want := []string{}
		for range 2 {
			if c.Warns {
				want = append(want, NoUtilities)
			}
			if _, err := b.Build(nil); err != nil || !slices.Equal(warnings, want) {
				t.Errorf("case %d: %v, warnings %q, want %q, for %s and %s", i, err, warnings, want, c.CSS, c.Config)
			}
		}
	}
}

// TestSettingsRefused: a setting this engine can't follow stops the build with
// an error, not with CSS that differs from Tailwind's.
func TestSettingsRefused(t *testing.T) {
	const pad = `"corePlugins": ["padding"], "theme": {"padding": {"1": "1px"}}`
	bg := func(results string) string {
		return `{"corePlugins": ["backgroundColor"], "theme": {"opacity": {"50": "0.5"}, "backgroundColor": {"brand": {"$colorFunction": ` + results + `}}}}`
	}
	for _, c := range []struct{ name, config, class, want string }{
		{"pattern syntax", `{"safelist": [{"pattern": "^\\p{L}-1$", "flags": "u"}], ` + pad + `}`, "", `safelist pattern /^\p{L}-1$/u: `},
		{"pattern flag", `{"safelist": [{"pattern": "^p-1$", "flags": "v"}], ` + pad + `}`, "", `safelist pattern /^p-1$/v: `},
		{"pattern lost in an old export", `{"safelist": ["p-1", {"pattern": {}}], ` + pad + `}`, "", "safelist entry 2 has no pattern; export the config again"},
		{"opacity not in the export", bg(`{"plain": "red", "variable": "blue", "values": {"0.5": "pink"}}`), "bg-brand/[0.33]", "theme.backgroundColor.brand is a function, and the exported config doesn't say what it returns for the opacity 0.33"},
		{"no result without an opacity", bg(`{"opacity": "rgb(1 2 3 / ${opacityValue})"}`), "", "theme.backgroundColor.brand is a function, and the exported config doesn't say what it returns without an opacity"},
		{"function outside the colours", `{"corePlugins": ["blur"], "theme": {"blur": {"big": {"$colorFunction": {"plain": "9px"}}}}}`, "blur-big", "only colours can be functions"},
		{"function a plugin uses for every build", `{"corePlugins": ["ringWidth"], "theme": {"ringColor": {"DEFAULT": {"$colorFunction": {"plain": "red"}}}}}`, "", "theme.ringColor.DEFAULT is a function"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg, err := LoadResolvedConfig([]byte(c.config))
			var got string
			if err == nil {
				css := "@tailwind utilities;"
				if c.class == "" {
					css += " a { color: theme(backgroundColor.brand) }"
				}
				got, err = BuildWith(cfg, css, []string{c.class}, Options{PostCSS: true})
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("want an error with %q, got %v and the CSS %q", c.want, err, got)
			}
		})
	}
}

// TestSettingsWide builds every utility (a safelist pattern that matches all
// of them) and every variant with a prefix and an important selector, and
// compares the size and hash of what Tailwind writes.
func TestSettingsWide(t *testing.T) {
	var cases []struct {
		Name     string
		Config   json.RawMessage
		Prefixed *string // the variants, with this prefix on the utilities
		Bytes    int
		SHA256   string
	}
	readSettings(t, "wide.json", &cases)
	templ, err := os.ReadFile("../testdata/templ-variants/variants.templ")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			cfg := settingsConfig(t, c.Config)
			if c.Prefixed != nil {
				cfg.RawContent = []RawContent{{Raw: prefixClasses(string(templ), *c.Prefixed)}}
			}
			got, err := BuildWith(cfg, "@tailwind base;\n@tailwind components;\n@tailwind utilities;\n", nil, Options{PostCSS: true})
			if err != nil {
				t.Fatal(err)
			}
			if sum := sha256.Sum256([]byte(got)); len(got) != c.Bytes || hex.EncodeToString(sum[:]) != c.SHA256 {
				t.Errorf("%d bytes, sha256 %x; Tailwind writes %d bytes, %s", len(got), sum, c.Bytes, c.SHA256)
			}
		})
	}
}

var (
	classAttrRe    = regexp.MustCompile(`class="([^"]*)"`)
	utilityPartsRe = regexp.MustCompile(`^(!?)(-?)(.*)$`)
)

// prefixClasses returns the classes in a template, a line each, with prefix
// on their utilities: "hover:-mt-1" becomes "hover:-tw-mt-1".
func prefixClasses(templ, prefix string) string {
	var out []string
	for _, m := range classAttrRe.FindAllStringSubmatch(templ, -1) {
		for _, class := range strings.Fields(html.UnescapeString(m[1])) {
			parts := splitAtTopLevelOnly(class, ":")
			last := &parts[len(parts)-1]
			if p := utilityPartsRe.FindStringSubmatch(*last); !strings.HasPrefix(p[3], "[") {
				*last = p[1] + p[2] + prefix + p[3]
			}
			out = append(out, strings.Join(parts, ":"))
		}
	}
	return strings.Join(out, "\n")
}

// TestJSRegexAnswers compares the regular expression engine with what
// RegExp.prototype.test says.
func TestJSRegexAnswers(t *testing.T) {
	var data struct {
		Inputs   []string
		Patterns [][3]string // source, flags, a 1 or 0 for each input
	}
	readSettings(t, "patterns.json", &data)
	for _, p := range data.Patterns {
		re, err := compileJSRegexFlags(p[0], p[1])
		if err != nil {
			t.Errorf("/%s/%s: %v", p[0], p[1], err)
			continue
		}
		test := re.tester()
		for i, in := range data.Inputs {
			if got := test(in); got != (p[2][i] == '1') {
				t.Errorf("/%s/%s on %q: got %v", p[0], p[1], in, got)
			}
		}
	}
}

// TestSettingsBuilder: a Builder gives the same stylesheets as clean builds
// with these settings too. It finds the classes the config brings itself only
// once, and keeps the rules of the others from build to build.
func TestSettingsBuilder(t *testing.T) {
	var cases []struct {
		Name             string
		Config           json.RawMessage
		CSS, Want, Error string
	}
	readSettings(t, "cases.json", &cases)
	more := strings.Fields("flex tw-flex hover:p-3 hover:tw-p-3 group-hover:p-4 group-hover:tw-p-4 -mt-2 -tw-mt-2 bg-docs/50 space-x-4 tw-space-x-4 dark:p-1 dark:tw-p-1")
	for _, c := range cases {
		if c.Error != "" {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			cfg, opts := settingsConfig(t, c.Config), Options{PostCSS: true}
			b := NewBuilder(cfg, c.CSS, opts)
			for i, candidates := range [][]string{nil, more, more[:5], more[3:], nil} {
				want, err := BuildWith(cfg, c.CSS, candidates, opts)
				if err != nil {
					t.Fatal(err)
				}
				if candidates == nil && want != c.Want {
					t.Error("a clean build differs from Tailwind's")
				}
				got, err := b.Build(candidates)
				if err != nil {
					t.Fatal(err)
				}
				if got != want {
					r := cssdiff.Compare(want, got)
					t.Errorf("build %d: %s\n%s", i+1, r.Summary(), r.Report(5))
				}
			}
		})
	}
}
