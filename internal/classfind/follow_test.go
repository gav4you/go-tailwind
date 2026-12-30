package classfind

import (
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
	"time"
)

// followed returns the classes that the names in all files stand for, a line for each file with
// some. The files are in one string, each after a line "-- name --".
func followed(t *testing.T, files string) string {
	t.Helper()
	var project Project
	var names []string
	values := map[string][]Value{}
	for _, part := range strings.Split("\n"+strings.TrimPrefix(files, "\n"), "\n-- ")[1:] {
		name, text, ok := strings.Cut(part, " --\n")
		if !ok {
			t.Fatalf("no name in %q", part)
		}
		var found []Value
		FindAlso(name, text, Also{Values: &found})
		values[name] = found
		project.Add(name, text)
		names = append(names, name)
	}
	var out []string
	found := project.Follow(values)
	for _, name := range names {
		if lists := show(found[name]); lists != "" {
			out = append(out, path.Base(name)+" "+strings.ReplaceAll(lists, "code: ", ""))
		}
	}
	return strings.Join(out, "\n")
}

func TestFollow(t *testing.T) {
	for _, c := range []struct{ name, files, want string }{
		// Go
		{"map", `
-- a.templ --
var sizes = map[Size]string{
	Small: "text-sm", // the default
	Large: "text-lg p-2",
}

templ A(size Size) {
	<p class={ "flex", sizes[size] }></p>
}`, "a.templ text-sm | text-lg p-2"},
		{"struct as a key", `
-- a.templ --
var both = map[look]string{
	{Small, Red}: "font-bold",
	look{Size: Large}: "italic",
}

templ A(size Size, color Color) {
	<p class={ both[look{size, color}] }></p>
}`, "a.templ font-bold | italic"},
		{"method of a struct in a list", `
-- a.templ --
var all = []string{look{Small, Red}.text(), "italic"}

func (l look) text() string { return "font-bold" }

templ A(i int) {
	<p class={ all[i] }></p>
}`, "a.templ font-bold | italic"},
		{"code that merges", `
-- a.go --
var sizes = map[Size]string{Small: "text-sm"}

func (l Look) Attrs() string {
	return styles.Merge("flex", sizes[l.Size], l.More)
}`, "a.go text-sm"},
		{"array in another file", `
-- ui/a.templ --
templ A(p Props) {
	<p class={ styles.Merge("flex", colors[p.Color], p.Class) }></p>
}
-- ui/colors.go --
var colors = [...]string{Plain: "", Red: "bg-red-500"}
-- other/colors.go --
var colors = [...]string{"bg-blue-500"}`, "colors.go bg-red-500"},
		{"field of what is in a map", `
-- a.templ --
var looks = map[string]look{"a": {text: "text-sm", icon: "size-4"}, "b": {text: "text-lg"}}

templ A(kind string) {
	<p class={ looks[kind].text }><b class={ looks["a"].icon }></b></p>
}`, "a.templ text-sm | text-lg | size-4"},
		{"switch", `
-- a.templ --
func size(big bool) string {
	switch {
	case big:
		return "text-lg"
	}
	return "text-sm"
}

templ A() {
	<p class={ size(true) }></p>
}`, "a.templ text-lg | text-sm"},
		{"method", `
-- ui/a.templ --
templ A(p Props) {
	<p class={ p.Kind.Color() }></p>
}
-- model/kind.go --
func (k Kind) Color() string {
	if k == Bad {
		return "text-red-500"
	}
	return base + " text-black"
}

const base = "font-bold"`, "kind.go text-red-500 | text-black | font-bold"},
		{"function named for classes", `
-- a.templ --
templ A(p Props) {
	<p class={ buttonClasses(p.Size) }></p>
}

func buttonClasses(size string) string {
	if size == "big" {
		return "p-4"
	}
	return "p-2"
}`, "a.templ p-4 | p-2"},
		{"parameter", `
-- a.templ --
templ A(color string) {
	if color == "none" {
		<br/>
	}
	<p class={ "p-2", color }></p>
}

templ B() {
	@A("text-red-500")
	@A("none")
}`, "a.templ text-red-500"},
		{"variable", `
-- a.templ --
templ A(on bool) {
	{{ look := "p-2" }}
	if on {
		{{ look = "p-4" }}
	}
	<p class={ look }></p>
}`, "a.templ p-2 | p-4"},
		{"list", `
-- a.templ --
var base = []string{"p-2", "m-2"}

templ A() {
	<p class={ strings.Join(base, " ") }></p>
}`, "a.templ p-2 | m-2"},
		{"in code", `
-- a.go --
var sizes = map[string]string{"sm": "text-sm"}

func A(size string) g.Node {
	return Div(Class("flex " + sizes[size]))
}`, "a.go text-sm"},
		{"what Tailwind doesn't see", `
-- a.templ --
func color(name string) string { return "bg-" + name + "-500 p-2" }

templ A() {
	<p class={ color("red") }></p>
}`, "a.templ p-2"},

		// JavaScript
		{"object", `
-- a.tsx --
const sizes: Record<Size, string> = { sm: 'text-sm', lg: "text-lg p-2" }

export function A({ size }) {
  return <p className={cn('flex', sizes[size])} />
}`, "a.tsx text-sm | text-lg p-2"},
		{"function", `
-- a.tsx --
export const A = ({ status }) => {
  const color = (s: Status): string => {
    switch (s) {
      case 'ok':
        return 'text-green-500'
      default:
        return s === 'bad' ? 'text-red-500' : 'text-black'
    }
  }
  return <p className={color(status)}><b className={icon(status)} /></p>
}

function icon(s) {
  if (s) return "size-4"
  return base
}

const base = 'size-6'`, "a.tsx text-green-500 | text-red-500 | text-black | size-4 | size-6"},
		{"only an expression", `
-- a.tsx --
const color = s => s ? "text-red-500" : colors[0]
const colors = ["text-black"]
const A = () => <p className={color(1)} />`, "a.tsx text-red-500 | text-black"},
		{"two of a name", `
-- a.tsx --
const color = (s) => 'text-red-500'
const A = () => <p className={color(1)} />
const B = () => { const color = (s) => 'text-black'; return <p className={color(1)} /> }
-- b.tsx --
const A = () => { const size = "p-2"; return <p className={size} /> }
const B = () => { const size = "p-4"; return <p className={size} /> }
const C = () => <p className={size} />`, "a.tsx text-red-500 | text-black\nb.tsx p-2 | p-4"},
		{"Vue", `
-- a.vue --
<script setup lang="ts">
const size = computed(() => props.big ? 'text-lg' : 'text-sm')
const color = computed(() => {
  if (props.bad) return "text-red-500"
  return "text-black"
})
</script>
<template><p :class="[size, color, { 'p-2': open }]"></p></template>`, "a.vue text-lg | text-sm | text-red-500 | text-black"},
		{"Svelte", `
-- a.svelte --
<script>
  let size = $derived(big ? 'text-lg' : 'text-sm')
  $: color = bad ? "text-red-500" : "text-black"
</script>
<p class="p-2 {size} {color}"></p>`, "a.svelte text-lg | text-sm | text-red-500 | text-black"},
		{"React's memo", `
-- a.jsx --
function A() {
  const size = useMemo(() => (big ? 'text-lg' : 'text-sm'), [big])
  return <p className={size} />
}`, "a.jsx text-lg | text-sm"},
		{"names from other files", `
-- src/a.tsx --
import React, { sizes as all, color, type Size } from "./looks"
import { bold } from '@/lib/looks.js'
import { round, square } from "@acme/ui"
const A = () => <p className={cn(all.sm, color("red"))}><b className={bold} /><i className={on ? round : square} /></p>
-- src/looks.ts --
export const sizes: Record<Size, string> = { sm: "text-sm" }
export async function color(c) { return base }
const base = "text-red-500"
-- src/lib/looks/index.ts --
export const bold = "font-bold"
-- src/pdf/looks.ts --
export const bold = "font-black"
-- packages/ui/src/index.ts --
export { round, square } from "./shapes"
-- packages/ui/src/shapes.ts --
const round = "rounded-full"
const square = "rounded-none"
export { round, square }`, "looks.ts text-sm | text-red-500\nindex.ts font-bold\nshapes.ts rounded-full | rounded-none"},

		// Nothing of this goes to a class attribute
		{"conditions", `
-- a.tsx --
const A = ({ kind }) => {
  const open = "a-1", mode = "b-1", size = "c-1", key = "d-1", look = "e-1"
  return <p className={cn(open && "p-1", mode === "x" && "p-2", size ? "p-3" : "p-4", { "p-5": key }, !look && "p-6")} />
}`, ""},
		{"parts of names", `
-- a.tsx --
const A = () => {
  const color = "red", size = "4", n = "p"
  return <p className={"bg-" + color + "-500 " + n + "-2"}><b className={` + "`size-${size}`" + `} /></p>
}`, ""},
		{"arguments and keys", `
-- a.tsx --
const A = () => {
  const kind = "primary", i = "a-1"
  return <p className={cn(look(kind), looks[kind], looks[i].x, buttonClasses(kind))} />
}`, ""},
		{"other functions with a body", `
-- a.tsx --
const color = (list) => {
  list.forEach(function (x) { return "a-1" })
  return "text-red-500"
}
const A = () => <p className={color(1)} />`, ""},
		{"values of an enum as keys", `
-- a.tsx --
const sizes: Record<Size, string> = { [Size.Small]: "text-sm", ["big"]: "text-lg", [name(1)] : "p-1" }
const lists = [["m-1"], [on ? "m-2" : ""]]
const A = (p) => <p className={cn(sizes[p.size], lists[0])} />`, "a.tsx text-sm | text-lg | p-1 | m-1 | m-2"},
		{"names that other files don't have, or more than one", `
-- a.tsx --
import { sizes, color } from "./b"
import { icon } from "icons"
import icons from "./c"
const A = () => <p className={cn(sizes, color, icon, icons, look)} />
-- b.tsx --
const sizes = "text-sm"
/* export const color = "text-red-500" */
-- c.tsx --
export const icon = "size-4", icons = "size-5", look = "size-6"
-- d.tsx --
export const icon = "size-7"`, ""},
		{"settings", `
-- a.ts --
const colors = { red: "text-red-500" }
export default { darkMode: "class", colors }`, ""},
		{"loop", `
-- a.tsx --
const a = b, b = a
const f = () => g(), g = () => f()
const A = () => <p className={cn(a, f())} />`, ""},
	} {
		if got := followed(t, c.files); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, strings.ReplaceAll(got, "\n", "\n     "), strings.ReplaceAll(c.want, "\n", "\n     "))
		}
	}
}

func TestLeadingTo(t *testing.T) {
	files := map[string]string{
		"app/page.tsx":           `import { Button as B, type Props } from "@/ui/button"`,
		"app/ui/button.tsx":      `import React, { useState } from 'react'; import { sizes } from "./look"; export const Button = () => sizes`,
		"app/ui/look/index.ts":   `import { small } from "../sizes.js"; export const sizes = { small }`,
		"app/ui/sizes.ts":        `export const small = "text-sm", large = "text-lg"`,
		"app/admin/ui/button.ts": `import { sizes } from "./look"; export { Button, sizes }`,
		"app/admin/page.tsx":     `import { Button } from "./ui/button.ts"`,
		"app/other.vue":          `<script setup>import { small as s } from "#looks"</script>`,
		"app/loop.ts":            `import { a } from "./loop"; export const a = 1`,
		"app/old.html":           `<script type="module">import { small } from "./ui/sizes.js"</script>`,
		"views/button.templ":     "package views",
		"main.go":                "package main",
	}
	var project Project
	for _, name := range slices.Sorted(maps.Keys(files)) {
		project.Add(name, files[name])
	}
	for _, c := range []struct{ file, want string }{
		{"app/ui/sizes.ts", "app/other.vue app/page.tsx app/ui/button.tsx app/ui/look/index.ts"}, // no other file has a name small
		{"app/ui/button.tsx", "app/page.tsx"},
		{"app/admin/ui/button.ts", "app/admin/page.tsx app/page.tsx"}, // for all that is known of "@/"
		{"app/loop.ts", "app/loop.ts"},
		{"app/page.tsx", ""},
		{"app/old.html", ""},
		{"main.go", "main.go views/button.templ"},
	} {
		got := project.LeadingTo([]string{c.file})
		slices.Sort(got)
		if got := strings.Join(got, " "); got != c.want {
			t.Errorf("to %s: got %s, want %s", c.file, got, c.want)
		}
	}
}

// TestFollowLong has files with thousands of names that lead to the same. Each takes about half a
// second. When what a name leads to was looked up anew for each, they took 18 to 50.
func TestFollowLong(t *testing.T) {
	const uses = 10_000
	for _, c := range []struct{ name, file, src string }{
		{"function", "a.tsx", "const f = (a) => {\n" + strings.Repeat("  if (a == 1) return 'p-1'\n", 1_000) + "}\n" + strings.Repeat("const A = () => <p className={f(1)} />\n", uses)},
		{"function in Go", "a.templ", "package a\n\nfunc f(a int) string {\n" + strings.Repeat("\tif a == 1 { return \"p-1\" }\n", 1_000) + "}\n\ntempl A() {\n" + strings.Repeat("\t<p class={ f(1) }></p>\n", uses) + "}\n"},
		{"brackets", "a.tsx", "const color = 'p-1'\nconst A = () => <p className={" + strings.Repeat("(a || ", uses) + "color" + strings.Repeat(")", uses) + "} />\n"},
	} {
		var project Project
		var values []Value
		start := time.Now()
		project.Add(c.file, c.src)
		FindAlso(c.file, c.src, Also{Values: &values})
		found := show(project.Follow(map[string][]Value{c.file: values})[c.file])
		if !strings.HasPrefix(found, "code: p-1") {
			t.Errorf("%s: found %.40q", c.name, found)
		}
		if took := time.Since(start); took > 15*time.Second {
			t.Errorf("%s: it took %v", c.name, took)
		}
	}
}
