package go4wind

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckMouse(t *testing.T) {
	const pages = `
-- list.templ --
package main

templ List(name string, attrs templ.Attributes) {
	<ul>
		<li class="group">{ name } <button class="opacity-0 group-hover:opacity-100">Delete</button></li>
		<li class="group">{ name } <button class="opacity-0 focus-visible:opacity-100 group-hover:opacity-100 disabled:opacity-50">Delete</button></li>
		<li class="group/row relative">
			{ name }
			<div class="absolute right-0 flex opacity-0 pointer-events-none group-hover/row:opacity-100 group-hover/row:pointer-events-auto">
				<a href="/edit">Edit</a>
				<button class="opacity-0 hover:opacity-100">Delete</button>
				<input type="hidden" name="id"/>
			</div>
		</li>
		<li class="group">Menu <div class="absolute invisible group-hover:visible"><a href="/a">A</a><a href="/b">B</a></div></li>
		<li class="group">Menu <div class="hidden group-hover:flex">@ui.Button(ui.Props{}) { A } @ui.IconButton("b") <select name="c"></select></div></li>
		<li class="group">{ name } <span class="opacity-0 group-hover:opacity-100" onclick="remove(this)">x</span></li>
		<li class="group">{ name } <span class="opacity-0 group-hover:opacity-100" role="button" tabindex="0">x</span></li>
		<li class="group">{ name } <button class="opacity-0 group-hover:opacity-100" { attrs... }>Delete</button></li>
		<li class="group">{ name } <span class="opacity-0 focus-within:opacity-100 group-hover:opacity-100"><svg onclick="remove(this)"></svg></span></li>
	</ul>
	<b class="peer">?</b><a class="opacity-0 md:peer-hover:opacity-60" href="/help">Help</a>
	<div class="group" data-state="open"><a class="invisible opacity-0 group-hover:visible group-hover:opacity-100 active:opacity-50" href="/">Top</a></div>
	<div class="hidden data-[open]:block"><button class="opacity-0! hover:opacity-100!">Close</button></div>
	<div class="group"><p class="opacity-0 focus:opacity-100 group-hover:opacity-100"><a href="/">Top</a></p></div>
}
-- Row.tsx --
export const Row = ({ row }) => <tr className="group">
	<td>{row.name}</td>
	<td><Button variant="ghost" onClick={() => { if (ok) remove(row) }} className="opacity-0 group-hover:opacity-100">Delete</Button></td>
	<td><Menu.Trigger style={{ color: "red" }} className="opacity-0 focus:opacity-100 group-hover:opacity-100" /></td>
	<td><input type="checkbox" className="opacity-0 group-hover:opacity-100" /></td>
</tr>
-- fine.html --
<div class="group">
	<span class="opacity-0 group-hover:opacity-100">A tip</span>
	<button class="opacity-0 group-hover:opacity-100 pointer-coarse:opacity-100">a</button>
	<button class="opacity-0 group-hover:opacity-100 [@media(hover:none)]:opacity-100">b</button>
	<button class="opacity-0 group-hover:opacity-100 group-focus:opacity-100">c</button>
	<button class="opacity-0 group-hover:opacity-100 data-open:opacity-100">d</button>
	<button class="opacity-0 group-hover:opacity-100 not-disabled:opacity-100">e</button>
	<button class="opacity-0 group-hover:opacity-100 md:focus:opacity-100">e</button>
	<button class="md:opacity-0 md:group-hover:opacity-100">f</button>
	<button class="opacity-60 group-hover:opacity-100">g</button>
	<button class="hidden md:block md:opacity-0 group-hover:opacity-100">h</button>
	<button class="hidden opacity-0 group-hover:opacity-100">i</button>
	<button class="opacity-0 focus:opacity-100 hover:underline">j</button>
	<button class="opacity-0 animate-pulse group-hover:opacity-100">k</button>
	<button class="absolute inset-0 opacity-0 group-hover:opacity-100">Another picture</button>
	<button class="opacity-0 group-hover:opacity-100 {{.Class}}">l</button>
	<button class="opacity-0 group-hover:opacity-100" :class="{ 'opacity-100': open }">m</button>
	<button {{if .Wide}}class="w-full"{{end}} class="opacity-0 group-hover:opacity-100">n</button>
	<div class="opacity-0 group-hover:opacity-100" onclick="event.stopPropagation()">o</div>
	<button id="more" class="hidden group-hover:block">p</button>
	<button data-more class="hidden group-hover:block">q</button>
	<button class="more hidden group-hover:block">r</button>
	<button class="invisible group-hover:visible">s</button>
	<a class="opacity-0 pointer-events-none group-hover:opacity-100" href="/">A tip</a>
	<a class="pointer-events-none group-hover:pointer-events-auto group-hover:inline-flex" href="/">t</a>
	<!-- <button class="opacity-0 group-hover:opacity-100">t</button> -->
</div>
<aside class="hidden lg:block"><button class="opacity-0 hover:opacity-100">u</button></aside>
<aside class="max-md:hidden"><button class="opacity-0 hover:opacity-100">v</button></aside>
<aside class="hidden md:flex {{.Class}}"><button class="opacity-0 hover:opacity-100">w</button></aside>
<script>document.querySelector("s").classList.remove("invisible")</script>
`
	const wanted = `
Row.tsx:3:91: "group-hover:opacity-100" needs a mouse, so nobody sees this <Button> on a phone or with the keyboard; add "pointer-coarse:opacity-100 focus-visible:opacity-100"
Row.tsx:4:84: "group-hover:opacity-100" needs a mouse, so nobody sees this <Menu.Trigger> on a phone; add "pointer-coarse:opacity-100"
Row.tsx:5:50: "group-hover:opacity-100" needs a mouse, so nobody sees this <input> on a phone or with the keyboard; add "pointer-coarse:opacity-100 focus-visible:opacity-100"
list.templ:5:55: "group-hover:opacity-100" needs a mouse, so nobody sees this <button> on a phone or with the keyboard; add "pointer-coarse:opacity-100 focus-visible:opacity-100"
list.templ:6:81: "group-hover:opacity-100" needs a mouse, so nobody sees this <button> on a phone; add "pointer-coarse:opacity-100"
list.templ:9:68: "group-hover/row:opacity-100" needs a mouse, so nobody sees the button and link in this <div> on a phone or with the keyboard; add "pointer-coarse:opacity-100 pointer-coarse:pointer-events-auto focus-within:opacity-100"
list.templ:15:57: "group-hover:visible" needs a mouse, so nobody sees the links in this <div> on a phone; add "pointer-coarse:visible", or open it with a click as well
list.templ:16:45: "group-hover:flex" needs a mouse, so nobody sees the buttons and field in this <div> on a phone; add "pointer-coarse:flex", or open it with a click as well
list.templ:17:53: "group-hover:opacity-100" needs a mouse, so nobody sees this <span> on a phone; add "pointer-coarse:opacity-100"
list.templ:18:53: "group-hover:opacity-100" needs a mouse, so nobody sees this <span> on a phone or with the keyboard; add "pointer-coarse:opacity-100 focus-visible:opacity-100"
list.templ:19:55: "group-hover:opacity-100" needs a mouse, so nobody sees this <button> on a phone or with the keyboard; add "pointer-coarse:opacity-100 focus-visible:opacity-100"
list.templ:20:78: "group-hover:opacity-100" needs a mouse, so nobody sees the button in this <span> on a phone; add "pointer-coarse:opacity-100"
list.templ:22:43: "md:peer-hover:opacity-60" needs a mouse, so nobody sees this <a> on a phone or with the keyboard; add "pointer-coarse:opacity-60 focus-visible:opacity-60"
list.templ:23:69: "group-hover:visible" needs a mouse, so nobody sees this <a> on a phone; add "pointer-coarse:visible pointer-coarse:opacity-100"
list.templ:24:66: "hover:opacity-100!" needs a mouse, so nobody sees this <button> on a phone or with the keyboard; add "pointer-coarse:opacity-100! focus-visible:opacity-100!"
list.templ:25:59: "group-hover:opacity-100" needs a mouse, so nobody sees the link in this <p> on a phone or with the keyboard; add "pointer-coarse:opacity-100 focus-within:opacity-100"
`
	four := writeProject(t, pages+`
-- in.css --
@import "tailwindcss";
`)
	o := Options{Dir: four.Dir, Input: filepath.Join(four.Dir, "in.css")}
	want(t, problems(t, o, CheckOptions{}), wanted)
	want(t, problems(t, o, CheckOptions{Ignore: []string{"*hover*:opacity-*"}}), `
list.templ:15:57: "group-hover:visible" needs a mouse, so nobody sees the links in this <div> on a phone; add "pointer-coarse:visible", or open it with a click as well
list.templ:16:45: "group-hover:flex" needs a mouse, so nobody sees the buttons and field in this <div> on a phone; add "pointer-coarse:flex", or open it with a click as well
list.templ:23:69: "group-hover:visible" needs a mouse, so nobody sees this <a> on a phone; add "pointer-coarse:visible pointer-coarse:opacity-100"
`)
}

// TestCheckMouseVersions has Tailwind 3, with which a tap does what the mouse does, unless
// its config asks for the same as in version 4. There that can be turned off as well.
func TestCheckMouseVersions(t *testing.T) {
	const (
		supported = `, future: { hoverOnlyWhenSupported: true } }`
		three     = `
-- a.html --
<p class="group"><button class="tw-opacity-0 group-hover:tw-opacity-100">Delete</button></p>
-- in.css --
@tailwind utilities;
-- tailwind.config.js --
module.exports = { content: ["./*.html"], prefix: "tw-"`
		four = `
-- a.html --
<p class="tw:group"><button class="tw:opacity-0 tw:group-hover:opacity-100">Delete</button></p>
-- in.css --
@import "tailwindcss" prefix(tw);
`
		in3 = `a.html:1:46: "group-hover:tw-opacity-100" needs a mouse, so nobody sees this <button> on a phone or with the keyboard; add "[@media(pointer:coarse)]:tw-opacity-100 focus-visible:tw-opacity-100"`
		in4 = `a.html:1:49: "tw:group-hover:opacity-100" needs a mouse, so nobody sees this <button> on a phone or with the keyboard; add "tw:pointer-coarse:opacity-100 tw:focus-visible:opacity-100"`
	)
	threeWith := func(css string) string {
		return strings.Replace(three, "utilities;\n", "utilities;\n"+css+"\n", 1) + supported
	}
	for project, want := range map[string]string{
		threeWith(".group button { opacity: 1 }"): "",
		threeWith(".group { color: red }"):        in3,
		threeWith("button { opacity: 1 }"):        in3,
		three + ` }`:                              "",
		three + supported:                         in3,
		four:                                      in4,
		four + "@custom-variant hover (&:hover);": "",
		four + "@custom-variant hover { @media (hover: hover) and (pointer: fine) { &:hover { @slot; } } }": in4,
	} {
		o := writeProject(t, project+"\n")
		if got := problems(t, Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "in.css")}, CheckOptions{}); strings.TrimSpace(got) != want {
			t.Errorf("%s: got %s", project, got)
		}
	}
}

// TestCheckMouseOwn has CSS of the project's own, which can bring the element out in another
// way.
func TestCheckMouseOwn(t *testing.T) {
	t.Parallel()
	const page = `<ul class="rows overflow-hidden" aria-hidden="false"><li class="row group" data-row="1"><button class="more opacity-0 group-hover:opacity-100" disabled>Delete</button></li></ul>`
	for name, tt := range map[string]struct {
		css, files string
		isSilent   bool
	}{
		"nothing":                  {},
		"another look":             {css: `.more { color: red } .row { display: flex } button { cursor: pointer }`},
		"other elements":           {css: `.less, .row > a, aside button { opacity: 1 }`},
		"itself":                   {css: `.more { opacity: 1 }`, isSilent: true},
		"without a mouse":          {css: `@media (hover: none) { .row .more { opacity: 1 } }`, isSilent: true},
		"with a mouse":             {css: `@media (hover: hover) { .row:hover .more { opacity: 1 } }`},
		"in a layer that loses":    {css: `@layer base { button { opacity: 1 } }`},
		"for all buttons":          {css: `button { opacity: 1 }`, isSilent: true},
		"for those that are off":   {css: `button:disabled { opacity: .5 } button[disabled] { opacity: .5 }`},
		"an animation":             {css: `@layer components { .more { animation: fade 1s forwards } }`, isSilent: true},
		"not for phones":           {css: `@media (width < 40rem) { .rows { display: none } }`, isSilent: true},
		"only for larger screens":  {css: `.rows { display: none } @media (width >= 40rem) { .rows { display: block } }`, isSilent: true},
		"opened by something else": {css: `.rows { display: none } .rows.open { display: block }`},
		"hidden is another word":   {css: `[hidden] { display: none } @media (width >= 40rem) { [hidden] { display: block } }`},
		"in another file":          {files: "-- b.css --\n@media (pointer: coarse) { .more { opacity: 1 } }\n", isSilent: true},
		"in Sass":                  {files: "-- b.scss --\n.rows { @media (max-width: $small) { display: none; } }\n", isSilent: true},
		"with @apply":              {files: "-- b.css --\n.more { @apply flex visible opacity-100; }\n", isSilent: true},
		"with an animation":        {files: "-- b.css --\n.more { @apply flex animate-pulse; }\n", isSilent: true},
		"with another @apply":      {files: "-- b.css --\n.more { @apply flex hidden invisible md:hover:opacity-0; }\n"},
	} {
		o := writeProject(t, "\n-- a.html --\n"+page+"\n-- in.css --\n@import \"tailwindcss\";\n"+tt.css+"\n"+tt.files)
		got := problems(t, Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "in.css")}, CheckOptions{})
		if isSilent := !strings.Contains(got, "needs a mouse"); isSilent != tt.isSilent {
			t.Errorf("%s: got %q", name, got)
		}
	}
}
