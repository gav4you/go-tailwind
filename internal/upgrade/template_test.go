package upgrade

import "testing"

type someNames map[string]string

func (n someNames) Class(name string) string {
	if now := n[name]; now != "" {
		return now
	}
	return name
}

func (n someNames) IsUnmistakable(name string) bool { return name == "shadow-sm" }

// Words that look like class names and are something else.
func TestTemplatesOtherWords(t *testing.T) {
	names := &Templates{Names: someNames{"outline": "outline-solid", "shadow-sm": "shadow-xs", "blur": "blur-sm"}, Loose: true}
	for _, c := range []struct{ name, file, text, want string }{
		{"class names", "a.html", `<p class="outline blur">`, `<p class="outline-solid blur-sm">`},
		{"in a comparison", "a.jsx", `<B variant={a ? "x" : "y"} c={variant === "outline" ? "outline" : ""}/>`, `<B variant={a ? "x" : "y"} c={variant === "outline" ? "outline-solid" : ""}/>`},
		{"a variant", "a.jsx", `<B variant="outline" className="outline"/>`, `<B variant="outline" className="outline-solid"/>`},
		{"a variant that is worked out", "a.jsx", `<B variant={on ? "outline" : 'blur'}/>`, `<B variant={on ? "outline" : 'blur'}/>`},
		{"a map of variants", "a.js", `x({ variant: { outline: "outline" } })`, `x({ variant: { outline: "outline-solid" } })`},
		{"a variant in an object", "a.js", `x({ variant: "outline", b: 'it\'s' })`, `x({ variant: "outline", b: 'it\'s' })`},
		{"an event", "a.js", `addEventListener("blur", f); emit("blur"); b = "blur"`, `addEventListener("blur", f); emit("blur"); b = "blur-sm"`},
		{"another attribute", "a.html", `<input type="outline" class='blur'>`, `<input type="outline" class='blur-sm'>`},
		{"a calculation", "a.js", "a = `${b.blur && blur || outline ? 1 : 2}`", "a = `${b.blur && blur || outline ? 1 : 2}`"},
		{"a function", "a.js", `blur(1); "a".outline()`, `blur(1); "a".outline()`},
		{"in styles", "a.html", "<style>\n .a { shadow-sm: 1; }</style><p style=\"shadow-sm\" class=\"shadow-sm\"><styled><style>shadow-sm", "<style>\n .a { shadow-sm: 1; }</style><p style=\"shadow-sm\" class=\"shadow-xs\"><styled><style>shadow-xs"},
		{"in a style that has no end", "a.html", `<p style = "shadow-sm`, `<p style = "shadow-xs`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := names.Upgrade(c.file, c.text).Text; got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

func TestClassesIn(t *testing.T) {
	for _, c := range []struct {
		selector string
		want     []string
	}{
		{`.a\:b:hover > .c.\31 0, #d[href=".e\"]"] .f`, []string{"a:b", "c", "10", "f"}},
		{`.a:not(.b, .c):is(.d .e)`, []string{"a", "d", "e"}},
		{`[title=a\]b].a ".b" \.c`, []string{"a"}},
		{`.a:not(.b`, []string{"a"}},
	} {
		var got []string
		for _, class := range ClassesIn(c.selector) {
			got = append(got, class.Name)
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: got %q, want %q", c.selector, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: got %q, want %q", c.selector, got, c.want)
			}
		}
	}
	if got := SplitList(`a, b(c, d), "e, f", [g, h], i\, j`, ','); len(got) != 5 {
		t.Errorf("%q", got)
	}
}

func TestWithoutPlugins(t *testing.T) {
	gone := func(i int, p Plugin) bool { return p.Name == "x" }
	for _, c := range []struct{ name, src, want string }{
		{"the default export", "export default {\n  x: { a: 1 },\n  plugins: [require('x'), require('y')],\n}", "export default {\n  plugins: [require('y')],\n}"},
		{"only names", "export const plugins = [require('x')]\nexport const content = []", "export const plugins = []\nexport const content = []"},
		{"not to be read", "export default {{", ""},
	} {
		got, ok := WithoutPlugins("a.config.js", c.src, gone)
		if ok != (c.want != "") || ok && got != c.want {
			t.Errorf("%s: %v\n%s", c.name, ok, got)
		}
	}
}
