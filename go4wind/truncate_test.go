package go4wind

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestCheckTruncate checks texts that are to be cut off when they are long.
func TestCheckTruncate(t *testing.T) {
	const pages = `
-- row.templ --
package main

templ Row(name string, isOpen bool) {
	<div class="flex gap-2">
		<div class="flex-1">
			<p class="truncate">{ name }</p>
			<p class="overflow-hidden text-ellipsis whitespace-nowrap">{ name }</p>
			<p class="text-sm">{ name }</p>
		</div>
		<span class="shrink-0 truncate">{ name }</span>
		<div class="flex-none"><h2 class="truncate">{ name }</h2></div>
	</div>
	<ul class="md:flex">
		<li>
			if isOpen {
				<b class="block truncate">{ name }</b>
			} else {
				<i class="block md:truncate">{ name }</i>
			}
		</li>
	</ul>
	<div class="flex flex-col items-center">
		<p class="truncate">{ name }</p>
	</div>
	<div>
		<button class="truncate">{ name }</button>
		<fieldset><p class="truncate">{ name }</p></fieldset>
		<p><span class="w-40"><b class="inline-block truncate">{ name }</b></span></p>
		<div class="w-max"><p class="truncate">{ name }</p></div>
	</div>
	<div class="md:max-lg:flex flex-col">
		<fieldset class="hidden sm:block"><p class="truncate">{ name }</p></fieldset>
		<div class="md:self-end"><p class="truncate">{ name }</p></div>
	</div>
	<div class="flex"><div class="lg:hidden"><p class="truncate">{ name }</p></div></div>
}
-- line.html --
<p><span class="truncate">{{.Name}}</span></p>
<p><span class="truncate">{{.Name}}</span> {{if .New}}<b>new</b>{{end}}</p>
<p>{{if .Name}}<a class="truncate" href="/">{{.Name}}</a>{{end}}</p>
<p><a class="hidden max-w-40 truncate md:inline" href="/">{{.Name}}</a></p>
<p><a class="hidden truncate md:inline-block lg:block" href="/">{{.Name}}</a></p>
<p><i class="block">1</i>{{if .Name}}<b class="truncate">{{.Name}}</b>{{else}}none{{end}}</p>
<p>{{if .X}}<i>1</i>{{else}}<b class="truncate">{{.Name}}</b>{{end}}</p>
<p>By <b class="truncate">{{.Name}}</b></p>
<p><b class="truncate">{{.Name}}</b> and others</p>
<p><b class="truncate">{{.Name}}</b><i class="block">1</i></p>
-- Grid.tsx --
export const Grid = ({ users }) => <>
	<ul className="grid gap-2">
		{users.map((user) => <li key={user.id}><h3 className="truncate">{user.name}</h3> <p className="truncate">{user.mail}</p></li>)}
	</ul>
	<ul className="grid grid-cols-[1fr_2fr]"><li><p className="truncate">{users[0].name}</p></li></ul>
	<ul className="grid sm:grid-cols-2"><li className="justify-self-start"><p className="truncate">{users[0].name}</p></li></ul>
	<table>
		<tbody><tr><td><div className="truncate">{users[0].name}</div></td><td className="truncate lg:max-w-none">{users[0].name}</td></tr></tbody>
	</table>
</>
-- more.html --
<div class="relative"><p class="absolute truncate">{{.Name}}</p></div>
<div class="flex flex-col flex-wrap"><p class="truncate">{{.Name}}</p></div>
<div class="flex flex-col items-start"><p class="truncate lg:max-w-none">{{.Name}}</p></div>
<fieldset class="flex w-64"><b class="shrink-0 truncate">{{.Name}}</b></fieldset>
<p><b class="shrink-0 truncate">{{.Name}}</b> and others</p>
<p class="md:block"><b class="truncate">{{.Name}}</b> and others</p>
<div class="grid"><p class="w-max truncate">{{.Name}}</p></div>
<div><div class="w-max"><div class="grid"><p class="truncate">{{.Name}}</p></div></div></div>
<div class="flex"><div class="shrink-0"><div class="grid"><p class="truncate">{{.Name}}</p></div></div></div>
<div class="flex"><div class="flex-none"><table class="w-full table-fixed"><tr><td class="truncate">{{.Name}}</td></tr></table></div></div>
<table class="table-fixed"><tr><td><div class="flex"><p class="w-full truncate">{{.Name}}</p></div></td></tr></table>
<table class="block w-full"><tr><td><i><b class="truncate">{{.Name}}</b></i></td></tr></table>
<div class="table"><p class="truncate">{{.Name}}</p></div>
<div class="flex flex-col items-start md:items-stretch lg:items-end"><p class="truncate">{{.Name}}</p></div>
<p class="truncate"><span class="absolute"><b class="truncate">{{.Name}}</b></span></p>
-- two.html --
<div class="flex"><div class="flex-1"><p class="truncate">{{.Name}}</p>
	<p class="truncate md:w-40">{{.Name}}</p></div></div>
<div class="flex"><div class="flex-1"><p class="w-40 truncate md:w-auto">{{.Name}}</p>
	<p class="truncate md:w-40">{{.Name}}</p></div></div>
-- fine.templ --
package main

templ Fine(name, class string, attrs templ.Attributes) {
	<p class="contents truncate">{ name }</p>
	<p class="truncate">{ name }</p>
	<div class="flex">
		<div class="min-w-0 flex-1"><p class="truncate">{ name }</p></div>
		<div class="flex-1 overflow-hidden"><p class="truncate">{ name }</p></div>
		<div class="w-40 shrink-0"><p class="truncate">{ name }</p></div>
		<div class="flex-1"><p class="max-w-xs truncate">{ name }</p></div>
		<div class="flex-1"><p class="truncate">A text that is always the same</p></div>
		<div class="flex-1"><p class="absolute inset-x-0 truncate">{ name }</p></div>
		<div class="overflow-y-auto"><p class="truncate">{ name }</p></div>
		<p class="w-fit truncate">{ name }</p>
		<div class="flex-1"><p class="hidden truncate">{ name }</p></div>
		<div class="min-w-fit"><p class="truncate">{ name }</p></div>
		<div class="hover:min-w-0"><p class="truncate">{ name }</p></div>
		<div class={ "flex-1", class }><p class="truncate">{ name }</p></div>
		<div class="flex-1" { attrs... }><p class="truncate">{ name }</p></div>
		<div class="flex-1" style="min-width: 0"><p class="truncate">{ name }</p></div>
		<!-- <div class="flex-1"><p class="truncate">{ name }</p></div> -->
		<p class="truncate">{ name }</p>
		<div class="contents"><p class="truncate">{ name }</p></div>
		@card(name) {
			<p class="truncate">{ name }</p>
		}
	</div>
	<p class="truncate">By <b><span class="truncate">{ name }</span></b></p>
	<div class="grid grid-cols-1"><div><p class="truncate">{ name }</p></div></div>
	<div class="grid grid-cols-[1fr_2fr]"><div class="min-w-0"><p class="truncate">{ name }</p></div></div>
	<div class="grid grid-cols-[4rem_1fr]"><div><p class="truncate">{ name }</p></div></div>
	<div class="flex flex-col"><p class="truncate">{ name }</p></div>
	<div class="flex flex-col flex-wrap"><p class="w-full truncate">{ name }</p></div>
	<div class="flex flex-col items-center"><p class="max-w-full truncate">{ name }</p></div>
	<div class="grid auto-cols-max"><p class="truncate">{ name }</p></div>
	<div class="grid grid-cols-[1fr_2fr]"><div class="col-span-2"><p class="truncate">{ name }</p></div></div>
	<div class="inline-block"><div class="grid"><p class="truncate">{ name }</p></div></div>
	<div class="flex"><div class="grid w-fit shrink-0"><p class="truncate">{ name }</p></div></div>
	<div class="flex"><div class="grid max-w-fit shrink-0"><p class="truncate">{ name }</p></div></div>
	<div class="flex"><div class="grid grid-cols-[10rem_1fr] shrink-0"><div class="grid"><p class="truncate">{ name }</p></div></div></div>
	<div class="inline-flex"><p class="basis-64 truncate">{ name }</p></div>
	<table class="w-full table-fixed"><tr><td><p class="truncate">{ name }</p></td></tr></table>
	<table class="w-fit table-fixed"><tr><td><p class="truncate">{ name }</p></td></tr></table>
	<table><tr><td class="max-w-xs"><p class="truncate">{ name }</p></td></tr></table>
	<table class="block"><tbody class="block"><tr class="flex"><td class="min-w-0"><p class="truncate">{ name }</p></td></tr></tbody></table>
	<tr><td><p class="truncate">{ name }</p></td></tr>
	<my-row class="flex"><div><p class="truncate">{ name }</p></div></my-row>
}
`
	const wanted = `
Grid.tsx:2:2: "truncate" in line 3 cuts nothing off, because the columns of this <ul> are never narrower than the text in them; add "grid-cols-1"
Grid.tsx:5:43: "truncate" in line 5 cuts nothing off, because this <li> is never narrower than the text in it; add "min-w-0"
Grid.tsx:6:2: "truncate" in line 6 cuts nothing off on screens narrower than 640px, because the columns of this <ul> are never narrower than the text in them; add "grid-cols-1"
Grid.tsx:6:38: "truncate" in line 6 cuts nothing off, because this <li> gets as wide as the text in it; add "max-w-full"
Grid.tsx:8:18: "truncate" cuts nothing off, because the columns of a table are never narrower than the text in them; add "max-w-xs" or another width
Grid.tsx:8:70: "truncate" cuts nothing off on screens narrower than 1024px, because the columns of a table are never narrower than the text in them; add "max-w-xs" or another width
Grid.tsx:8:70: "truncate" cuts nothing off on screens from 1024px on, because the columns of a table are never narrower than the text in them; write "lg:max-w-xs" in place of "lg:max-w-none"
line.html:1:4: "truncate" cuts nothing off, because this <span> is a part of a line of text; add "block"
line.html:2:4: "truncate" cuts nothing off, because this <span> is a part of a line of text; add "flex" to the <p> around it
line.html:3:16: "truncate" cuts nothing off, because this <a> is a part of a line of text; add "block"
line.html:4:4: "truncate" cuts nothing off, because this <a> is a part of a line of text; write "md:block" in place of "md:inline"
line.html:5:4: "truncate" cuts nothing off on screens narrower than 1024px, because this <a> gets as wide as its text; add "max-w-full"
line.html:6:38: "truncate" cuts nothing off, because this <b> is a part of a line of text; add "block"
line.html:7:29: "truncate" cuts nothing off, because this <b> is a part of a line of text; add "block"
line.html:8:7: "truncate" cuts nothing off, because this <b> is a part of a line of text; add "flex" to the <p> around it
line.html:9:4: "truncate" cuts nothing off, because this <b> is a part of a line of text; add "flex" to the <p> around it
line.html:10:4: "truncate" cuts nothing off, because this <b> is a part of a line of text; add "block"
more.html:1:23: "truncate" cuts nothing off, because this <p> gets as wide as its text; add "max-w-full"
more.html:2:38: "truncate" cuts nothing off, because this <p> gets as wide as its text; add "max-w-full"
more.html:3:40: "truncate" cuts nothing off on screens narrower than 1024px, because this <p> gets as wide as its text; add "max-w-full"
more.html:3:40: "truncate" cuts nothing off on screens from 1024px on, because this <p> gets as wide as its text; write "lg:max-w-full" in place of "lg:max-w-none"
more.html:4:1: "truncate" in line 4 cuts nothing off, because this <fieldset> is never narrower than the text in it; add "min-w-0"
more.html:4:29: "truncate" cuts nothing off, because "shrink-0" keeps this <b> as wide as its text; leave it out
more.html:5:4: "truncate" cuts nothing off, because this <b> is a part of a line of text; add "block"
more.html:6:21: "truncate" cuts nothing off, because this <b> is a part of a line of text; add "block"
more.html:7:1: "truncate" in line 7 cuts nothing off, because the columns of this <div> are never narrower than the text in them; add "grid-cols-1"
more.html:7:19: "truncate" cuts nothing off, because this <p> gets as wide as its text; add "max-w-full"
more.html:8:6: "truncate" in line 8 cuts nothing off, because this <div> gets as wide as the text in it; add "max-w-full"
more.html:9:19: "truncate" in line 9 cuts nothing off, because "shrink-0" keeps this <div> as wide as the text in it; write "min-w-0" in its place
more.html:10:19: "truncate" in line 10 cuts nothing off, because "flex-none" keeps this <div> as wide as the text in it; write "min-w-0" in its place
more.html:11:54: "truncate" cuts nothing off, because the columns of a table are never narrower than the text in them; add "max-w-xs" or another width
more.html:12:40: "truncate" cuts nothing off, because this <b> is a part of a line of text; add "block"
more.html:12:40: "truncate" cuts nothing off, because the columns of a table are never narrower than the text in them; add "max-w-xs" or another width
more.html:13:20: "truncate" cuts nothing off, because the columns of a table are never narrower than the text in them; add "max-w-xs" or another width
more.html:14:70: "truncate" cuts nothing off on screens narrower than 768px and from 1024px on, because this <p> gets as wide as its text; add "max-w-full"
more.html:15:21: "truncate" in line 15 cuts nothing off, because this <span> gets as wide as the text in it; add "max-w-full"
more.html:15:44: "truncate" cuts nothing off, because this <b> is a part of a line of text; add "block"
row.templ:5:3: "truncate" in lines 6 and 7 cuts nothing off, because this <div> is never narrower than the text in it; add "min-w-0"
row.templ:10:3: "truncate" cuts nothing off, because "shrink-0" keeps this <span> as wide as its text; leave it out
row.templ:11:3: "truncate" in line 11 cuts nothing off, because "flex-none" keeps this <div> as wide as the text in it; write "min-w-0" in its place
row.templ:14:3: "truncate" in lines 16 and 18 cuts nothing off on screens from 768px on, because this <li> is never narrower than the text in it; add "min-w-0"
row.templ:23:3: "truncate" cuts nothing off, because this <p> gets as wide as its text; add "max-w-full"
row.templ:26:3: "truncate" cuts nothing off, because this <button> gets as wide as its text; add "max-w-full"
row.templ:27:3: "truncate" in line 27 cuts nothing off, because this <fieldset> is never narrower than the text in it; add "min-w-0"
row.templ:28:25: "truncate" cuts nothing off, because this <b> gets as wide as its text; add "max-w-full"
row.templ:29:3: "truncate" in line 29 cuts nothing off, because this <div> gets as wide as the text in it; add "max-w-full"
row.templ:32:3: "truncate" in line 32 cuts nothing off, because this <fieldset> is never narrower than the text in it; add "min-w-0"
row.templ:33:3: "truncate" in line 33 cuts nothing off on screens from 768px to 1023px, because this <div> gets as wide as the text in it; add "max-w-full"
row.templ:35:20: "truncate" in line 35 cuts nothing off, because this <div> is never narrower than the text in it; add "min-w-0"
two.html:1:19: "truncate" in line 1 cuts nothing off, because this <div> is never narrower than the text in it; add "min-w-0"
two.html:3:19: "truncate" in line 3 cuts nothing off on screens from 768px on, because this <div> is never narrower than the text in it; add "min-w-0"
`
	three := writeProject(t, pages+`
-- in.css --
@tailwind base; @tailwind components; @tailwind utilities;
-- tailwind.config.js --
module.exports = { content: ["./**/*.{templ,tsx,html}"] }
`)
	want(t, problems(t, Options{Dir: three.Dir, Input: filepath.Join(three.Dir, "in.css")}, CheckOptions{}), wanted)
	four := writeProject(t, pages+`
-- in.css --
@import "tailwindcss";
`)
	o := Options{Dir: four.Dir, Input: filepath.Join(four.Dir, "in.css")}
	want(t, problems(t, o, CheckOptions{}), wanted)
	want(t, problems(t, o, CheckOptions{Ignore: []string{"truncate", "*:truncate"}}), `
row.templ:5:3: "text-ellipsis" in line 7 cuts nothing off, because this <div> is never narrower than the text in it; add "min-w-0"
`)
}

// TestCheckTruncateNames has a prefix for Tailwind's classes, and a theme that lacks the
// classes that would help.
func TestCheckTruncateNames(t *testing.T) {
	three := writeProject(t, `
-- a.html --
<div class="tw-flex"><div class="tw-flex-1"><p class="tw-truncate">{{.Name}}</p></div></div>
<p><b class="tw-hidden md:tw-inline tw-truncate">{{.Name}}</b></p>
<table><tr><td class="tw-truncate">{{.Name}}</td></tr></table>
<div class="tw-grid"><p class="tw-truncate">{{.Name}}</p></div>
<div><button class="tw-truncate">{{.Name}}</button></div>
-- in.css --
@tailwind utilities;
-- tailwind.config.js --
module.exports = { content: ["./*.html"], prefix: "tw-", theme: { minWidth: {}, maxWidth: { page: "80rem" }, gridTemplateColumns: {} } }
`)
	want(t, problems(t, Options{Dir: three.Dir, Input: filepath.Join(three.Dir, "in.css")}, CheckOptions{}), `
a.html:1:22: "tw-truncate" in line 1 cuts nothing off, because this <div> is never narrower than the text in it; add "tw-min-w-[0]"
a.html:2:4: "tw-truncate" cuts nothing off, because this <b> is a part of a line of text; write "md:tw-block" in place of "md:tw-inline"
a.html:3:12: "tw-truncate" cuts nothing off, because the columns of a table are never narrower than the text in them; add "tw-max-w-[20rem]" or another width
a.html:5:6: "tw-truncate" cuts nothing off, because this <button> gets as wide as its text; add "tw-max-w-[100%]"
`)
	four := writeProject(t, `
-- a.html --
<div class="tw:flex"><div class="tw:shrink-0"><p class="tw:truncate">{{.Name}}</p></div></div>
<p><b class="tw:hidden tw:md:inline tw:truncate">{{.Name}}</b></p>
<table><tr><td class="tw:truncate">{{.Name}}</td></tr></table>
-- in.css --
@import "tailwindcss" prefix(tw);
@theme { --container-*: initial; --spacing: initial }
`)
	want(t, problems(t, Options{Dir: four.Dir, Input: filepath.Join(four.Dir, "in.css")}, CheckOptions{}), `
a.html:1:22: "tw:truncate" in line 1 cuts nothing off, because "tw:shrink-0" keeps this <div> as wide as the text in it; write "tw:min-w-[0]" in its place
a.html:2:4: "tw:truncate" cuts nothing off, because this <b> is a part of a line of text; write "tw:md:block" in place of "tw:md:inline"
a.html:3:12: "tw:truncate" cuts nothing off, because the columns of a table are never narrower than the text in them; add "tw:max-w-[20rem]" or another width
`)
}

// TestCheckTruncateMargin has margins for all that is in an element. In version 3 those from
// left to right win against mx-auto.
func TestCheckTruncateMargin(t *testing.T) {
	const pages = `
-- a.html --
<div class="flex flex-col"><i>1</i><p class="truncate mx-auto">{{.Name}}</p></div>
<div class="flex flex-col space-y-2"><i>1</i><p class="truncate mx-auto">{{.Name}}</p></div>
<div class="flex flex-col space-x-2"><i>1</i><p class="truncate mx-auto">{{.Name}}</p></div>
-- in.css --
`
	const because = `: "truncate" cuts nothing off, because this <p> gets as wide as its text; add "max-w-full"`
	three := writeProject(t, pages+"@tailwind base; @tailwind utilities;\n-- tailwind.config.js --\nmodule.exports = { content: ['./*.html'] }\n")
	want(t, problems(t, Options{Dir: three.Dir, Input: filepath.Join(three.Dir, "in.css")}, CheckOptions{}),
		"\na.html:1:36"+because+"\na.html:2:46"+because+"\n")
	four := writeProject(t, pages+"@import \"tailwindcss\";\n")
	want(t, problems(t, Options{Dir: four.Dir, Input: filepath.Join(four.Dir, "in.css")}, CheckOptions{}),
		"\na.html:1:36"+because+"\na.html:2:46"+because+"\na.html:3:46"+because+"\n")
}

// TestCheckTruncateShared has a page with a look of its own in a folder that the stylesheet
// names. The other project has no text that is not cut off.
func TestCheckTruncateShared(t *testing.T) {
	const page = `
-- app/a.html --
<div class="flex"><div class="cell"><p class="truncate">{{.Name}}</p></div></div>
-- app/in.css --
@import "tailwindcss"; @source "../shared";
-- shared/b.html --
`
	for style, want := range map[string]string{
		"":                                  `a.html:1:19: "truncate" in line 1 cuts nothing off, because this <div> is never narrower than the text in it; add "min-w-0"`,
		"<style>.cell { width: 0 }</style>": "",
	} {
		dir := filepath.Join(writeProject(t, page+style+"<p class=\"flex\"></p>\n").Dir, "app")
		if got := problems(t, Options{Dir: dir, Input: filepath.Join(dir, "in.css")}, CheckOptions{}); strings.TrimSpace(got) != want {
			t.Errorf("%s: got %s", style, got)
		}
	}
	o := writeProject(t, "\n-- a.html --\n<div class=\"flex\"><p class=\"truncate\">{{.Name}}</p></div>\n-- in.css --\n@import \"tailwindcss\";\n")
	want(t, problems(t, Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "in.css")}, CheckOptions{}), "\n")
}

// TestCheckTruncateOwn has CSS of the project's own, which can lay the elements out in
// another way.
func TestCheckTruncateOwn(t *testing.T) {
	t.Parallel()
	const page = `<div class="row flex" id="top"><section class="cell" data-cell="1"><p class="name truncate">{{.Name}}</p></section></div>`
	for name, tt := range map[string]struct {
		css, files string
		isSilent   bool
	}{
		"nothing":                {},
		"another look":           {css: `.cell { color: red; padding: 1px } .row { margin: 0 1rem; position: relative; left: 0 }`},
		"other elements":         {css: `.cell > i, nav section, .rows section, .row > .name, #bottom p { display: flex; min-width: 0 }`},
		"what is around it":      {css: `.row { display: block }`, isSilent: true},
		"itself":                 {css: `.cell { min-width: 0 }`, isSilent: true},
		"the text":               {css: `.name { max-width: 10rem }`, isSilent: true},
		"by the element":         {css: `section { overflow: hidden }`, isSilent: true},
		"for all":                {css: `* { min-width: 0 }`, isSilent: true},
		"by its place":           {css: `.row > section { min-width: 0 }`, isSilent: true},
		"by a place further out": {css: `.page .row section { min-width: 0 }`, isSilent: true},
		"by an id":               {css: `#top > :first-child { min-width: 0 }`, isSilent: true},
		"in a list":              {css: `:is(.rows, .row) :where(section, article) { min-width: 0 }`, isSilent: true},
		"nested":                 {css: `.row { color: red; & > section { min-width: 0 } }`, isSilent: true},
		"on some screens":        {css: `@media (width >= 40rem) { .cell { min-width: 0 } }`, isSilent: true},
		"in a layer":             {css: `@layer components { .cell { min-width: 0 } }`, isSilent: true},
		"with @apply":            {css: `.cell { @apply min-w-0; }`, isSilent: true},
		"as a utility":           {css: `@utility cell { min-width: 0; }`, isSilent: true},
		"before it":              {css: `section::before { min-width: 0 }`},
		"next to something":      {css: `h2 + .cell { min-width: 0 }`, isSilent: true},
		"in any place":           {css: `.home .list .cell { min-width: 0 }`, isSilent: true},
		"an animation":           {css: `@keyframes cell { from { min-width: 0 } }`},
		"on paper":               {css: `@media print { .cell { min-width: 0 } }`},
		"in another stylesheet":  {files: "-- b.scss --\n// it's\n.row { section { min-width: 0; } }", isSilent: true},
		"for others there":       {files: "-- b.scss --\n.rows { section { min-width: 0; } } nav > section { min-width: 0 }"},
		"nested in a list there": {files: "-- b.css --\nnav, .row { section { min-width: 0; } }", isSilent: true},
		"an animation there":     {files: "-- b.css --\n@keyframes a { section { min-width: 0 } }"},
		"a utility there":        {files: "-- b.css --\n@utility cell { min-width: 0; }", isSilent: true},
		"with @apply there":      {files: "-- b.css --\n.cell { @apply text-red-500 min-w-0; }", isSilent: true},
		"a color there":          {files: "-- b.css --\n.cell { @apply text-red-500; }"},
		"in a page":              {files: "-- b.html --\n<style>.cell { min-width: 0 }</style>", isSilent: true},
		"for that page":          {files: "-- b.html --\n<style>section { min-width: 0 }</style>"},
		"in this page":           {files: "-- a.html --\n<style>section { min-width: 0 }</style>\n" + page, isSilent: true},
		"by an attribute there":  {files: "-- b.css --\n.page [data-cell=\"1\"] { min-width: 0 } .page [data-row] { min-width: 0 }", isSilent: true},
		"a built stylesheet":     {files: "-- dist/b.css --\n.flex { display: flex } .truncate { overflow: hidden }"},
		"by a class around it":   {files: "-- b.html --\n<div class=\"[&_.cell]:min-w-0\">{{template \"a\"}}</div>", isSilent: true},
	} {
		o := writeProject(t, "\n-- a.html --\n"+page+"\n-- in.css --\n@import \"tailwindcss\";\n"+tt.css+"\n"+tt.files)
		res, err := Check(Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "in.css")}, CheckOptions{})
		if err != nil {
			t.Fatal(name, err)
		}
		isSilent := !slices.ContainsFunc(res.Problems, func(p Problem) bool {
			return strings.Contains(p.Message, "this <section> is never narrower")
		})
		if isSilent != tt.isSilent {
			t.Errorf("%s: silent %v, want %v", name, isSilent, tt.isSilent)
		}
	}
}
