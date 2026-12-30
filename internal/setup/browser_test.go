package setup

import (
	"fmt"
	"testing"
)

// TestReadPage has what a page can have for the script in the browser, and the line that it
// begins in.
func TestReadPage(t *testing.T) {
	for _, tt := range []struct{ text, want string }{
		{"<p>\n" + script3, "a.html:2 for 3"},
		{"<script defer src=\n  \"https://cdn.tailwindcss.com\"></script>", "a.html:1 for 3"},
		{script4, "a.html:1 for 4"},
		{"<script src=\"https://unpkg.com/@tailwindcss/browser\"></script>", "a.html:1 for 4"},
		{"\n<style type=\"text/tailwindcss\">\n  a {}\n</style>", "a.html:2 with [\n  a {}\n]"},
		{"<style type=\"text/tailwindcss\"> </style>", "a.html:1"},
		{"<script>\ntailwind.config = { a: '}\\'}', b: [`)`] }\nb()</script>\n" + script3, "a.html:2 for 3 with { a: '}\\'}', b: [`)`] }"},
		{"<p>tailwind</p>", "nothing"},
	} {
		got := "nothing"
		if p := readPage("a.html", tt.text); p != nil {
			got = p.String()
			if p.version != 0 {
				got += fmt.Sprint(" for ", p.version)
			}
			if p.config != nil {
				got += " with " + p.config.text
			}
			if len(p.styles) > 0 {
				got += fmt.Sprintf(" with %s", p.styles)
			}
		}
		if got != tt.want {
			t.Errorf("%q: got %s, want %s", tt.text, got, tt.want)
		}
		for i := range tt.text { // as it is while somebody writes it
			readPage("a.html", tt.text[:i])
		}
	}
}

// TestScriptAround has a script around a text, and other places.
func TestScriptAround(t *testing.T) {
	for _, tt := range []struct{ before, after, want string }{
		{"<script>a;", "b</script>", "a;b"},
		{"<script>a</script><script defer>b;", "c</script><script>d</script>", "b;c"},
		{"<script>a</script>", "b<script>c</script>", ""},
		{"<script>a;", "b<script>c</script>", ""}, // nobody closed it
		{"</script>", "a</script>", ""},
		{"<script>a;", "b", ""},
		{"a", "b", ""},
	} {
		if got := scriptAround(tt.before+tt.after, len(tt.before)); got != tt.want {
			t.Errorf("%q and %q: got %q, want %q", tt.before, tt.after, got, tt.want)
		}
	}
}

// TestIndented has texts whose lines begin further right than they do in a file of their own.
func TestIndented(t *testing.T) {
	for _, tt := range []struct{ text, indent, want string }{
		{"\n  a {\n    b\n  }\n", "", "a {\n  b\n}"},
		{"\n  a\n    b\n      c", "", "a\n  b\n    c"}, // the first line counts, because it is one of its own
		{"  a {\n      b\n    }", "", "a {\n  b\n}"},   // and here it doesn't
		{"a {\n      b\n    c\n  }", "\t", "\ta {\n\t    b\n\t  c\n\t}"},
		{"\r\n\ta\r\n\r\n\t\tb \r\n", " ", " a\n\n \tb"},
		{"\n    a\n\n   \n  b\n   c", "", "a\n\n\nb\n c"},
		{"\n  a\n    `b\n  `", "  ", "  a\n    `b\n  `"},
	} {
		if got := indented(tt.text, tt.indent); got != tt.want {
			t.Errorf("%q: got %q, want %q", tt.text, got, tt.want)
		}
	}
}
