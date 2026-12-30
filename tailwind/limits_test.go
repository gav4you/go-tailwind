package tailwind

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestLimits builds class names that take all memory, or never end, without the
// limits.
func TestLimits(t *testing.T) {
	type class struct {
		name  string
		valid bool
	}
	flex := func(variant string, times int) string { return strings.Repeat(variant, times) + "flex" }
	nested := func(times int) string {
		return "[&_&" + strings.Repeat("{&_&", times) + strings.Repeat("}", times) + "]:flex"
	}
	cfg, err := ResolveConfig(NewObj("plugins", []any{"@tailwindcss/typography"}))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Plugins = append(cfg.Plugins, func(api *PluginAPI) {
		api.AddVariant("long", "&"+strings.Repeat(".a", 300_000))
		api.AddVariant("too-long", "&"+strings.Repeat(".a", 600_000))
	})
	for name, classes := range map[string][]class{
		"stacked":         {{flex("hover:", 64), true}, {flex("hover:", 65), false}, {flex("hover:", 100_000), false}},
		"two parents":     {{flex("[&_&]:", 5), true}, {flex("[&_&]:", 20), false}, {flex("[&_&]:", 64), false}},
		"nested parents":  {{nested(4), true}, {nested(20), false}, {nested(10_000), false}},
		"two groups":      {{flex("group-[&_&]:", 3), true}, {flex("group-[&_&]:", 20), false}},
		"two rules":       {{flex("marker:", 5), true}, {flex("marker:", 20), false}, {flex("marker:", 64), false}},
		"rules of others": {{flex("max-md:", 64), true}, {strings.Repeat("max-md:", 3) + "marker:flex", true}, {strings.Repeat("max-md:", 10) + "marker:flex", false}},
		"many rules":      {{"max-md:prose", true}, {"max-md:marker:prose", true}, {"max-md:max-lg:prose", false}},
		"a plugin's":      {{"long:flex", true}, {"too-long:flex", false}, {"long:long:flex", false}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := NewContext(cfg)
			for _, class := range classes {
				if valid := c.HasClass(class.name); valid != class.valid {
					t.Errorf("%.40s… (%d bytes): valid is %t, want %t", class.name, len(class.name), valid, class.valid)
				}
			}
		})
	}
}

// TestVariantInItself: a variant with the class in it goes into itself, again and
// again. Tailwind makes no CSS for one that ends up too deep.
func TestVariantInItself(t *testing.T) {
	cfg, err := ResolveConfig(NewObj())
	if err != nil {
		t.Fatal(err)
	}
	got, err := BuildWith(cfg, "@layer components{.card.card{color:red}} @tailwind components;", []string{"card", "[&:has(.card.card)]:card"}, Options{PostCSS: true})
	if want := ".card.card{color:red}"; err != nil || strings.TrimSpace(got) != want {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

// TestNesting: what is too deep is an error before it takes all of the stack, which
// would end the process.
func TestNesting(t *testing.T) {
	start := time.Now()
	cfg, err := ResolveConfig(NewObj())
	if err != nil {
		t.Fatal(err)
	}
	nested := func(open, inner, end string, times int) string {
		return strings.Repeat(open, times) + inner + strings.Repeat(end, times)
	}
	css := func(open string, times int) error {
		_, err := BuildWith(cfg, nested(open, "a{color:red}", "}", times), nil, Options{PostCSS: true})
		return err
	}
	config := func(name, text string) error {
		_, err := LoadConfigFile(name, func(string) ([]byte, error) { return []byte(text), nil })
		return err
	}
	resolved := func(text string) error {
		_, err := LoadResolvedConfig([]byte(text))
		return err
	}
	// f calls itself from deep inside, so what runs is much deeper than the code
	deep := func(f string) error { return config("a.js", "const f = () => "+f+"\nmodule.exports = f()") }
	const itself = "config: a preset or a plugin includes itself"
	const tooDeep = "code that is nested so deeply can't be read without a JavaScript engine"
	for name, c := range map[string]struct {
		err  error
		want string // "" for none
	}{
		"blocks":              {css("a{", maxBlocks-1), ""},
		"too many blocks":     {css("a{", maxBlocks), "<css input>:1:10001: Too many nested blocks"},
		"far too many":        {css("a{", 1_000_000), "<css input>:1:10001: Too many nested blocks"},
		"media queries":       {css("@media print{", 1_000_000), "Too many nested blocks"},
		"a JSON config":       {config("a.json", nested("[", "", "]", 1_000_000)), "exceeded max depth"},
		"a resolved config":   {resolved(nested("[", "", "]", 1_000_000)), "exceeded max depth"},
		"its objects":         {resolved(nested(`{"a":`, "1", "}", 1_000_000)), "exceeded max depth"},
		"a config":            {config("a.js", "module.exports = { a: "+nested("[", "", "]", 1_000_000)+" }"), "a.js:1:5020: this is nested too deeply"},
		"a sum":               {config("a.js", "module.exports = { a: 1"+strings.Repeat("+1", 90_000)+" }"), ""},
		"minus in itself":     {deep("f()" + strings.Repeat("-1", 90_000)), tooDeep},
		"calls in itself":     {deep("f()" + strings.Repeat("()", 90_000)), tooDeep},
		"objects in itself":   {deep("(" + nested("{a:", "f()", "}", 4_900) + ")"), tooDeep},
		"blocks in itself":    {deep(nested("{", "f()", "}", 4_900)), tooDeep},
		"tries in itself":     {deep(nested("{try{", "f()", "}catch{}}", 2_400)), tooDeep},
		"patterns in itself":  {deep("{const " + nested("[", "a=f()", "]", 4_400) + "=" + nested("[", "", "]", 4_400) + "}"), tooDeep},
		"caught mistakes":     {config("a.js", "for (let i = 0; i < 200; i++) try { "+nested("[", "null.x", "]", 1_000)+" } catch {}\nmodule.exports = {}"), ""},
		"a value in itself":   {config("a.js", "const a = {}\na.a = a\nmodule.exports = { theme: { extend: { spacing: () => a } } }"), "config: a value contains itself"},
		"a preset in itself":  {config("a.js", "const a = {}\na.presets = [a]\nmodule.exports = a"), itself},
		"a plugin in itself":  {config("a.js", "const a = { handler() {}, config: {} }\na.config.plugins = [a]\nmodule.exports = { plugins: [a] }"), itself},
		"a config of plugins": {config("a.js", "const a = {}\na.config = { plugins: [a] }\nmodule.exports = { plugins: [a] }"), itself},
	} {
		if got := fmt.Sprint(c.err); c.want == "" && c.err != nil || !strings.HasSuffix(got, c.want) {
			t.Errorf("%s: got %.200s, want %q", name, got, c.want)
		}
	}
	if took := time.Since(start); took > time.Minute { // it is less than a second, with Go 1.24 as well
		t.Errorf("that took %s", took)
	}
}
