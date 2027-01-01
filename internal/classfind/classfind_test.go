package classfind

import (
	"math/rand/v2"
	"regexp"
	"slices"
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
		if len(words) == 0 {
			continue // names that are built, for TestBuilt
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
		{"expression in a string", "a.templ", `<p data-class={ open + " ? 'p-2 flex' : ''", "{'m-2 grid': " + open + "}", "w-['a b']" }>`, "attr: p-2 flex | attr: m-2 grid | attr: } | attr: w-['a b']"},
		{"component", "a.templ", `@Button(ButtonProps{Variant: "primary", Class: "w-full mt-2"})`, "code: w-full mt-2"},

		// Go
		{"named variables", "a.go", "const cardClass = `p-6 border`\nerrorClass := \"mt-1\"\nclasses += \" gap-2\"\nname := \"a-b c\"", "code: p-6 border | code: mt-1 | code: gap-2 | text: a-b c"},
		{"slices", "a.go", "classes := []string{\"flex\", base}\nclasses = append(classes, \"p-2\")\nother := \"grid\"", "code: flex | code: p-2"},
		{"long strings", "a.go", "c.Class = \"flex \" +\n\t\"gap-2\" + \" p-2\"\n", "code: flex | code: gap-2 | code: p-2"},
		{"not classes", "a.go", `ClassGroupID: "a", if class == "x" || className != "y" {}`, ""},
		{"gomponents", "a.go", `Div(Class("flex gap-2"), ID("main-nav b"), Classes{"p-2": on})`, "code: flex gap-2 | text: main-nav b"},
		{"names of attributes", "a.go", `s.SetAttr("class", "flex"); el.Set("className", on+" p-2"); el.Call("setAttribute", "class", "m-2", "w-2"); f("style", "h-2")`, "code: flex | code: p-2 | code: m-2"},
		{"keys and values", "a.go", `html.Attribute{Key: "class", Val: "flex"}, xml.Attr{Name: xml.Name{Local: "class"}, Value: "p-2"}, xml.Name{Local: "class"}, "m-2"`, "code: flex | code: p-2"},
		{"dark mode", "tailwind.config.js", `module.exports = { darkMode: "class", "theme": {}, 'mode': 'class', "x": 1 }; f("mode", "class", "flex")`, "code: flex"},
		{"merged", "a.templ", `<p class={ styles.Merge("p-2", c.Class), html.Merge("m-2") } id={ html.Merge("w-2") }>`, "attr: p-2 | attr: m-2"},
		{"merged in code", "a.go", `a := styles.Merge("p-2", c, "p-3"); b := app.Styles.Merge(class("m-2")); s.merger.Merge("m-3"); config.Merge("w-2"); styles.Join("w-3")`, "code: p-2 | code: p-3 | code: m-2 | code: m-3"},
		{"javascript in go", "a.go", "el.Get(\"classList\").Call(\"add\", \"flex\", \"p-2\")\nclassList.\n\tCall(\"toggle\", \"m-2\", on)\nlist.Call(\"add\", \"w-2\")\nclassList.Call(\"item\", \"h-2\")", "code: flex | code: p-2 | code: m-2"},
		{"variables called cls", "a.go", "cls := \"flex\"\nrowCls += \" p-2\"\nrow_cls = on + \" m-2\"\nacls := \"w-2\"", "code: flex | code: p-2 | code: m-2"},
		{"map values", "a.go", "var sizes = map[string]string{\n\t\"sm\": \"text-sm\",\n\t\"md\": \"text-md\",\n\t\"lg\": \"text-lg\",\n}", "loose: text-sm text-md text-lg"},
		{"switch", "a.go", "switch s {\ncase \"ok\":\n\treturn \"bg-green-500\"\ncase \"bad\":\n\treturn \"bg-red-500\"\ncase \"\":\n\treturn \"bg-white\"\n}\nreturn \"bg-\" + s + \"-500\"", "loose: bg-green-500 bg-red-500 bg-white"},
		{"far apart", "a.go", "x := \"a-b\"\ny := \"c-d\"\n\n\nz := \"e-f\"\n", ""},
		{"a block after a value", "a.go", "switch class := x.(type) {\ncase string:\n\treturn \"a-b c\"\n}", "text: a-b c"},
		{"text joined by a space", "a.go", `x := "flex p-2" + " m-2 w-2"`, "text: flex p-2 | text: m-2 w-2"},
		{"concatenated text", "a.go", `x := "flex p-2 bg-" + color + " m-2 h-" + n + " w-2 b-1"`, "text: flex p-2 | text: m-2 | text: w-2 b-1"},
		{"markup in strings", "a.go", `w.WriteString("<p class=\"flex gap-2\">" + "<b class=\"" + cls + " p-2\">")`, "attr: flex gap-2 | attr: p-2"},
		{"markup in parts", "a.go", "w.WriteString(\"<p class=\\\"flex p-2 btn-\")\nif err != nil {\n}\nw.WriteString(\"<p class=\\\"\")\nw.WriteString(\"\\\">\")", "attr: flex p-2"},
		{"markup looked for", "a.go", "for _, want := range []string{`class=\"`, `fixed top-0`, `<p class=\"flex p-2`}", "text: fixed top-0 | attr: flex"},
		{"strings that end in class=", "a.go", "q := \"?class=\" + kind + \"&by=a-b c-d\"\nif strings.Contains(s, \"class=\") || strings.Count(s, `<p class=`) == 1 {\n\tClass(\"flex\")\n}\nfor _, s := range []string{\"class=\", \"p-2 m-2\"} {}", "text: c-d | code: flex | text: p-2 m-2"},
		{"markup in single quotes", "a.go", `w("<p class='flex p-2 w-"+n+" h-2'>"); w("<p class='m-2 "); if a-b { w("gap-2 c") }`, "attr: flex p-2 h-2 | attr: m-2 | text: gap-2 c"},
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
		{"quotes in an action", "a.html", `<p class="{% if on == 'a b' %}p-2{% endif %} flex">`, "attr: p-2 flex"},
		{"expression", "a.html", `<p x-class="ok ? 'p-2 flex' : 'grid'"><p data-class="!ok && 'hidden'"><p class="a' 'b">`, "attr: p-2 flex | attr: grid | attr: hidden | attr: a' 'b"},

		// JavaScript
		{"jsx", "a.tsx", "<p className=\"flex\"/><p className={'grid'}/><p className={`p-2 ${on ? \"m-1\" : 'm-2'} w-${n} h-2`}/>", "attr: flex | attr: grid | attr: p-2 h-2 | attr: m-1 | attr: m-2"},
		{"clsx", "a.jsx", `<p className={clsx("flex", on && "p-2", {"m-2": on, block: x === "y"}, ["h-2"])} id="a">`, "attr: flex | attr: p-2 | attr: m-2 | attr: h-2"},
		{"looked up", "a.jsx", `<p className={clsx({"p-2": ["a", "b"].includes(x)}, ["m-2", ["c"].indexOf(y) < 0 && "h-2"])}>`, "attr: p-2 | attr: m-2 | attr: h-2"},
		{"cva", "a.ts", `const button = cva("flex", {variants: {size: {"sm": "h-8", lg: "h-10"}}, defaultVariants: {size: "sm"}})`, "code: flex | code: h-8 | code: h-10"},
		{"dom", "a.js", `el.classList.add("flex", "p-2"); el.className = "m-2"; list.add("grid")`, "code: flex | code: p-2 | code: m-2"},
		{"dom attribute", "a.js", `el.setAttribute("class", on ? "flex" : 'p-2'); d3.select("g").attr('class', 'm-2'); f(["id", "class"], "w-2")`, "code: flex | code: p-2 | code: m-2"},
		{"types", "a.ts", `interface P { className?: string; class: "a" | "b" }`, "code: a | code: b"},
		{"typed values", "a.ts", `const sizeClasses: Record<Exclude<Size, "x-l">, () => string> = {sm: "p-1"}; bClass: string = "p-2"`, "code: p-1 | code: p-2"},
		{"other typed values", "a.tsx", `const aClasses: { [key in Size]: "x" } = {sm: "p-1"}, bClass: (s: "x") => string = s => on ? "p-2" : "p-3"`, "code: p-1 | code: p-2 | code: p-3"},
		{"renamed with a default", "a.jsx", `function Card({ className: extra = "p-2", ...props }) {}`, "code: p-2"},
		{"no typed values", "a.js", "x = {aClass: b == \"p-1\" ? \"p-2\" : \"p-3\"}\nswitch (y) {\ncase aClass:\n\tz = \"p-4\"\n}", "code: p-2 | code: p-3"},
		{"string over lines", "a.js", "x.innerHTML = '<p class=\"flex ' +\n\t'p-2 m-' + '2 ' + \"w-[\" + n + ']\">'", "attr: flex p-2"},
		{"strings that end in class=", "a.js", "q = 'class=' ; r = s == 'class=' ? 'p-2 m-2' : ' class=';", "text: p-2 m-2"},
		{"strings that end in an attribute", "a.js", "a = s.startsWith('className=\"') ? f(b-c, 1) : g(\"x\"); h = `<p class=\"flex p-2 `; i = \"m-2 w-2\"", "attr: flex p-2 | text: m-2 w-2"},
		{"a quote in a string", "a.js", `a = '<p class="flex before:content-[\'x\'] p-2">'; b = 'c d'`, `attr: flex before:content-[\'x\'] p-2`},
		{"strings in a string", "a.js", "a = `p-2 flex ${b.map(c => `m-2 ${d ? `w-2` : 'e'} gap-2`)} h-2`; f = `k-${l} grid`", "text: p-2 flex h-2 | text: m-2 gap-2 | text: w-2 | text: e | text: grid"},
		{"tagged", "a.jsx", "const A = tw`flex p-2`", "code: flex p-2"},
		{"no comment", "a.js", `x.replace( /a/, "a-b c") /* d */`, "text: a-b c"},

		// Vue, Alpine, Angular, Svelte, Astro
		{"bound attribute", "a.vue", `<p :class="{ 'flex p-2': on, 'm-2': !on }" x-bind:class="on ? 'a' : 'b'" v-bind:class="cls">`, "attr: flex p-2 | attr: m-2 | attr: a | attr: b"},
		{"bound list", "a.vue", `<p :class="['flex', on ? 'p-2' : '', other]">`, "attr: flex | attr: p-2"},
		{"other bound attributes", "a.vue", "<a :popper-class=\"`p-2 ${b}`\" v-bind:list-class=\"on ? `flex` : c\" data-class=\"m-2 w-2\" :itemClass=\"cls\">", "attr: p-2 | attr: flex | attr: m-2 w-2"},
		{"other bound attributes in angular", "a.html", "<a [panelClass]=\"on ? `p-2` : b\" x=\"[data-class='flex m-2']\">", "attr: p-2 | attr: flex m-2"},
		{"code in a string", "a.js", `a = '<p class="flex ' + (b === 'c-d e' ? 'p-2 m-2' : "p-3") + ' w-2 h-' + (big ? '2' : '1') + '">'`, "attr: flex w-2 | attr: p-2 m-2 | attr: p-3"},
		{"unocss", "a.vue", `<p class=":uno: flex p-2">`, "attr: :uno: flex p-2"},
		{"bound comparison", "a.html", `<p :class="n > 0 && n < 9 ? 'flex p-2' : 'grid'">`, "attr: flex p-2 | attr: grid"},
		{"alpine in templ", "a.templ", `<p x-bind:class="{'flex': on}" x-transition:enter="transition ease-out duration-200">`, "attr: flex | text: transition ease-out duration-200"},
		{"angular", "a.html", `<p [ngClass]="{'flex': on}" ng-class="{'p-2': on}">`, "attr: flex | attr: p-2"},
		{"svelte", "a.svelte", `<p class="flex {on ? 'p-2' : 'p-4'} m-{n}" class:hidden={!on} class:block>`, "attr: flex | attr: p-2 | attr: p-4 | attr: hidden | attr: block"},
		{"astro", "a.astro", `<p class:list={["flex", { "p-2": on }]}>`, "attr: flex | attr: p-2"},

		// other languages
		{"python", "a.py", `cards = [c for c in html.split('<p class="flex p-2')[1:] if a-b in c]; assert f'<p class="m-2 ' in x-y(z), "it's a-b c"`, "attr: flex | attr: m-2 | text: it's a-b c"},
		{"apostrophes", "a.html", `<p>{{ .Name }}'s 5" <b class="before:content-['x'] flex">don't</b></p>`, "attr: before:content-['x'] flex"},
		{"elixir", "a.ex", `<p class={"flex #{if(@on, do: "p-2", else: "p-3")} m-2"} id="a">#{"b-c d #{e("f-g")} h"}`, "attr: flex m-2 | attr: p-2 | attr: p-3 | text: b-c d h"},
		{"elixir without brackets", "a.heex", `<p class={["flex #{if @kind == "info", do: "p-2 m-2"}", @on && "w-2"]}>`, "attr: flex | attr: p-2 m-2 | attr: w-2"},
		{"ruby", "a.rb", `f(class: "flex #{on ? "p-2" : "a"} m-2", b: f('c-d #{e', 'g }'))`, "code: flex m-2 | code: p-2 | code: a | text: c-d #{e"},
		{"a condition after a list", "a.js", `f({class: "flex p-2" + (a ? " m-2" : ""), itemClass: "flex p-" + (a ? "2" : "4"), rowClass: "w-2 h-2" + (a == "b" ? " m-2" : "")})`, "code: flex p-2 | code: m-2 | code: flex | code: w-2"},
		{"strings joined in elixir", "a.ex", `class = "flex p-" <> size <> " m-2 w-" <> "2"; a <> "b-c d"`, "code: flex | code: m-2 | text: d"},
		{"strings joined in twig", "a.twig", `{% set class = 'flex p-' ~ size ~ ' m-2' %}<p class="~p-2/4 w-2">`, "code: flex | code: m-2 | attr: ~p-2/4 w-2"},
		{"strings joined in php", "a.php", `$class = 'flex p-' . $size . ' m-2'; echo '<p class="flex ' . $a . ' p-2 w-' . $b . '">' . f("?class=" . $c, 'd-e f-' . $g);`, "code: flex | code: m-2 | attr: flex p-2 | text: d-e"},
		{"markup in php", "a.php", "$a = '<p class=\"flex '.\n  'p-2 ' . ($on ? 'm-2 b' : 'c') . ' w-2\">'; $b = \"<p class='flex '\" + '<p class=\"h-2 ' + b + '\">';", "attr: flex p-2 w-2 | attr: m-2 b | attr: c | attr: flex | attr: h-2"},
		{"comparison in ruby", "a.rb", `if a =~ "b-c d" || class =~ "e-f g"`, "text: b-c d | text: e-f g"},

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
			// An editor has a file that is not finished yet
			for n := range len(tt.src) + 1 {
				for _, l := range Find(tt.file, tt.src[:n]) {
					for _, w := range l.Words {
						if !strings.HasPrefix(tt.src[w.Pos:n], w.Text) {
							t.Errorf("%q is not at offset %d in the first %d bytes", w.Text, w.Pos, n)
						}
					}
				}
			}
		})
	}
}

// showBuilt writes names as "bg-<color>-500 bg-red-500".
func showBuilt(src string, b Built) string {
	var out []string
	for _, n := range b.Names {
		text := n.Text
		for _, v := range n.Values {
			text = strings.Replace(text, Unknown, "<"+src[v.Start:v.End]+">", 1)
		}
		out = append(out, text)
	}
	return strings.Join(out, " ")
}

// TestWhen has a question mark behind classes that are there under a condition, and a
// tilde behind those that can be left out for another reason. "+" is between the lists
// of one value.
func TestWhen(t *testing.T) {
	tests := []struct{ name, file, src, want string }{
		{"templ", "a.templ", `<p class={ "flex", templ.KV("p-2 m-2", on), utils.IfElse(on, "w-2", "w-3"), p.Class } id="x">`, "flex + p-2? m-2? + w-2? + w-3?"},
		{"map of conditions", "a.templ", `<p class={ "flex", map[string]bool{"p-2": on} }>`, "flex + p-2?"},
		{"map of classes", "a.templ", `<p class={ "flex", map[string]string{"sm": "p-2"}[size] }>`, "flex + p-2~"},
		{"functions", "a.templ", `<p class={ "flex", templ.Classes("p-2"), templ.SafeClass("m-2"), twmerge.Merge("w-2", "w-3"), buttonClass("h-2") }>`, "flex + p-2 + m-2 + w-2~ + w-3~ + h-2~"},
		{"function literal", "a.templ", `<p class={ "flex", func() string { if on { return "p-2" }; return "p-3" }() }>`, "flex + p-2~ + p-3~"},
		{"function literal without spaces", "a.templ", `<p class={ "flex", func() string {return "p-2"}() }>`, "flex + p-2~"},
		{"template", "a.html", `<p class="flex {{ if .On }}p-2 {{ if .Big }}m-2{{ end }}{{ else }}p-3{{ end }} w-2 {{ .Class }}">`, "flex p-2? m-2? p-3? w-2"},
		{"alpine", "a.html", `<p class="flex" :class="{ 'p-2 m-2': on, 'w-2': !on }" x-bind:class="on ? 'h-2' : 'h-3'">`, "flex | p-2? m-2? + w-2? | h-2? + h-3?"},
		{"vue", "a.vue", `<p :class="['flex', on ? 'p-2' : '', { 'm-2': on }]">`, "flex + p-2? + m-2?"},
		{"jsx", "a.jsx", "<p className={`flex ${on ? 'p-2' : 'p-3'} ${on && 'm-2'} w-2`} />", "flex w-2 + p-2? + p-3? + m-2?"},
		{"clsx", "a.tsx", `<p className={clsx("flex", on && "p-2", { "m-2": on }, ["w-2", on ? "h-2" : "h-3"])} />`, "flex + p-2? + m-2? + w-2 + h-2? + h-3?"},
		{"comma", "a.tsx", `<p className={clsx(on && "p-2", "flex")} />`, "p-2? + flex"},
		{"cva", "a.ts", `cva("flex", { variants: { size: { sm: "p-2" } } })`, "flex~ + p-2~"},
		{"svelte", "a.svelte", `<p class="flex {on ? 'p-2' : ''}" class:m-2={on}>`, "flex + p-2? | m-2?"},
		{"variables", "a.templ", "class := \"flex\"\nif on {\n\tclass += \" p-2\"\n}\nclass = \"grid\"\nclass += \" m-2\"", "flex + p-2? | grid | m-2~"},
		{"variables of two functions", "a.templ", "func a() {\n\tclass := \"flex\"\n}\n\nfunc b() {\n\tclass += \" p-2\"\n}", "flex | p-2~"},
		{"variables of javascript", "a.js", "let className = 'flex';\nif (on) className += ' p-2';", "flex + p-2?"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got strings.Builder
			value := 0
			for i, l := range Find(tt.file, tt.src) {
				if i > 0 {
					got.WriteString(map[bool]string{true: " +", false: " |"}[l.Value == value])
				}
				value = l.Value
				for j, w := range l.Words {
					if i+j > 0 {
						got.WriteString(" ")
					}
					got.WriteString(w.Text + [...]string{"", "?", "~"}[w.When])
				}
			}
			if got.String() != tt.want {
				t.Errorf("Find(%s)\n got %s\nwant %s", tt.src, got.String(), tt.want)
			}
		})
	}
}

func TestBuilt(t *testing.T) {
	tests := []struct{ file, src, want string }{
		// templ and Go
		{"a.templ", `<p class={ "h-2", "bg-" + color + "-500", "p-2 " + extra + " m-2" }>`, "bg-<color>-500"},
		{"a.templ", `<p class={ "p-2 bg-" + colors["a b"] + "-500 m-2 w-" + strconv.Itoa(n) }>`, `bg-<colors["a b"]>-500 | w-<strconv.Itoa(n)>`},
		{"a.templ", `<p class={ "bg-" + a + b, prefix + "-500", "text-" + (pick("sm-2", "lg-2")) }>`, `bg-<> | <>-500 | text-<(pick("sm-2", "lg-2"))>`},
		{"a.templ", `<p class={ fmt.Sprintf("flex w-[%d%%] h-%[2]s p-2 %s-1 m-%02d", n, f(a, b), x) }>`, "w-[<n>%] | h-<f(a, b)> | <x>-1 | m-<>"},
		{"a.templ", `<p class={fmt.Sprintf("w-%d h-%s",n,"a")}>`, `w-<n> | h-<"a">`},
		{"a.go", `w.WriteString("<p class=\"flex text-" + size + "\">")`, "text-<size>"},
		{"a.go", "w.WriteString(\"<p class=\\\"flex btn-\")", "btn-<>"},
		{"a.go", `x := "flex p-2 bg-" + color + " m-2"`, ""},
		{"a.go", `badgeClass := "badge-" + a.b(c, "d")`, `badge-<a.b(c, "d")>`},
		{"a.go", `class := "bg-" + "red-500"`, "bg-red-500"},
		{"a.go", `if class == "bg-" + x || "bg-" + x == class {}`, ""},

		// templates
		{"a.html", `<p class="flex bg-{{ .Color }}-500 {{ .Class }} p-2 w-{{- .W -}}">`, "bg-<.Color>-500 | w-<.W>"},
		{"a.html", `<p class="btn-{{ if .On }}primary{{ else }}plain{{ end }} text-{{ if .L }}left{{ end }} p-2">`, "btn-primary btn-plain | text-left"},
		{"a.html", `<p class="{{ if .On }}bg{{ else }}text{{ end }}-red-500 p-2">`, "bg-red-500 | text-red-500"},
		{"a.html", `<p class="{{ if .On }}hover:{{ end }}flex">`, "hover:flex"},
		{"a.html", `<p class="bg-{{ if .On }}dark-{{ end }}{{ .C }} text-{{ if .On }}red{{ else }}blue{{ end }}-500">`, "bg-dark-<.C> bg-<.C> | text-red-500 text-blue-500"},
		{"a.html", `<p class="a{{ if .On }} {{ end }}bg-{{ .C }}">`, "abg-<.C> | bg-<.C>"},
		{"a.html", `<p class="a{{ if .On }} {{ else }}b{{ end }}bg-{{ .C }}">`, "abbg-<.C> | bg-<.C>"},
		{"a.html", `<p class="a{{ if .On }}b{{ end }}bg-{{ .C }}">`, "abbg-<.C> abg-<.C>"},
		{"a.html", `<p class="bg-{{ if eq .C "a" }}red{{ else if .C }}{{ .C }}{{ else }}blue{{ end }}-500">`, "bg-red-500 bg-<.C>-500 bg-blue-500"},
		{"a.html", `<p class="{{ range .Cs }}bg-{{ . }}-500 {{ end }}{{ .X }}{{ .Y }}">`, "bg-<.>-500"},
		{"a.html", `<p class="flex{{/* row */}} p-2 nav-link{{ if .On }} active{{ end }}">`, ""},
		{"a.html", `<b class="w-<%= n %> h-<%= n ? 'full' : 'auto' %>">`, "w-<n> | h-<n ? 'full' : 'auto'>"},
		{"a.qtpl", `<b class="bg-{%s color %} w-{%d= n %} h-{%= f(n) %}">`, "bg-<color> | w-<n> | h-<f(n)>"},

		// JavaScript
		{"a.tsx", "<p className={`p-2 bg-${on ? \"red\" : 'green'}-500 w-${n} ${on ? \"m-1\" : 'm-2'}`}/>", `bg-<on ? "red" : 'green'>-500 | w-<n>`},
		{"a.tsx", `<p className={"text-" + (on ? "red-500" : "lg") + " p-2"}/>`, `text-<(on ? "red-500" : "lg")>`},
		{"a.tsx", `<p className={"flex p-2" + (on ? " m-2" : "") + " w-" + n}/>`, "w-<n>"},
		{"a.vue", `<p :class="{ ['bg-' + color]: on, ['flex']: x }">`, "bg-<color>"},
		{"a.svelte", `<p class="flex bg-{color}-500 w-{on ? 'full' : 'auto'}">`, "bg-<color>-500 | w-<on ? 'full' : 'auto'>"},
		{"a.js", `el.classList.add("grid-cols-" + n, 'flex')`, "grid-cols-<n>"},
		{"a.js", `x.innerHTML = '<p class="flex bg-' + (on ? 'red' : 'blue') + '-500">'`, "bg-<(on ? 'red' : 'blue')>-500"},
		{"a.js", "x.innerHTML = '<p class=\"flex ' +\n\t'p-2 m-' + '2 ' + \"w-[\" + n + ']\">'", "m-2 | w-[<n>]"},
	}
	for _, tt := range tests {
		var got []string
		for _, l := range Find(tt.file, tt.src) {
			for _, b := range l.Built {
				got = append(got, showBuilt(tt.src, b))
			}
		}
		if got := strings.Join(got, " | "); got != tt.want {
			t.Errorf("Find(%s)\n got %s\nwant %s", tt.src, got, tt.want)
		}
	}
}

func TestAreTogether(t *testing.T) {
	for _, c := range []struct {
		between string
		want    bool
	}{
		{" ", true},
		{"\n\t\t", true},
		{`\n\t`, true},
		{` {{ if eq .Size "lg" }}`, true},
		{` {% if size == 'lg' %}`, true},
		{` <%= open ? "block" : "hidden" %> `, true},
		{` ${open ? "block" : "hidden"} `, true},
		{` {open ? 'block' : 'hidden'} `, true},
		{` bg-{{ .Color }} `, true},
		{` content-['{{ .Text }}'] `, false}, // it could be
		{`", "`, false},
		{`' : '`, false},
		{"`, `", false},
		{`\", \"`, false},
		{` ", isOpen && "`, false},
		{` " + "`, false},
		{` \" + \"`, false},
		{` " + color + " `, false},
		{` m-2"+color `, false},
	} {
		src := "flex" + c.between + "p-4"
		if got := AreTogether(src, len("flex"), len(src)-len("p-4")); got != c.want {
			t.Errorf("%s: %t", src, got)
		}
	}
}

// TestFindAlso has a project with names of its own for what takes classes.
func TestFindAlso(t *testing.T) {
	also := Also{
		Functions:  func(name string) bool { return name == "styles" || name == "ui.look" },
		Attributes: func(name string) bool { return name == "enter-from" || strings.HasSuffix(name, "Look") },
	}
	for _, c := range []struct{ file, src, want string }{
		{"a.vue", `<T enter-from="opacity-0 p-2" leave="a b-c">`, "attr: opacity-0 p-2 | text: a b-c"},
		{"a.vue", `<T :enter-from="on ? 'opacity-0' : 'p-2'">`, "attr: opacity-0 | attr: p-2"},
		{"a.html", `<p [ngLook]="{'flex p-2': on}" (ngLook)="x" ngLook = 'm-2'>`, "attr: flex p-2 | attr: m-2"},
		{"a.html", `<p x-t:enter-from="'flex'" x-t:enter-from-x="a b-c">`, "attr: flex | text: a b-c"},
		{"a.tsx", `<T a="b c-d" titleLook="flex" e={titleLook == "g h-i"} />`, "text: b c-d | attr: flex | text: g h-i"},
		{"a.go", `w("<p enter-from=\"flex\">")`, "attr: flex"},
		{"a.go", `w("<p enter-from=" + a + " leave=a b-c")`, "text: <p | text: leave=a b-c"},
		{"a.tsx", "<T enter-from={on ? 'flex' : `p-2 ${x}`} />", "attr: flex | attr: p-2"},
		{"a.tsx", `<T enter-from-x="a-b" xenter-from="a-b" enter-from>`, ""},
		{"a.vue", `enter-from="flex"`, ""}, // no element has it
		{"a.vue", ` enter-from`, ""},
		{"a.vue", ` enter-from=`, ""},
		{"a.ts", "const a = styles('flex', { 'p-2': on }), b = ui.look('m-2'), c = look('h-2'), d = other.styles('w-2')", "code: flex | code: p-2 | code: m-2"},
		{"a.ts", "const a = styles`flex ${b} p-2`, b = look`m-2`", "code: flex p-2"},
		{"a.templ", `<p class="flex" { styles("p-2")... }>`, "attr: flex | code: p-2"},
	} {
		if got := show(FindAlso(c.file, c.src, also)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.src, got, c.want)
		}
	}
}

func TestStyleElements(t *testing.T) {
	const src = `<style>.a {}</style><p></p><style lang="sass" scoped>
.b
  color: red
</style><script>const s = 1</script><STYLE lang="postcss"></STYLE>`
	var got []string
	for _, e := range StyleElements(src) {
		text := src[e.Start:e.End]
		if e.Indented {
			text += "indented"
		}
		got = append(got, text)
	}
	if want := []string{".a {}", "\n.b\n  color: red\nindented", ""}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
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

// TestFindNested has 40,000 strings side by side, and in each other. That takes some 10 times
// as long, on any machine. Without a limit on how deep the finder looks it takes 20 seconds,
// 1,700 times as long.
func TestFindNested(t *testing.T) {
	took := func(src string) time.Duration {
		start := time.Now()
		Find("a.js", src)
		return time.Since(start)
	}
	const n = 40_000
	flat := took(strings.Repeat("`flex ${on ? 'a' : 'b'}`, ", n))
	if nested := took(strings.Repeat("`flex ${on ? ", n) + "'a'" + strings.Repeat("}`", n)); nested > 200*flat {
		t.Errorf("took %v, and only %v side by side", nested, flat)
	}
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
	// 1.5 MB with brackets that are too far apart, which must not use up what may be read
	src := strings.Repeat("aClasses = ['"+strings.Repeat("a ", 2_500)+"', 'p-2']\n", 300)
	n := 0
	for _, l := range Find("a.js", src) {
		if l.Words[0].Text == "p-2" {
			n++
		}
	}
	if n != 300 {
		t.Errorf("found the end of %d lists of 300", n)
	}
}

// TestLikeExpressions compares loops with the regular expressions that say the same and
// that take 20 to 50 times as long.
func TestLikeExpressions(t *testing.T) {
	comparedRe := regexp.MustCompile("(?:[=!]=\\s*|\\bcase\\b[^:\\n]*)[\"'`]red[\"'`]|[\"'`]red[\"'`]\\s*[=!]=")
	quotedRe := map[byte]*regexp.Regexp{
		'"':  regexp.MustCompile(`"(?:[^"\\\n]|\\.)*"`),
		'\'': regexp.MustCompile(`'(?:[^'\\\n]|\\.)*'`),
		'`':  regexp.MustCompile("`[^`]*`"),
	}
	commentRe := regexp.MustCompile(`(?m)(^|\s)//.*$`)
	selectorRe := regexp.MustCompile(`(?:^|[\s>+~,(\]])[\w-]*((?:\.-?[a-zA-Z_][\w-]*)+)`)
	declaringRe := regexp.MustCompile(`(?:^|[^\w$.])(function(?:\s*\*\s*|\s+)([\w$]+)\s*[(<]|(?:const|let|var)\s+([\w$]+)\s*([:=]))`)
	pieces := append(strings.Split("class,Class,CLASS,cls,Cls,es,Name,s,List,:list,ES,_NAMES,:=,=>,//,.a,.-b", ","), strings.Split("\"'`][? \t\n\r\f:=+>a.$@-\\é\xff()_9#~,{}/", "")...)
	comparisons := append(strings.Split(`==,!=,"red",'red',red,case,"cased", case ,"blue",:=,++`, ","), strings.Split("=:\"'` \t\n,.;()[]*xy", "")...)
	declaring := append(strings.Split("function,const,let,var, function ,\nconst ,\tlet , var ,ab,$c", ","), strings.Split(" \n*(<=:.;_$x", "")...)
	rnd := rand.New(rand.NewPCG(1, 2))
	random := func(pieces []string) string {
		var b strings.Builder
		for range 1 + rnd.IntN(16) {
			b.WriteString(pieces[rnd.IntN(len(pieces))])
		}
		return b.String()
	}
	sets, compared := 0, 0
	for range 30_000 {
		code := random(comparisons)
		want := comparedRe.MatchString(code)
		if got := isCompared(code, "red"); got != want {
			t.Fatalf("isCompared(%q) is %t", code, got)
		}
		if want {
			compared++
		}
		if stepRe.MatchString(code) || tupleRe.MatchString(code) || setRe.MatchString(code) {
			if sets++; isOnlyUsed(code) {
				t.Fatalf("%q can set the name before it", code)
			}
		}
	}
	if sets < 1000 || compared < 1000 {
		t.Errorf("only %d texts set a name, and %d compare it", sets, compared)
	}
	declared := 0
	for range 30_000 {
		code := random(declaring)
		var want [][]int
		for at := 0; ; { // where one ends the next can begin
			m := declaringRe.FindStringSubmatchIndex(code[at:])
			if m == nil {
				break
			}
			for i := range m {
				if m[i] >= 0 {
					m[i] += at
				}
			}
			want = append(want, m[2:])
			at = m[1] - 1
		}
		got := declarations(code)
		slices.SortFunc(got, func(a, b []int) int { return a[0] - b[0] })
		if !slices.EqualFunc(got, want, slices.Equal) {
			t.Fatalf("declarations in %q: got %v, want %v", code, got, want)
		}
		declared += len(got)
	}
	if declared < 1000 {
		t.Errorf("only %d declarations", declared)
	}
	for range 30_000 {
		src := random(pieces)
		if got, want := names(src), nameRe.FindAllStringSubmatchIndex(src, -1); !slices.EqualFunc(got, want, slices.Equal) {
			t.Fatalf("names in %q: got %v, want %v", src, got, want)
		}
		for quote, re := range quotedRe {
			var got [][]int
			f := &finder{src: src, goLike: true}
			f.eachString(0, len(src), quote, 0, func(start, end int) { got = append(got, []int{start - 1, end + 1}) })
			if want := re.FindAllStringIndex(src, -1); !slices.EqualFunc(got, want, slices.Equal) {
				t.Fatalf("strings in %q: got %v, want %v", src, got, want)
			}
		}
		if got, want := blankStyleComments(src), commentRe.ReplaceAllString(src, "$1"); got != want {
			t.Fatalf("%q without comments: got %q, want %q", src, got, want)
		}
		selector := strings.NewReplacer(`"`, "", "\n", "").Replace(src)
		var want []string
		for _, m := range selectorRe.FindAllStringSubmatch(selector, -1) {
			want = append(want, strings.Split(m[1][1:], ".")...)
		}
		if got := Selected(`"` + selector + `"`); !slices.Equal(got, want) {
			t.Fatalf("classes in the selector %q: got %v, want %v", selector, got, want)
		}
	}
}

// FuzzFind checks that Find and Follow get through any text, and that every word they
// return stands where they say.
func FuzzFind(f *testing.F) {
	f.Add("a.templ", `<p class={ "flex", templ.KV("p-2", on) } id='x'>{ "a-b c" }</p>`)
	f.Add("a.go", "w.WriteString(\"<p class=\\\"flex \" + cls + \" p-2\\\">\") // x\nvar aClass = `b\nc`")
	f.Add("a.html", `<p class="{{ if eq .A "b" }}c{{ else }}d-{{ .E }}{{ end }} f"><!-- x --><b :class="{ 'g h': i }">`)
	f.Add("a.tsx", "<p className={clsx(`flex ${a ? \"b\" : 'c'}`, { \"d e\": f }, [\"g\"].includes(h))}>")
	f.Add("a.svelte", `<p class="a {b ? 'c' : "d"}" class:e={f} class:g>`)
	f.Add("b.templ", "templ A(\n\tcolor string,\n\tps ...B,\n) {\n\t{{ c := B{Color: \"red\"} }}\n\t<p class={ \"bg-\" + color + \"-500\", `text-` + c.Color }>\n}\ntempl C() {\n\t@A(\"red\", B{}...)\n}")
	f.Add("b.go", "var m = map[string]string{\"a\": \"red\"}\nfunc f(k string) string { return fmt.Sprintf(\"%[2]s bg-%s-%d\", m[k], 5) }")
	f.Add("b.js", "const c = on ? 'red' : \"blue\"\nel.className = `bg-${c} ` + 'p-' + n")
	f.Add("a.ex", `<p class={if(@on, do: "a b", else: "c")}><b class={"d-#{@e} #{if @f, do: "g", else: "h"}"}>`+"\nclass: \"i \" <> j")
	f.Add("a.php", `<p class="<?= 'a ' . $b ?>"><?php echo '<p class="c ' . ($d ? 'e' : 'f') . ' g-' . $h . '">';`)
	f.Add("a.twig", `{% set class = 'a b-' ~ c ~ ' d' %}<p class="{{ class }}">`)
	f.Add("c.templ", "<p class={ a[k], b(1), c.D, F }>\nvar a = map[string]string{\"x\": \"red\"}\nfunc b(i int) string {\n\treturn a[\"x\"] + \" p-2\"\n}\nconst F = \"flex\"")
	f.Add("c.tsx", "import { a, b as c } from \"./c\"\nexport const a = { x: \"y\" }, d = (e) => { return e ? 'f' : a }\nexport { b }\nconst g = useMemo(() => \"h\")\n<p className={cn(a.x, c[1], d(2), g)}>")
	f.Fuzz(func(t *testing.T, name, src string) {
		var project Project
		project.Add(name, src)
		areThere := func(lists []List) {
			for _, l := range lists {
				for _, w := range l.Words {
					if w.Text == "" || !strings.HasPrefix(src[w.Pos:], w.Text) {
						t.Errorf("%q is not at offset %d", w.Text, w.Pos)
					}
				}
			}
		}
		var stand []Value
		FindAlso(name, src, Also{Values: &stand})
		areThere(project.Follow(map[string][]Value{name: stand})[name])
		lists := Find(name, src)
		areThere(lists)
		for _, l := range lists {
			for _, b := range l.Built {
				if b.Pos >= len(src) || len(b.Names) == 0 {
					t.Errorf("%d names at offset %d", len(b.Names), b.Pos)
				}
				for _, n := range b.Names {
					if strings.Count(n.Text, Unknown) != len(n.Values) && !strings.Contains(src, Unknown) {
						t.Errorf("%q has %d values", n.Text, len(n.Values))
					}
					for _, v := range n.Values {
						project.Values(name, v)
					}
				}
			}
		}
		Styled(name+".scss", src)
		InlineStyles(src)
		Selected(src)
	})
}
