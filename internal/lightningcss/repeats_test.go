// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package lightningcss

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestRepeats: leaving out the rules that no longer change gives what minifying
// the whole list gives each time that a rule is added, as upstream does.
func TestRepeats(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 0))
	pick := func(list string) string {
		all := strings.Split(list, "|")
		return all[r.IntN(len(all))]
	}
	// A few of these make up a style sheet, so that many rules can be put
	// together and many are like an earlier one.
	const (
		around    = "@media print|@media (width>=1px)|@supports (display:grid)|@container (width>1px)|@media (--m)"
		selectors = ".a|.b|.c|.a:hover|.b::before|:is(.a)|.c::-moz-foo|.d::placeholder|.e:fullscreen|.a,.b|.b,.c::-moz-foo|:root"
		decls     = "color:red|color:oklch(50% .2 20)|--x:oklch(50% .2 20)|--x:1|--y:light-dark(red,blue)|color:light-dark(red,blue)|all:unset|" +
			"margin:1px|margin-top:2px|margin-inline:4px|padding:1px|padding-left:2px|padding-inline:3px!important|padding:var(--d) 1px|" +
			"width:1px|width:fit-content|inline-size:3px|border:1px solid red|border-left:2px solid red|border-inline-start:1px solid|border-radius:1px|" +
			"inset:0|top:1px|inset-inline:3px|scroll-margin:1px|scroll-margin-inline:3px|transition:color 1s|transition-duration:2s|b:c|" +
			"font:1px a|font-weight:700|background:red|background-image:url(a)|mask:url(a)|display:flex|user-select:none|direction:rtl|color:rgb(none 1 2)|margin:1px!important"
		others = "@layer x{.a{b:c}}|@layer x,y;|@keyframes k{to{color:red}}|@property --p{syntax:\"*\";inherits:false}|.a{}|.a{b:c;&:hover{b:d}b:e}|@media print{}"
	)
	minify := func(css string, targets Targets, noShortcuts bool) (both string) {
		for range 2 { // as Optimize
			s := parseStylesheet(css, flagCustomMedia|flagDeepCombinator)
			if err := s.minify(&minifyContext{targets: targets, noShortcuts: noShortcuts}); err != nil {
				return err.Error()
			}
			css = s.ToCSS(false, targets)
			both += css + "\n"
		}
		return both
	}
	compare := func(css string) {
		t.Helper()
		for _, targets := range []Targets{Tailwind4Targets, NextTargets} {
			if got, want := minify(css, targets, false), minify(css, targets, true); got != want {
				t.Fatalf("%s\ngot %s\nwant %s", css, got, want)
			}
		}
	}
	// Two that many random ones found: what a rule does depends on the one before.
	compare("@media print { a { @supports (top: 0) { b { border-inline-start: solid } } } c { border: solid; border-left: solid } } @media print {} @media print { {} }")
	compare("@media print { a { inset-inline-start: 1px } b { all: unset } c { inset: 0; inset: 0 } } @media print { b { all: unset } } @media print { d { top: 0 } }")
	for range 2000 {
		query, inner := pick(around), pick(around)
		var some []string
		for range 2 + r.IntN(6) {
			some = append(some, pick(selectors)+"{"+pick(decls)+";"+pick(decls)+"}", pick(selectors)+"{"+pick(decls)+"}")
		}
		start, end := "@custom-media --m (width>2px);", ""
		if r.IntN(2) == 0 { // all in a rule, where a declaration needs no selector
			start, end = start+pick(selectors)+"{", "}"
			some = append(some, inner+"{"+pick(decls)+"}", inner+"{--x:lab(50% 20 30)}", "--x:lab(50% 20 30);")
		}
		some = append(some, inner+"{"+some[0]+"}", inner+"{"+some[1]+"}", pick(others))
		var b strings.Builder
		b.WriteString(start)
		for range 3 + r.IntN(20) {
			body := some[r.IntN(len(some))] + some[r.IntN(len(some))]
			if r.IntN(10) > 0 {
				body = query + "{" + body + "}"
			}
			b.WriteString(body)
		}
		compare(b.String() + end)
	}
}

// TestLongStylesheets has what takes the square of its length upstream, up to
// minutes for these. N is a number that counts up.
func TestLongStylesheets(t *testing.T) {
	took := func(t *testing.T, start, repeat, end string) time.Duration {
		var b strings.Builder
		b.WriteString(start)
		for i := 0; b.Len() < 200_000; i++ {
			b.WriteString(strings.ReplaceAll(repeat, "N", strconv.Itoa(i)))
		}
		b.WriteString(end)
		begin := time.Now()
		if _, err := Optimize(b.String(), true, Browsers{}); err != nil {
			t.Error(err)
		}
		return time.Since(begin)
	}
	ordinary := took(t, "", ".aN { b: N }", "") // to know how fast the machine is
	for _, c := range []struct{ start, repeat, end string }{
		{"", "@media print { .aN { b: N } }", ""},
		{"", "@media print { .aN { b: c } }", ""},
		{"", "@supports (top: 0) { .a { --bN: 0 } }", ""},
		{"", "@container (width > 1px) { .aN { margin: 1px; margin-left: 2px } }", ""},
		{"", "@media print { @layer x { .aN { b: N } } }", ""},
		{"", "@media print { @media (width > Npx) { .a { b: N } } }", ""},
		{"", "@media print { @keyframes aN { to { top: 0 } } }", ""},
		{"", ".a { --bN: 0 }", ""},
		{"", ".a { b: c } .a { d: e } .b { d: e }", ""},
		{"", "[aN] { b: c }", ""},
		{"@custom-media --m (width > 1px);", "@media (--m) { .a { b: N } }", ""},
		{".a {", "@media print { b: N }", "}"},
		{".a {", "--bN: 0; all: unset;", "}"},
		{".a { transition: top 1s", ", bN 1s", "}"},
		{"@supports (top: 0)", " and (width: Npx)", " { .a { b: c } }"},
		{"@font-feature-values a { @styleset {", "bN: 1;", "} }"},
		{strings.Repeat("a { b: c;", 900), "dN: e;", strings.Repeat(strings.Repeat(" ", 1000)+"}", 900)},
		{"a { font-family: " + strings.Repeat("b ", 200_000), "b ", "}"},
		{"a { grid-template-areas: '", "aN ", "' }"},
		// Something long, and what is minified again with it for each rule that follows
		{strings.Repeat(":has(&) {", 600), "--bN: 0;", strings.Repeat("@media print { top: 0 } }", 600)},
		{"a { box-shadow: " + strings.Repeat("0 0 1px red, ", 8000) + "0 0 1px red }", "a { top: 0 }", ""},
		{"@media print { a { box-shadow: " + strings.Repeat("0 0 1px red, ", 8000) + "0 0 1px red } }", "@media print { a { top: 0 } }", ""},
	} {
		t.Run(c.repeat, func(t *testing.T) {
			if d := took(t, c.start, c.repeat, c.end); d > 100*ordinary {
				t.Errorf("took %v, and an ordinary stylesheet %v", d, ordinary)
			}
		})
	}
}
