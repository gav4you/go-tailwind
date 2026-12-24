package tailwind

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"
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
		"flex": "", "text-sm": "", "p-13": "", "p-[3px]": "",
	} {
		if got := c.ClassValue(class); got != want {
			t.Errorf("ClassValue(%q) = %q, want %q", class, got, want)
		}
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
		}
	})
}
