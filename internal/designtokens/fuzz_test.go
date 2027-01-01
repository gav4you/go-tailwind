package designtokens

import (
	"cmp"
	"encoding/json"
	"flag"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

// What FuzzTokens puts into files: names of groups and tokens, values, and names of files.
var (
	oddNames = strings.Split("color|Light|Dark mode|text|font|font size|size|spacing|space|radius|border|border width|shadow|line height|heading|body|h1|base|default|DEFAULT|$root|$value|$type|$extends|$ref|value|type|tokens|styles|"+
		"$themes|$extensions|brand|gutter|title|0|4|0.5|50|2xl|md|full|none|auto|center|black|white|current|transparent|inherit|initial|x|s|a/b|a.b|Größe|🎨| |--|_|*|brand--line-height|z index|opacity|blur|breakpoint|container|duration|delay|ease|aspect", "|")
	oddValues = strings.Split(`null|true|0|-1|7|0.5|1e30|0.47999998927116394|""|" "|"{"|"{}"|"{color}"|"{color.brand}"|"{color.link}"|"{color.link} * 2"|"{spacing.gutter} * 2"|"{nowhere}"|"16px"|"1.5rem"|"-2px"|"2"|"50%"|"120%"|"1dp"|"0"|"200ms"|"red"|"#0a7"|"red;"|"red}"|"/*"|"*/"|"</style>"|`+
		`"url(x)"|"'"|"\""|"\\"|"a\nb"|"Größe"|"none"|"normal"|"inherit"|"initial"|"unset"|"var(--x)"|"theme(colors.red)"|"--alpha(red / 5%)"|"red !important"|"oklch(0.5 0.1 200)"|"rgba({color.brand}, 0.5)"|"linear-gradient(red, blue)"|"currentColor"|"transparent"|"calc(1px + 2px)"|"calc(1px"|"clamp(1rem, 2vw, 3rem)"|"bold"|"Extra Light"|`+
		`"0 1px 2px #000"|"inset 0 1px 2px red"|"0 1px 2px {color.brand}"|"ease-in"|"16 / 9"|"4:3"|"Fira Code"|"A, \"B C\", serif"|{}|[]|[[]]|[0, 0, 1, 1]|["Lora", "Arial"]|["0 1px 2px #000", "{shadow.sm}"]|{"$ref": "#/color/brand"}|{"$ref": "#/color/brand/$value"}|{"value": 1, "unit": "px"}|{"value": 1.5, "unit": "rem"}|{"value": "x"}|`+
		`{"colorSpace": "oklch", "components": [0.5, "none", 200], "alpha": 0.5}|{"colorSpace": "srgb", "components": [2, 0, 0]}|{"fontSize": "1px", "lineHeight": 2}|{"offsetX": 1, "blur": 2, "color": "red"}|[{"y": 1, "color": "{color.brand}", "inset": true}]|{"$value": "1px", "$type": "dimension"}|{"$value": "red", "$type": "color"}|{"$value": 2, "$type": "number"}|`+
		`"color"|"dimension"|"number"|"string"|"shadow"|"typography"|"fontFamily"|"fontWeight"|"fontSizes"|"lineHeights"|"borderRadius"|"sizing"|"opacity"|"cubicBezier"|"duration"|"border"|"spring"`, "|")
	oddFiles = strings.Split("a.json|b.json|Dark.tokens.json|light.tokens.json|colors/dark.json|colors/light.json|spacing.json|Ocean/Mode 1.tokens.json|$themes.json|$metadata.json|x.json5", "|")
)

// FuzzTokens changes files at random, and looks whether Tailwind can read what they make, has a class for
// each value, and has the same values as here:
//
//	go test -run XXX -fuzz FuzzTokens ./internal/designtokens
func FuzzTokens(f *testing.F) {
	files := 50
	if flag.Lookup("test.fuzz").Value.String() != "" {
		files = 2000 // to begin with
	}
	for i := range files {
		choices := make([]byte, 80)
		rand.NewChaCha8([32]byte{byte(i), byte(i >> 8)}).Read(choices)
		f.Add(choices)
	}
	f.Fuzz(func(t *testing.T, choices []byte) {
		next := func(n int) int {
			if len(choices) < 2 {
				return 0
			}
			c := int(choices[0])<<8 | int(choices[1])
			choices = choices[2:]
			return c % n
		}
		var files []string
		for range 1 + next(3) {
			i := next(len(forms)/2) * 2
			value, err := parse(forms[i], []byte(forms[i+1]))
			if err != nil {
				t.Fatal(err)
			}
			for range next(8) {
				change(t, value, next)
			}
			var b strings.Builder
			write(&b, value)
			files = append(files, oddFiles[next(len(oddFiles))], b.String())
		}
		dir := folderOf(t, files...)
		sources := from(dir, []string{".", files[0], "ocean=" + files[0], "dark=" + files[0]}[next(4)])
		if len(files) > 2 && next(2) == 0 {
			sources = append(sources, from(dir, []string{"", "ocean=", "dark=", "ocean:dark="}[next(4)]+files[2])...)
		}
		r, err := newReader()
		if err != nil {
			t.Fatal(err)
		}
		theme, err := r.read(sources)
		if err != nil {
			return
		}
		css := theme.CSS("x")
		c, err := tailwind4.Compile("@import \"tailwindcss\";\n"+css+"@custom-variant ocean ([data-theme=ocean] &);", tailwind4.Options{})
		if err != nil {
			t.Fatalf("%v\n%s\n%s", err, css, strings.Join(files, "\n"))
		}
		editor := c.Editor()
		wrong := func(format string, args ...any) {
			t.Helper()
			t.Errorf(format+"\n%s\n%s", append(args, css, strings.Join(files, "\n"))...)
		}
		for _, v := range theme.Values {
			class, property, want := classOf(v)
			if class == "bg-current" || class == "bg-transparent" { // which need no variable
				want = property
			}
			if css := " " + textOfCSS(editor.CSS(class)); !strings.Contains(css, want) || property != "" && strings.Count(css, " "+property+": ") != 1 {
				wrong("%s has no %s for %s: %s", class, want, v.Token, css)
			}
			for theme, text := range v.In {
				value := func(name string) (string, bool) { return editor.Variable(name) }
				if theme != "" {
					value = func(name string) (value string, ok bool) {
						for _, part := range editor.ThemeParts() {
							if part.Variant == theme {
								value, ok = part.Values[name]
							}
						}
						return value, ok
					}
				}
				for _, p := range append([]Part{{CSS: text.CSS}}, text.With...) {
					name := v.Variable()
					if p.Name != "" {
						name += "--" + p.Name
					}
					if got, ok := value(name); !ok || editor.WithoutFunctions(got) != editor.WithoutFunctions(p.CSS) {
						wrong("%s is %q %v in %q, want %q", name, got, ok, theme, p.CSS)
					}
				}
			}
		}
		if text := theme.JSON(); !json.Valid([]byte(text)) {
			wrong("not JSON: %s", text)
		}

		// In each theme each variable has the value of its tokens there, also where it refers to others
		values := map[string]*Value{}
		for _, v := range theme.Values {
			values["var("+v.Variable()+")"] = v
		}
		var in func(theme string, v *Value) *Text
		is := func(theme, css string) string {
			return varRe.ReplaceAllStringFunc(css, func(name string) string { return in(theme, values[name]).Plain })
		}
		in = func(theme string, v *Value) *Text {
			text := v.In[theme]
			for _, part := range strings.Split(theme, ":") {
				text = cmp.Or(text, v.In[part])
			}
			text = cmp.Or(text, v.In[""])
			now := &Text{Plain: is(theme, text.CSS)}
			for _, p := range text.With {
				now.With = append(now.With, Part{Name: p.Name, Plain: is(theme, p.CSS)})
			}
			return now
		}
		for _, e := range r.entries {
			for theme, text := range e.plain {
				if e.as == nil {
					continue
				}
				if got := in(theme, e.as); !text.isLike(got) {
					wrong("%s is %+v in %q, want %+v", strings.Join(e.place, "/"), got, theme, text)
				}
			}
		}
	})
}

// change changes something in a file.
func change(t *testing.T, root any, next func(n int) int) {
	type place struct {
		in   any
		name string
		i    int
	}
	var places []place
	var walk func(x any)
	walk = func(x any) {
		switch x := x.(type) {
		case *object:
			for _, name := range x.names {
				places = append(places, place{x, name, 0})
				walk(x.values[name])
			}
		case []any:
			for i, e := range x {
				places = append(places, place{x, "", i})
				walk(e)
			}
		}
	}
	walk(root)
	if len(places) == 0 {
		return
	}
	where := func() place { return places[next(len(places))] }
	copied := func(p place) any {
		var b strings.Builder
		if o, ok := p.in.(*object); ok {
			write(&b, o.values[p.name])
		} else {
			write(&b, p.in.([]any)[p.i])
		}
		value, err := parse("copy", []byte(b.String()))
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	to := where()
	var value any
	switch next(4) {
	case 0, 1:
		var err error
		if value, err = parse("odd", []byte(oddValues[next(len(oddValues))])); err != nil {
			t.Fatal(err)
		}
	case 2:
		value = copied(where())
	default: // the same value with another name
		value, to.name = copied(to), oddNames[next(len(oddNames))]
	}
	if o, ok := to.in.(*object); ok {
		o.set(to.name, value)
	} else {
		to.in.([]any)[to.i] = value
	}
}
