package go4wind

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestCheckFields checks fields with classes for the forms plugin, which the project
// doesn't load.
func TestCheckFields(t *testing.T) {
	const pages = `
-- form.templ --
package main

templ Form(on bool, attrs templ.Attributes) {
	<input name="a" class="w-full border-gray-300 focus:ring-blue-500 focus:border-blue-500 dark:border-gray-600"/>
	<input class="dark:focus:ring-red-300 border border-gray-300 focus:ring-red-500" type="email" { attrs... }/>
	<select class="rounded border-gray-300"><option>1</option></select>
	<textarea class='focus:border-blue-500' placeholder="Write > here ..."></textarea>
	<input
		type="checkbox"
		if on {
			checked
		}
		class="h-4 w-4 rounded border-gray-300 text-blue-600 focus:ring-blue-500"
	/>
	<input type="radio" class="checked:text-[#123456]"/>
	<input type="checkbox" class="rounded border-gray-300"/>
	<input type="checkbox" class="text-blue-600 outline-2 outline-gray-300"/>
	<input type="checkbox" class="text-blue-600 focus:outline-none focus:ring-2 focus:ring-blue-500"/>
}

templ Fine(on bool, kind string, attrs templ.Attributes) {
	<input class="border-2 border-gray-300 focus:ring-2 focus:ring-blue-500"/>
	<input class="border-transparent focus:border-transparent"/>
	<input class="own border-gray-300"/>
	<input class="border-gray-300" :class="{ 'border': on }"/>
	<input class={ "border-gray-300", templ.KV("border", on) }/>
	<input { attrs... } class="border-gray-300"/>
	<input type={ kind } class="border-gray-300"/>
	<input type="hidden" class="border-gray-300"/>
	<input type="file" class="border-gray-300"/>
	<!-- <input class="border-gray-300"/> -->
	<input type="checkbox" class="appearance-none text-blue-600"/>
	<input type="checkbox" class="text-blue-600 accent-blue-600"/>
	<input type="checkbox" class="text-blue-600 outline-2"/>
	<input type="checkbox" class="text-blue-600 focus:outline-dashed outline-offset-2 hover:outline-blue-500"/>
	<input type="checkbox" class="text-blue-600 ring-2 ring-current"/>
	<input type="checkbox" class="text-blue-600 shadow shadow-current"/>
	<input type="checkbox" class="text-transparent"/>
	<p class="border-gray-300 text-blue-600"></p>
}
-- App.tsx --
export const Field = (props) => <>
	<input onChange={(e) => set(e.target.value)} className="border-gray-300" />
	<input {...props} className="border-gray-300" />
	<input className="border-gray-300" {...props} />
	<input onChange={(e) => setForm({ ...form, name: e.target.value })} className="border-gray-300" />
</>
-- docs/a.html --
<input class="border-gray-300">
`
	const want3 = `
App.tsx:2:58: "border-gray-300" has no effect, because nothing gives this <input> a border; add "border", or load the plugin @tailwindcss/forms
App.tsx:5:81: "border-gray-300" has no effect, because nothing gives this <input> a border; add "border", or load the plugin @tailwindcss/forms
form.templ:4:32: "border-gray-300" and "focus:ring-blue-500" have no effect, because nothing gives this <input> a border or a ring; add "border" and "focus:ring-2", or load the plugin @tailwindcss/forms
form.templ:5:63: "focus:ring-red-500" has no effect, because nothing gives this <input> a ring; add "focus:ring-2", or load the plugin @tailwindcss/forms
form.templ:6:25: "border-gray-300" has no effect, because nothing gives this <select> a border; add "border", or load the plugin @tailwindcss/forms
form.templ:7:19: "focus:border-blue-500" has no effect, because nothing gives this <textarea> a border; add "focus:border", or load the plugin @tailwindcss/forms
form.templ:13:42: "text-blue-600" has no effect, because a browser draws checkboxes itself; write "accent-blue-600", or load the plugin @tailwindcss/forms
form.templ:15:29: "checked:text-[#123456]" has no effect, because a browser draws radio buttons itself; write "checked:accent-[#123456]", or load the plugin @tailwindcss/forms
form.templ:16:40: "border-gray-300" has no effect, because a browser draws checkboxes itself; load the plugin @tailwindcss/forms
form.templ:17:32: "text-blue-600" has no effect, because a browser draws checkboxes itself; write "accent-blue-600", or load the plugin @tailwindcss/forms
form.templ:18:32: "text-blue-600" has no effect, because a browser draws checkboxes itself; write "accent-blue-600", or load the plugin @tailwindcss/forms
`
	three := writeProject(t, pages+`
-- in.css --
@tailwind base; @tailwind components; @tailwind utilities; .own { color: red }
-- tailwind.config.js --
module.exports = { content: ["./**/*.{templ,tsx,html}"] }
`)
	want(t, problems(t, Options{Dir: three.Dir, Input: filepath.Join(three.Dir, "in.css")}, CheckOptions{}), want3)

	four := writeProject(t, pages+`
-- in.css --
@import "tailwindcss"; .own { color: red }
`)
	o := Options{Dir: four.Dir, Input: filepath.Join(four.Dir, "in.css")}
	want(t, problems(t, o, CheckOptions{}), want3)
	want(t, problems(t, o, CheckOptions{Ignore: []string{"border-*", "text-*", "*:border-*", "*:text-*"}}), `
form.templ:4:48: "focus:ring-blue-500" has no effect, because nothing gives this <input> a ring; add "focus:ring-2", or load the plugin @tailwindcss/forms
form.templ:5:63: "focus:ring-red-500" has no effect, because nothing gives this <input> a ring; add "focus:ring-2", or load the plugin @tailwindcss/forms
`)
	res, err := Check(o, CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		if strings.HasPrefix(p.Class, "text-") && (len(p.Suggestions) != 1 || p.Suggestions[0] != "accent-blue-600") {
			t.Errorf("%s: suggestions %q", p.Class, p.Suggestions)
		}
	}
}

// TestHasSpread tells an object whose attributes an element gets from one that is copied.
func TestHasSpread(t *testing.T) {
	for tag, want := range map[string]bool{
		`<input {...props}>`:                       true,
		`<input value={a}{ ...props }>`:            true,
		"<input\n\t{\n\t\t...props\n\t}\n>":        true,
		`<input {...(on && { ...a })}>`:            true,
		`<input v-bind="{ ...$attrs, id }">`:       true,
		`<input value={{ ...a }} {...register()}>`: true,

		`<input>`:                                  false,
		`<input placeholder="Search ...">`:         false,
		`<input value={[...a, ...b]}>`:             false,
		`<input style={{ ...a }}>`:                 false,
		`<input value={f({ ...a }, { ...b })}>`:    false,
		`<input value={on ? { ...a } : { ...b }}>`: false,
		`<input value={{ a: { ...b } }}>`:          false,
		`<input value={[{ ...a }]}>`:               false,
		`<input value={a || { ...b }}>`:            false,
		`<input value={a && { ...b }}>`:            false,
		"<input onChange={(e) => {\n\tconst a = { ...b };\n\tset((c) => { return {\n\t\t...a } }) }}>": false,
	} {
		if got := hasSpread(tag); got != want {
			t.Errorf("hasSpread(%q) = %v", tag, got)
		}
	}
}

// TestCheckFieldsRing has a ring without a color, which is blue in version 3, and in the color
// of the text in version 4.
func TestCheckFieldsRing(t *testing.T) {
	const page = `
-- a.html --
<input type="checkbox" class="text-blue-600 ring-2 focus:ring-red-500">
-- in.css --
`
	three := writeProject(t, page+"@tailwind utilities;\n-- tailwind.config.js --\nmodule.exports = { content: ['./*.html'] }\n")
	want(t, problems(t, Options{Dir: three.Dir, Input: filepath.Join(three.Dir, "in.css")}, CheckOptions{}), `
a.html:1:31: "text-blue-600" has no effect, because a browser draws checkboxes itself; write "accent-blue-600", or load the plugin @tailwindcss/forms
`)
	four := writeProject(t, page+"@import \"tailwindcss\";\n")
	want(t, problems(t, Options{Dir: four.Dir, Input: filepath.Join(four.Dir, "in.css")}, CheckOptions{}), "\n")
}

// TestCheckFieldsPrefix has a prefix for Tailwind's classes.
func TestCheckFieldsPrefix(t *testing.T) {
	three := writeProject(t, `
-- a.html --
<input class="tw-border-gray-300 focus:tw-ring-blue-500"><input type="checkbox" class="!tw-text-blue-600">
-- in.css --
@tailwind utilities;
-- tailwind.config.js --
module.exports = { content: ["./*.html"], prefix: "tw-" }
`)
	want(t, problems(t, Options{Dir: three.Dir, Input: filepath.Join(three.Dir, "in.css")}, CheckOptions{}), `
a.html:1:15: "tw-border-gray-300" and "focus:tw-ring-blue-500" have no effect, because nothing gives this <input> a border or a ring; add "tw-border" and "focus:tw-ring-2", or load the plugin @tailwindcss/forms
a.html:1:88: "!tw-text-blue-600" has no effect, because a browser draws checkboxes itself; write "!tw-accent-blue-600", or load the plugin @tailwindcss/forms
`)
	four := writeProject(t, `
-- a.html --
<input class="tw:border-gray-300 tw:focus:ring-blue-500"><input type="checkbox" class="tw:text-blue-600!">
-- in.css --
@import "tailwindcss" prefix(tw);
`)
	want(t, problems(t, Options{Dir: four.Dir, Input: filepath.Join(four.Dir, "in.css")}, CheckOptions{}), `
a.html:1:15: "tw:border-gray-300" and "tw:focus:ring-blue-500" have no effect, because nothing gives this <input> a border or a ring; add "tw:border" and "tw:focus:ring-2", or load the plugin @tailwindcss/forms
a.html:1:88: "tw:text-blue-600!" has no effect, because a browser draws checkboxes itself; write "tw:accent-blue-600!", or load the plugin @tailwindcss/forms
`)
}

// TestCheckFieldsLook has CSS that gives the fields a look: the plugin's, or the
// project's own.
func TestCheckFieldsLook(t *testing.T) {
	const line, box = `"border-gray-300" has no effect, because nothing gives this <input> a border`, `"text-blue-600" has no effect, because a browser draws checkboxes itself`
	const page = `<input class="border-gray-300"><input type="checkbox" class="text-blue-600">`
	for name, tt := range map[string]struct{ css, files, want string }{
		"nothing":              {"", "", line + box},
		"the plugin":           {`@plugin "@tailwindcss/forms";`, "", ""},
		"the plugin's classes": {`@plugin "@tailwindcss/forms" { strategy: "class"; }`, "", line + box},
		"in a layer":           {`@layer base { input, select { border: 1px solid } }`, "", box},
		"with @apply":          {`@layer base { input { @apply border border-gray-300 focus:border-blue-500; } }`, "", box},
		"only a color":         {`@layer base { * { @apply border-gray-300; } input { @apply text-black; } }`, "", line + box},
		"no border":            {`@layer base { input { border: none; border-width: 0; border-width: 0 0; border: 0 solid red; box-shadow: none; appearance: auto } }`, "", line + box},
		"a border below":       {`input:not(.plain):focus { border-width: 0 0 1px }`, "", box},
		"a shadow":             {`.form > input { box-shadow: 0 0 0 1px red }`, "", box},
		"by type":              {`input[type="checkbox"], [type='radio'] { accent-color: red }`, "", line},
		"for other types":      {`input[type="range"] { accent-color: red; border: 1px solid } input::placeholder { border: 1px solid } input.own { border: 1px solid }`, "", line + box},
		"a list":               {`:where(input, select) { appearance: none; border: 1px solid }`, "", ""},
		"for all":              {`* { border-bottom: 1px solid }`, "", box},
		"for all in a place":   {`.icons > * { border: 1px solid; appearance: none }`, "", line + box},
		"nested":               {`.form { color: red; & input { color: red; border: 1px solid } }`, "", box},
		"another stylesheet":   {"", "-- b.scss --\n// it's\n.form { input { border: 1px solid; } }", box},
		"one with the plugin":  {"", "-- b.css --\n@import \"tailwindcss\"; @plugin \"@tailwindcss/forms\";", ""},
		"in a page":            {"", "-- b.html --\n<style media=\"screen\">\ninput { /* } */ appearance: none }\n</style>", line},
		"from a server":        {"", "-- b.html --\n<link rel=\"stylesheet\" href=\"https://unpkg.com/@tailwindcss/forms@0.5.11/dist/forms.min.css\">", ""},
		"of a framework":       {"", "-- b.html --\n<link rel=\"stylesheet\" href=\"https://cdn.jsdelivr.net/npm/flowbite@3.1.2/dist/flowbite.min.css\">", ""},
	} {
		o := writeProject(t, "\n-- a.html --\n"+page+"\n-- in.css --\n@import \"tailwindcss\";\n"+tt.css+"\n"+tt.files)
		res, err := Check(Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "in.css")}, CheckOptions{})
		if err != nil {
			t.Fatal(name, err)
		}
		got := ""
		for _, p := range res.Problems {
			message, _, _ := strings.Cut(p.Message, ";")
			got += message
		}
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}
}

// TestCheckFieldsStrategy has the plugin with its option that only gives it classes.
func TestCheckFieldsStrategy(t *testing.T) {
	three := writeProject(t, `
-- a.html --
<select class="border-gray-300"></select><select class="form-select border-gray-300"></select>
<input class="focus:ring-blue-500"><input type="checkbox" class="text-blue-600"><input type="radio" class="border-gray-300">
-- in.css --
@tailwind base; @tailwind utilities;
-- tailwind.config.js --
module.exports = { content: ["./*.html"], plugins: [require("@tailwindcss/forms")({ strategy: "class" })] }
`)
	want(t, problems(t, Options{Dir: three.Dir, Input: filepath.Join(three.Dir, "in.css")}, CheckOptions{}), `
a.html:1:16: "border-gray-300" has no effect, because nothing gives this <select> a border; add "border", or give it the class "form-select" of the plugin @tailwindcss/forms
a.html:2:15: "focus:ring-blue-500" has no effect, because nothing gives this <input> a ring; add "focus:ring-2", or give it the class "form-input" of the plugin @tailwindcss/forms
a.html:2:66: "text-blue-600" has no effect, because a browser draws checkboxes itself; write "accent-blue-600", or give it the class "form-checkbox" of the plugin @tailwindcss/forms
a.html:2:108: "border-gray-300" has no effect, because a browser draws radio buttons itself; give it the class "form-radio" of the plugin @tailwindcss/forms
`)
	four := writeProject(t, `
-- a.html --
<textarea class="tw:border-gray-300"></textarea>
-- in.css --
@import "tailwindcss" prefix(tw); @plugin "@tailwindcss/forms" { strategy: "class"; }
`)
	want(t, problems(t, Options{Dir: four.Dir, Input: filepath.Join(four.Dir, "in.css")}, CheckOptions{}), `
a.html:1:18: "tw:border-gray-300" has no effect, because nothing gives this <textarea> a border; add "tw:border", or give it the class "tw:form-textarea" of the plugin @tailwindcss/forms
`)
}
