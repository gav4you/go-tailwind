package go4wind

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestCheckSmallPages checks pages that a phone shows as if its screen were a wide one.
func TestCheckSmallPages(t *testing.T) {
	const tag = `<meta name="viewport" content="width=device-width, initial-scale=1">`
	const pages = `
-- shop.html --
<!DOCTYPE html>
<html lang="en">
<head>
	<meta charset="utf-8">
	<title>{{.Title}} > Shop</title>
	<link rel="stylesheet" href="{{ asset "app.css" }}">
	{{- if .Dev }}<script>if (a < b) { reload("<meta>") }</script>{{ end }}
	{{/* a comment */}}
	<!-- another <br> -->
</head>
<body class="p-4 md:flex"></body>
</html>
-- signin.html --
<html><head><title>Sign in</title><link href="/app.css" rel="stylesheet"></head><body class="mx-auto max-w-sm"></body></html>
-- layout.gohtml --
{{define "layout"}}<html><head hidden><script src="/app.js"></script></head><body class="max-lg:p-2">{{template "main" .}}</body></html>{{end}}
-- app.templ --
package main

templ Layout(title string) {
	<!DOCTYPE html>
	<html>
		@head(title)
		<body>{ children... }</body>
	</html>
}

templ head(title string) {
	<head>
		if title != "" {
			<title>{ title }</title>
		}
		<link rel="stylesheet" href="/app.css"/>
	</head>
}

templ Home(names []string) {
	@Layout("Home") {
		<ul class={ "grid", templ.KV("sm:grid-cols-2", len(names) > 1) }>
			for _, name := range names {
				<li>{ name }</li>
			}
		</ul>
	}
}

templ About() {
	@Layout("About") {
		<p>All about it</p>
	}
}
-- fine.html --
<html><head>TAG<link rel="stylesheet" href="/app.css"></head><body class="md:flex"></body></html>
-- old.html --
<HTML><HEAD><META CONTENT='width=device-width' NAME=viewport><LINK REL=stylesheet HREF=/app.css></HEAD><BODY CLASS="md:flex"></BODY></HTML>
-- outside.html --
<html><meta name="viewport" content="width=1024"><head><link rel="stylesheet" href="/app.css"></head><body class="md:flex"></body></html>
-- parts.html --
<html><head><link rel="stylesheet" href="/app.css">{{template "head" .}}</head><body class="md:flex"></body></html>
-- block.html --
<html><head><link rel="stylesheet" href="/app.css">{{block "head" .}}{{end}}</head><body class="md:flex"></body></html>
-- value.html --
<html><head><link rel="stylesheet" href="/app.css">{{.Head}}</head><body class="md:flex"></body></html>
-- other.html --
<html><head><link rel="stylesheet" href="/app.css"><app-head></app-head></head><body class="md:flex"></body></html>
-- jinja.html --
<html><head><link rel="stylesheet" href="/app.css">{% include "head.html" %}</head><body class="md:flex"></body></html>
-- open.html --
<html><head><link rel="stylesheet" href="/app.css"><body class="md:flex"></body></html>
-- answer.html --
<head hx-head="merge"><title>For htmx</title><link rel="stylesheet" href="/app.css"></head><main class="md:flex"></main>
-- inside.html --
<div class="md:flex"><head><link rel="stylesheet" href="/map.css"></head></div>
-- bare.html --
<html><head><title>No stylesheet</title></head><body class="md:flex"></body></html>
-- email/welcome.html --
<html><head><link rel="stylesheet" href="/app.css"></head><body class="md:flex"></body></html>
-- reset_mail.html --
<html><head><link rel="stylesheet" href="/app.css"></head><body class="md:flex"></body></html>
-- docs/page.html --
<html><head><link rel="stylesheet" href="/app.css"></head><body class="md:flex"></body></html>
-- page.go --
package main

const page = ` + "`" + `<html><head><link rel="stylesheet" href="/app.css"></head><body class="md:flex"></body></html>` + "`" + `
-- fine.templ --
package main

templ Shell(isPart bool) {
	if isPart {
		<head><title>The page that is open has the line</title><link rel="stylesheet" href="/app.css"/></head>
		<main class="md:flex">{ children... }</main>
	} else {
		<html>
			<head>TAG<link rel="stylesheet" href="/app.css"/></head>
			<body class="md:flex">{ children... }</body>
		</html>
	}
}

templ Map() {
	<head><link rel="stylesheet" href="/map.css"/></head>
	<div class="md:flex"></div>
}

templ Places() {
	@Shell(false) {
		@Map()
	}
}

templ Meta(more templ.Component) {
	<html><head><link rel="stylesheet" href="/app.css"/>@more</head><body class="md:flex"></body></html>
}
`
	const small = ": a phone shows this page 980 pixels wide and very small, because its <head> lacks " + tag + "\n"
	const wanted = "app.templ:12:2" + small + "layout.gohtml:1:26" + small + "shop.html:3:1" + small + "signin.html:1:7" + small
	project := strings.ReplaceAll(pages, "TAG", tag)
	three := writeProject(t, project+`
-- in.css --
@tailwind base; @tailwind components; @tailwind utilities;
-- tailwind.config.js --
module.exports = { content: ["./**/*.{templ,html,gohtml,go}"] }
`)
	want(t, problems(t, Options{Dir: three.Dir, Input: filepath.Join(three.Dir, "in.css")}, CheckOptions{}), wanted)
	four := writeProject(t, project+`
-- in.css --
@import "tailwindcss";
`)
	o := Options{Dir: four.Dir, Input: filepath.Join(four.Dir, "in.css")}
	want(t, problems(t, o, CheckOptions{}), wanted)
	want(t, problems(t, o, CheckOptions{Ignore: []string{"viewport"}}), "")
	want(t, problems(t, o, CheckOptions{Files: []string{filepath.Join(four.Dir, "signin.html")}}), "")
}

// TestCheckPagesForComputers has pages without a class for screens of some widths.
func TestCheckPagesForComputers(t *testing.T) {
	for _, head := range []string{"", ` prefix(tw)`} {
		page := `<html><head><link rel="stylesheet" href="/app.css"></head><body class="flex dark:p-2 print:hidden hover:p-4 @md:p-2 [@media(orientation:landscape)]:p-2 [color:red]"></body></html>`
		if head != "" {
			page = strings.NewReplacer(`"flex`, `"tw:flex`, " dark:", " tw:dark:", " print:", " tw:print:", " hover:", " tw:hover:", " @", " tw:@", " [", " tw:[").Replace(page)
		}
		four := writeProject(t, "\n-- a.html --\n"+page+"\n-- in.css --\n@import \"tailwindcss\""+head+";\n")
		o := Options{Dir: four.Dir, Input: filepath.Join(four.Dir, "in.css")}
		want(t, problems(t, o, CheckOptions{}), "")
		// The same with a class for them
		four = writeProject(t, "\n-- a.html --\n"+strings.Replace(page, "print:", "max-md:", 1)+"\n-- in.css --\n@import \"tailwindcss\""+head+";\n")
		o = Options{Dir: four.Dir, Input: filepath.Join(four.Dir, "in.css")}
		want(t, problems(t, o, CheckOptions{}), "a.html:1:7: a phone shows this page 980 pixels wide and very small, because its <head> lacks <meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	}
}

func TestEditorSmallPages(t *testing.T) {
	const lacks = " smallOnPhones: a phone shows this page 980 pixels wide and very small, because its <head> lacks <meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n"
	c := editor(t, `
-- in.css --
@import "tailwindcss";
-- package.json --
{}
`, `{}`)
	for _, test := range []struct{ name, text, at, repaired string }{
		{"page.html", "<html>\r\n<head>\r\n\r\n\t<title>A</title>\r\n\t<link rel=\"stylesheet\" href=\"/a.css\">\r\n</head>\r\n<body class=\"md:flex\"></body>\r\n</html>\r\n", "2:1-6",
			"<html>\r\n<head>\r\n\tTAG\r\n\r\n\t<title>A</title>\r\n\t<link rel=\"stylesheet\" href=\"/a.css\">\r\n</head>\r\n<body class=\"md:flex\"></body>\r\n</html>\r\n"},
		{"line.html", `<html><head lang="en > de"><link rel="stylesheet" href="/a.css"></head><body class="md:flex"></body></html>`, "1:7-12",
			`<html><head lang="en > de">TAG<link rel="stylesheet" href="/a.css"></head><body class="md:flex"></body></html>`},
		{"page.templ", "package main\n\ntempl Page() {\n\t<html>\n\t\t<head>\n\t\t\t<title>A</title>\n\t\t\t<script src=\"/a.js\"></script>\n\t\t</head>\n\t\t<body class=\"md:flex\"></body>\n\t</html>\n}\n", "5:3-8",
			"package main\n\ntempl Page() {\n\t<html>\n\t\t<head>\n\t\t\tTAG/>\n\t\t\t<title>A</title>\n\t\t\t<script src=\"/a.js\"></script>\n\t\t</head>\n\t\t<body class=\"md:flex\"></body>\n\t</html>\n}\n"},
	} {
		c.open(test.name, strings.TrimPrefix(filepath.Ext(test.name), "."), test.text)
		c.shows(test.name, test.at+lacks)
		after := strings.NewReplacer("TAG/>", strings.TrimSuffix(viewportTag, ">")+"/>", "TAG", viewportTag).Replace(test.repaired)
		if got, want := c.repairs(test.name, test.text, test.at, "quickfix"), "quickfix: Add "+viewportTag+"\n"+after+"\n"; got != want {
			t.Errorf("got\n%q\nwant\n%q", got, want)
		}
		c.write(test.name, after)
		c.shows(test.name, "")
	}

	// A component can have the line, which only go4wind check knows
	c.open("other.templ", "templ", "package main\n\ntempl Page() {\n\t<html><head><script src=\"/a.js\"></script>@head()</head><body class=\"md:flex\"></body></html>\n}\n")
	c.shows("other.templ", "")
}
