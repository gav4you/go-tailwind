package cssmin

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/lightningcss"
)

var cases = []struct{ name, in, want string }{
	{"empty", " \n", ""},
	{"a byte order mark", "\ufeff\n@import 'a' ;", "\ufeff@import 'a';"},
	{"a rule", "\n.a {\n    color: red;\n    margin: 0 auto;\n}\n", ".a{color:red;margin:0 auto}"},
	{"rules", ".a { color: red }\n\n.b { }", ".a{color:red}.b{}"},
	{"semicolons", ".a { color: red;; top: 0 ; ; }", ".a{color:red;top:0}"},
	{"semicolons that end what old browsers leave out", ".a { ; &:hover { top: 0 }; color: red }", ".a{;&:hover{top:0};color:red}"},
	{"a semicolon between rules, which breaks the second", ".a { top: 0 }; .b { top: 0 }", ".a{top:0};.b{top:0}"},

	{"selectors", "a > b ,\na + b , a ~ b c {}", "a>b,a+b,a~b c{}"},
	{"selectors in functions", ":is( .a , .b > .c ) :not( .d ) {}", ":is(.a,.b>.c) :not(.d){}"},
	{"attributes", `[ a = "x y" i ] [b |= 'c'] [d*=e] {}`, `[a="x y" i] [b|='c'] [d*=e]{}`},
	{"every element", ".a * > * .b * {}", ".a *>* .b *{}"},
	{"escapes", `.\32 xl\:a .b\/\[1\,_2\] > .c\\ .d\+ .e {}`, `.\32 xl\:a .b\/\[1\,_2\]>.c\\ .d\+ .e{}`},
	{"an escape at the end", ".\\31  .a , .\\31 {}", ".\\31  .a,.\\31 {}"},
	{"nth-child", ":nth-child( 2n + 1 ):nth-child(2n - 1):nth-child(even of .a > .b) {}", ":nth-child(2n + 1):nth-child(2n - 1):nth-child(even of .a>.b){}"},
	{"after an HTML comment", "<!-- a:hover { top: 0 } --> b:hover { top: 0 }", "<!-- a:hover{top:0}-->b:hover{top:0}"},
	{"nesting", ".a { color: red; &:hover { top: 0 } b:hover , > c { top: 0 } color: blue }", ".a{color:red;&:hover{top:0}b:hover,>c{top:0}color:blue}"},

	{"media", "@media (min-width: 640px) and ( max-width : 767.98px ) , print { a { top: 0 } }", "@media (min-width:640px) and (max-width:767.98px),print{a{top:0}}"},
	{"ranges", "@media (400px <= width < 800px) and (aspect-ratio > 16 / 9) {}", "@media (400px<=width<800px) and (aspect-ratio>16/9){}"},
	{"supports", "@supports not ( (display: grid) or selector(a > b) ) {}", "@supports not ((display:grid) or selector(a>b)){}"},
	{"supports for a property without a value", "@supports (--a: ) {}", "@supports (--a: ){}"},
	{"a selector in an at-rule", "@scope (.a *) to (.b > *) {} @page :first {}", "@scope (.a *) to (.b>*){}@page :first{}"},
	{"statements", `@charset "utf-8";` + "\n@import url( 'a.css' )  layer(b) ;\n@layer a , b;\na { @apply b ; }", `@charset "utf-8";@import url('a.css') layer(b);@layer a,b;a{@apply b}`},
	{"no space", "@media(min-width:1px){} @layer{ a{} }", "@media(min-width:1px){}@layer{a{}}"},
	{"keyframes", "@keyframes a { from , 50.5% { top: 0 } to { top: 1px } }", "@keyframes a{from,50.5%{top:0}to{top:1px}}"},

	{"values", "a { font : 12px / 1.5 a , 'b  c' ; grid-area: 1 / 2 ; transform: scale( 1 , 2 ) rotate( 1deg ) }", "a{font:12px/1.5 a,'b  c';grid-area:1/2;transform:scale(1,2) rotate(1deg)}"},
	{"calc", "a { width: calc( (1px + 2px) * 3 - var(--a) / 2 ) }", "a{width:calc((1px + 2px)*3 - var(--a)/2)}"},
	{"numbers", "a { margin: 0.5px -0.25em +0.5% 10.0px 0.0; width: calc(1px - 0.5px) }", "a{margin:.5px -.25em +.5% 10.0px .0;width:calc(1px - .5px)}"},
	{"no numbers", "a { b: a0.5 #0.5 00.5 0. 0.a \\30.5 }", "a{b:a0.5 #0.5 00.5 0. 0.a \\30.5}"},
	{"important", "a { color: red ! important }", "a{color:red!important}"},
	{"what would be one token", "a { b: c( * = 1 ) / d( / * 2 ) } @media (a < = 1) {}", "a{b:c(* = 1)/d(/ *2)}@media (a< =1){}"},
	{"url", "a { b: url( a b ) url( 'c' ) url(data:image/svg+xml;utf8,%3Csvg/*x*/) no-repeat }", "a{b:url( a b ) url('c') url(data:image/svg+xml;utf8,%3Csvg/*x*/) no-repeat}"},
	{"url with escapes", `a { b: \url( a/*b*/ ) \55 R\00006c( a/*b*/ ) \75l( a/*b*/ ) }`, `a{b:\url( a/*b*/ ) \55 R\00006c( a/*b*/ ) \75l(a)}`},
	{"strings", `a { b: "/* \" ; } " '\'' "\` + "\n" + `"  "}" }`, `a{b:"/* \" ; } " '\'' "\` + "\n" + `" "}"}`},

	{"custom properties", "a { --b:  0.5px  1px , 2px ; --c: ; --d:  ;--e:; --f: ! important; --g: h !important }", "a{--b:0.5px 1px,2px;--c: ;--d: ;--e:;--f: !important;--g:h!important}"},
	{"a block as a value", "a { --b: { color: red; top: 0 } ; --c: [ } ] ; top: 0 }", "a{--b:{ color: red; top: 0 };--c:[}];top:0}"},
	{"fallbacks", "a { b: var(--c, ) var(--d , var( --e )) }", "a{b:var(--c, ) var(--d,var(--e))}"},

	{"comments", "/* a */ a /* b */ b/* c */ { /* d */ color /* e */ : /* f */ red /* g */ ; /* h */ } /* i", "a b{color:red}"},
	{"comments between words", "a/**/b { c: d/**/e f/* */ g (/**/h/**/)/**/i }", "a/**/b{c:d/**/e f g (h)/**/i}"},
	{"licences", "/*! a  b */\na { /*! c */ top: 0; /*! d */ left: 0; } /*! e */", "/*! a  b */a{/*! c */top:0;/*! d */left:0}/*! e */"},
	{"what stood for an empty value", "a { --b: var(--c,/*!*/ /*!*/); d: var(--c, /*!*/ /*!*/) }", "a{--b:var(--c,/*!*/ /*!*/);d:var(--c,/*!*/ /*!*/)}"},

	// Nothing is left out because it looks wrong, old or repeated.
	{"hacks", "a { color: red; *zoom: 1; _top: 0; top: 0\\9; left: 0 }", "a{color:red;*zoom:1;_top:0;top:0\\9;left:0}"},
	{"old Internet Explorer", "a { filter: progid:DXImageTransform.Microsoft.gradient( startColorstr = '#80000000' , endColorstr='#0' ) }", "a{filter:progid:DXImageTransform.Microsoft.gradient(startColorstr = '#80000000',endColorstr='#0')}"},
	{"twice", "a { height: 100vh; height: 100dvh } a { height: 100vh }", "a{height:100vh;height:100dvh}a{height:100vh}"},
	{"prefixes", "::-moz-x { -webkit-hyphens: auto; hyphens: auto }", "::-moz-x{-webkit-hyphens:auto;hyphens:auto}"},
	{"mistakes", "a::b::: { color red; top: 0 } .1 { : ; x } }", "a::b:::{color red;top:0}.1{:;x}}"},
	{"not closed", "a { b: ( c ; d: e } f { }", "a{b:(c ; d: e } f { }"},
	{"not closed string", "a { b: 'c ; \n d: e }", "a{b:'c ; \n d: e}"},
}

func TestMinify(t *testing.T) {
	for _, tt := range cases {
		if got := Minify(tt.in); got != tt.want {
			t.Errorf("%s: %s\n got %s\nwant %s", tt.name, tt.in, got, tt.want)
		}
		check(t, tt.name, tt.in)
	}
}

// TestSheets checks that real style sheets say the same afterwards.
func TestSheets(t *testing.T) {
	for _, pattern := range []string{"config/*/expected.css", "ref/*.css", "ref/shipped/*.css", "sheets/*.css.gz", "lightningcss/twfull.css.gz"} {
		files, err := filepath.Glob(filepath.Join("../../testdata", pattern))
		if err != nil || len(files) == 0 {
			t.Fatal(pattern, files, err)
		}
		for _, file := range files {
			check(t, file, read(t, file))
		}
	}
	var examples [][2]string // from lightningcss's own tests, and what it makes of them
	if err := json.Unmarshal([]byte(read(t, "../../testdata/lightningcss/upstream.json")), &examples); err != nil || len(examples) < 2000 {
		t.Fatal(len(examples), err)
	}
	for _, e := range examples {
		check(t, "upstream", e[0])
	}
}

func FuzzMinify(f *testing.F) {
	for _, tt := range cases {
		f.Add(tt.in)
	}
	f.Fuzz(func(t *testing.T, css string) {
		if strings.Count(css, "(")+strings.Count(css, "[")+strings.Count(css, "{") >= 1000 {
			t.Skip("over the limit of lightningcss")
		}
		if strings.LastIndex(css, "\ufeff") > 0 {
			t.Skip("a byte order mark that could come to the start")
		}
		check(t, "", css)
	})
}

// check checks that a style sheet has the same tokens after Minify, and that the
// white space that is gone made no difference.
func check(t *testing.T, name, css string) {
	t.Helper()
	small := Minify(css)
	if len(small) > len(css)+1 {
		t.Errorf("%s: %q became longer: %q", name, css, small)
	}
	if again := Minify(small); again != small {
		t.Errorf("%s: a second time makes something else: %s", name, difference(small, again))
	}
	for _, targets := range []lightningcss.Targets{{}, lightningcss.NextTargets} {
		run := func(css string) string {
			out, _, err := lightningcss.Run(css, targets)
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			// It keeps some white space in values that it does not know.
			return strings.NewReplacer(" }", "}", " )", ")").Replace(Minify(out))
		}
		// That can also keep two rules apart that are the same, until the second time.
		if a, b := run(css), run(small); a != b && run(a) != run(b) {
			t.Errorf("%s: another meaning: %s", name, difference(a, b))
		}
	}
	if a, b := tokens(css), tokens(small); !slices.Equal(a, b) {
		t.Errorf("%s: other tokens: %s", name, difference(strings.Join(a, " "), strings.Join(b, " ")))
	}
}

// tokens lists the tokens of a style sheet, without white space, comments and the
// semicolons that a block can miss.
func tokens(css string) []string {
	var out []string
	var read func(p *lightningcss.Parser, top bool)
	read = func(p *lightningcss.Parser, top bool) {
		start := len(out)
		for {
			tok, err := p.NextIncludingWhitespaceAndComments()
			if err != nil {
				break
			}
			closing := ""
			switch tok.Type {
			case lightningcss.TWhiteSpace, lightningcss.TComment:
				continue
			case lightningcss.TSemicolon:
				if !top && len(out) > start && out[len(out)-1] == ";" {
					continue
				}
				out = append(out, ";")
				continue
			case lightningcss.TCurlyBracketBlock:
				closing = "}"
			case lightningcss.TParenthesisBlock, lightningcss.TFunction:
				closing = ")"
			case lightningcss.TSquareBracketBlock:
				closing = "]"
			}
			out = append(out, fmt.Sprint(tok))
			if closing != "" {
				lightningcss.ParseNestedBlock(p, func(p *lightningcss.Parser) (struct{}, error) {
					read(p, false)
					return struct{}{}, nil
				})
				if out[len(out)-1] == ";" {
					out = out[:len(out)-1]
				}
				out = append(out, closing)
			}
		}
	}
	read(lightningcss.NewParser(strings.TrimPrefix(css, "\ufeff")), true)
	return out
}

func difference(a, b string) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	part := func(s string) string { return s[max(i-60, 0):min(i+60, len(s))] }
	return fmt.Sprintf("\n%q\n%q", part(a), part(b))
}

func read(t *testing.T, file string) string {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(file, ".gz") {
		if r, err = gzip.NewReader(f); err != nil {
			t.Fatal(err)
		}
	}
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
