package go4wind

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckKeyboard(t *testing.T) {
	const pages = `
-- page.templ --
package main

templ Page(name, class, url string, busy bool, attrs templ.Attributes) {
	<button class="rounded bg-blue-600 text-white focus:outline-none">Save</button>
	<button class="outline-none focus-visible:outline-2 focus-visible:outline-blue-500" disabled?={ busy }>Save</button>
	<button class="outline-hidden focus:outline-hidden hover:underline hover:outline-2 active:opacity-50">Save</button>
	<button class="outline-0! md:hidden" { attrs... }>Menu</button>
	<a class="flex outline-none focus:outline-offset-2" href={ templ.URL(url) }>Home</a>
	<select class="border focus:outline-none" name="year"></select>
	<input class="focus:outline-none" type="checkbox"/>
	<details><summary class="outline-none">More</summary></details>
	<div class="outline-none" tabindex="0" @click="open = true">Open</div>
	<div tabindex="-1" class="focus:outline-none" x-data="{ close() { $refs.button.focus() } }"><button class="outline-none">Close</button></div>
	<button { attrs... } class="outline-none">Close</button>
}
-- Save.tsx --
export const Save = () => <button className="outline-none focus:outline-[3px]" onClick={() => save()}>Save</button>
export const Drop = () => <button className="focus-visible:outline-2 outline-none">Drop</button>
-- fine.html --
<button class="outline-none focus:ring-2">a</button>
<button class="outline-none dark:focus:bg-white">b</button>
<button class="outline-none focus:shadow-outline">c</button>
<button class="outline-none focus-visible:outline-2 focus-visible:outline-solid">d</button>
<button class="outline-none md:focus:outline-solid">e</button>
<button class="outline-2 focus:outline-none">f</button>
<button class="outline-dashed focus:outline-none">f</button>
<button class="outline-2 outline-none">f</button>
<button class="outline-offset-2">g</button>
<button class="outline-none opacity-0">h</button>
<button class="outline-none sr-only">i</button>
<button class="outline-none" tabindex="-1">j</button>
<button class="outline-none" role="menuitem">k</button>
<button class="outline-none" disabled>l</button>
<button class="outline-none" disabled name="m">m</button>
<button class="outline-none" @focus="open = true">n</button>
<button class="outline-none" :class="{ 'ring-2': on }">o</button>
<button class="outline-none {{.Class}}">p</button>
<button class="outline-none group"><span class="group-focus:underline">q</span></button>
<button class="outline-none peer">r</button><span class="peer-focus:underline">r</span>
<a class="outline-none">s</a>
<input class="outline-none"><input type="email" class="outline-none"><textarea class="outline-none"></textarea>
<div class="outline-none" tabindex="0">A long text to scroll</div>
<p class="focus-within:ring-2"><button class="outline-none">t</button></p>
<p class="has-[:focus-visible]:ring-2"><button class="outline-none">u</button></p>
<p class="[&_button:focus]:ring-2"><button class="outline-none">v</button></p>
<p class="group/x"><button class="outline-none">w</button><b class="group-focus-within/x:underline">w</b></p>
<!-- <button class="outline-none">x</button> -->
`
	four := writeProject(t, pages+`
-- in.css --
@import "tailwindcss";
`)
	o := Options{Dir: four.Dir, Input: filepath.Join(four.Dir, "in.css")}
	want(t, problems(t, o, CheckOptions{Ignore: []string{"focus:shadow-outline"}}), `
Save.tsx:1:59: "focus:outline-[3px]" draws nothing next to "outline-none", so nobody sees the keyboard focus on this <button>; leave "outline-none" out
Save.tsx:2:46: "focus-visible:outline-2" draws nothing next to "outline-none", so nobody sees the keyboard focus on this <button>; leave "outline-none" out
page.templ:4:48: "focus:outline-none" hides the keyboard focus on this <button>; leave it out, since a click shows no outline anyway
page.templ:5:30: "focus-visible:outline-2" draws nothing next to "outline-none", so nobody sees the keyboard focus on this <button>; leave "outline-none" out
page.templ:6:17: "outline-hidden" and "focus:outline-hidden" hide the keyboard focus on this <button>; leave them out, since a click shows no outline anyway
page.templ:7:17: "outline-0!" hides the keyboard focus on this <button>; leave it out, since a click shows no outline anyway
page.templ:8:17: "outline-none" hides the keyboard focus on this <a>; leave it out, since a click shows no outline anyway
page.templ:9:24: "focus:outline-none" hides the keyboard focus on this <select>; leave it out
page.templ:10:16: "focus:outline-none" hides the keyboard focus on this <input>; leave it out, since a click shows no outline anyway
page.templ:11:27: "outline-none" hides the keyboard focus on this <summary>; leave it out, since a click shows no outline anyway
page.templ:12:14: "outline-none" hides the keyboard focus on this <div>; leave it out, since a click shows no outline anyway
page.templ:13:109: "outline-none" hides the keyboard focus on this <button>; leave it out, since a click shows no outline anyway
`)
	want(t, problems(t, o, CheckOptions{Ignore: []string{"focus:shadow-outline", "*outline-none"}}), `
page.templ:6:17: "outline-hidden" and "focus:outline-hidden" hide the keyboard focus on this <button>; leave them out, since a click shows no outline anyway
page.templ:7:17: "outline-0!" hides the keyboard focus on this <button>; leave it out, since a click shows no outline anyway
`)
}

// TestCheckKeyboardVersions has Tailwind 3, where outline-none makes the outline transparent,
// so that a color brings it back, and prefixes.
func TestCheckKeyboardVersions(t *testing.T) {
	const (
		three = `
-- in.css --
@tailwind base;
@tailwind utilities;
-- tailwind.config.js --
module.exports = { content: ["./*.html"], prefix: "tw-", corePlugins: { preflight: true } }
-- a.html --
`
		four = `
-- in.css --
@import "tailwindcss" prefix(tw);
-- a.html --
`
		item = `<nav class="menu"><button class="item tw-outline-none">Save</button></nav>`
	)
	threeWith := func(css string) string { return strings.Replace(three, "utilities;\n", "utilities;\n"+css+"\n", 1) }
	for page, want := range map[string]string{
		three + `<button class="focus:tw-outline-none">Save</button>`: `a.html:1:16: "focus:tw-outline-none" hides the keyboard focus on this <button>; leave it out, since a click shows no outline anyway`,
		three + `<button class="tw-outline-none focus:tw-outline-2">Save</button>`: `a.html:1:32: "focus:tw-outline-2" draws nothing next to "tw-outline-none", ` +
			`so nobody sees the keyboard focus on this <button>; leave "tw-outline-none" out`,
		three + `<button class="tw-outline-none focus:tw-outline-2 focus:tw-outline-blue-500">Save</button>`: "",
		three + `<button class="tw-outline-none focus:tw-ring">Save</button>`:                                "",
		three + `<button class="tw-outline focus:tw-outline-none">Save</button>`:                             "",
		four + `<button class="tw:focus:outline-none">Save</button>`:                                         `a.html:1:16: "tw:focus:outline-none" hides the keyboard focus on this <button>; leave it out, since a click shows no outline anyway`,
		four + `<button class="tw:outline-none tw:focus:outline-blue-500">Save</button>`:                     `a.html:1:16: "tw:outline-none" hides the keyboard focus on this <button>; leave it out, since a click shows no outline anyway`,
		four + `<button class="tw:outline-none tw:focus:ring">Save</button>`:                                 "",
		four + `<button class="tw:outline-none tw:peer">Save</button><b class="tw:peer-focus:flex">x</b>`:    "",
		threeWith(`:where(.menu) .item:focus { outline: 2px solid red }`) + item:                             "",
		threeWith(`:where(.item:focus) { outline: 2px solid red }`) + item:                                   `a.html:1:39: "tw-outline-none" hides the keyboard focus on this <button>; leave it out, since a click shows no outline anyway`,
	} {
		o := writeProject(t, page+"\n")
		if got := problems(t, Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "in.css")}, CheckOptions{}); strings.TrimSpace(got) != want {
			t.Errorf("%s: got %s", page, got)
		}
	}
}

// TestCheckKeyboardOwn has CSS of the project's own, which can show the focus in another way.
func TestCheckKeyboardOwn(t *testing.T) {
	t.Parallel()
	const page = `<nav class="menu"><button class="item text-sm outline-none" type="button"><b class="key">S</b>ave</button><i class="lamp"></i></nav>`
	for name, tt := range map[string]struct {
		css, files string
		isSilent   bool
	}{
		"nothing":                  {},
		"another look":             {css: `.item { color: red } .item:hover { color: blue } button { box-shadow: 0 0 2px red }`},
		"other elements":           {css: `.menu a:focus, input:focus-visible { color: red }`},
		"another type":             {css: `[type="text"]:focus { color: red }`},
		"the same type":            {css: `[type="button"]:focus { color: red }`, isSilent: true},
		"itself":                   {css: `.item:focus { color: red }`, isSilent: true},
		"a utility":                {css: `@utility item { color: red; &:focus { color: blue } }`, isSilent: true},
		"a utility that hides it":  {css: `@utility item { color: red; outline-style: none }`, isSilent: true},
		"a utility for a mouse":    {css: `@utility item { color: red; &:hover { color: blue } }`},
		"what is around it":        {css: `.menu:focus-within { color: red }`, isSilent: true},
		"what has it":              {css: `.menu:has(:focus-visible) { color: red }`, isSilent: true},
		"what has something else":  {css: `.menu:has(:hover) { color: red }`},
		"only what is around it":   {css: `.menu:focus, body:focus .menu { color: red }`},
		"what is in it":            {css: `.item:focus .key { color: red }`, isSilent: true},
		"what is next to it":       {css: `button:focus-visible + .lamp { color: red }`, isSilent: true},
		"what isn't there":         {css: `.item:focus .light { color: red } .menu:focus .key { color: red }`},
		"an outline for all":       {css: `:focus-visible { outline: 2px solid red }`, isSilent: true},
		"one in a layer":           {css: `@layer base { :focus-visible { outline: 2px solid red } }`},
		"an important one":         {css: `@layer base { :focus-visible { outline: 2px solid red !important } }`, isSilent: true},
		"a shadow in a layer":      {css: `@layer base { :focus-visible { box-shadow: 0 0 0 2px red } }`, isSilent: true},
		"no outline, no shadow":    {css: `button:focus { outline: none; box-shadow: none; outline-offset: 2px; --ring: red }`},
		"an attribute of a script": {css: `[data-focus] { color: red }`},
		"in another file":          {files: "-- b.css --\nbutton:focus { color: red }\n", isSilent: true},
		"no selector":              {files: "-- b.html --\n<style> > { color: red } </style>\n"},
		"with @apply":              {files: "-- b.css --\n.item:focus { @apply ring-2; }\n", isSilent: true},
	} {
		o := writeProject(t, "\n-- a.html --\n"+page+"\n-- in.css --\n@import \"tailwindcss\";\n"+tt.css+"\n"+tt.files)
		got := problems(t, Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "in.css")}, CheckOptions{})
		if isSilent := !strings.Contains(got, "keyboard focus"); isSilent != tt.isSilent {
			t.Errorf("%s: got %q", name, got)
		}
	}
}
