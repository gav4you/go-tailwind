package intellisense

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// systems returns one for each version, with a color and a class of their own.
func systems(t *testing.T) (three, four *System) {
	t.Helper()
	obj := tailwind.NewObj
	cfg, err := tailwind.ResolveConfig(obj("theme", obj("extend", obj("colors", obj("brand", "#3f3cbb")))))
	if err != nil {
		t.Fatal(err)
	}
	e, err := tailwind.NewEditor(cfg, "@tailwind components; @tailwind utilities; @layer components { .btn { padding: 1rem } }", tailwind.Options{})
	if err != nil {
		t.Fatal(err)
	}
	c, err := tailwind4.Compile(`@import "tailwindcss";
@theme { --color-brand: #3f3cbb }
@utility btn { padding: 1rem }`, tailwind4.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return For3(cfg, e), For4(c)
}

// TestSuggestOrder tests which names an editor shows first. They go by how often public Go
// projects use them, so a new popular_names.go can change some.
func TestSuggestOrder(t *testing.T) {
	three, four := systems(t)
	for _, c := range []struct{ written, with3, with4 string }{
		{written: "", with4: "flex items-center"},
		{written: "f", with4: "flex flex-col focus: font-medium"},
		{written: "hover:", with4: "underline text-white"},
		{written: "md:", with4: "flex-row hidden grid-cols-2"},

		// The project's own color and class
		{written: "bg-", with4: "bg-white bg-brand bg-gray-100"},
		{written: "bra", with4: "text-brand bg-brand border-brand"},
		{written: "hover:bg-", with4: "bg-gray-100 bg-gray-700 bg-blue-700"},
		{written: "bt", with4: "btn"},

		// Sizes and numbers in their order
		{written: "p-", with3: "p-0 p-1 p-2 p-3 p-4", with4: "p-0 p-0.5 p-1 p-1.5 p-2"},
		{written: "-mt", with3: "-mt-0 -mt-1 -mt-2", with4: "-mt-0 -mt-0.5 -mt-1"},
		{written: "max-w-", with3: "max-w-xs max-w-sm max-w-md", with4: "max-w-3xs max-w-2xs max-w-xs max-w-sm"},
		{written: "rounded", with3: "rounded rounded-full rounded-sm rounded-md rounded-lg", with4: "rounded-full rounded-xs rounded-sm rounded-md rounded-lg"},
		{written: "text-s", with4: "text-sm text-slate-500"},

		// Short forms, and parts of a name
		{written: "ic", with4: "items-center"},
		{written: "mt4", with4: "mt-4 mt-40"},
		{written: "wfull", with4: "w-full"},
		{written: "tx", with4: "text-xs text-xl text-sm"},
		{written: "red", with4: "text-red-500 text-red-600"},
		{written: "2xl", with4: "2xl: text-2xl rounded-2xl"},
		{written: "MT-4", with4: "mt-4 mt-40"},
		{written: "bg-white/", with4: "bg-white/0 bg-white/5 bg-white/10"},
		{written: "bg-white/5", with4: "bg-white/5 bg-white/50 bg-white/55 bg-white/15"},
		{written: "hover:bg-white/1", with4: "bg-white/10 bg-white/15 bg-white/100"},
		{written: "bg-white/x", with4: ""},
		{written: "nothing-like-this", with4: ""},
	} {
		if c.with3 == "" {
			c.with3 = c.with4
		}
		for _, v := range []struct {
			system *System
			want   string
		}{{three, c.with3}, {four, c.with4}} {
			before := `<p class="` + c.written
			found, ok := v.system.Suggest(NewDocument("a.html", "html", before+`"></p>`, &Settings{}), len(before), SuggestOptions{Most: 500})
			var labels []string
			for _, item := range found.Items[:min(len(found.Items), max(len(strings.Fields(v.want)), 1))] {
				labels = append(labels, item.Label)
			}
			if got := strings.Join(labels, " "); ok != (v.want != "") || got != v.want {
				t.Errorf("Tailwind %d, %q: got %s, want %s", v.system.Version, c.written, got, v.want)
			}
			if c.written == "" && !found.IsPart {
				t.Errorf("Tailwind %d: an editor has to ask again after the first letter", v.system.Version)
			}
		}
	}
}

func TestFitOf(t *testing.T) {
	names := map[int]string{
		isSame: "same", startsWith: "starts with it", isWithout: "without hyphens", hasPart: "a part starts with it",
		hasStarts: "starts of parts", hasInside: "has it inside", hasInOrder: "has the letters", noFit: "no",
	}
	for _, c := range []struct {
		name, query string
		want        int
	}{
		{"flex", "flex", isSame},
		{"flex-row", "fl", startsWith},
		{"flex-row", "flexr", isWithout},
		{"mt-4", "mt4", isWithout},
		{"p-0.5", "p05", isWithout},
		{"bg-red-500", "red", hasPart},
		{"bg-red-500", "red-5", hasPart},
		{"group-hover", "h", hasPart},
		{"items-center", "ic", hasStarts},
		{"bg-red-500", "br5", hasStarts},
		{"items-center", "itce", hasStarts},
		{"grayscale", "scale", hasInside},
		{"text-sm", "tx", hasInOrder},
		{"text-sm", "xq", noFit},
		{"text-sm", "x", hasInside},
		{"text-sm", "q", noFit},
		{"flex", "flexx", noFit},
	} {
		if got := fitOf(c.name, c.query); got != c.want {
			t.Errorf("%s for %s: %s, want %s", c.name, c.query, names[got], names[c.want])
		}
	}
}

func TestBlockOf(t *testing.T) {
	for _, c := range [][3]string{
		{"flex", "flex", ""},
		{"p-4", "p-#", ""},
		{"p-px", "p-#", ""},
		{"w-1/2", "w-#", ""},
		{"space-x-0.5", "space-x-#", ""},
		{"max-w-2xl", "max-w-@", ""},
		{"text-base", "text-@", ""},
		{"bg-red-500", "bg-~", "red"},
		{"border-t-slate-50", "border-t-~", "slate"},
		{"bg-brand-500", "bg-brand-#", ""},
		{"items-center", "items-center", ""},
		{"-mt-4", "-mt-#", ""},
		{"-4", "-4", ""}, // is no class, but somebody can write it
	} {
		if block, color := BlockOf(c[0]); block.String() != c[1] || color != c[2] {
			t.Errorf("%s: %s %q, want %s %q", c[0], block, color, c[1], c[2])
		}
	}
}

// TestSuggestOwn tests where the classes of a project's stylesheets are among Tailwind's.
func TestSuggestOwn(t *testing.T) {
	three, four := systems(t)
	own := map[string]string{"btn": "a.css", "btn-large": "a.css", "text-fancy": "a.css", "group": "a.css", "mt-4": "a.css"}
	for i := range 2000 {
		own[fmt.Sprintf("icon-%d", i)] = "icons.css"
	}
	three.SetOwn(own)
	four.SetOwn(own)
	for _, c := range []struct{ page, want string }{
		{`<p class="¦"></p>`, "flex items-center"},
		{`<p class="bt¦"></p>`, "btn btn-large border-t"},
		{`<p class="gro¦"></p>`, "grow group"},
		{`<p class="fancy¦"></p>`, "text-fancy"},
		{`<p class="mt-4¦"></p>`, "mt-4 mt-40"},
		{`<p class="ic¦"></p>`, "icon-0 icon-1"},
		// Those that the page has already come first
		{`<p class="¦"></p><p class="icon-7 mt-4"></p>`, "icon-7 mt-4 flex"},
		{`<p class="ic¦"></p><p class="icon-7"></p>`, "icon-7 icon-0"},
		{`<p class="hover:¦"></p><p class="icon-7 mt-4"></p>`, "mt-4 underline"},
		// Tailwind can't make others from them
		{`<p class="hover:text-fan¦"></p>`, ""},
		{`<p class="!text-fan¦"></p>`, ""},
		{`.a { @apply text-fan¦; }`, ""},
	} {
		before, after, _ := strings.Cut(c.page, "¦")
		name, language := "a.html", "html"
		if c.page[0] == '.' {
			name, language = "a.css", "css"
		}
		for _, s := range []*System{three, four} {
			found, _ := s.Suggest(NewDocument(name, language, before+after, &Settings{}), len(before), SuggestOptions{Most: 500})
			var labels []string
			for _, item := range found.Items[:min(len(found.Items), max(len(strings.Fields(c.want)), 1))] {
				labels = append(labels, item.Label)
			}
			if got := strings.Join(labels, " "); got != c.want {
				t.Errorf("%s with Tailwind %d: got %s, want %s", c.page, s.Version, got, c.want)
			}
		}
	}
}
