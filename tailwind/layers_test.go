package tailwind

import (
	"slices"
	"strings"
	"testing"
)

const directives = "@tailwind components;\n@tailwind utilities;\n"

// TestLayerErrors: input on which Tailwind crashes or never ends.
func TestLayerErrors(t *testing.T) {
	for name, tc := range map[string]struct{ css, want string }{
		"statement": {"@layer components;\n" + directives, "`@layer components` needs a block"},
		// .link leaves the selector on the way, so Tailwind does not see the circle.
		"circular apply": {directives + "@layer components {\n  a.link { @apply title }\n  .p-4:hover::after, .title:hover { @apply link }\n}\n", "creates a circular dependency"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Build(fixtureConfig{}.load(t), tc.css, []string{"p-4", "link"})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("want error %q, got %v", tc.want, err)
			}
		})
	}
}

// TestImportantWithDash: !-btn finds .btn, but no selector has its name.
// Tailwind 3.4.19 crashes on it, and Go builds the rest without it.
func TestImportantWithDash(t *testing.T) {
	const css = directives + "@layer utilities {\n  .btn { color: red }\n}\n"
	for _, class := range []string{"!-btn", "hover:!-btn"} {
		got, err := Build(fixtureConfig{}.load(t), css, []string{class, "btn"})
		if err != nil {
			t.Fatalf("%s: %v", class, err)
		}
		if want := ".btn {\n  color: red\n}\n"; got != want {
			t.Errorf("%s:\nwant %q\ngot  %q", class, want, got)
		}
	}
}

// TestLayersStayInTheirSheet builds several sheets on one Context.
func TestLayersStayInTheirSheet(t *testing.T) {
	ctx := NewContext(fixtureConfig{}.load(t))
	for _, tc := range []struct{ css, want string }{
		{directives + "@layer components {\n  .btn { color: red }\n}\n", ".btn {\n  color: red\n}\n"},
		{directives, "\n"},
		{directives + "@layer utilities {\n  .btn { color: blue }\n}\n", ".btn {\n  color: blue\n}\n"},
	} {
		got, err := ctx.Build(tc.css, []string{"btn"})
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("%s\nwant %q\ngot  %q", tc.css, tc.want, got)
		}
	}
}

// TestLayerWarnings: @responsive and @variants still work, with Tailwind's
// warning, and rules with an unknown name in theme() are left out.
func TestLayerWarnings(t *testing.T) {
	const old = " directive has been deprecated in Tailwind CSS v3.0. Use `@layer utilities` or `@layer components` instead."
	const dropped = " contains an invalid theme value and was not generated."
	for name, tc := range map[string]struct {
		css     string
		classes []string
		want    []string
	}{
		"old directives": {
			directives + "@responsive {\n  .a { color: red }\n}\n@layer utilities {\n  @variants hover { .b { color: red } }\n}\n",
			[]string{"p-1"},
			[]string{"<css input>:3:1: The `@responsive`" + old, "<css input>:7:3: The `@variants`" + old},
		},
		"theme()": {
			"@tailwind base;\n@tailwind utilities;\n@layer base {\n  h1 { top: 0; color: theme(nope) }\n  @font-face { src: theme(nope) }\n}\n@layer utilities { .btn { color: theme(nope) } }\n",
			[]string{"btn", "p-[theme(nope)]"},
			[]string{
				"<css input>:4:16: The rule `h1`" + dropped, "<css input>:5:16: The rule `@font-face`" + dropped,
				"<css input>:7:27: The utility `btn`" + dropped, "The utility `p-[theme(nope)]`" + dropped,
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			_, err := BuildWith(fixtureConfig{}.load(t), tc.css, tc.classes,
				Options{Warn: func(m string) { got = append(got, m) }})
			if err != nil {
				t.Fatal(err)
			}
			slices.Sort(got)
			slices.Sort(tc.want)
			if !slices.Equal(got, tc.want) {
				t.Errorf("want %q\ngot  %q", tc.want, got)
			}
		})
	}
}
