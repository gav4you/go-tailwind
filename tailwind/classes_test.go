package tailwind

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"
	"time"
)

func classContext(t *testing.T, change func(*Config)) *Context {
	t.Helper()
	cfg, err := LoadResolvedConfigFile("../testdata/default-resolved-config.json")
	if err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(cfg)
	}
	return NewContext(cfg)
}

func withPrefix(cfg *Config) { cfg.Prefix, cfg.Separator = "tw-", "_" }

// digest is how reference/class-list.cjs sums up a list.
func digest(list []string) string {
	slices.Sort(list)
	sum := sha256.Sum256([]byte(strings.Join(list, "\n") + "\n"))
	return hex.EncodeToString(sum[:])
}

// TestClassList and TestVariants hold the lists against Tailwind 3's own,
// as reference/class-list.cjs printed them.
func TestClassList(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*Config)
		want   string
	}{
		{"default", nil, "771cb3e0088e2495cd8ebab725f8f8650069f86dae4c0d0af7d39f41df25490a"},
		{"prefix", withPrefix, "f0cb0a0a2e723d62f52f4fcf945883e71a3b8dbaa782b8078e39645c1f0fadf6"},
	} {
		c := classContext(t, tt.change)
		list := c.ClassList()
		for _, class := range list {
			if !c.HasClass(class) {
				t.Errorf("%s: ClassList has %q, which makes no CSS", tt.name, class)
			}
		}
		if got := digest(list); len(list) != 11344 || got != tt.want {
			t.Errorf("%s: %d classes with digest %s, want 11344 with %s", tt.name, len(list), got, tt.want)
		}
	}
}

func TestVariants(t *testing.T) {
	const want = "1fb9d8cd745a9db6536af5cc56b5de9faeb472932b150d6e9902769b444c0c03"
	for name, change := range map[string]func(*Config){"default": nil, "prefix": withPrefix} {
		var list []string
		for _, v := range classContext(t, change).Variants() {
			if v.Arbitrary {
				v.Name += "-[]"
			}
			list = append(list, v.Name)
		}
		if got := digest(list); len(list) != 165 || got != want {
			t.Errorf("%s: %d variants with digest %s, want 165 with %s", name, len(list), got, want)
		}
	}
}

func TestHasClass(t *testing.T) {
	c := classContext(t, func(cfg *Config) { cfg.Blocklist = []string{"container"} })
	for class, want := range map[string]bool{
		"flex": true, "hover:md:!-mt-2": true, "bg-red-500/50": true, "w-[calc(100%-2rem)]": true, "[mask-type:alpha]": true,
		"container": false, // blocked
		"flx":       false, "mb-22": false, "hovr:flex": false, "bg-primary": false, "group": false, "bg-[url(/a.png]": false, "": false,
	} {
		if got := c.HasClass(class); got != want {
			t.Errorf("HasClass(%q) = %v", class, got)
		}
	}
}

func TestClassValue(t *testing.T) {
	c := classContext(t, nil)
	for class, want := range map[string]string{
		"p-4": "1rem", "-m-4": "1rem", "bg-red-500": "#ef4444", "rounded": "0.25rem", "w-1/2": "50%",
		"flex": "", "text-sm": "", "p-13": "", "p-[3px]": "", "[color:red]": "", "[color:red]/50": "",
	} {
		if got := c.ClassValue(class); got != want {
			t.Errorf("ClassValue(%q) = %q, want %q", class, got, want)
		}
	}
}

func TestAmbiguous(t *testing.T) {
	c := classContext(t, func(cfg *Config) {
		cfg.Prefix = "tw-"
		cfg.Plugins = append(cfg.Plugins, func(api *PluginAPI) {
			set := func(name string, css func(value string) []*Obj) {
				api.MatchUtilities([]NamedUtility{{Name: name, Fn: func(value, _ any) []*Obj { return css(value.(string)) }}}, MatchOptions{})
			}
			api.AddUtilities(NewObj(".duration", NewObj("color", "red")), nil)
			set("duration", func(value string) []*Obj { return []*Obj{NewObj("animationDuration", value)} })
			set("mt", func(value string) []*Obj { return []*Obj{NewObj("top", value)} })
			set("p", func(value string) []*Obj { return []*Obj{NewObj("padding", value)} })
			set("m", func(value string) []*Obj { return []*Obj{NewObj("top", value, "color", "red")} })
			set("w", func(value string) []*Obj { return []*Obj{NewObj("top", value), NewObj("left", value)} })
			set("z", func(value string) []*Obj { return []*Obj{NewObj("&:hover", NewObj("order", value))} })
			set("h", func(value string) []*Obj { return []*Obj{NewObj("--height", value)} })
			set("order", func(value string) []*Obj { return []*Obj{NewObj("zIndex", "calc("+value+" * 2)")} })
		})
	})
	for class, want := range map[string]string{
		"tw-duration-[1s]":          "[transition-duration:1s] [animation-duration:1s]",
		"tw-duration-[a;b]":         "",
		"tw-mt-[calc(1px+2_*_3px)]": "[margin-top:calc(1px+2_*_3px)] [top:calc(1px+2_*_3px)]",
		"tw-p-[1px]":                "[padding:1px]",
		"tw-m-[1px]":                "[margin:1px]",
		"tw-w-[1px]":                "[width:1px]",
		"tw-z-[1]":                  "[z-index:1]",
		"tw-h-[1px]":                "[height:1px]",
		"tw-order-[1]":              "[order:1]",
	} {
		if instead, ok := c.Ambiguous(class); !ok || strings.Join(instead, " ") != want {
			t.Errorf("Ambiguous(%q) = %q, %v, want %q", class, instead, ok, want)
		}
	}
	for _, class := range []string{
		"tw-duration-200", "tw-duration-201", "tw-duration-[time:1s]", "tw-duration-[}]", "duration-[1s]", "tw-none-[1s]", "[width:1px]", "",
		"tw-size-[1px]", "tw-size-[a;b]", "tw-truncate-[1px]", "tw-bg-[center]",
	} {
		if instead, ok := c.Ambiguous(class); ok || instead != nil {
			t.Errorf("Ambiguous(%q) = %q, %v", class, instead, ok)
		}
	}
}

// TestLongVariant has a variant with rules inside each other, each with two `&`, so that
// its selector gets very long. It took 25 seconds, and takes 0.03 now, or 2 on an emulated
// processor.
func TestLongVariant(t *testing.T) {
	c := classContext(t, nil)
	start := time.Now()
	class := "[" + strings.Repeat("&_&{", 13) + "&" + strings.Repeat("_a", 10) + strings.Repeat("}", 13) + "]:flex"
	if !c.HasClass(class) {
		t.Error("it is a class")
	}
	if d := time.Since(start); d > 15*time.Second {
		t.Errorf("took %v", d)
	}
}

// TestVariantBraces has variants with a `}` too many. Tailwind's build ends at one, but
// a page can have any text, so here only a plugin with that mistake is an error.
func TestVariantBraces(t *testing.T) {
	c := classContext(t, func(cfg *Config) {
		cfg.Plugins = append(cfg.Plugins, func(api *PluginAPI) {
			api.MatchVariant("in", func(value, _ any, _ *VariantCtx) (string, []string, bool) {
				return "@media (" + value.(string) + ") { & }", nil, false
			}, nil)
		})
	})
	for class, want := range map[string]bool{
		"[&_a{&_b}]:flex": true, "[@media_print{&_a}]:flex": true, "group-[.a{b}]:flex": true, "in-[a:b]:flex": true,
		"[&_a}]:flex": false, "[@media_print{&_a}}]:flex": false, "group-[.a}]:flex": false, "in-[a}:b]:flex": false,
	} {
		if got := c.HasClass(class); got != want {
			t.Errorf("HasClass(%q) = %v", class, got)
		}
	}
	if !throws(func() {
		classContext(t, func(cfg *Config) {
			cfg.Plugins = append(cfg.Plugins, func(api *PluginAPI) { api.AddVariant("on", "&:hover }") })
		})
	}) {
		t.Error("no error for a plugin with a mistake")
	}
}

// FuzzHasClass looks for classes that the engine fails on, as Tailwind itself
// does on a url( without its closing bracket.
func FuzzHasClass(f *testing.F) {
	for _, class := range []string{
		"flex", "-mt-2", "!p-4", "hover:md:flex", "bg-red-500/50", "bg-red-500/[0.3]", "w-[calc(100%-2rem)]", "[mask-type:alpha]", "[&>a]:p-1", "group-hover/name:flex",
		"data-[state=open]:flex", "supports-[display:grid]:flex", "min-[640px]:flex", "text-[length:var(--x)]", "text-[#fff]/50", "from-[rgb(1,2,3)]", "grid-cols-[1fr_2fr]",
		"font-['Inter']", "bg-[url(/a.png)]", "bg-[url(/a.png]", "bg-[url(a)url(]", "bg-red-500/[url(]", "content-['\\'']", "shadow-[0_0_#000,0_0_red]", "w-[--x]", "aspect-[1/0]",
	} {
		f.Add(class)
	}
	var contexts []*Context
	classes := 0
	f.Fuzz(func(t *testing.T, class string) {
		// New ones now and then, because they remember every class
		if classes++; classes%100000 == 1 {
			contexts = []*Context{classContext(t, nil), classContext(t, withPrefix)}
		}
		for _, c := range contexts {
			c.HasClass(class)
			c.Ambiguous(class)
			c.ClassValue(class)
		}
	})
}
