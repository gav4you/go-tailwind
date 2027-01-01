package tailwind4

import (
	"slices"
	"strings"
	"testing"
)

// These tests are about `--utility-float-*: initial` in a theme, which leaves utilities out.

const themeInput = defaultInput + `@import "go4wind/theme.css";`

// leaving returns a theme that leaves utilities out.
func leaving(patterns string) string {
	css := "@theme {"
	for _, p := range strings.Fields(patterns) {
		css += " --utility-" + p + ": initial;"
	}
	return css + " }"
}

func TestLeftOut(t *testing.T) {
	testLeftOut(t, themeInput)
	testLeftOut(t, themeInput+forFixes) // corrected mistakes of Tailwind change nothing about it
}

func testLeftOut(t *testing.T, input string) {
	for _, test := range []struct {
		css       string
		out, stay string
	}{
		{leaving("container"), "container md:container !container container!", "flex @container"},
		{leaving("float-*"), "float-left float-start hover:float-right! md:dark:float-none", "clear-left flex"},
		{leaving("float-* clear-*"), "float-left clear-both", "flex"},
		{leaving("float-*") + leaving("clear-*"), "float-left clear-both", "flex"},
		{"@theme { --color-x: red; --utility-float-*: initial; --spacing: 1px; }", "float-left", "bg-x p-4"},
		{"@theme inline default { --utility-float-*: initial }", "float-left", "flex"},
		// The names are whole ones
		{leaving("ring"), "ring", "ring-2 ring-red-500 inset-ring"},
		{leaving("ring ring-*"), "ring ring-2 ring-red-500 ring-offset-2 ring-[3px] ring-(--x)", "inset-ring"},
		{leaving("ring*"), "ring ring-2 ring-red-500", "inset-ring"},
		// One value of a utility, or some of them
		{leaving("text-xs"), "text-xs text-xs/7 md:text-xs", "text-sm text-left text-red-500"},
		{leaving("bg-red-*"), "bg-red-500 bg-red-500/50", "bg-blue-500 bg-linear-to-r"},
		{leaving("*-red-*"), "bg-red-500 text-red-500/20 inset-shadow-red-50", "bg-blue-500"},
		{leaving(`text-\[* *-\(*`), "text-[11px] text-[#123456] bg-(--x) md:p-(--gap)", "text-xs w-[3px] bg-red-500"},
		{leaving(`*\[*`), "w-[3px] -mt-[3px] md:p-[1rem]", "[color:red] [&_p]:flex data-[a]:p-4 p-4"},
		// A minus in front, and a fraction
		{leaving("m-*"), "m-4 -m-4 m-auto", "mx-4 -mt-4"},
		{leaving("-m*"), "-m-4 -mt-4", "m-4 mt-4"},
		{leaving(`w-1\/2`), "w-1/2", "w-1/3 w-4"},
		// What comes after it counts
		{leaving("container") + "@utility container { width: 70rem; }", "", "container md:container"},
		{"@utility container { width: 70rem; }" + leaving("container"), "container", "flex"},
		{leaving("text-*") + "@utility text-* { font-size: --value('big', integer); }", "text-xs text-red-500 text-left text-[3px]", "text-big text-4"},
		{leaving("text-*") + "@utility text-* { font-size: --value('big', integer); }" + leaving("text-big"), "text-xs text-big", "text-4"},
		// Those of other stylesheets and of plugins
		{`@import "tw-animate-css";` + leaving("fade-*"), "fade-in-0", "zoom-in-0 animate-in"},
		{leaving("fade-*") + `@import "tw-animate-css";`, "", "fade-in-0"},
		{`@plugin "@tailwindcss/typography";` + leaving("prose-lg prose-invert"), "prose-lg prose-invert md:prose-lg", "prose prose-xl"},
		{leaving("btn btn-*") + `@plugin "daisyui";`, "btn btn-primary", "card badge"},
	} {
		c := compiled(t, input+test.css)
		out, stay := strings.Fields(test.out), strings.Fields(test.stay)
		list := c.ClassList()
		for _, class := range out {
			if c.HasClass(class) {
				t.Errorf("%s\nhas %s", test.css, class)
			}
			if variable, ok := c.LeftOut(class); !ok || !strings.Contains(strings.ReplaceAll(test.css, `\`, ""), variable+": initial") {
				t.Errorf("%s\ndoesn't say what leaves %s out: %q", test.css, class, variable)
			}
			if slices.Contains(list, class) { // for editors
				t.Errorf("%s\n%s is in the list of classes", test.css, class)
			}
		}
		for _, class := range stay {
			if !c.HasClass(class) {
				t.Errorf("%s\nhas no %s", test.css, class)
			}
			if variable, ok := c.LeftOut(class); ok {
				t.Errorf("%s\nsays that %s leaves %s out", test.css, variable, class)
			}
		}
		if isUseless := strings.HasPrefix(test.css, leaving("fade-*")); len(c.Warnings()) > 0 != isUseless {
			t.Errorf("%s\n%q", test.css, c.Warnings())
		}

		// The CSS is the same as if nobody had used these classes
		got, err := c.Build(append(out, stay...))
		if err != nil {
			t.Fatal(err)
		}
		if want, _ := compiled(t, input+test.css).Build(stay); got != want {
			t.Errorf("%s\n%s", test.css, difference(got, want))
		}
	}
}

// TestLeftOutChangesNothingElse: all other classes make the same CSS.
func TestLeftOutChangesNothingElse(t *testing.T) {
	without, with := compiled(t, defaultInput), compiled(t, themeInput+leaving("container float-* clear-* *-red-*"))
	var others []string
	for _, class := range without.ClassList() {
		if class != "container" && !strings.HasPrefix(class, "float-") && !strings.HasPrefix(class, "clear-") && !strings.Contains(class, "-red-") {
			others = append(others, class)
		}
	}
	if list := with.ClassList(); !slices.Equal(list, others) || len(list) < 10_000 {
		t.Errorf("%d classes, want %d", len(list), len(others))
	}
	want, err := without.Build(others)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := with.Build(others); err != nil || got != want {
		t.Errorf("%v, %s", err, difference(got, want))
	}
}

func TestLeftOutWithPrefix(t *testing.T) {
	c := compiled(t, `@import "tailwindcss" prefix(tw); @import "go4wind/theme.css";`+leaving("container float-*")+"@utility container { width: 1px; }")
	css, err := c.Build(strings.Fields("tw:float-left tw:md:float-left tw:container float-left tw:flex"))
	_, css, _ = strings.Cut(css, "@layer utilities {\n")
	if want := "  .tw\\:flex {\n    display: flex;\n  }\n  .tw\\:container {\n    width: 1px;\n  }\n}\n"; err != nil || css != want {
		t.Errorf("%v\n%s\nwant\n%s", err, css, want)
	}
	if variable, ok := c.LeftOut("tw:md:float-left"); !ok || variable != "--utility-float-*" {
		t.Errorf("%q leaves tw:md:float-left out", variable)
	}
	if variable, ok := c.LeftOut("float-left"); ok {
		t.Errorf("%q leaves float-left out, which is no class with a prefix", variable)
	}
}

func TestLeftOutMistakes(t *testing.T) {
	for css, want := range map[string]string{
		leaving("float-*") + ".a { @apply float-left; }":                                              "Cannot apply utility class `float-left` because `--utility-float-*: initial` in the theme leaves it out.",
		leaving("float-*") + ".a { @apply md:hover:float-left!; }":                                    "Cannot apply utility class `md:hover:float-left!` because `--utility-float-*: initial` in the theme leaves it out.",
		leaving("float-*") + ".a { @apply flaot-left; }":                                              "Cannot apply unknown utility class `flaot-left`",
		leaving("flex") + "@utility btn { @apply flex; } .a { @apply btn; }":                          "Cannot apply utility class `flex` because `--utility-flex: initial` in the theme leaves it out.",
		leaving("btn") + "@utility btn { @apply flex; } .a { @apply btn; }":                           "",
		`@import "tw-animate-css";` + leaving("fade-*") + ".a { @apply fade-in-0; }":                  "Cannot apply utility class `fade-in-0` because `--utility-fade-*: initial` in the theme leaves it out.",
		`@source not inline("float-left"); .a { @apply float-left; }`:                                 "Cannot apply utility class `float-left` because it has been explicitly disabled: https://tailwindcss.com/docs/detecting-classes-in-source-files#explicitly-excluding-classes",
		leaving("float-*") + "@utility float-* { float: --value('left'); } .a { @apply float-left; }": "",
		"@theme { --utility-float-*: none; }":                                                         "`--utility-float-*` can only be `initial`, which leaves utilities out.",
		"@theme { --utility-: initial; }":                                                             "`--utility-` has to end in the name of a utility, without variants.",
		leaving(`md\:float-left`):                                                                     "`--utility-md\\:float-left` has to end in the name of a utility, without variants.",
	} {
		_, err := Compile(themeInput+css, Options{Base: t.TempDir(), LoadStylesheet: LoadFile})
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != want {
			t.Errorf("%s\nerror %q\nwant  %q", css, got, want)
		}
	}
}

// TestLeftOutWarnings: a name that no utility has is most likely misspelled.
func TestLeftOutWarnings(t *testing.T) {
	for name, isWrong := range map[string]bool{
		"flaot-*": true, "containers": true, "bg-red-550": true, "btn": true, "float": true, "float-lefts*": true,
		"float-*": false, "grid-cols-*": false, "bg-red-500": false, "*": false, "*-red-500": false, `text-\[*`: false, "text-[3px]": false, "p-13": false, "p-1*": false,
	} {
		want := ""
		if isWrong {
			want = "`--utility-" + name + ": initial` leaves nothing out, because no utility above it has such a name"
		}
		if got := strings.Join(compiled(t, themeInput+leaving(name)).Warnings(), "\n"); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// TestLeftOutAgain: a Compiler that builds again and again leaves them out each time.
func TestLeftOutAgain(t *testing.T) {
	c := compiled(t, themeInput+leaving("float-*"))
	want, err := c.Build([]string{"flex"})
	if err != nil {
		t.Fatal(err)
	}
	for _, classes := range [][]string{{"flex", "float-left"}, {"float-left", "flex", "float-right"}} {
		if got, err := c.Build(classes); err != nil || got != want {
			t.Errorf("Build(%q): %v, %s", classes, err, difference(got, want))
		}
		if got, err := c.BuildOnly(classes); err != nil || got != want {
			t.Errorf("BuildOnly(%q): %v, %s", classes, err, difference(got, want))
		}
	}
}

func TestFitsName(t *testing.T) {
	for _, test := range []struct {
		pattern, name string
		want          bool
	}{
		{"float-*", "float-left", true}, {"float-*", "float", false}, {"float-*", "float-", true}, {"float", "float", true}, {"float", "floats", false},
		{"*", "", true}, {"*", "a", true}, {"*-red-*", "bg-red-500", true}, {"*-red-*", "bg-red", false}, {"a*a", "a", false}, {"a*a", "aa", true},
		{"a*b*c", "abc", true}, {"a*b*c", "axbxc", true}, {"a*b*c", "acb", false}, {"a**b", "ab", true}, {"*b", "abab", true}, {"*b*b", "ab", false}, {"", "", true}, {"", "a", false},
	} {
		if got := fitsName(test.pattern, test.name); got != test.want {
			t.Errorf("fitsName(%q, %q) = %v", test.pattern, test.name, got)
		}
	}
}
