package tailwind

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestHelpers compares with testdata/helpers.json: see reference/make-helper-cases.cjs.
func TestHelpers(t *testing.T) {
	b, err := os.ReadFile("../testdata/helpers.json")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseJSON(b)
	if err != nil {
		t.Fatal(err)
	}
	called := map[string]bool{}
	for _, c := range parsed.([]any) {
		c := c.([]any)
		module, name, args, want := c[0].(string), c[1].(string), c[2].([]any), c[3]
		called[module+" "+name] = true
		got, err := callHelper(t, module, name, args...)
		if err != nil {
			got = NewObj("error", err.Error())
		}
		if a, b := plainJSON(got), plainJSON(want); !reflect.DeepEqual(a, b) {
			t.Errorf("%s(%s) of %s = %s, want %s", name, plainJSON(args), module, a, b)
		}
	}
	withFunctions := []string{"tailwindcss/lib/lib/defaultExtractor defaultExtractor", "tailwindcss/lib/util/transformThemeValue default", "tailwindcss/lib/util/createUtilityPlugin default"}
	for module, names := range JSHelpers() {
		for _, name := range names {
			if !called[module+" "+name] && !slices.Contains(withFunctions, module+" "+name) {
				t.Errorf("there is no test for %s of %s", name, module)
			}
		}
	}
}

func callHelper(t *testing.T, module, name string, args ...any) (result any, err error) {
	t.Helper()
	defer catchBuildError(&err)
	exports, ok := JSModule(module)
	if !ok {
		t.Fatalf("there is no %s", module)
	}
	f, _ := exports.(*Obj).Get(name)
	return f.(JSFunc)(args...), nil
}

// plainJSON is a value as JSON, where null and undefined are the same.
func plainJSON(v any) string {
	if o, ok := v.(*Obj); ok {
		text := "{"
		for name, v := range o.All() {
			text += name + ":" + plainJSON(v) + ","
		}
		return text + "}"
	} else if list, ok := v.([]any); ok {
		text := "["
		for _, v := range list {
			text += plainJSON(v) + ","
		}
		return text + "]"
	} else if v == nil || v == (Null{}) {
		return "null"
	}
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// TestHelpersWithFunctions has what reference/npm/programs.mjs compares with Tailwind's own.
func TestHelpersWithFunctions(t *testing.T) {
	transform := func(section string, args ...any) any {
		f, err := callHelper(t, "tailwindcss/lib/util/transformThemeValue", "default", section)
		if err != nil {
			t.Fatal(err)
		}
		return f.(JSFunc)(args...)
	}
	opacity := JSFunc(func(args ...any) any { return "opacity " + jsString(args[0].(*Obj).lookup("opacityValue")) })
	for _, c := range []struct {
		got  any
		want string
	}{
		{transform("fontSize", []any{"1px", "2px"}), `"1px"`},
		{transform("fontFamily", []any{[]any{"a", "b"}, NewObj("x", 1)}), `"a, b"`},
		{transform("boxShadow", []any{"a", "b"}), `"a, b"`},
		{transform("objectPosition", "a, b"), `"a b"`},
		{transform("colors", opacity, NewObj("opacityValue", "0.5")), `"opacity 0.5"`},
		{transform("backgroundColor", opacity, NewObj("opacityValue", "0.5")), `"opacity undefined"`},
	} {
		if got := plainJSON(c.got); got != c.want {
			t.Errorf("got %s, want %s", got, c.want)
		}
	}
	extract, err := callHelper(t, "tailwindcss/lib/lib/defaultExtractor", "defaultExtractor", NewObj("tailwindConfig", NewObj("separator", ":")))
	if err != nil {
		t.Fatal(err)
	}
	if found := extract.(JSFunc)(`class="md:p-1"`).([]any); !slices.Contains(found, any("md:p-1")) {
		t.Errorf("found %v", found)
	}
}

// TestUtilityPlugin gives createUtilityPlugin the functions of Tailwind.
func TestUtilityPlugin(t *testing.T) {
	make := func(args ...any) *PluginDef {
		f, err := callHelper(t, "tailwindcss/lib/util/createUtilityPlugin", "default", args...)
		if err != nil {
			t.Fatal(err)
		}
		return &PluginDef{Handler: func(api *PluginAPI) { f.(JSFunc)(api.JS()) }}
	}
	cfg, err := ResolveConfig(NewObj(
		"corePlugins", false,
		"theme", NewObj("spacing", NewObj("1", "1px"), "q", NewObj("7", "seven", "DEFAULT", "no"), "fontSize", NewObj("lg", []any{"2px", "3px"})),
		"plugins", []any{
			make("spacing", []any{[]any{"x", []any{"x-a", []any{"fixed", "f"}}}, []any{[]any{"xy", []any{"a", "b"}}, []any{"p", []any{"pad"}}}}, NewObj("type", []any{"length"})),
			make("q", nil, NewObj("filterDefault", true)),
			make("fontSize", []any{[]any{"fs", []any{"fs"}}}),
		},
	))
	if err != nil {
		t.Fatal(err)
	}
	css, err := Build(cfg, "@tailwind utilities", []string{"x-1", "xy-1", "p-[3px]", "q-7", "q", "fs-lg"})
	if err != nil {
		t.Fatal(err)
	}
	const want = `.x-1 {
  x-a: 1px;
  fixed: f
}

.p-\[3px\] {
  pad: 3px
}

.xy-1 {
  a: 1px;
  b: 1px
}

.q-7 {
  q: seven
}

.fs-lg {
  fs: 2px
}`
	if strings.TrimSpace(css) != want {
		t.Errorf("got\n%s\nwant\n%s", css, want)
	}
	if _, err := func() (_ any, err error) {
		defer catchBuildError(&err)
		f, _ := callHelper(t, "tailwindcss/lib/util/createUtilityPlugin", "default", "q")
		return f.(JSFunc)(NewObj()), nil
	}(); err == nil {
		t.Error("it needs the functions of Tailwind")
	}
}
