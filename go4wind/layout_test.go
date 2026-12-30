package go4wind

import (
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/classfind"
)

// TestBoxes finds out which elements are in which others, and which could have more
// classes than the page says.
func TestBoxes(t *testing.T) {
	for _, tt := range []struct{ page, src, want string }{
		{"a.html", `<div class="a"><br><img src="x"/><p>1 < 2</p><p class='b c'><b></b></p></div><i></i>`,
			"div.a, br? in div, img? in div, p in div, p.b.c in div, b in p, i"},
		{"a.html", `<ul><li>one<li><b>two</b></ul><i></i>`, "ul, li? in ul, li? in li, b in li, i"},
		{"a.html", `<div>{{if .X}}<p class="a">{{else}}<p>{{end}}<b></b></p></div>`, "div, p.a? in div, p in p, b in p"},
		{"a.html", `<div><b></i></b></div>`, "div?, b? in div"},
		{"a.html", `<style>a > b { }</style><script>"<p>"</script><p><!-- <b> --></p>`, "style?, script?, p"},
		{"a.html", `<div>{{define "x"}}<p></p>{{end}}`, "div?, p"},
		{"a.html", `<p class="a {{.X}}"></p><p {{if .X}}class="a"{{end}}></p><p title="{{.X}}"></p>`, "p?, p?, p"},
		{"a.html", `<p class="a" :class="b"></p><p style="color: red"></p><p style="width: 1rem"></p><p class="a" class="b"></p>`, "p?, p, p?, p?"},
		{"a.html", `<table><tr><td width="10"></td><td></td></tr></table>`, "table, tr in table, td? in tr, td in tr"},
		{"a.templ", "templ A() {\n<div>\n}\ntempl B() {\n<p></p>\n}", "div?, p"},
		{"a.templ", `<div>@ui.Card("a)", x) { <p></p> }<b>@icon("x")</b></div>`, "div, ? in div, p in , b in div"},
		{"a.templ", `<div>@ui.Card("", "a)") { <p></p> }</div>`, "div, ? in div, p in "},
		{"a.templ", `<div>me@home.de <b></b> @big( <p></p>`, "div?, b in div"},
		{"a.html", `<div>@big { <p></p> }</div>`, "div, p in div"},
		{"a.templ", `<p { attrs... }></p><p class={ "a", b }></p><p data-x={ y }></p>`, "p?, p?, p"},
		{"a.tsx", `<p className="a" {...b}><i onClick={() => set({ ...old, on: true })} className="c d"/></p>`, "p?, i.c.d in p"},
		{"a.tsx", `const [a] = useState<string>(""); n<max && n > 1; return <><Card className="x"><p className="a"></p></Card><i {...props}/></>`, "Card.x?, p.a in Card, i?"},
		{"a.tsx", `<Button asChild><a className="b"><i/></a></Button><Menu.Item as={Fragment}><p></p></Menu.Item><Menu as="p"><p></p></Menu>`,
			"Button?, a.b? in Button, i in a, Menu.Item?, p? in Menu.Item, Menu?, p in Menu"},
		{"a.vue", `<Button as-child><a class="b"></a></Button>`, "Button?, a.b? in Button"},
	} {
		var got []string
		for _, b := range boxes(&doc{file: tt.page}, classfind.WithoutComments(tt.src)) {
			name := b.tag
			for _, w := range b.classes {
				name += "." + w.Text
				if tt.src[w.Pos:w.Pos+len(w.Text)] != w.Text {
					t.Errorf("%s: %s is not at %d", tt.src, w.Text, w.Pos)
				}
			}
			if b.isUnsure {
				name += "?"
			}
			if b.around != nil {
				name += " in " + b.around.tag
			}
			got = append(got, name)
		}
		if got := strings.Join(got, ", "); got != tt.want {
			t.Errorf("%s:\ngot  %s\nwant %s", tt.src, got, tt.want)
		}
	}
}

// TestIsReached has rules that are for an element in ways that its classes don't tell.
func TestIsReached(t *testing.T) {
	const menu = `<ul class="menu"><li class="on"><a class="flex">x</a></li></ul>`
	for _, tt := range []struct{ page, css, want string }{
		{menu, `.menu li > * { display: grid }`, "a"},
		{menu, `.menu > li a { display: grid } .menu > a { display: grid } .menu:hover { display: grid }`, "a ul"},
		{menu, `.menu { li { display: grid } } nav, .menu { &.menu { color: red; .on { display: grid } } }`, "li"},
		{menu, `b + a, li ~ b { display: grid }`, "a"},
		{menu, `.on, .menu { color: red; padding: 1px; display: none; position: relative } i { display: grid }`, ""},
		{menu, `.page nav .on { display: grid }`, "li"},
		{menu, `.page nav a { display: grid }`, ""},
		{menu, `.page .on a { display: grid }`, "a"},
		{menu, `#nav { display: grid } [data-nav] a { display: grid }`, ""},
		// A part of a list or a table without the rest of it
		{`<li class="flex">x</li><ul><li>x</li></ul><td>x</td>`, `.menu li { display: grid } .menu td { display: block }`, "li td"},
		{`<body><li class="on">x</li></body>`, `.menu li { display: grid } .menu .on { display: grid }`, ""},
		// Classes that a page puts together
		{`<div class="row {{.X}}"><p>x</p></div>`, `.row p { display: grid } .col p { display: grid }`, "p"},
		{`<div class="row {{.X}}"><b>x</b></div>`, `.col b { display: grid }`, ""},
		// A component can have more in it
		{`<div class="row">@card() { <p class="note">x</p> }</div>`, `.row p { display: grid } .row > .note { display: grid }`, "p"},
		{`<div class="row">@card() { <p class="flex">x</p> }</div>`, `.row > p { display: grid }`, ""},
	} {
		l := &layout{topic: widths, names: map[string]bool{"flex": true}, own: map[string][]setting{}, rules: map[string][]otherRule{}, reached: map[reach]bool{}}
		if err := l.read(tt.css, at{to: math.Inf(1), depth: 1}); err != nil {
			t.Fatal(err)
		}
		found := map[string]bool{}
		for _, b := range boxes(&doc{file: "a.templ"}, tt.page) {
			if b.text != "" && l.isReached(b) {
				found[b.tag] = true
			}
		}
		if got := strings.Join(slices.Sorted(maps.Keys(found)), " "); got != tt.want {
			t.Errorf("%s in %s: got %q, want %q", tt.css, tt.page, got, tt.want)
		}
	}
	// One that can fit in millions of ways
	l := &layout{topic: widths, own: map[string][]setting{}, rules: map[string][]otherRule{}, reached: map[reach]bool{}}
	l.readRoughly("", "i"+strings.Repeat(" div", 12)+"{ display: grid }")
	all := boxes(&doc{file: "a.html"}, strings.Repeat("<div>", 60)+strings.Repeat("</div>", 60))
	if l.isReached(all[5]) || !l.isReached(all[59]) {
		t.Error("the one with too many ways has to count as reached")
	}
}

// TestLayoutOwn has rules of Tailwind and its plugins for a class: for all elements that
// have it, for some of them, and for those in a certain place.
func TestLayoutOwn(t *testing.T) {
	const css = `.badge { width: fit-content } .badge:first-child { width: 1px } .menu .badge { width: 2px } .group:hover .group-hover\:flex { display: flex }`
	l := &layout{topic: widths, names: map[string]bool{"badge": true, "group-hover:flex": true}, own: map[string][]setting{}, rules: map[string][]otherRule{}, reached: map[reach]bool{}}
	if err := l.read(css, at{to: math.Inf(1), depth: 1, isTailwinds: true}); err != nil {
		t.Fatal(err)
	}
	if own := l.own["badge"]; len(own) != 2 || own[0].isUnsure || !own[1].isUnsure || len(l.own["group-hover:flex"]) != 1 {
		t.Errorf("the classes set %v", l.own)
	}
	all := boxes(&doc{file: "a.html"}, `<p class="menu"><i class="badge"></i></p><b class="badge"></b>`)
	if !l.isReached(all[1]) || l.isReached(all[2]) {
		t.Error("the rule for .menu .badge is for the first badge")
	}
}

// TestShape has properties that set several of those that matter, or that have another
// name.
func TestShape(t *testing.T) {
	for css, want := range map[string]string{
		"inline-size: 1px; min-inline-size: 2px; max-inline-size: 3px": "max-width:3px min-width:2px width:1px",
		"overflow: hidden auto":                            "overflow-x:hidden overflow-y:auto",
		"overflow: clip":                                   "overflow-x:clip overflow-y:clip",
		"overflow-inline: clip; overflow-block: auto":      "overflow-x:clip overflow-y:auto",
		"block-size: 1px; max-block-size: 2px":             "height:1px max-height:2px",
		"inset: 1px":                                       "bottom:1px left:1px right:1px top:1px",
		"inset: 1px 2px":                                   "bottom:1px left:2px right:2px top:1px",
		"inset: 1px 2px 3px":                               "bottom:3px left:2px right:2px top:1px",
		"inset: 1px 2px 3px 4px":                           "bottom:3px left:4px right:2px top:1px",
		"inset-block: 1px 2px":                             "bottom:2px top:1px",
		"inset-block-start: 1px; inset-block-end: 2px":     "bottom:2px top:1px",
		"inset-inline: 1px 2px; inset-inline-end: 3px":     "left:1px right:3px",
		"inset-inline-start: 1px":                          "left:1px",
		"margin: 0 auto":                                   "margin-left:auto margin-right:auto",
		"margin: 1px 2px 3px":                              "margin-left:2px margin-right:2px",
		"margin: 1px 2px 3px 4px":                          "margin-left:4px margin-right:2px",
		"margin-inline: 1px 2px; margin-inline-start: 3px": "margin-left:3px margin-right:2px",
		"margin-inline-end: auto":                          "margin-right:auto",
		"place-items: center start":                        "align-items:center justify-items:start",
		"place-self: center":                               "align-self:center justify-self:center",
		"flex-flow: column wrap":                           "flex-direction:column flex-wrap:wrap",
		"flex: 1":                                          "flex-basis:0 flex-grow:1 flex-shrink:1",
		"flex: 0 0 calc(1px + 1%)":                         "flex-basis:calc(1px + 1%) flex-grow:0 flex-shrink:0",
		"flex: 1 1 0":                                      "flex-basis:0px flex-grow:1 flex-shrink:1",
		"flex: auto":                                       "flex-basis:auto flex-grow:1 flex-shrink:1",
		"flex: initial":                                    "flex-basis:auto flex-grow:0 flex-shrink:1",
		"flex: none":                                       "flex-basis:auto flex-grow:0 flex-shrink:0",
		"text-wrap: balance":                               "white-space:normal",
		"white-space: pre; text-wrap: nowrap":              "white-space:nowrap",
		"grid-template-columns: repeat(2, minmax(0, 1fr)); display: block": "display:block grid-template-columns:repeat(2, minmax(0, 1fr))",
	} {
		s := shape{}
		for _, declaration := range strings.Split(css, "; ") {
			prop, value, _ := strings.Cut(declaration, ": ")
			s.set(prop, value, "a")
		}
		var got []string
		for _, prop := range slices.Sorted(maps.Keys(s)) {
			if !strings.HasSuffix(prop, " by") {
				got = append(got, prop+":"+s[prop])
			}
		}
		if got := strings.Join(got, " "); got != want {
			t.Errorf("%s: got %s, want %s", css, got, want)
		}
	}
}

func TestSelectors(t *testing.T) {
	for list, want := range map[string]string{
		`.a`:                                ".a",
		`UL>li.on , .a+.b ~ i`:              "ul >li.on, .a +.b ~i",
		`.md\:flex .\32xl\:w-1`:             ".md:flex  .2xl:w-1",
		`:is(.a, .b) > p`:                   ".a >p, .b >p",
		`.x :where(.a li, ul:is(.b, .c)) i`: ".x  .a  li  i, .x  ul:is…  i",
		`.x > :is(.a li, .b)`:               ".x >li, .x >.b",
		`p::before, .a:after, p`:            "p",
		`a:hover:not(.b, i) :root`:          "a:hover:not…  html:root…",
		`#top [data-x="y z"] p[title]`:      "#top…  @data-x[y z]…  p@title…",
		`.a, `:                              ".a",
		`>, a > , :is(>)`:                   "a",
		`p[type='text' i]:focus`:            "p@type=text:focus…",
		`p:has(> a:focus):not(b) i`:         "p:has(> a:focus):not…  i",
	} {
		var got []string
		for _, parts := range selectors(list) {
			out := ""
			for i, p := range parts {
				if i > 0 {
					out += " " + string(p.by)
				}
				out += p.tag
				for _, class := range p.classes {
					out += "." + class
				}
				if p.id != "" {
					out += "#" + p.id
				}
				for _, name := range p.attrs {
					out += "@" + name
				}
				if p.typeIs != "" {
					out += "=" + p.typeIs
				}
				if p.words != nil {
					out += "[" + strings.Join(p.words, "|") + "]"
				}
				for _, name := range p.states {
					out += ":" + name
				}
				if !p.isPlain {
					out += "…"
				}
			}
			got = append(got, out)
		}
		if got := strings.Join(got, ", "); got != want {
			t.Errorf("%s:\ngot  %s\nwant %s", list, got, want)
		}
	}
	many := strings.Repeat(":is(a, b) ", 40)
	if n := len(selectors(many)); n < maxSelectors || n > 2*maxSelectors {
		t.Errorf("%d selectors", n)
	}
}

func TestScreens(t *testing.T) {
	inf := math.Inf(1)
	for query, want := range map[string]struct {
		from, to float64
		ok       bool
	}{
		"(min-width: 640px)":             {640, inf, true},
		"(width >= 40rem)":               {640, inf, true},
		"(width > 40rem)":                {641, inf, true},
		"(max-width: 639px)":             {0, 640, true},
		"(width<40em)":                   {0, 640, true},
		"not all and (min-width: 640px)": {0, 640, true},
		"screen and (min-width: 640px) and (max-width: 767.98px)": {640, 768, true},
		"print":                               {0, 0, true},
		"(hover: hover)":                      {0, inf, false},
		"not (width >= 40rem)":                {0, inf, false},
		"(min-width: 40rem) and (hover)":      {0, inf, false},
		"screen and (min-width: 1rem), print": {0, inf, false},
	} {
		if from, to, ok := screens(query); from != want.from || to != want.to || ok != want.ok {
			t.Errorf("%s: %v to %v, %v", query, from, to, ok)
		}
	}
}

// TestReadable has rules that can't be read, in and around others.
func TestReadable(t *testing.T) {
	const css = `@layer utilities {
  .a {
    b(c: d;
  }
  .e {
    f: g;
    &:hover {
      h(i: j;
    }
  }
}
@media )x {
  .k {
    l: m;
  }
}
.n {
  o: p;
}
`
	const want = "@layer utilities {\n  .e {\n    f: g;\n  }\n}\n.n {\n  o: p;\n}\n"
	if got := readable(css); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if _, err := nodesOf(css); err != nil {
		t.Error(err)
	}
	if _, err := nodesOf(".a { b(c: d }"); err == nil {
		t.Error("no error")
	}
}
