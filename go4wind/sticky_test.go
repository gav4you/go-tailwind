package go4wind

import (
	"path/filepath"
	"testing"
)

// TestCheckSticky checks elements that are to stay on the screen when somebody scrolls.
func TestCheckSticky(t *testing.T) {
	const pages = `
-- boxes.html --
<div><div class="overflow-hidden rounded-lg"><h2 class="sticky top-0">Name</h2></div></div>
<div><div class="overflow-x-auto"><table><thead class="sticky top-0"><tr><th>Name</th></tr></thead></table></div></div>
<div><table class="overflow-hidden"><tr><th class="sticky top-0">Name</th></tr></table></div>
<div class="flex h-screen items-start"><nav class="overflow-y-auto"><a class="sticky top-4" href="/">Home</a></nav></div>
<div><div class="flex min-h-screen"><main class="flex-1 overflow-hidden"><p class="sticky bottom-0">Save</p></main></div></div>
<div><div class="grid min-h-screen grid-rows-[auto_1fr]"><main class="md:overflow-x-hidden"><p class="sticky top-0">Name</p></main></div></div>
<div><div class="overflow-x-hidden"><div class="overflow-hidden"><p class="sticky top-0">Name</p></div></div></div>
<div><div class="overflow-auto lg:h-64"><p class="sticky top-0">Name</p></div></div>
<div class="relative"><div class="absolute top-full overflow-hidden"><p class="sticky top-0">Name</p></div></div>
<div><div class="overflow-hidden"><p class="sticky top-0 hidden md:block">Name</p></div></div>
<div class="flex h-screen flex-col"><div class="shrink-0 overflow-auto"><p class="sticky top-0">Name</p></div></div>
<div><div class="flex flex-col"><div class="flex-1 overflow-hidden"><p class="md:sticky top-0">Name</p></div></div></div>
<div class="fixed inset-0 overflow-y-auto"><div class="overflow-hidden"><p class="sticky top-0">Name</p><p>Text</p></div></div>
<table><tr><td class="overflow-hidden"><p class="sticky top-0">Name</p></td></tr></table>
<div><div class="overflow-hidden"><p class="sticky top-0">Name</p><ul class="overflow-y-auto"><li>1</li></ul></div></div>
<div><div class="overflow-hidden"><p class="sticky top-0 md:static">Name</p></div></div>
-- lines.html --
<div>
	<div class="overflow-hidden">
		<p class="sticky top-0">Name</p>
		<div class="overflow-visible">
			<p class="sticky top-8">Mail</p>
			<p class="md:sticky top-8">Mail</p>
		</div>
	</div>
</div>
-- side.html --
<nav class="sticky z-10">Home</nav>
<footer class="md:sticky">Mail</footer>
-- card.templ --
package main

templ Card(title string) {
	<section class="overflow-hidden rounded-lg">
		@head(title)
		{ children... }
	</section>
}

templ head(title string) {
	<h2 class="sticky top-0">{ title }</h2>
}
-- page.templ --
package main

templ Page(names []string) {
	<html>
		<body class="flex min-h-screen flex-col">
			<main class="flex-1">
				@Card("Names") {
					for _, name := range names {
						<p>{ name }</p>
					}
				}
			</main>
		</body>
	</html>
}
-- fine.html --
<div class="overflow-hidden"><p class="sticky top-0">What is around this can have a height</p></div>
<div><div class="h-64 overflow-auto"><p class="sticky top-0">Name</p></div></div>
<div><div class="max-h-screen overflow-hidden"><p class="sticky top-0">Name</p></div></div>
<div><div class="h-full overflow-auto"><p class="sticky top-0">Name</p></div></div>
<div class="flex h-screen flex-col"><div class="flex-1 overflow-auto"><p class="sticky top-0">Name</p></div></div>
<div class="flex h-screen"><div class="overflow-auto"><p class="sticky top-0">Name</p></div></div>
<div><div class="flex flex-col"><div class="basis-64 overflow-auto"><p class="sticky top-0">Name</p></div></div></div>
<div class="grid h-screen grid-rows-[auto_1fr]"><div class="overflow-auto"><p class="sticky top-0">Name</p></div></div>
<div><div class="grid grid-rows-[4rem_20rem]"><div class="overflow-auto"><p class="sticky top-0">Name</p></div></div></div>
<div><div class="overflow-clip"><p class="sticky top-0">Name</p></div></div>
<div><div class="overflow-x-clip"><p class="sticky top-0">Name</p></div></div>
<div><div class="aspect-video overflow-auto"><p class="sticky top-0">Name</p></div></div>
<div><div class="fixed top-0 overflow-auto"><p class="sticky top-0">Name</p></div></div>
<div><div class="absolute inset-y-0 overflow-auto"><p class="sticky top-0">Name</p></div></div>
<div><div class="contents overflow-hidden"><p class="sticky top-0">Name</p></div></div>
<div><div class="overflow-hidden"><div class="absolute"><p class="sticky top-0">Name</p></div></div></div>
<div><div class="overflow-x-auto overflow-y-hidden"><p class="sticky top-0">Name</p></div></div>
<div><div class="truncate"><b class="sticky top-0">Name</b></div></div>
<div><table class="overflow-auto"><tr><th class="sticky top-0">Name</th></tr></table></div>
<div><div class="overflow-auto"><p class="sticky left-0">Name</p></div></div>
<div><div class="overflow-auto"><p class="sticky top-0 left-0">Name</p></div></div>
<div><div class="overflow-hidden" style="height: 10rem"><p class="sticky top-0">Name</p></div></div>
<div><div class="overflow-hidden {{.Class}}"><p class="sticky top-0">Name</p></div></div>
<div><dialog class="overflow-hidden"><p class="sticky top-0">Name</p></dialog></div>
<div><div class="overflow-hidden"><p class="sticky top-0">Find</p><ul class="max-h-60 overflow-y-auto"><li>1</li></ul></div></div>
<p class="sticky {{.Side}}">Name</p>
<p class="sticky" style="top: 1rem">Name</p>
-- shell.templ --
package main

templ Shell(isWide bool) {
	<html>
		<body>
			if isWide {
				<main class="overflow-hidden">{ children... }</main>
			} else {
				<main>{ children... }</main>
			}
		</body>
	</html>
}

templ Settings() {
	@Shell(false) {
		<h2 class="sticky top-0">Settings</h2>
	}
}
`
	const wanted = `
boxes.html:1:6: "sticky" in line 1 never sticks, because "overflow-hidden" keeps it to this <div>, which never scrolls; write "overflow-clip" in its place
boxes.html:2:6: "sticky" in line 2 never sticks, because "overflow-x-auto" keeps it to this <div>, which has no height and never scrolls up or down; add "max-h-screen" or another height
boxes.html:3:6: "sticky" in line 3 never sticks, because "overflow-hidden" keeps it to this <table>, which never scrolls; write "overflow-clip" in its place
boxes.html:4:40: "sticky" in line 4 never sticks, because "overflow-y-auto" keeps it to this <nav>, which has no height and never scrolls up or down; add "max-h-screen" or another height
boxes.html:5:37: "sticky" in line 5 never sticks, because "overflow-hidden" keeps it to this <main>, which never scrolls; write "overflow-clip min-w-0" in its place
boxes.html:6:58: "sticky" in line 6 never sticks on screens from 768px on, because "md:overflow-x-hidden" keeps it to this <main>, which never scrolls; write "md:overflow-x-clip md:min-w-0" in its place
boxes.html:7:6: "sticky" in line 7 never sticks, because "overflow-x-hidden" keeps it to this <div>, which never scrolls; write "overflow-x-clip" in its place
boxes.html:7:37: "sticky" in line 7 never sticks, because "overflow-hidden" keeps it to this <div>, which never scrolls; write "overflow-clip" in its place
boxes.html:8:6: "sticky" in line 8 never sticks on screens narrower than 1024px, because "overflow-auto" keeps it to this <div>, which has no height and never scrolls up or down; add "max-h-screen" or another height
boxes.html:9:23: "sticky" in line 9 never sticks, because "overflow-hidden" keeps it to this <div>, which never scrolls; write "overflow-clip" in its place
boxes.html:10:6: "sticky" in line 10 never sticks, because "overflow-hidden" keeps it to this <div>, which never scrolls; write "overflow-clip" in its place
boxes.html:11:37: "sticky" in line 11 never sticks, because "overflow-auto" keeps it to this <div>, which has no height and never scrolls up or down; add "max-h-screen" or another height
boxes.html:12:33: "md:sticky" in line 12 never sticks, because "overflow-hidden" keeps it to this <div>, which never scrolls; write "overflow-clip" in its place
boxes.html:13:44: "sticky" in line 13 never sticks, because "overflow-hidden" keeps it to this <div>, which never scrolls; write "overflow-clip" in its place
boxes.html:14:12: "sticky" in line 14 never sticks, because "overflow-hidden" keeps it to this <td>, which never scrolls; write "overflow-clip" in its place
boxes.html:15:6: "sticky" in line 15 never sticks, because "overflow-hidden" keeps it to this <div>, which never scrolls; write "overflow-clip" in its place
boxes.html:16:6: "sticky" in line 16 never sticks, because "overflow-hidden" keeps it to this <div>, which never scrolls; write "overflow-clip" in its place
card.templ:4:2: "sticky" in line 11 never sticks, because "overflow-hidden" keeps it to this <section>, which never scrolls; write "overflow-clip" in its place
lines.html:2:2: "sticky" in lines 3 and 5 never sticks, because "overflow-hidden" keeps it to this <div>, which never scrolls; write "overflow-clip" in its place
lines.html:2:2: "md:sticky" in line 6 never sticks, because "overflow-hidden" keeps it to this <div>, which never scrolls; write "overflow-clip" in its place
side.html:1:1: "sticky" never sticks, because it has no side to stick to; add "top-0" or another one
side.html:2:1: "md:sticky" never sticks, because it has no side to stick to; add "bottom-0" or another one
`
	three := writeProject(t, pages+`
-- in.css --
@tailwind base; @tailwind components; @tailwind utilities;
-- tailwind.config.js --
module.exports = { content: ["./**/*.{templ,html}"] }
`)
	want(t, problems(t, Options{Dir: three.Dir, Input: filepath.Join(three.Dir, "in.css")}, CheckOptions{}), wanted)
	four := writeProject(t, pages+`
-- in.css --
@import "tailwindcss";
`)
	want(t, problems(t, Options{Dir: four.Dir, Input: filepath.Join(four.Dir, "in.css")}, CheckOptions{}), wanted)
}
