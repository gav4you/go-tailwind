package designtokens

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// folderOf writes files into a new folder: their names, each with its text behind it.
func folderOf(t *testing.T, files ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "tokens")
	for i := 0; i < len(files); i += 2 {
		name := filepath.Join(dir, filepath.FromSlash(files[i]))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(files[i+1]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// zipOf writes the files into a .zip file.
func zipOf(t *testing.T, name string, files ...string) {
	t.Helper()
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for i := 0; i < len(files); i += 2 {
		w, err := z.Create(files[i])
		if err == nil {
			_, err = w.Write([]byte(files[i+1]))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// from says where files are, by their names in a folder, also with a theme in front: dark=night.json.
func from(dir string, names ...string) (files []Source) {
	for _, name := range names {
		theme, file, ok := strings.Cut(name, "=")
		if !ok {
			theme, file = "", name
		}
		files = append(files, Source{Path: filepath.Join(dir, filepath.FromSlash(file)), Theme: theme})
	}
	return files
}

func read(t *testing.T, dir string, names ...string) *Theme {
	t.Helper()
	theme, err := Read(from(dir, names...))
	if err != nil {
		t.Fatalf("%v: %v", names, err)
	}
	return theme
}

// lines returns the stylesheet of a theme without its comment and empty lines.
func lines(theme *Theme) string {
	_, text, _ := strings.Cut(theme.CSS("x"), "*/\n")
	return strings.ReplaceAll(text, "\n\n", "\n")
}

// said returns what a theme has besides its values, for a message.
func said(theme *Theme) string {
	var b strings.Builder
	for _, o := range theme.Others {
		fmt.Fprintf(&b, "others in %s: %s\n", filepath.Base(o.Path), strings.Join(o.Themes, ", "))
	}
	for _, r := range theme.Replaced {
		fmt.Fprintf(&b, "%d replaced by %s\n", r.N, filepath.Base(r.What))
	}
	for _, n := range theme.Numbers {
		fmt.Fprintf(&b, "%s is %s, not %s\n", n.Name, n.Is, n.Was)
	}
	for _, l := range theme.Left {
		fmt.Fprintf(&b, "left out %s\n", l)
	}
	for _, p := range theme.Problems {
		b.WriteString(p + "\n")
	}
	return b.String()
}

func compare(t *testing.T, name, got, want string) {
	t.Helper()
	if want = strings.TrimPrefix(want, "\n"); got != want {
		t.Errorf("%s: got\n%s\nwant\n%s", name, got, want)
	}
}

// figma is what Figma saves for three collections of variables: a file for each mode. The color of another
// variable has the name of that one next to it, and a number says what it is for.
var figma = []string{
	"Primitives/Mode 1.tokens.json", `{
  "blue": {
    "500": {"$type": "color", "$value": {"colorSpace": "srgb", "components": [0.247, 0.235, 0.733], "alpha": 1, "hex": "#3F3CBB"}, "$extensions": {"com.figma.scopes": ["ALL_SCOPES"]}},
    "300": {"$type": "color", "$value": {"colorSpace": "srgb", "components": [0.729, 0.784, 0.98], "alpha": 1, "hex": "#BAC8FA"}}
  },
  "white": {"$type": "color", "$value": {"colorSpace": "srgb", "components": [1, 1, 1], "alpha": 1, "hex": "#FFFFFF"}},
  "$extensions": {"com.figma.modeName": "Mode 1"}
}`,
	"Colors/Light.tokens.json", `{
  "surface": {"$type": "color", "$value": {"colorSpace": "srgb", "components": [1, 1, 1], "alpha": 1, "hex": "#FFFFFF"}, "$extensions": {"com.figma.aliasData": {"targetVariableName": "white", "targetVariableSetName": "Primitives"}}},
  "text": {
    "link": {"$type": "color", "$value": {"colorSpace": "srgb", "components": [0.247, 0.235, 0.733], "alpha": 1, "hex": "#3F3CBB"}, "$extensions": {"com.figma.aliasData": {"targetVariableName": "blue/500", "targetVariableSetName": "Primitives"}}},
    "muted": {"$type": "color", "$value": {"colorSpace": "srgb", "components": [0, 0, 0], "alpha": 0.6000000238418579, "hex": "#000000"}}
  },
  "$extensions": {"com.figma.modeName": "Light"}
}`,
	"Colors/Dark.tokens.json", `{
  "surface": {"$type": "color", "$value": {"colorSpace": "srgb", "components": [0.0431, 0.0431, 0.0588], "alpha": 1, "hex": "#0B0B0F"}},
  "text": {
    "link": {"$type": "color", "$value": {"colorSpace": "srgb", "components": [0.729, 0.784, 0.98], "alpha": 1, "hex": "#BAC8FA"}, "$extensions": {"com.figma.aliasData": {"targetVariableName": "blue/300", "targetVariableSetName": "Primitives"}}},
    "muted": {"$type": "color", "$value": {"colorSpace": "srgb", "components": [1, 1, 1], "alpha": 0.6000000238418579, "hex": "#FFFFFF"}}
  },
  "$extensions": {"com.figma.modeName": "Dark"}
}`,
	"Sizes/Mode 1.tokens.json", `{
  "gap": {"md": {"$type": "number", "$value": 12, "$extensions": {"com.figma.scopes": ["GAP"]}}},
  "card": {"$type": "number", "$value": 10, "$extensions": {"com.figma.scopes": ["CORNER_RADIUS"]}},
  "large": {"$type": "number", "$value": 18, "$extensions": {"com.figma.scopes": ["FONT_SIZE"]}},
  "Heading font": {"$type": "string", "$value": "Source Sans 3", "$extensions": {"com.figma.scopes": ["FONT_FAMILY"]}},
  "is new": {"$type": "boolean", "$value": true}
}`,
}

const figmaCSS = `
@import "go4wind/theme.css";
@theme {
  --color-blue-500: #3f3cbb;
  --color-blue-300: #bac8fa;
  --color-white: #ffffff;
  --color-surface: var(--color-white);
  --color-text-link: var(--color-blue-500);
  --color-text-muted: rgb(0 0 0 / 0.6);
  --font-heading: "Source Sans 3", sans-serif;
  --text-large: 1.125rem; /* 18px */
  --spacing-md: 0.75rem; /* 12px */
  --radius-card: 0.625rem; /* 10px */
}
@theme inline {
  --text-color-link: var(--color-text-link);
  --text-color-muted: var(--color-text-muted);
  --max-width-md: var(--container-md);
}
@theme dark {
  --color-surface: #0b0b0f;
  --color-text-link: var(--color-blue-300);
  --color-text-muted: rgb(255 255 255 / 0.6);
}
`

func TestFigma(t *testing.T) {
	dir := folderOf(t, figma...)
	theme := read(t, dir, figma[0], figma[2], figma[4], figma[6])
	compare(t, "files", lines(theme), figmaCSS)
	compare(t, "files", said(theme), "left out 1 boolean\n")

	// The folder with all of them, and a .zip file for each collection
	inOrder := func(css string) string {
		all := strings.Split(css, "\n")
		slices.Sort(all)
		return strings.TrimSpace(strings.Join(all, "\n"))
	}
	compare(t, "the folder", inOrder(lines(read(t, dir, "."))), inOrder(figmaCSS))
	zips := t.TempDir()
	zipOf(t, filepath.Join(zips, "Primitives.zip"), "Mode 1.tokens.json", figma[1])
	zipOf(t, filepath.Join(zips, "Colors.ZIP"), "Light.tokens.json", figma[3], "Dark.tokens.json", figma[5], "__MACOSX/._Light.tokens.json", "?")
	zipOf(t, filepath.Join(zips, "Sizes.zip"), "Sizes/", "", "Sizes/Mode 1.tokens.json", figma[7])
	compare(t, ".zip files", lines(read(t, zips, "Primitives.zip", "Colors.ZIP", "Sizes.zip")), figmaCSS)

	// A name next to a value only counts if it has the same one, and is another variable
	of := func(value, name string) string {
		return `{"$type": "number", "$value": ` + value + `, "$extensions": {"com.figma.aliasData": {"targetVariableName": "` + name + `"}}}`
	}
	compare(t, "names of others", lines(read(t, folderOf(t, "a.json", `{"gap": {"md": {"$type": "number", "$value": 12}, "lg": `+of("12", "gap/md")+`, "xl": `+of("20", "gap/md")+`, "xs": `+of("4", "gap/xs")+`, "sm": `+of("8", "gap/none")+`}}`), "a.json")), `
@theme {
  --spacing-md: 0.75rem; /* 12px */
  --spacing-lg: var(--spacing-md);
  --spacing-xl: 1.25rem; /* 20px */
  --spacing-xs: 0.25rem; /* 4px */
  --spacing-sm: 0.5rem; /* 8px */
}
@theme inline {
  --max-width-md: var(--container-md);
  --max-width-lg: var(--container-lg);
  --max-width-xl: var(--container-xl);
  --max-width-xs: var(--container-xs);
  --max-width-sm: var(--container-sm);
}
`)

	// The name of a mode counts more than that of the file, which counts without one
	theme = read(t, folderOf(t, "a.json", colors("a", "#111"), "dark.json", `{"a": {"$type": "color", "$value": "#eee"}, "$extensions": {"com.example": 1}}`), "a.json", "dark.json")
	compare(t, "themes", strings.Join(theme.Themes, " "), "dark")
	dir = folderOf(t, "1.json", figma[3], "2.json", strings.ReplaceAll(figma[5], `"Dark"`, `"🌙 Dark mode"`), "light.json", figma[5])
	compare(t, "modes", lines(read(t, dir, "1.json", "2.json")), `
@import "go4wind/theme.css";
@theme {
  --color-surface: #ffffff;
  --color-text-link: #3f3cbb;
  --color-text-muted: rgb(0 0 0 / 0.6);
}
@theme inline {
  --text-color-link: var(--color-text-link);
  --text-color-muted: var(--color-text-muted);
}
@theme dark {
  --color-surface: #0b0b0f;
  --color-text-link: #bac8fa;
  --color-text-muted: rgb(255 255 255 / 0.6);
}
`)
}

// forms are the same tokens in all the forms that files have.
var forms = []string{
	// The standard, also with comments and a comma too many
	"standard/light.tokens.json", "\ufeff" + `{
  "color": {
    "$type": "color",
    "brand": {"$value": "#3F3CBB", "$description": "Not for text"}, // of the logo
    "link": {"$value": "{color.brand}"},
  },
  "font": {"family": {"body": {"$type": "fontFamily", "$value": ["Inter", "sans-serif"]}}},
  "text": {"title": {"$type": "typography", "$value": {"fontFamily": "{font.family.body}", "fontSize": {"value": 24, "unit": "px"}, "fontWeight": 700, "lineHeight": 1.2}}},
  "spacing": {"gutter": {"$type": "dimension", "$value": {"value": 16, "unit": "px"}}},
}`,
	"standard/dark.tokens.json", `{"color": {"link": {"$type": "color", "$value": "#BAC8FA"}}}`,

	// Style Dictionary, before there was a standard
	"old/tokens.json", `{
  "color": {
    "brand": {"value": "#3F3CBB", "comment": "Not for text"},
    "link": {"value": "{color.brand.value}"}
  },
  "font": {"family": {"body": {"value": "Inter, sans-serif", "type": "fontFamily"}}},
  "text": {"title": {"value": {"fontFamily": "{font.family.body}", "fontSize": "24px", "fontWeight": "Bold", "lineHeight": "120%"}, "type": "typography"}},
  "spacing": {"gutter": {"value": "16px"}}
}`,
	"old/tokens.dark.json", `{"color": {"link": {"value": "#BAC8FA"}}}`,

	// Only names and values
	"plain/tokens.json", `{
  "color": {"brand": "#3F3CBB", "link": "{color.brand}", "dark": {"link": "#BAC8FA"}, "light": {"link": "{color.brand}"}},
  "font": {"family": {"body": "Inter, sans-serif"}},
  "text": {"title": {"size": 24, "line-height": 1.2, "font-weight": "bold"}},
  "spacing": {"gutter": 16}
}`,

	// Tokens Studio, with all sets in one file
	"studio.json", `{
  "core": {
    "color": {"brand": {"value": "#3F3CBB", "type": "color"}},
    "fontFamilies": {"body": {"value": "Inter", "type": "fontFamilies"}},
    "spacing": {"gutter": {"value": "16", "type": "spacing"}}
  },
  "light": {"color": {"link": {"value": "{color.brand}", "type": "color"}}},
  "dark": {"color": {"link": {"value": "#BAC8FA", "type": "color"}}},
  "styles": {"text": {"title": {"value": {"fontFamily": "{fontFamilies.body}", "fontSize": "24", "fontWeight": "Bold", "lineHeight": "120%"}, "type": "typography"}}},
  "unused": {"color": {"brand": {"value": "red", "type": "color"}}},
  "$themes": [
    {"id": "1", "name": "dark", "selectedTokenSets": {"core": "source", "dark": "enabled", "styles": "enabled", "unused": "disabled"}},
    {"id": "2", "name": "light", "selectedTokenSets": {"core": "source", "light": "enabled", "styles": "enabled"}}
  ],
  "$metadata": {"tokenSetOrder": ["core", "styles", "light", "dark", "nowhere"]}
}`,

	// Penpot, where each value is a text, and the parts of a text style have the names of types
	"penpot.json", `{
  "core": {
    "color": {"brand": {"$value": "#3f3cbb", "$type": "color", "$description": ""}, "link": {"$value": "{color.brand}", "$type": "color"}},
    "font": {"body": {"$value": ["Inter"], "$type": "fontFamilies"}},
    "text": {"title": {"$value": {"fontFamilies": "{font.body}", "fontSizes": "24", "fontWeights": "bold", "lineHeights": "1.2", "textCase": "none"}, "$type": "typography"}},
    "spacing": {"gutter": {"$value": "16", "$type": "spacing"}}
  },
  "night": {"color": {"link": {"$value": "#bac8fa", "$type": "color"}}},
  "$themes": [
    {"name": "Light", "group": "Mode", "description": "", "is-source": false, "selectedTokenSets": {"core": "enabled"}},
    {"name": "Dark", "group": "Mode", "description": "", "is-source": false, "selectedTokenSets": {"core": "enabled", "night": "enabled"}}
  ],
  "$metadata": {"tokenSetOrder": ["core", "night"], "activeThemes": ["Mode/Light"], "activeSets": ["core"]}
}`,

	// A design system that Claude has made
	"claude/tokens.json", `{
  "name": "Shop", "version": 1, "meta": {"source": "a sketch"},
  "color": {
    "themes": [{"id": "light", "name": "Light"}, {"id": "dark", "name": "Dark"}],
    "tokens": [
      {"name": "brand", "value": "#3f3cbb", "usage": "Not for text"},
      {"name": "link", "value": {"light": "{brand}", "dark": "#bac8fa"}, "usage": "Text on white"}
    ]
  },
  "type": {
    "fonts": [{"family": "Inter", "file": "fonts/Inter.woff2", "weight": "400 700"}],
    "families": {"body": "Inter, sans-serif"},
    "groups": [{"name": "Headings", "family": "body", "styles": [{"name": "title", "fontSize": "24px", "lineHeight": 1.2, "fontWeight": 700, "sample": "Good morning", "usage": "One for each page"}]}]
  },
  "spacing": {"note": "Few of them", "tokens": [{"name": "space-gutter", "value": "16px", "usage": "Around the page"}]}
}`,

	// The standard's file that says which others count
	"resolver/parts/base.json", `{
  "color": {"brand": {"$type": "color", "$value": "#3F3CBB"}},
  "font": {"family": {"body": {"$type": "fontFamily", "$value": "Inter"}}},
  "text": {"title": {"$type": "typography", "$value": {"fontFamily": "{font.family.body}", "fontSize": {"value": 24, "unit": "px"}, "fontWeight": 700, "lineHeight": 1.2}}}
}`,
	"modes.json", `{"dark": {"color": {"link": {"$type": "color", "$value": "#BAC8FA"}}}}`,
	"resolver/tokens.resolver.json", `{
  "version": "2025.10",
  "sets": {"base": {"sources": [{"$ref": "parts/base.json"}, {"spacing": {"gutter": {"$type": "dimension", "$value": {"value": 16, "unit": "px"}}}}]}},
  "modifiers": {"mode": {"default": "dark", "contexts": {
    "dark": [{"$ref": "../modes.json#/dark"}],
    "light": [{"color": {"link": {"$type": "color", "$value": "{color.brand}"}}}]
  }}},
  "resolutionOrder": [{"$ref": "#/sets/base"}, {"$ref": "#/modifiers/mode"}]
}`,
}

func TestForms(t *testing.T) {
	const want = `
@import "go4wind/theme.css";
@theme {
  --color-brand: #3f3cbb;
  --color-link: var(--color-brand);
  --font-body: Inter, sans-serif;
  --text-title: 1.5rem; /* 24px, with font-body */
  --text-title--line-height: 1.2;
  --text-title--font-weight: 700;
  --spacing-gutter: 1rem; /* 16px */
}
@theme dark {
  --color-link: #bac8fa;
}
`
	dir := folderOf(t, forms...)
	for _, files := range [][]string{
		{"standard/light.tokens.json", "standard/dark.tokens.json"}, {"standard"}, {"standard/light.tokens.json", "dark=standard/dark.tokens.json"},
		{"old/tokens.json", "old/tokens.dark.json"}, {"old"}, {"plain/tokens.json"}, {"plain"}, {"studio.json"}, {"penpot.json"}, {"claude/tokens.json"}, {"claude"}, {"resolver/tokens.resolver.json"},
	} {
		theme := read(t, dir, files...)
		name := strings.Join(files, " ")
		want := want
		if strings.HasPrefix(name, "plain") { // where nothing says that these belong together
			want = strings.Replace(want, ", with font-body", "", 1)
		}
		compare(t, name, lines(theme), want)
		compare(t, name, said(theme), "")
	}
}

// colors writes a file with colors: their places, each with its value behind it.
func colors(all ...string) string {
	root := newObject()
	root.set("$type", "color")
	for i := 0; i < len(all); i += 2 {
		in := root
		for _, name := range strings.Split(all[i], "/") {
			if in.object(name) == nil {
				in.set(name, newObject())
			}
			in = in.object(name)
		}
		in.set("$value", all[i+1])
	}
	var b strings.Builder
	writeJSON(&b, root, "")
	return b.String()
}

// The values of a theme can be in a file or in a group of their own.
func TestThemes(t *testing.T) {
	const dark = `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
  --color-u: #222;
}
@theme dark {
  --color-a: #eee;
}
`
	palettes := []string{"base.json", colors("a", "{red}", "u", "{blue}"), "palettes/ocean.json", colors("red", "#00f", "blue", "#0ff"),
		"palettes/default.json", colors("red", "#f00", "blue", "#00f"), "palettes/sand.json", colors("red", "#a00")}

	// Tokens Studio, with one theme of each group at a time
	const sets = `"core": {"red": {"value": "#f00", "type": "color"}}, "light": {"a": {"value": "{red}", "type": "color"}}, "dark": {"a": {"value": "#a00", "type": "color"}},
"acme": {"logo": {"value": "#0a0", "type": "color"}}, "zeta": {"logo": {"value": "#00a", "type": "color"}}`
	const groups = `[
{"name": "Dark", "group": "Mode", "selectedTokenSets": {"core": "source", "dark": "enabled"}}, {"name": "Light", "group": "Mode", "selectedTokenSets": {"core": "source", "light": "enabled"}},
{"name": "Acme", "group": "Brand", "selectedTokenSets": {"acme": "enabled"}}, {"name": "Zeta", "group": "Brand", "selectedTokenSets": {"zeta": "enabled", "light": "disabled"}}]`
	studio := []string{"s.json", "{" + sets + `, "$themes": ` + groups + "}"}
	const brands = `
@import "go4wind/theme.css";
@theme {
  --color-red: #f00;
  --color-a: var(--color-red);
  --color-logo: #0a0;
}
`
	const modes = `{"resolutionOrder": [
{"type": "modifier", "name": "theme", "contexts": {"sepia": [{"a": {"$type": "color", "$value": "#fed"}}], "light": [{"a": {"$type": "color", "$value": "#fff"}}], "Dark mode": [{"a": {"$type": "color", "$value": "#000"}}]}},
{"type": "modifier", "name": "density", "default": "cosy", "contexts": {"compact": [{"space": {"gutter": {"$type": "dimension", "$value": "8px"}}}], "cosy": [{"space": {"gutter": {"$type": "dimension", "$value": "16px"}}}]}}
]}`
	const system = `{"color": {"themes": [{"id": "dark", "name": "Dark"}, {"id": "light", "name": "Light"}, {"id": "high-contrast", "name": "High contrast"}], "tokens": [
{"name": "page", "value": {"dark": "#000", "light": "#fff", "high-contrast": "#ff0"}}, {"name": "brand", "value": "#3f3cbb"}, {"name": "focus", "value": {"dark": "{page}", "light": "{brand}"}}]},
"shadow": {"tokens": [{"name": "shadow-card", "value": {"dark": "none", "light": "0 1px 2px {brand}"}}]}}`
	const ofSystem = `
@import "go4wind/theme.css";
@theme {
  --color-page: #fff;
  --color-brand: #3f3cbb;
  --color-focus: var(--color-brand);
  --shadow-card: 0 1px 2px #3f3cbb;
}
@theme dark {
  --color-page: #000;
  --color-focus: var(--color-page);
  --shadow-card: none;
}
`

	folders := []string{"default/colors.tokens.json", colors("a", "#111", "u", "#222"), "default/sizes.tokens.json", tokensOf(t, "space/gutter", "dimension", ""),
		"coral/colors.tokens.json", colors("a", "#f00"), "coral/sizes.tokens.json", tokensOf(t, "space/gutter", "dimension", `"8px"`)}
	const ofFolders = `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
  --color-u: #222;
  --spacing-gutter: 0.75rem; /* 12px */
}
@theme coral {
  --color-a: #f00;
  --spacing-gutter: 0.5rem; /* 8px */
}
`
	// themes has three of Tokens Studio, each with a set of its own
	themes := func(names ...string) []string {
		return []string{"s.json", fmt.Sprintf(`{"1": {"a": {"value": "#111", "type": "color"}}, "2": {"a": {"value": "#222", "type": "color"}}, "3": {"a": {"value": "#333", "type": "color"}},
"$themes": [{"name": "%s", "selectedTokenSets": {"1": "enabled"}}, {"name": "%s", "selectedTokenSets": {"2": "enabled"}}, {"name": "%s", "selectedTokenSets": {"3": "enabled"}}]}`, names[0], names[1], names[2])}
	}
	// contexts has three of the standard's resolver
	contexts := func(usual string, names ...string) []string {
		return []string{"r.json", fmt.Sprintf(`{"resolutionOrder": [7, {"type": "modifier", "name": "empty", "contexts": {}}, {"type": "modifier", "name": "theme", "default": "%s", "contexts": {
"%s": [{"a": {"$type": "color", "$value": "#111"}}], "%s": [{"a": {"$type": "color", "$value": "#222"}}], "%s": [{"a": {"$type": "color", "$value": "#333"}}]}}]}`, usual, names[0], names[1], names[2])}
	}
	usual := func(value, others string) string {
		return "\n@theme {\n  --color-a: " + value + ";\n}\nothers in " + others + "\n"
	}
	both := func(light, dark, others string) string {
		return "\n@import \"go4wind/theme.css\";\n@theme {\n  --color-a: " + light + ";\n}\n@theme dark {\n  --color-a: " + dark + ";\n}\nothers in " + others + "\n"
	}

	for _, c := range []struct {
		name  string
		files []string
		words string // of the command
		want  string
	}{
		// The one that counts if nobody chooses another
		{"the light theme first", themes("Sepia", "Day light", "Dark"), "s.json", both("#222", "#333", "s.json: sepia")},
		{"the default theme first", themes("Sepia", "Default", "Dark"), "s.json", both("#222", "#333", "s.json: sepia")},
		{"a theme without a name", themes("", "Day light", "Dark"), "s.json", strings.Split(both("#222", "#333", ""), "others")[0]},
		{"a dark theme that the command asks for", themes("Acme dark", "Acme", "Sepia"), "dark=s.json", both("#222", "#111", "s.json: sepia")},
		{"a file that is there twice", contexts("light", "light", "ocean", "sepia"), "ocean=r.json light=r.json", `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
}
@theme ocean {
  --color-a: #222;
}
others in r.json: sepia
`},
		{"another one before the dark theme", themes("Dark", "Sepia", "Ocean"), "s.json", both("#222", "#111", "s.json: ocean")},
		{"the default of the file", contexts("sepia", "light", "default", "sepia"), "r.json", usual("#333", "r.json: light, default")},
		{"a dark default next to a light theme", contexts("dark", "sepia", "dark", "light"), "r.json", both("#333", "#222", "r.json: sepia")},
		{"a dark default without a light theme", contexts("dark", "sepia", "dark", "base"), "r.json", usual("#222", "r.json: sepia, base")},
		{"no default", contexts("", "sepia", "light", "dark"), "r.json", both("#222", "#333", "r.json: sepia")},
		{"themes in folders", folders, ".", strings.Split(ofFolders, "@theme coral")[0][len("\n@import \"go4wind/theme.css\";"):] + "others in tokens: coral\n"},
		{"another theme in a folder", folders, "coral=.", ofFolders},
		{"names with dark at the start", []string{"light-colors.json", colors("a", "#111"), "dark-colors.json", colors("a", "#eee"), "sepia-colors.json", colors("a", "#fed")}, ".", both("#111", "#eee", "tokens: sepia-colors")},
		{"names with only dark", []string{"colors.json", colors("a", "#111"), "dark-colors.json", colors("a", "#eee"), "sepia-colors.json", colors("a", "#fed")}, ".", both("#111", "#eee", "tokens: sepia-colors")},
		{"dark for something else", []string{"base.json", colors("a", "#111"), "dark-red.json", colors("a", "#a00")}, ".", usual("#111", "tokens: dark-red")},
		// other has other values than base, and nothing of more
		{"a file that clashes with one of two", []string{"base.json", colors("a", "#111"), "more.json", colors("c", "#222", "d", "#333"), "other.json", colors("a", "#444")}, ".", `
@theme {
  --color-a: #111;
  --color-c: #222;
  --color-d: #333;
}
others in tokens: other
`},
		// 1 and 3 have more tokens together than 2
		{"a file that clashes with two", []string{"1.json", colors("a", "#111"), "2.json", colors("a", "#222", "c", "#222"), "3.json", colors("c", "#333", "d", "#333")}, ".", `
@theme {
  --color-a: #111;
  --color-c: #333;
  --color-d: #333;
}
others in tokens: 2
`},
		{"dark files that clash", []string{"base.json", colors("a", "#111", "u", "#111"), "1.dark.json", colors("c", "#222", "d", "#222"), "2.dark.json", colors("a", "#333", "c", "#333", "f", "#333")}, ".", `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
  --color-u: #111;
  --color-c: #333;
  --color-f: #333;
}
@theme dark {
  --color-a: #333;
}
others in tokens: 1-dark
`},
		{"the last set in the order", []string{"s.json", `{"1": {"a": {"value": "#111", "type": "color"}}, "2": {"a": {"value": "#222", "type": "color"}}, "$themes": [{"name": "All", "selectedTokenSets": {"1": "enabled", "2": "enabled"}}], "$metadata": {"tokenSetOrder": ["2", "1"]}}`}, "s.json",
			"\n@theme {\n  --color-a: #111;\n}\n"},
		{"themes without sets", []string{"s.json", `{"1": {"a": {"value": "#111", "type": "color"}}, "dark": {"a": {"value": "#222", "type": "color"}}, "$themes": [{"name": "Default", "selectedTokenSets": {}}]}`}, "s.json",
			"\n@import \"go4wind/theme.css\";\n@theme {\n  --color-a: #111;\n}\n@theme dark {\n  --color-a: #222;\n}\n"},
		// Both groups have a theme with the name Default, and Two needs the one of the other group
		{"a theme of one group", []string{"s.json", `{"day": {"a": {"value": "#111", "type": "color"}}, "night": {"a": {"value": "#222", "type": "color"}}, "one": {"logo": {"value": "#333", "type": "color"}}, "two": {"logo": {"value": "{a}", "type": "color"}}, "$themes": [
{"name": "Default", "group": "Mode", "selectedTokenSets": {"day": "enabled"}}, {"name": "Night", "group": "Mode", "selectedTokenSets": {"night": "enabled"}},
{"name": "Default", "group": "Brand", "selectedTokenSets": {"one": "enabled"}}, {"name": "Two", "group": "Brand", "selectedTokenSets": {"two": "enabled"}}]}`}, "two=s.json", `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
  --color-logo: #333;
}
@theme two {
  --color-logo: var(--color-a);
}
others in s.json: night
`},
		{"sets of the resolver in other sets", []string{"r.json", `{"sets": {"all": {"sources": [7, {"$ref": "#/sets/colors"}, {"$ref": "./more.json"}]}, "colors": {"sources": [{"a": {"$type": "color", "$value": "#111"}}]}}, "resolutionOrder": [{"$ref": "#/sets/all"},
{"type": "modifier", "name": "one", "contexts": {"compact": [{"c": {"$type": "color", "$value": "#222"}}]}}, {"type": "modifier", "name": "two", "contexts": {"base": [{"d": {"$type": "color", "$value": "#333"}}], "wide": [{"d": {"$type": "color", "$value": "#444"}}]}},
{"type": "modifier", "name": "three", "contexts": {"base": [{"f": {"$type": "color", "$value": "#555"}}], "wide": [{"f": {"$type": "color", "$value": "#666"}}]}}]}`, "more.json", colors("u", "#777")}, "r.json", `
@theme {
  --color-a: #111;
  --color-u: #777;
  --color-c: #222;
  --color-d: #333;
  --color-f: #555;
}
others in r.json: wide
`},

		{"nothing says that a file is for a theme", []string{"a.json", colors("a", "#111", "u", "#222"), "b.json", colors("u", "#333", "c", "#444")}, "a.json b.json", `
@theme {
  --color-a: #111;
  --color-u: #333;
  --color-c: #444;
}
1 replaced by b.json
`},
		{"the command says it", []string{"a.json", colors("a", "#111", "u", "#222"), "b.json", colors("u", "#333", "c", "#444")}, "a.json ocean=b.json", `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
  --color-u: #222;
  --color-c: #444;
}
@theme ocean {
  --color-u: #333;
}
`},
		{"the command says it for all", []string{"a.dark.json", colors("a", "#111"), "b.json", colors("a", "#222"), "c.dark.json", colors("a", "#333")}, "light=a.dark.json dark=b.json ocean=c.dark.json", `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
}
@theme dark {
  --color-a: #222;
}
@theme ocean {
  --color-a: #333;
}
`},
		{"two files for a theme", []string{"a.json", colors("a", "#111", "u", "#222"), "1.json", colors("a", "#00f"), "2.json", colors("u", "#0ff")}, "a.json ocean=1.json ocean=2.json", `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
  --color-u: #222;
}
@theme ocean {
  --color-a: #00f;
  --color-u: #0ff;
}
`},
		// u is what a is, also in ocean, but not where both count. ocean:dark repeats nothing
		{"two themes at a time", []string{"a.json", colors("a", "#111", "u", "{a}", "c", "#333"), "d.json", colors("a", "#eee", "c", "#333"), "o.json", colors("a", "#00f", "c", "#ccc"),
			"od.json", colors("a", "#aaf", "u", "#abc", "c", "#ccc")}, "a.json dark=d.json ocean=o.json ocean:dark=od.json", `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
  --color-u: var(--color-a);
  --color-c: #333;
}
@theme dark {
  --color-a: #eee;
}
@theme ocean {
  --color-a: #00f;
  --color-c: #ccc;
}
@theme ocean:dark {
  --color-a: #aaf;
  --color-u: #abc;
}
`},
		// The value for both comes last, wherever it is in the command. Without one, a is written again, because
		// the variants of a project say which of the two themes would win
		{"two themes at a time, in another order", []string{"a.json", colors("a", "#111", "c", "#222"), "d.json", colors("a", "#eee", "c", "#ddd"), "o.json", colors("a", "#00f", "c", "#0ff"),
			"od.json", colors("c", "#222")}, "a.json ocean:dark=od.json ocean=o.json dark=d.json", `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
  --color-c: #222;
}
@theme ocean {
  --color-a: #00f;
  --color-c: #0ff;
}
@theme dark {
  --color-a: #eee;
  --color-c: #ddd;
}
@theme ocean:dark {
  --color-a: #eee;
  --color-c: #222;
}
`},
		// The last file counts, and in the same file a value for the theme
		{"groups for themes, and values without", []string{"a.json", colors("light/a", "#111", "light/c", "#222", "dark/a", "#eee", "dark/c", "#ddd", "c", "#333"), "b.json", colors("a", "#444")}, "a.json b.json", `
@import "go4wind/theme.css";
@theme {
  --color-c: #222;
  --color-a: #444;
}
@theme dark {
  --color-c: #ddd;
}
`},
		{"half of them for both", []string{"a.json", colors("light/a", "#111", "light/c", "#222", "dark/a", "#eee", "dark/d", "#ddd")}, "a.json", `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
  --color-c: #222;
  --color-d: #ddd;
}
@theme dark {
  --color-a: #eee;
}
`},
		{"few of them for both", []string{"a.json", colors("light/a", "#111", "light/c", "#222", "light/d", "#333", "dark/a", "#eee", "dark/u", "#ddd", "dark/x", "#ccc")}, "a.json", `
@theme {
  --color-light-a: #111;
  --color-light-c: #222;
  --color-light-d: #333;
  --color-dark-a: #eee;
  --color-dark-u: #ddd;
  --color-dark-x: #ccc;
}
`},
		{"colors with these names", []string{"a.json", colors("light", "#fff", "dark", "#000", "brand/light", "#aaf", "brand/dark", "#00a")}, "a.json", `
@theme {
  --color-light: #fff;
  --color-dark: #000;
  --color-brand-light: #aaf;
  --color-brand-dark: #00a;
}
`},
		{"one group for all", []string{"a.json", colors("dark/a", "#111", "dark/c", "#222")}, "a.json", `
@theme {
  --color-a: #111;
  --color-c: #222;
}
`},
		{"another theme with groups", []string{"a.json", colors("light/a", "#111", "light/c", "#222", "dark/a", "#eee", "dark/c", "#ddd"), "o.json", colors("light/a", "#00f", "dark/a", "#aaf")}, "a.json ocean=o.json", `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
  --color-c: #222;
}
@theme ocean {
  --color-a: #00f;
}
@theme dark {
  --color-a: #eee;
  --color-c: #ddd;
}
@theme ocean:dark {
  --color-a: #aaf;
}
`},
		{"another theme without groups", []string{"a.json", colors("light/a", "#111", "dark/a", "#eee"), "o.json", colors("a", "#00f")}, "a.json ocean=o.json", `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
}
@theme ocean {
  --color-a: #00f;
}
@theme dark {
  --color-a: #eee;
}
`},
		{"light is the usual one", []string{"day.json", colors("a", "#111", "u", "#222"), "night.json", colors("a", "#eee")}, "light=day.json dark=night.json", dark},
		{"the dark file first", []string{"Dark.tokens.json", colors("a", "#eee"), "Light.tokens.json", colors("a", "#111", "u", "#222")}, "Dark.tokens.json Light.tokens.json", dark},
		{"dark next to another name", []string{"Colors.tokens.json", colors("a", "#111", "u", "#222"), "dark.tokens.json", colors("a", "#eee")}, "Colors.tokens.json dark.tokens.json", dark},
		{"the name of a theme", []string{"base.tokens.json", colors("a", "#111"), "Harbor Blue.tokens.json", colors("a", "#222")}, ".", usual("#111", "tokens: harbor-blue")},
		{"names that begin with that of another one", []string{"brand.tokens.harbor.json", colors("a", "#222"), "brand.tokens.json", colors("a", "#111"), "brand.tokens.ocean.json", colors("a", "#333")}, ".", usual("#111", "tokens: brand-harbor, brand-ocean")},
		{"the theme at the end", []string{"a.tokens.dark.json", colors("a", "#eee"), "b.tokens.light.json", colors("a", "#111", "u", "#222")}, "a.tokens.dark.json b.tokens.light.json", dark},
		{"only a dark file", []string{"dark.json", colors("a", "#111")}, "dark.json", "@theme {\n  --color-a: #111;\n}\n"},

		{"groups", []string{"a.json", colors("dark/a", "#eee", "light/a", "#111", "light/u", "#222")}, "a.json", dark},
		{"groups for colors", []string{"a.json", colors("brand/color/Light mode/a", "#111", "brand/color/Dark mode/a", "#eee", "brand/color/u", "#222")}, "a.json", `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
  --color-u: #222;
}
@theme dark {
  --color-a: #eee;
}
`},
		{"a button that is light or dark", []string{"a.json", colors("button/light/bg", "#111", "button/dark/bg", "#eee", "u", "#222")}, "a.json", `
@theme {
  --color-button-light-bg: #111;
  --color-button-dark-bg: #eee;
  --color-u: #222;
}
`},
		{"names in only one of the groups", []string{"a.json", colors("light/50", "#111", "light/a", "#222", "dark/500", "#eee")}, "a.json", `
@theme {
  --color-light-50: #111;
  --color-light-a: #222;
  --color-dark-500: #eee;
}
`},
		{"all in a group for the theme of the file", []string{"1.json", colors("Light/a", "#111", "Light/u", "#222"), "2.json", colors("Dark/a", "#eee")}, "1.json dark=2.json", dark},

		{"a folder with a dark file", []string{"colors.json", colors("a", "#111", "u", "#222"), "colors.dark.json", colors("a", "#eee")}, ".", dark},
		{"a folder with a dark folder", []string{"dark/colors.json", colors("a", "#eee"), "light/colors.json", colors("a", "#111", "u", "#222")}, ".", dark},
		{"a folder with a pair", []string{"dark-semantic.json", colors("a", "#eee"), "light-semantic.json", colors("a", "#111", "u", "#222")}, ".", dark},
		{"a folder with palettes", palettes, ".", `
@theme {
  --color-a: var(--color-red);
  --color-u: var(--color-blue);
  --color-red: #f00;
  --color-blue: #00f;
}
others in tokens: ocean, sand
`},
		{"one of the palettes", palettes, "Ocean=.", `
@import "go4wind/theme.css";
@theme {
  --color-a: var(--color-red);
  --color-u: var(--color-blue);
  --color-red: #f00;
  --color-blue: #00f;
}
@theme Ocean {
  --color-red: #00f;
  --color-blue: #0ff;
}
others in tokens: sand
`},
		{"a folder with brands", []string{"brands/a/color.json", colors("brand", "#a00"), "brands/b/color.json", colors("brand", "#0b0", "u", "#222"), "base/color.json", colors("a", "#111")}, ".", `
@theme {
  --color-a: #111;
  --color-brand: #0b0;
  --color-u: #222;
}
others in tokens: a
`},

		{"Tokens Studio", studio, "s.json", brands + `@theme dark {
  --color-a: #a00;
}
others in s.json: zeta
`},
		{"another theme of Tokens Studio", studio, "zeta=s.json", brands + `@theme zeta {
  --color-logo: #00a;
}
@theme dark {
  --color-a: #a00;
}
`},
		{"a folder of Tokens Studio", []string{"all.json", `{"x": 1}`, "$themes.json", strings.Replace(groups, `"zeta": "enabled"`, `"brands/other": "enabled"`, 1), "$metadata.json", `{"tokenSetOrder": ["core", "light", "dark", "acme", "brands/other"]}`,
			"core.json", `{"red": {"value": "#f00", "type": "color"}}`, "light.json", `{"a": {"value": "{red}", "type": "color"}}`, "dark.json", `{"a": {"value": "#a00", "type": "color"}}`,
			"acme.json", `{"logo": {"value": "#0a0", "type": "color"}}`, "brands/other.json", `{"logo": {"value": "#00a", "type": "color"}}`}, ".", brands + `@theme dark {
  --color-a: #a00;
}
others in tokens: zeta
`},
		{"Tokens Studio without themes", []string{"s.json", "{" + sets + `, "$themes": []}`}, "s.json", brands + `@theme dark {
  --color-a: #a00;
}
others in s.json: zeta
`},
		{"Tokens Studio with only the order", []string{"s.json", "{" + sets + `, "$metadata": {"tokenSetOrder": ["zeta", "core"]}}`}, "s.json", `
@import "go4wind/theme.css";
@theme {
  --color-logo: #00a;
  --color-red: #f00;
  --color-a: var(--color-red);
}
@theme dark {
  --color-a: #a00;
}
others in s.json: acme
`},
		// The older form is one where most have a value, whatever is next to it. In the other one, a name can be "value" too
		{"notes next to values", []string{"s.json", `{"strength": {"type": "fontWeight", "description": "Ours", "comment": "Of 2024", "a": {"value": 600}}}`}, "s.json", "\n@theme {\n  --font-weight-strength-a: 600;\n}\n"},
		{"types of values and of groups", []string{"s.json", `{"strength": {"$type": "fontWeight", "a": {"value": 600}, "label": "Ours"}, "strong": {"value": 700, "type": "fontWeight"}, "card": {"wide": {"value": 12, "type": "number", "$extensions": {"com.figma.scopes": ["CORNER_RADIUS"]}}}}`}, "s.json", `
@theme {
  --font-weight-strength-a: 600;
  --font-weight-strong: 700;
  --radius-card-wide: 0.75rem; /* 12px */
}
`},
		{"a name that is value", []string{"s.json", `{"color": {"a": "#111", "u": "#222", "chart": {"value": "#333", "label": "#444"}}}`}, "s.json", `
@theme {
  --color-a: #111;
  --color-u: #222;
  --color-chart-value: #333;
  --color-chart-label: #444;
}
`},
		{"groups with other notes", []string{"s.json", `{"brand": {"a": {"value": "#111", "type": "color"}}, "$metadata": {"version": 1, "by": "Kim"}}`}, "s.json", "\n@theme {\n  --color-brand-a: #111;\n}\n"},
		{"two dark themes", []string{"s.json", `{"l": {"a": {"value": "#111", "type": "color"}, "u": {"value": "#222", "type": "color"}}, "h": {"a": {"value": "#fff", "type": "color"}}, "d": {"a": {"value": "#eee", "type": "color"}}, "$themes": [
{"name": "Dark high", "selectedTokenSets": {"l": "source", "h": "enabled"}}, {"name": "Light", "selectedTokenSets": {"l": "enabled"}}, {"name": "Dark", "selectedTokenSets": {"l": "source", "d": "enabled"}}]}`}, "s.json",
			dark + "others in s.json: dark-high\n"},
		{"a folder with only a dark file", []string{"dark.json", colors("a", "#eee")}, ".", "\n@theme {\n  --color-a: #eee;\n}\n"},
		// Only two of these files have tokens
		{"a folder with all kinds of files", []string{".a.json", colors("no", "#f00"), "b.json", `{"color": {"a": "#111"}}`, "r.json", modes, "s.json", `{"$schema": "https://json-schema.org/draft/2020-12/schema", "properties": {"no": {"value": "red", "type": "color"}}}`,
			"x.tokens/c.json", `{"color": {"c": "#222"}}`, "README.md", "# Colors"}, ".", "\n@theme {\n  --color-a: #111;\n  --color-c: #222;\n}\n"},
		{"a dark theme with a longer name", []string{"s.json", `{"l": {"a": {"value": "#111", "type": "color"}, "u": {"value": "#222", "type": "color"}}, "d": {"a": {"value": "#eee", "type": "color"}}, "$themes": [
{"name": "Acme Dark", "selectedTokenSets": {"l": "source", "d": "enabled"}}, {"name": "Acme Light", "selectedTokenSets": {"l": "enabled"}}, {"name": "Acme Dark High", "selectedTokenSets": {"l": "source", "d": "enabled"}}]}`}, "s.json",
			dark + "others in s.json: acme-dark-high\n"},
		// These sets are groups
		{"references with the names of sets", []string{"s.json", `{"$metadata": {"tokenSetOrder": ["primitives", "semantic"]},
"primitives": {"red": {"value": "#f00", "type": "color"}}, "semantic": {"a": {"value": "{primitives.red}", "type": "color"}}}`}, "s.json", `
@theme {
  --color-red: #f00;
  --color-a: var(--color-red);
}
`},

		{"dark in light", []string{"a.json", colors("color/light/on/dark/a", "#111", "color/light/on/light/a", "#222", "color/dark/on/dark/a", "#333", "color/dark/on/light/a", "#444")}, "a.json", `
@import "go4wind/theme.css";
@theme {
  --color-on-dark-a: #111;
  --color-on-light-a: #222;
}
@theme dark {
  --color-on-dark-a: #333;
  --color-on-light-a: #444;
}
`},

		// Two tokens with the same name are one only if they are the same in all themes
		{"the same token twice", []string{"a.json", colors("red", "#f00", "color/red", "#f00", "blue", "#00f", "color/blue", "#00f"), "dark.json", colors("color/blue", "#aaf")}, "a.json dark.json", `
@import "go4wind/theme.css";
@theme {
  --color-red: #f00;
  --color-blue: #00f;
  --color-color-blue: #00f;
}
@theme dark {
  --color-blue: #aaf;
}
`},

		// Nothing refers to itself, and a value that is wrong in one theme only is left out there
		{"references", []string{"a.json", tokensOf(t, "color/red", "color", `"{red}"`, "red", "color", `"#f00"`, "color/one", "color", `"{two}"`, "two", "color", `"#222"`, "Two", "color", `"#aaa"`, "TWO", "color", `"#bbb"`, "three", "color", `"{TWO}"`), "dark.json", tokensOf(t, "color/one", "color", `"#111"`, "two", "color", `"{nothing}"`)}, "a.json dark.json", `
@import "go4wind/theme.css";
@theme {
  --color-red: #f00;
  --color-one: var(--color-two);
  --color-two: #222;
  --color-color-two: #aaa;
  --color-three: #bbb;
}
@theme dark {
  --color-one: #111;
}
two: in dark it needs nothing, which isn't there
TWO: another token has the same name for a class
`},
		{"wrong for one only", []string{"a.json", tokensOf(t, "font size/b", "dimension", "", "space/a", "dimension", `"{font size.b}"`), "dark.json", tokensOf(t, "font size/b", "dimension", `"-4px"`)}, "a.json dark.json", `
@import "go4wind/theme.css";
@theme {
  --text-b: 0.75rem; /* 12px */
  --spacing-a: var(--text-b);
}
@theme dark {
  --spacing-a: -0.25rem; /* -4px */
}
font size/b: in dark "-4px" is no value for a text size
`},
		{"a variable of your own", []string{"a.json", tokensOf(t, "shadow/s", "shadow", `"0 1px 2px var(--x)"`, "shadow/t", "shadow", `"0 1px 2px var(--x)"`), "dark.json", tokensOf(t, "shadow/s", "shadow", `"0 2px 4px var(--x)"`, "shadow/t", "shadow", `"0 1px 2px var(--x)"`)}, "a.json dark.json", `
@import "go4wind/theme.css";
@theme {
  --shadow-s: 0 1px 2px var(--x);
  --shadow-t: 0 1px 2px var(--x);
}
@theme dark {
  --shadow-s: 0 2px 4px var(--x);
}
`},
		{"the first of two", []string{"a.json", tokensOf(t, "red", "color", `"{brand}"`, "color/red", "color", `"#f00"`, "brand", "color", `"#f00"`)}, "a.json", `
@theme {
  --color-red: var(--color-brand);
  --color-brand: #f00;
}
`},

		// Which class has the font of a style: that of the reference, or the first one with the same font
		{"fonts of text styles", []string{"a.json", tokensOf(t, "font/family/grün", "fontFamily", `"Lora"`, "font/family/title", "fontFamily", `"Lora"`, "font/family/body", "fontFamily", "", "font/family/ui", "fontFamily", "",
			"text/a", "typography", `{"fontSize": "20px", "fontFamily": "{font.family.ui}"}`, "text/c", "typography", `{"fontSize": "20px", "fontFamily": "Inter"}`, "text/d", "typography", `{"fontSize": "20px", "fontFamily": "Lora"}`,
			"text/f", "typography", `{"fontSize": "20px", "fontFamily": "Arial"}`, "text/g", "typography", `{"fontSize": "20px"}`, "text/h", "typography", `{"fontSize": "2em", "fontFamily": "Inter"}`), "dark.json", tokensOf(t, "font/family/night", "fontFamily", `"Georgia"`)}, "a.json dark.json", `
@theme {
  --font-title: Lora, serif;
  --font-body: Inter, sans-serif;
  --font-ui: Inter, sans-serif;
  --font-night: Georgia, serif;
  --text-a: 1.25rem; /* 20px, with font-ui */
  --text-c: 1.25rem; /* 20px, with font-body */
  --text-d: 1.25rem; /* 20px, with font-title */
  --text-f: 1.25rem; /* 20px */
  --text-g: 1.25rem; /* 20px */
  --text-h: 2em; /* with font-body */
}
font/family/grün: the name has letters that no class can have
`},

		// What a style has only in one theme is as usual in the other one
		{"text styles with other parts", []string{"a.json", tokensOf(t, "text/title", "typography", `{"fontSize": "20px", "lineHeight": 1.2}`, "text/lead", "typography", `{"fontSize": "18px", "lineHeight": 1.5}`),
			"dark.json", tokensOf(t, "text/title", "typography", `{"fontSize": "20px", "fontWeight": "bold", "letterSpacing": "1px"}`, "text/lead", "typography", `{"fontSize": "18px", "lineHeight": 1.5}`)}, "a.json dark.json", `
@import "go4wind/theme.css";
@theme {
  --text-title: 1.25rem; /* 20px */
  --text-title--line-height: 1.2;
  --text-title--letter-spacing: normal;
  --text-title--font-weight: 400;
  --text-lead: 1.125rem; /* 18px */
  --text-lead--line-height: 1.5;
}
@theme dark {
  --text-title: 1.25rem; /* 20px */
  --text-title--line-height: normal;
  --text-title--letter-spacing: 1px;
  --text-title--font-weight: 700;
}
`},

		{"the standard's resolver", []string{"r.json", modes}, "r.json", `
@import "go4wind/theme.css";
@theme {
  --color-a: #fff;
  --spacing-gutter: 1rem; /* 16px */
}
@theme dark {
  --color-a: #000;
}
others in r.json: sepia, compact
`},
		{"other themes of the resolver", []string{"r.json", modes}, "sepia=r.json compact:dark=r.json", `
@import "go4wind/theme.css";
@theme {
  --color-a: #fff;
  --spacing-gutter: 1rem; /* 16px */
}
@theme sepia {
  --color-a: #fed;
}
@theme compact:dark {
  --color-a: #000;
  --spacing-gutter: 0.5rem; /* 8px */
}
`},

		// Where a theme has no value for a token, it has that of the first one
		{"a design system", []string{"s.json", system}, "s.json", ofSystem + "others in s.json: high-contrast\n"},
		{"a folder with a design system", []string{"s.json", system, "shop.json", `{"title": "Shop"}`}, ".", ofSystem + "others in tokens: high-contrast\n"},
		{"another theme of a design system", []string{"s.json", system}, "high-contrast=s.json", `
@import "go4wind/theme.css";
@theme {
  --color-page: #fff;
  --color-brand: #3f3cbb;
  --color-focus: var(--color-brand);
  --shadow-card: 0 1px 2px #3f3cbb;
}
@theme high-contrast {
  --color-page: #ff0;
  --color-focus: var(--color-page);
  --shadow-card: none;
}
@theme dark {
  --color-page: #000;
  --color-focus: var(--color-page);
  --shadow-card: none;
}
`},
		{"a design system without themes", []string{"s.json", `{"color": {"tokens": [{"name": "a", "value": "#111"}, {"name": "u", "value": {"any": "#222"}}, {"name": "x"}, {"name": "y", "value": {}}, {"value": "#333"}, 7]},
"version": 1, "font": {"tokens": 1}, "radius": {"tokens": [{"name": "radius-card", "value": 12}]}}`}, "s.json", `
@theme {
  --color-a: #111;
  --color-u: #222;
  --radius-card: 0.75rem; /* 12px */
}
color/y: its value is no value for a color
`},
		{"text styles of a design system", []string{"s.json", `{"color": {"themes": [{"name": "Day"}]}, "type": {"families": {"sans": "Inter", "code": "Fira Code", "own": "Lora"}, "groups": [{"name": "Body", "family": "sans", "styles": [
{"name": "body", "fontSize": 16, "lineHeight": "24px", "fontWeight": "300 800"}, {"name": "code", "family": "code", "fontSize": "13px", "letterSpacing": "0.02em"}]}, {"styles": [{"name": "label", "fontSize": "12px", "fontWeight": 600}]}]}}`}, "s.json", `
@theme {
  --font-sans: Inter, sans-serif;
  --font-code: Fira Code, monospace;
  --font-own: Lora, serif;
  --text-body: 1rem; /* 16px, with font-sans */
  --text-body--line-height: 1.5rem; /* 24px */
  --text-code: 0.8125rem; /* 13px, with font-code */
  --text-code--letter-spacing: 0.02em;
  --text-label: 0.75rem; /* 12px */
  --text-label--font-weight: 600;
}
`},
	} {
		dir := folderOf(t, c.files...)
		theme := read(t, dir, strings.Fields(c.words)...)
		compare(t, c.name, lines(theme)+said(theme), c.want)
	}
}

// A value can refer to another one, to a part of it, and to a whole group.
func TestReferences(t *testing.T) {
	for _, c := range []struct{ name, files, words, want string }{
		{"to a token", `{"color": {"$type": "color",
  "brand": {"$value": {"colorSpace": "srgb", "components": [0.2, 0.4, 0.6]}},
  "a1": {"$value": "{color.brand}"}, "a2": {"$value": "{color.brand.$value}"}, "a3": {"$value": " { color.brand.value } "}, "a4": {"$value": {"$ref": "#/color/brand"}},
  "a5": {"$ref": "#/color/brand"}, "a6": {"$ref": "#/color/brand/$value"}, "Deep blue/50%": {"$value": "#00a"}, "a7": {"$ref": "#/color/Deep%20blue~150%25"},
  "chain": {"$value": "{color.a1}"}, "accent": {"$root": {"$value": "#f00"}, "soft": {"$value": "#fcc"}}, "a8": {"$value": "{color.accent}"}, "a9": {"$value": "{color.accent.$root}"},
  "code": {"DEFAULT": {"$value": "#0f0"}}, "Half%": {"$value": "#0aa"}, "b1": {"$ref": "#/color/Half%"}, "line": {"$root": {"$ref": "#/color/brand"}}}, "untyped": {"$value": "{color.brand}"}}`, "a.json", `
@theme {
  --color-brand: #336699;
  --color-a1: var(--color-brand);
  --color-a2: var(--color-brand);
  --color-a3: var(--color-brand);
  --color-a4: var(--color-brand);
  --color-a5: var(--color-brand);
  --color-a6: var(--color-brand);
  --color-deep-blue-50: #00a;
  --color-a7: var(--color-deep-blue-50);
  --color-chain: var(--color-a1);
  --color-accent: #f00;
  --color-accent-soft: #fcc;
  --color-a8: var(--color-accent);
  --color-a9: var(--color-accent);
  --color-code: #0f0;
  --color-half: #0aa;
  --color-b1: var(--color-half);
  --color-line: var(--color-brand);
  --color-untyped: var(--color-brand);
}
`},
		{"to a part, and in the middle of a text", `{
  "color": {"$type": "color", "brand": {"$value": {"colorSpace": "srgb", "components": [0.2, 0.4, 0.6]}}, "part": {"$value": {"colorSpace": "srgb", "components": [{"$ref": "#/color/brand/$value/components/2"}, 0, {"$ref": "#/color/brand/$value/components/0"}], "alpha": 0.5}},
    "half": {"$value": "rgba({color.soft}, 0.5)"}, "soft": {"$value": "#f00"}, "quarter": {"$value": "rgba({color.brand}, 0.25)"}, "line": {"$value": "{border.thin.color}"}},
  "border": {"$type": "border", "thin": {"$value": {"color": "{color.brand}", "width": "1px", "style": "solid"}}},
  "size": {"$type": "dimension", "base": {"$value": {"value": 4, "unit": "px"}}, "double": {"$value": "{size.base} * 2"}, "sum": {"$value": "{size.base} + {size.double}"}, "calc": {"$value": "calc({size.base} * 4)"}, "less": {"$value": "{size.calc} - 2px"}, "own": {"$value": "4px * 5"}},
  "font": {"$type": "fontFamily", "base": {"$value": ["Inter", "Arial"]}, "more": {"$value": ["{font.base}", "Courier New"]}, "e": {"$value": "E"}},
  "text": {"title": {"$type": "typography", "$value": {"fontSize": "{size.double}", "lineHeight": "{size.sum}"}}, "small": {"$type": "dimension", "$value": "{text.title.fontSize}"}, "other": {"$type": "typography", "$value": "{text.title}"}}
}`, "a.json", `
@theme {
  --color-brand: #336699;
  --color-part: rgb(153 0 51 / 0.5);
  --color-half: rgb(255 0 0 / 0.5);
  --color-soft: #f00;
  --color-quarter: rgb(51 102 153 / 0.25);
  --color-line: #336699;
  --font-base: Inter, Arial, sans-serif;
  --font-more: Inter, Arial, Courier New, sans-serif;
  --font-e: E, sans-serif;
  --text-title: var(--spacing-double);
  --text-title--line-height: var(--spacing-sum);
  --text-small: 0.5rem; /* 8px */
  --text-other: var(--spacing-double);
  --text-other--line-height: var(--spacing-sum);
  --spacing-base: 0.25rem; /* 4px */
  --spacing-double: 0.5rem; /* 8px */
  --spacing-sum: 0.75rem; /* 12px */
  --spacing-calc: 1rem; /* 16px */
  --spacing-less: 0.875rem; /* 14px */
  --spacing-own: 1.25rem; /* 20px */
}
left out 1 border
`},
		{"shadows", `{"color": {"$type": "color", "brand": {"$value": "#369"}}, "shadow": {"$type": "shadow",
  "one": {"$value": {"color": "{color.brand}", "offsetX": "0px", "offsetY": "4px", "blur": "8px", "spread": "-1px", "inset": "false"}},
  "same": {"$value": "{shadow.one}"},
  "two": {"$value": ["{shadow.one}", {"color": "#0003", "offsetX": {"value": 0, "unit": "px"}, "offsetY": {"value": 1, "unit": "px"}, "blur": {"value": 2, "unit": "px"}, "spread": {"value": 0, "unit": "px"}, "inset": true}]},
  "all": {"$value": [{"$ref": "#/shadow/two"}, "0 1px 1px {color.brand}"]},
  "in": {"$value": {"color": "#000", "x": 0, "y": 1, "blur": 2, "type": "innerShadow"}},
  "in/list": {"$value": ["{shadow.in}"]}, "deep": {"$value": [{"color": "#000", "offsetX": "0", "offsetY": "1", "blur": "2", "spread": "0", "inset": "true"}]}, "text": {"$value": "0 1px 2px rgb(0 0 0 / 0.1)"}, "none": {"$value": []}, "commas": {"$value": "inset 0 1px 2px rgba(0, 0, 0, 0.1),inset 0 1px red"}, "both": {"$value": "inset 0 1px red, 0 1px red"}}}`, "a.json", `
@theme {
  --color-brand: #369;
  --shadow-one: 0 4px 8px -1px var(--color-brand);
  --shadow-same: 0 4px 8px -1px var(--color-brand);
  --shadow-two: 0 4px 8px -1px var(--color-brand), inset 0 1px 2px 0 #0003;
  --shadow-all: 0 4px 8px -1px var(--color-brand), inset 0 1px 2px 0 #0003, 0 1px 1px #369;
  --shadow-text: 0 1px 2px rgb(0 0 0 / 0.1);
  --shadow-none: none;
  --shadow-both: inset 0 1px red, 0 1px red;
  --inset-shadow-in: inset 0 1px 2px 0 #000;
  --inset-shadow-in-list: inset 0 1px 2px 0 #000;
  --inset-shadow-deep: inset 0 1px 2px 0 #000;
  --inset-shadow-commas: inset 0 1px 2px rgba(0, 0, 0, 0.1),inset 0 1px red;
}
`},
		{"groups that extend others", `{"$type": "color",
  "button": {"bg": {"$value": "#111"}, "label": {"$value": "#fff"}, "hover": {"bg": {"$value": "#222"}, "line": {"$value": "#333"}}},
  "danger": {"$extends": "{button}", "bg": {"$value": "#a00"}, "hover": {"bg": {"$value": "#b00"}}},
  "deep": {"$extends": "#/danger", "label": {"$value": "#eee"}}}`, "a.json", `
@theme {
  --color-button-bg: #111;
  --color-button-label: #fff;
  --color-button-hover-bg: #222;
  --color-button-hover-line: #333;
  --color-danger-bg: #a00;
  --color-danger-label: #fff;
  --color-danger-hover-bg: #b00;
  --color-danger-hover-line: #333;
  --color-deep-bg: #a00;
  --color-deep-label: #eee;
  --color-deep-hover-bg: #b00;
  --color-deep-hover-line: #333;
}
`},
		// A name without light or dark is the one that counts, and line stays light
		{"in groups for themes", `{"color": {"$type": "color", "light": {"brand": {"$value": "#111"}, "link": {"$value": "{color.brand}"}},
  "dark": {"brand": {"$value": "#eee"}, "link": {"$value": "{color.brand}"}}, "line": {"$value": "{color.light.brand}"}, "other": {"$value": "{color.dark.brand}"}}}`, "a.json", `
@import "go4wind/theme.css";
@theme {
  --color-brand: #111;
  --color-link: var(--color-brand);
  --color-line: var(--color-brand);
  --color-other: #eee;
}
@theme dark {
  --color-brand: #eee;
  --color-line: #111;
}
`},
		// A number needs a type that says what it is: that of the nearest group, that of the first file, or
		// that of the token which it refers to
		{"types", `{"strength": {"$type": "fontWeight", "heavy": {"$value": 800}, "deep": {"one": {"$value": 500}}, "copy": {"$value": "{plain}"}}, "strong": {"$value": "{strength.heavy}"}, "plain": {"$value": 650}, "base": {"$root": {"$type": "fontWeight", "$value": 500}}}
{"strength": {"light": {"$value": 300}}, "base": {"$root": {"$value": 550}}}`, "a.json b.json", `
@theme {
  --font-weight-strength-heavy: 800;
  --font-weight-strength-deep-one: 500;
  --font-weight-strength-copy: 650;
  --font-weight-strength-light: 300;
  --font-weight-strong: var(--font-weight-strength-heavy);
  --font-weight-base: 550;
}
1 replaced by b.json
left out 1 number that doesn't say what it is for
`},
		{"names with groups in them", `{"$type": "color", "acme/look/red": {"$value": "#f00"}, "acme/look": {"$value": "#222"}, "acme/look/gap": {"$type": "dimension", "$value": "4px"}}`, "a.json", `
@theme {
  --color-look-red: #f00;
  --color-look: #222;
  --spacing-look-gap: 0.25rem; /* 4px */
}
`},
		{"in the same place, and in none", `{"$value": "#f00", "color/a": {"$type": "number", "$value": 1}, "color": {"$type": "color", "a": {"$value": "#222"}, "$extensions": {"x": {"$value": "#333"}, "y": {"$extends": "{nowhere}"}}}}`, "a.json", `
@theme {
  --color-a: #222;
}
`},
		// The type is that of the group in the same file, or of the first file if there is none
		{"in several files", `{"$type": "color", "a": {"$value": "#111"}, "c": {"$value": "#222"}, "gap": {"$value": "{space.x}", "$type": "dimension"}}
{"$type": "dimension", "space": {"x": {"$value": "4px"}}}
{"a": {"$value": "#333"}}`, "a.json b.json ocean=c.json", `
@import "go4wind/theme.css";
@theme {
  --color-a: #111;
  --color-c: #222;
  --spacing-default: var(--spacing-x);
  --spacing-x: 0.25rem; /* 4px */
}
@theme ocean {
  --color-a: #333;
}
`},
		{"in @media", `{"$type": "dimension", "size": {"wide": {"$value": "800px"}}, "breakpoint": {"md": {"$value": "{size.wide}"}}, "container": {"page": {"$value": "{size.wide}"}}, "gap": {"huge": {"$value": "{size.wide}"}}}`, "a.json", `
@theme {
  --spacing-wide: 50rem; /* 800px */
  --spacing-huge: var(--spacing-wide);
  --breakpoint-md: 50rem; /* 800px */
  --container-page: 50rem; /* 800px */
}
`},
		{"through one without a variable", `{"$type": "color", "brand": {"$value": "#111"}, "grün": {"$value": "{brand}"}, "link": {"$value": "{grün}"}}`, "a.json", `
@theme {
  --color-brand: #111;
  --color-link: var(--color-brand);
}
grün: the name has letters that no class can have
`},
		{"a file with only references", `{"color": {"$type": "color", "brand": {"$value": "#111"}}}
{"color": {"$type": "color", "link": {"$ref": "#/color/brand"}}}`, "a.json b.json", `
@theme {
  --color-brand: #111;
  --color-link: var(--color-brand);
}
`},
		// None of these may hang or crash the command
		{"to nothing, and in circles", `{"x": {"$type": "color", "ok": {"$value": "#111"}, "lost": {"$value": "{x.nowhere}"}, "no-part": {"$value": "{x.ok.red}"}, "half": {"$value": "rgb({x.lost} / 0.5)"}, "first": {"$value": "color-mix(in srgb, {x.lost}, {x.ok})"},
  "own": {"$value": "{x.own}"}, "part": {"$value": "{x.part.y}"}, "a": {"$value": "{x.c}"}, "c": {"$value": "{x.d}"}, "d": {"$value": "{x.c}"}, "e": {"$value": "{x.a.z}"}},
"list": {"$type": "cubicBezier", "$value": [0, 0, 1, 1]}, "z": {"$type": "number", "last": {"$value": "{list.3}"}, "far": {"$value": "{list.4}"}, "before": {"$value": "{list.-1}"}, "word": {"$value": "{list.x}"}},
"shadow": {"$type": "shadow", "one": {"$value": ["{shadow.two}"]}, "two": {"$value": ["{shadow.one}"]}},
"text": {"$type": "typography", "a": {"$value": {"fontSize": "{text.a.fontSize}"}}, "b": {"$value": {"fontSize": "{text.c.fontSize}", "lineHeight": 2}}, "c": {"$value": {"fontSize": "16px", "lineHeight": "{text.b.lineHeight}"}}}}`, "a.json", `
@theme {
  --color-x-ok: #111;
  --text-b: 1rem; /* 16px */
  --text-b--line-height: 2;
  --text-c: 1rem; /* 16px */
  --text-c--line-height: 2;
  --z-index-last: 1;
  --ease-list: cubic-bezier(0, 0, 1, 1);
}
x/lost: it needs x.nowhere, which isn't there
x/no-part: it needs x.ok.red, which isn't there
x/half: it needs x.nowhere, which isn't there
x/first: it needs x.nowhere, which isn't there
x/own: it needs itself
x/part: it needs x.part.y, which isn't there
x/a: it needs itself
x/c: it needs itself
x/d: it needs itself
x/e: it needs x.a.z, which isn't there
z/far: it needs list.4, which isn't there
z/before: it needs list.-1, which isn't there
z/word: it needs list.x, which isn't there
shadow/one: it needs itself
shadow/two: it needs itself
text/a: it needs itself
`},
		{"that are wrong in one theme", `{"a": {"$type": "color", "$value": "#111"}, "c": {"$type": "color", "$value": "#222"}, "no": {"$type": "color", "$value": "linear-gradient(red, blue)"}, "both": {"$type": "color", "$value": "linear-gradient(to right, red, orange, yellow, green, blue, violet)"}, "s": {"$type": "shadow", "$value": {"color": "red", "blur": "wide"}}, "s2": {"$type": "shadow", "$value": {"color": "nowhere", "blur": 2}}, "s3": {"$type": "shadow", "$value": ["{s2}", "{s}"]}, "s4": {"$type": "shadow", "$value": [7]}, "t": {"$type": "typography", "$value": {"lineHeight": 2}}, "t2": {"$type": "fontSizes", "$value": {"value": 18, "unit": "px"}}}
{"a": {"$value": "{nowhere}"}, "c": {"$value": "url(x)"}, "no": {"$value": "#fff"}, "both": {"$value": "none"}}`, "a.json dark=b.json", `
@theme {
  --color-a: #111;
  --color-c: #222;
  --text-t2: 1.125rem; /* 18px */
}
a: in dark it needs nowhere, which isn't there
c: in dark "url(x)" is no value for a color
no: "linear-gradient(red, blue)" is no value for a color
both: "linear-gradient(to right, red, orange, yellow, green, blu..." is no value for a color
s: its value is no value for a shadow
s2: its value is no value for a shadow
s3: its value is no value for a shadow
s4: "7" is no value for a shadow
t: its value is no value for a text size
`},
	} {
		files := []string{}
		for i, text := range strings.Split(c.files, "\n{") {
			files = append(files, string(rune('a'+i))+".json", "{"+strings.TrimPrefix(text, "{"))
		}
		theme := read(t, folderOf(t, files...), strings.Fields(c.words)...)
		compare(t, c.name, lines(theme)+said(theme), c.want)
	}

	for _, c := range []struct{ text, want string }{
		{`{"a": {"$extends": "{b}"}, "b": {"$extends": "{a}", "x": {"$type": "color", "$value": "#111"}}}`, "the group {b} extends itself"},
		{`{"a": {"$extends": "{b}", "x": {"$type": "color", "$value": "#111"}}}`, "a group extends {b}, which isn't there"},
	} {
		if _, err := Read(from(folderOf(t, "a.json", c.text), "a.json")); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v, want %s", c.text, err, c.want)
		}
	}
}

// text/muted is text-muted, and not only text-text-muted.
func TestShortNames(t *testing.T) {
	for _, c := range []struct {
		tokens []string // with their types
		want   string
	}{
		{[]string{"text/muted", "color", "bg/soft", "color", "background/page", "color", "border/line", "color", "fill/icon", "color", "stroke/chart", "color", "ring/focus", "color", "outline/error", "color"}, `
--text-color-muted: var(--color-text-muted)
--background-color-soft: var(--color-bg-soft)
--background-color-page: var(--color-background-page)
--border-color-line: var(--color-border-line)
--fill-icon: var(--color-fill-icon)
--stroke-chart: var(--color-stroke-chart)
--ring-color-focus: var(--color-ring-focus)
--outline-color-error: var(--color-outline-error)
`},
		// No name after it, no such group, and classes that Tailwind has: text-center, bg-fixed, border-collapse
		{[]string{"color/text", "color", "color/brand/muted", "color", "color/text/center", "color", "color/background/fixed", "color", "color/border/collapse", "color"}, ""},
		// text-muted is a color already, text-lead a size, and border-strong a width
		{[]string{"color/text/muted", "color", "color/muted", "color"}, ""},
		{[]string{"color/text/lead", "color", "color/fill/lead", "color", "font size/lead", "dimension"}, "--fill-lead: var(--color-fill-lead)\n"},
		{[]string{"color/border/strong", "color", "color/fill/strong", "color", "border width/strong", "dimension"}, "--fill-strong: var(--color-fill-strong)\n"},
		// Sizes with the names of Tailwind's widths
		{[]string{"space/md", "dimension", "space/4", "dimension", "space/gutter", "dimension", "space/none", "dimension", "space/full", "dimension"}, `
--max-width-md: var(--container-md)
--max-width-none: none
--max-height-none: none
`},
	} {
		var all []string
		for i := 0; i < len(c.tokens); i += 2 {
			all = append(all, c.tokens[i], c.tokens[i+1], "")
		}
		theme := read(t, folderOf(t, "a.json", tokensOf(t, all...)), "a.json")
		var got strings.Builder
		for _, line := range theme.Inline {
			fmt.Fprintln(&got, line[0]+": "+line[1])
		}
		compare(t, c.tokens[0], got.String(), c.want)
	}
}

// TestCSS has the empty lines too, and tokens in another order than that of the stylesheet.
func TestCSS(t *testing.T) {
	theme := read(t, folderOf(t, "a.json", tokensOf(t,
		"space/gutter", "dimension", "", "color/text/muted", "color", "", "heading/h1/height", "number", "", "heading/h1/size", "dimension", "", "heading/h2/size", "dimension", "", "heading/h2/height", "number", "", "radius/heading/h1", "dimension", ""),
		"dark.json", colors("color/text/muted", "#fff")), "a.json", "dark.json")
	compare(t, "CSS", theme.CSS("Written by a program */ @import 'x'"), `
/* Written by a program * / @import 'x' */
@import "go4wind/theme.css";

@theme {
  --color-text-muted: #111;

  --text-heading-h1: 0.75rem; /* 12px */
  --text-heading-h1--line-height: 2;
  --text-heading-h2: 0.75rem; /* 12px */
  --text-heading-h2--line-height: 2;

  --spacing-gutter: 0.75rem; /* 12px */

  --radius-heading-h1: 0.75rem; /* 12px */
}

@theme inline {
  --text-color-muted: var(--color-text-muted);
}

@theme dark {
  --color-text-muted: #fff;
}
`)
	theme = read(t, folderOf(t, "a.json", colors("color/brand", "#3f3cbb")), "a.json")
	compare(t, "one value", theme.CSS("x"), "/* x */\n@theme {\n  --color-brand: #3f3cbb;\n}\n")
}

// The config of Tailwind 3 has one value for each name, and no variables.
func TestJSON(t *testing.T) {
	theme := read(t, folderOf(t, "a.json", tokensOf(t,
		"color/brand/500", "color", `"#3F3CBB"`, "color/brand/600", "color", "", "color/brand", "color", `"{color.brand.500}"`, "color/gray-500", "color", "", "color/gray", "color", `"#222"`, "color/line", "color", `"rgb(0 0 0 / 0.1)"`, "color/line/50", "color", `"oklch(0.5 0.1 200 / 0.5)"`, "color/a/1.5", "color", `"hsl(210 40% 96%)"`, "color/p3", "color", `"color(display-p3 1 0 0)"`, "500", "color", "",
		"color/text/muted", "color", "", "color/bg/brand", "color", "", "color/border/soft", "color", "",
		"font/family/body", "fontFamily", `["Source \u00abSans\u00bb 3", "Arial"]`, "text/title", "typography", `{"fontFamily": "{font.family.body}", "fontSize": "20px", "lineHeight": 1.2, "letterSpacing": "1px"}`, "text/lead", "typography", `{"fontSize": "18px"}`, "text/one", "typography", `{"fontSize": "18px", "lineHeight": 1.5}`, "font/family/film", "fontFamily", `"B&W 2"`,
		"heading/h1/size", "dimension", "", "heading/h1/height", "number", "", "heading/h1/weight", "number", "700", "text/1.5/size", "dimension", "", "text/1.5/height", "number", "", "font weight/bold", "fontWeight", "",
		"space/1.5", "dimension", "", "space/md", "dimension", "", "space/none", "dimension", "0", "radius/default", "dimension", "", "radius/brand", "dimension", "", "border width/default", "dimension", "", "shadow/sm", "shadow", `{"color": "{color.brand}", "offsetY": 1}`, "shadow/in", "shadow", `"inset 0 1px 2px #000"`,
		"breakpoint/md", "dimension", "", "breakpoint/lg", "dimension", `"60em"`, "container/page", "dimension", "", "duration/fast", "duration", "", "ease/default", "cubicBezier", "", "z/modal", "number", "", "opacity/off", "opacity", "0.5", "blur/sm", "dimension", "", "aspect/card", "string", `"4:3"`),
		"dark.json", colors("color/line", "#fff")), "a.json", "dark.json")
	compare(t, "JSON", theme.JSON(), `
{
  "colors": {
    "brand": {
      "DEFAULT": "#3f3cbb",
      "500": "#3f3cbb",
      "600": "#111111"
    },
    "gray": {
      "500": "#111111",
      "DEFAULT": "#222222"
    },
    "line": {
      "DEFAULT": "rgb(0 0 0 / 0.1)",
      "50": "#00747a80"
    },
    "a-1.5": "hsl(210 40% 96%)",
    "p3": "color(display-p3 1 0 0)",
    "text-muted": "#111111",
    "bg-brand": "#111111",
    "border-soft": "#111111",
    "color": {
      "500": "#111111"
    }
  },
  "fontFamily": {
    "body": ["\"Source «Sans» 3\"", "Arial", "sans-serif"],
    "film": ["\"B&W 2\"", "sans-serif"]
  },
  "fontSize": {
    "title": ["1.25rem", {"lineHeight": "1.2", "letterSpacing": "1px"}],
    "lead": "1.125rem",
    "one": ["1.125rem", {"lineHeight": "1.5"}],
    "1.5": ["0.75rem", {"lineHeight": "2"}],
    "heading-h1": ["0.75rem", {"lineHeight": "2", "fontWeight": "700"}]
  },
  "fontWeight": {
    "bold": "600"
  },
  "spacing": {
    "1.5": "0.75rem",
    "md": "0.75rem",
    "none": "0px"
  },
  "borderRadius": {
    "DEFAULT": "0.75rem",
    "brand": "0.75rem"
  },
  "borderWidth": {
    "DEFAULT": "12px"
  },
  "boxShadow": {
    "sm": "0 1px 0 0 #3f3cbb",
    "inset-in": "inset 0 1px 2px #000"
  },
  "blur": {
    "sm": "12px"
  },
  "opacity": {
    "off": "0.5"
  },
  "screens": {
    "md": "12px",
    "lg": "60em"
  },
  "maxWidth": {
    "page": "0.75rem"
  },
  "aspectRatio": {
    "card": "4 / 3"
  },
  "zIndex": {
    "modal": "2"
  },
  "transitionDuration": {
    "fast": "200ms"
  },
  "transitionTimingFunction": {
    "DEFAULT": "cubic-bezier(0.4, 0, 1, 1)"
  },
  "textColor": {
    "muted": "#111111"
  },
  "borderColor": {
    "soft": "#111111"
  }
}
`)

	// There would be no bg-brand-500 if the background brand were a text, and a color can have a shade first
	theme = read(t, folderOf(t, "a.json", colors("bg/brand", "#111", "brand/500", "#222", "bg/line", "#333", "gray/500", "#444", "gray", "#555")), "a.json")
	compare(t, "JSON", theme.JSON(), `
{
  "colors": {
    "bg-brand": "#111111",
    "bg-line": "#333333",
    "brand": {
      "500": "#222222"
    },
    "gray": {
      "DEFAULT": "#555555",
      "500": "#444444"
    }
  },
  "backgroundColor": {
    "brand": {
      "DEFAULT": "#111111"
    },
    "line": "#333333"
  }
}
`)
}

// What the command says about a theme, besides its values. The number 7 says no size, 13 isn't in Tailwind 3
// and hardly in use, and 100 is one of a scale that begins with it.
func TestSaid(t *testing.T) {
	theme := read(t, folderOf(t, "a.json", tokensOf(t,
		"space/0", "dimension", `"0px"`, "space/1", "dimension", `"4px"`, "space/1.5", "dimension", `"0.375rem"`, "space/2.5", "dimension", `"12px"`, "space/4", "dimension", `"1.5rem"`, "space/7", "dimension", `"10%"`, "space/100", "dimension", `"6px"`, "space/13", "dimension", `"6px"`, "space/md", "dimension", `"6px"`, "radius/4", "dimension", `"4px"`,
		"line", "border", `{"color": "#111"}`, "line2", "border", `{"color": "#111"}`, "soft", "strokeStyle", `"solid"`, "softer", "strokeStyle", `"solid"`, "slow", "spring", `{"a": 1}`, "slower", "spring", `{"a": 1}`, "n", "number", "", "m", "number", "", "word", "string", "", "odd", "", `{"a": 1}`, "odder", "spring", `{"a": 1}`,
	)), "a.json")
	compare(t, "said", said(theme), `
2.5 is 12px, not 10px
4 is 24px, not 16px
left out 3 springs
left out 2 borders
left out 2 numbers that don't say what they are for
left out 2 stroke styles
left out 1 text
left out 1 value without a type
`)
}

func TestErrors(t *testing.T) {
	set := func(sources string) string {
		return `{"sets": {"a": {"sources": [` + sources + `]}}, "resolutionOrder": [{"$ref": "#/sets/a"}]}`
	}
	for _, c := range []struct {
		files       []string
		words, want string // where DIR stands for the folder
	}{
		{nil, "a.json", "there is no file DIR/a.json"},
		{nil, "a.zip", "there is no file DIR/a.zip"},
		{[]string{"a.json", "[]"}, "a.json", "DIR/a.json has no groups with design tokens"},
		{[]string{"a.json", "7"}, "a.json", "DIR/a.json has no groups with design tokens"},
		{[]string{"a.json", "{}"}, "a.json", "there are no design tokens for a theme in it"},
		{[]string{"a.json", colors("a", "red;")}, "a.json", `a: "red;" is no value for a color`},
		{[]string{"a.json", `{"a": {"$value": "{nowhere}"}}`}, "a.json", "a: it needs nowhere, which isn't there"},
		{[]string{"a.json", colors("a", "red"), "b/c.json", "{\n\"a\": }"}, ".", "DIR/b/c.json:2:6: ..."},
		{[]string{"a.json", "{}"}, "a.json/b.json", "DIR/a.json/b.json..."},
		{[]string{"a.json", set(`{"$ref": "b.json"}`), "b.json/c.json", "{}"}, "a.json", "DIR/b.json: ..."},
		{[]string{"a.txt", "{}", "package.json", `{"name": "a"}`, ".a.json", `{"a": "red"}`, "node_modules/a.json", `{"a": "red"}`, ".git/a.json", `{"a": "red"}`, "list.json", "[1]"}, ".", "DIR has no files with design tokens"},
		{[]string{"a.zip", "no"}, "a.zip", "DIR/a.zip: zip: not a valid zip file"},
		{[]string{"a.json", `{"resolutionOrder": [{"$ref": "#/sets/a"}]}`}, "a.json", "DIR/a.json has no #/sets/a"},
		{[]string{"a.json", set(`{"$ref": "#/sets/x"}`)}, "a.json", "DIR/a.json has no #/sets/x"},
		{[]string{"a.json", set(`{"$ref": "#/sets/a"}`)}, "a.json", "DIR/a.json: a set in it needs itself"},
		{[]string{"a.json", set(`{"$ref": "b/x.json"}`)}, "a.json", "there is no file DIR/b/x.json"},
		{[]string{"a.json", `{"resolutionOrder": [{"type": "modifier", "contexts": {"light": [{"$ref": "x.json"}], "dark": []}}]}`}, "a.json", "there is no file DIR/x.json"},
		{[]string{"c/a.json", set(`{"$ref": "../b.json#/x/y"}`), "b.json", "{}"}, "c/a.json", "DIR/b.json has no #/x/y, which DIR/c/a.json needs"},
		{[]string{"a.json", set(`{"$ref": "https://example.com/a.json"}`)}, "a.json", "DIR/a.json needs https://example.com/a.json. go4wind loads nothing from the web, so save it as a file"},
		{[]string{"a.json", `{"l": {"a": {"value": "red"}}, "$themes": [{"name": "Light", "selectedTokenSets": {"l": "enabled"}}, {"name": "Sea Blue", "selectedTokenSets": {"l": "enabled"}}, {"name": "Sand", "selectedTokenSets": {"l": "enabled"}}]}`}, "ocean=a.json",
			"DIR/a.json has no theme ocean. It has Sea Blue, Sand"},
	} {
		dir := folderOf(t, c.files...)
		_, err := Read(from(dir, c.words))
		if err == nil {
			t.Errorf("%s: no error, want %s", c.words, c.want)
			continue
		}
		got := filepath.ToSlash(strings.ReplaceAll(err.Error(), dir, "DIR"))
		if want, isPart := strings.CutSuffix(c.want, "..."); got != want && (!isPart || !strings.Contains(got, want)) { // the rest is the system's
			t.Errorf("%s: %s, want %s", c.words, got, c.want)
		}
	}
}
