package classfind

import (
	"strings"
	"testing"
	"time"
)

// show writes lists as "attr: a b | code: c | text: d e".
func show(lists []List) string {
	var out []string
	for _, l := range lists {
		var words []string
		for _, w := range l.Words {
			words = append(words, w.Text)
		}
		out = append(out, [...]string{"attr", "code", "text", "loose"}[l.Kind]+": "+strings.Join(words, " "))
	}
	return strings.Join(out, " | ")
}

func TestFind(t *testing.T) {
	tests := []struct{ name, file, src, want string }{
		// templ
		{"templ constant", "a.templ", `<p class="flex gap-2">`, "attr: flex gap-2"},
		{"over lines", "a.templ", "<p class=\"flex\n\t\tgap-2\"\n\tid=\"a b-c\">", "attr: flex gap-2 | text: a b-c"},
		{"templ expression", "a.templ", `<p class={ "flex gap-2", templ.KV("bg-red-500 p-2", kind == "danger"), p.Class } id="x">`, "attr: flex gap-2 | attr: bg-red-500 p-2"},
		{"templ conditional", "a.templ", `<hr if dark { class="bg-black" } else { class="bg-white" }/>`, "attr: bg-black | attr: bg-white"},
		{"templ concatenation", "a.templ", `<p class={ "h-2 w-2", "bg-" + color + "-500", "p-2 " + extra + " m-2" }>`, "attr: h-2 w-2 | attr: p-2 | attr: m-2"},
		{"merge helpers", "a.templ", `<p class={ utils.TwMerge("flex", p.Class), twmerge.Merge("p-2", "p-4") }>`, "attr: flex | attr: p-2 | attr: p-4"},
		{"other functions", "a.templ", `<p class={ buttonStyle("primary"), icon.Name("arrow-left") }>`, ""},
		{"class function", "a.templ", `<p class={ buttonClasses("flex", size) }>`, "attr: flex"},
		{"sprintf", "a.templ", `<p class={ fmt.Sprintf("flex w-%d p-2", n, "x") }>`, "attr: flex p-2"},
		{"map of classes", "a.templ", `<p class={ map[string]string{"danger": "bg-red-500", "ok": "bg-green-500"}[kind], "p-2" }>`, "attr: bg-red-500 | attr: bg-green-500 | attr: p-2"},
		{"map of conditions", "a.templ", `<p class={ map[string]bool{"flex": on, "hidden": !on} }>`, "attr: flex | attr: hidden"},
		{"index", "a.templ", `<p class={ styles["primary"] }>`, ""},
		{"function literal", "a.templ", `<p class={ func() string { switch k { case "a": return "flex" }; if k == "b" { return "grid" }; return "block" }() }>`, "attr: flex | attr: grid | attr: block"},
		{"attributes in go", "a.templ", `Attrs: templ.Attributes{":class": "{ 'flex': on, '" + cls + "': bad }", "x-bind:class": "on ? 'p-2' : ''", "class": "m-2"}`, "code: flex | code: p-2 | code: m-2"},
		{"bound expression", "a.templ", `<p :class={ "{ 'flex gap-2': " + p.Expr + " }" }>`, "attr: flex gap-2"},
		{"component", "a.templ", `@Button(ButtonProps{Variant: "primary", Class: "w-full mt-2"})`, "code: w-full mt-2"},

		// Go
		{"named variables", "a.go", "const cardClass = `p-6 border`\nerrorClass := \"mt-1\"\nclasses += \" gap-2\"\nname := \"a-b c\"", "code: p-6 border | code: mt-1 | code: gap-2 | text: a-b c"},
		{"slices", "a.go", "classes := []string{\"flex\", base}\nclasses = append(classes, \"p-2\")\nother := \"grid\"", "code: flex | code: p-2"},
		{"long strings", "a.go", "c.Class = \"flex \" +\n\t\"gap-2\" + \" p-2\"\n", "code: flex | code: gap-2 | code: p-2"},
		{"not classes", "a.go", `ClassGroupID: "a", if class == "x" || className != "y" {}`, ""},
		{"gomponents", "a.go", `Div(Class("flex gap-2"), ID("main-nav b"), Classes{"p-2": on})`, "code: flex gap-2 | text: main-nav b"},
		{"map values", "a.go", "var sizes = map[string]string{\n\t\"sm\": \"text-sm\",\n\t\"md\": \"text-md\",\n\t\"lg\": \"text-lg\",\n}", "loose: text-sm text-md text-lg"},
		{"switch", "a.go", "switch s {\ncase \"ok\":\n\treturn \"bg-green-500\"\ncase \"bad\":\n\treturn \"bg-red-500\"\ncase \"\":\n\treturn \"bg-white\"\n}\nreturn \"bg-\" + s + \"-500\"", "loose: bg-green-500 bg-red-500 bg-white"},
		{"far apart", "a.go", "x := \"a-b\"\ny := \"c-d\"\n\n\n\nz := \"e-f\"\n", ""},
		{"concatenated text", "a.go", `x := "flex p-2 bg-" + color + " m-2 h-" + n + " w-2 b-1"`, "text: flex p-2 | text: m-2 | text: w-2 b-1"},
		{"markup in strings", "a.go", `w.WriteString("<p class=\"flex gap-2\">" + "<b class=\"" + cls + " p-2\">")`, "attr: flex gap-2 | attr: p-2"},
		{"markup in parts", "a.go", "w.WriteString(\"<p class=\\\"flex p-2 btn-\")\nif err != nil {\n}\nw.WriteString(\"<p class=\\\"\")\nw.WriteString(\"\\\">\")", "attr: flex p-2"},
		{"markup looked for", "a.go", "for _, want := range []string{`class=\"`, `fixed top-0`, `<p class=\"flex p-2`}", "text: fixed top-0 | attr: flex"},
		{"comments", "a.go", "// class=\"flex\"\nx := 1 // Class: \"grid\"\n/* class=\"block\" */ // https://a.b/c", ""},
		{"globs and addresses", "a.go", `f("./**/*.templ", "https://a.b/c", Class("p-2"))`, "code: p-2"},

		// html/template and other template languages
		{"values", "a.html", `<p class="flex bg-{{ .Color }}-500 {{ .Class }} p-2">`, "attr: flex p-2"},
		{"conditions", "a.html", `<p class="nav-link{{ if eq .Page "home" }} active{{ else }} idle{{ end }}">`, "attr: nav-link active idle"},
		{"whole branches", "a.html", `<p class="{{ if .On }}bg-red-500 p-1{{ else if .Off }}p-2{{ else }}p-3{{ end }} m-2">`, "attr: bg-red-500 p-1 p-2 p-3 m-2"},
		{"parts in branches", "a.html", `<p class="btn-{{ if .On }}primary{{ else }}plain{{ end }} text-{{ if .L }}left{{ end }} p-2">`, "attr: p-2"},
		{"parts after branches", "a.html", `<p class="{{ if .On }}bg{{ else }}text{{ end }}-red-500 p-2">`, "attr: p-2"},
		{"comments in values", "a.html", `<p class="flex{{/* row */}} p-2 {{ $x := 1 }}m-2">`, "attr: flex p-2 m-2"},
		{"jinja and erb", "a.html", `<p class="flex {% if on %}p-2{% endif %}"><b class="<%= cls %> m-2 <% if on %>p-1<% end %>">`, "attr: flex p-2 | attr: m-2 p-1"},
		{"html comment", "a.html", "<!-- <p class=\"flex\"> -->\n<p class='p-2'>", "attr: p-2"},
		{"text with quotes", "a.html", `<p class="p-2">Don't use class: it's 5" wide</p>`, "attr: p-2"},

		// JavaScript
		{"jsx", "a.tsx", "<p className=\"flex\"/><p className={'grid'}/><p className={`p-2 ${on ? \"m-1\" : 'm-2'} w-${n} h-2`}/>", "attr: flex | attr: grid | attr: p-2 h-2 | attr: m-1 | attr: m-2"},
		{"clsx", "a.jsx", `<p className={clsx("flex", on && "p-2", {"m-2": on, block: x === "y"}, ["h-2"])} id="a">`, "attr: flex | attr: p-2 | attr: m-2 | attr: h-2"},
		{"looked up", "a.jsx", `<p className={clsx({"p-2": ["a", "b"].includes(x)}, ["m-2", ["c"].indexOf(y) < 0 && "h-2"])}>`, "attr: p-2 | attr: m-2 | attr: h-2"},
		{"cva", "a.ts", `const button = cva("flex", {variants: {size: {"sm": "h-8", lg: "h-10"}}, defaultVariants: {size: "sm"}})`, "code: flex | code: h-8 | code: h-10"},
		{"dom", "a.js", `el.classList.add("flex", "p-2"); el.className = "m-2"; list.add("grid")`, "code: flex | code: p-2 | code: m-2"},
		{"types", "a.ts", `interface P { className?: string; class: "a" | "b" }`, "code: a | code: b"},
		{"tagged", "a.jsx", "const A = tw`flex p-2`", "code: flex p-2"},

		// Vue, Alpine, Angular, Svelte, Astro
		{"bound attribute", "a.vue", `<p :class="{ 'flex p-2': on, 'm-2': !on }" x-bind:class="on ? 'a' : 'b'" v-bind:class="cls">`, "attr: flex p-2 | attr: m-2 | attr: a | attr: b"},
		{"bound list", "a.vue", `<p :class="['flex', on ? 'p-2' : '', other]">`, "attr: flex | attr: p-2"},
		{"alpine in templ", "a.templ", `<p x-bind:class="{'flex': on}" x-transition:enter="transition ease-out duration-200">`, "attr: flex | text: transition ease-out duration-200"},
		{"angular", "a.html", `<p [ngClass]="{'flex': on}" ng-class="{'p-2': on}">`, "attr: flex | attr: p-2"},
		{"svelte", "a.svelte", `<p class="flex {on ? 'p-2' : 'p-4'} m-{n}" class:hidden={!on} class:block>`, "attr: flex | attr: p-2 | attr: p-4 | attr: hidden | attr: block"},
		{"astro", "a.astro", `<p class:list={["flex", { "p-2": on }]}>`, "attr: flex | attr: p-2"},

		// arbitrary values
		{"arbitrary", "a.templ", `<p class="w-[calc(100%-2rem)] bg-[url('/a.png')] [&>a]:p-2 [@media(any-hover:hover){&:hover}]:m-2 from-[50%]">`,
			"attr: w-[calc(100%-2rem)] bg-[url('/a.png')] [&>a]:p-2 [@media(any-hover:hover){&:hover}]:m-2 from-[50%]"},

		// unfinished code
		{"no end", "a.templ", `<p class="flex`, ""},
		{"no end of braces", "a.templ", `<p class={ "flex", `, "attr: flex"},
		{"nothing after", "a.templ", `class=`, ""},
		{"no action", "a.html", `<p class="flex <%> {{}} p-2">`, "attr: flex <%> p-2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lists := Find(tt.file, tt.src)
			if got := show(lists); got != tt.want {
				t.Errorf("Find(%s)\n got %s\nwant %s", tt.src, got, tt.want)
			}
			for _, l := range lists {
				for _, w := range l.Words {
					if !strings.HasPrefix(tt.src[w.Pos:], w.Text) {
						t.Errorf("%q is not at offset %d", w.Text, w.Pos)
					}
				}
			}
		})
	}
}

// TestFindBroken has 60 KB of code in which nothing is ever closed. That takes
// some 60 times as long as closed code, on any machine. Without limits on what
// is read it takes over a minute, 3,000 times as long, or all memory.
func TestFindBroken(t *testing.T) {
	took := func(template, rule string) time.Duration {
		start := time.Now()
		Find("a.tsx", strings.Repeat(template, 12_000))
		Styled("a.scss", strings.Repeat(rule, 6_000))
		return time.Since(start)
	}
	closed := took("{{tw`a`}}", "&-x{.a .b,}")
	if broken := took("{{tw`", "&-x{.a .b,"); broken > 1000*closed {
		t.Errorf("took %v, and only %v when it was closed", broken, closed)
	}
}

// FuzzFind checks that Find gets through any text, and that every word it
// returns stands where it says.
func FuzzFind(f *testing.F) {
	f.Add("a.templ", `<p class={ "flex", templ.KV("p-2", on) } id='x'>{ "a-b c" }</p>`)
	f.Add("a.go", "w.WriteString(\"<p class=\\\"flex \" + cls + \" p-2\\\">\") // x\nvar aClass = `b\nc`")
	f.Add("a.html", `<p class="{{ if eq .A "b" }}c{{ else }}d-{{ .E }}{{ end }} f"><!-- x --><b :class="{ 'g h': i }">`)
	f.Add("a.tsx", "<p className={clsx(`flex ${a ? \"b\" : 'c'}`, { \"d e\": f }, [\"g\"].includes(h))}>")
	f.Add("a.svelte", `<p class="a {b ? 'c' : "d"}" class:e={f} class:g>`)
	f.Fuzz(func(t *testing.T, name, src string) {
		for _, l := range Find(name, src) {
			for _, w := range l.Words {
				if w.Text == "" || !strings.HasPrefix(src[w.Pos:], w.Text) {
					t.Errorf("%q is not at offset %d", w.Text, w.Pos)
				}
			}
		}
		Styled(name+".scss", src)
		InlineStyles(src)
		Selected(src)
	})
}

// TestFindLong has expressions that are cut off, at 64 KB, inside a string and
// inside brackets.
func TestFindLong(t *testing.T) {
	long := "el.className = clsx('" + strings.Repeat("a ", 32_750) + "', "
	for _, src := range []string{long + "'" + strings.Repeat("b ", 100) + "')", long + "['" + strings.Repeat("b", 100) + "'])"} {
		if lists := Find("a.js", src); len(lists) == 0 {
			t.Errorf("no list in %.30s", src)
		}
	}
}
