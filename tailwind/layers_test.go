package tailwind

import (
	"reflect"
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

// TestOldDirectiveWarnings: @responsive and @variants still work, with
// Tailwind's warning.
func TestOldDirectiveWarnings(t *testing.T) {
	var got []string
	_, err := BuildWith(fixtureConfig{}.load(t), directives+"@responsive {\n  .a { color: red }\n}\n@layer utilities {\n  @variants hover { .b { color: red } }\n}\n", nil,
		Options{Warn: func(m string) { got = append(got, m) }})
	if err != nil {
		t.Fatal(err)
	}
	const old = " directive has been deprecated in Tailwind CSS v3.0. Use `@layer utilities` or `@layer components` instead."
	want := []string{"<css input>:3:1: The `@responsive`" + old, "<css input>:7:3: The `@variants`" + old}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("want %q\ngot  %q", want, got)
	}
}
