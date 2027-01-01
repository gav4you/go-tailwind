package jslink

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/jsread"
)

// Files in lines, the first of which Node is asked to run, and what it says. Node 24 gave these
// answers.
func TestLink(t *testing.T) {
	const none = "The requested module './%s.mjs' does not provide an export named '%s'"
	for _, c := range []struct{ name, files, want string }{
		{"a name that a file has", `
main: import { a } from './b.mjs'
b: export const a = 1`, ""},
		{"a name that it lacks", `
main: import { a } from './b.mjs'
b: export const b = 1`, "main: " + fmt.Sprintf(none, "b", "a")},
		{"a name that it lacks, passed on", `
main: export { a } from './b.mjs'
b: export const b = 1`, "main: " + fmt.Sprintf(none, "b", "a")},
		{"all kinds of names", `
main: import d, { a, b, c, f, g, h as i, default as e } from './b.mjs'
b: export const { a, x: [b] } = { x: [1] }, c = 2; export function f() {} export class g {} const k = 1; export { k as h }; export default 1`, ""},
		{"no default", `
main: import d from './b.mjs'
b: export const a = 1`, "main: " + fmt.Sprintf(none, "b", "default")},
		{"a default by another name", `
main: import d from './b.mjs'
b: const a = 1; export { a as default }`, ""},
		{"a variable that is no export", `
main: import { k } from './b.mjs'
b: const k = 1; export { k as h }`, "main: " + fmt.Sprintf(none, "b", "k")},
		{"passed on by name", `
main: import { c } from './b.mjs'
b: export { a as c } from './c.mjs'
c: export const a = 1`, ""},
		{"passed on by name from one that lacks it", `
main: import './b.mjs'
b: export { a as c } from './c.mjs'
c: export const b = 1`, "b: " + fmt.Sprintf(none, "c", "a")},
		{"passed on with an import statement", `
main: import { c } from './b.mjs'
b: import { a } from './c.mjs'; export { a as c }
c: export const a = 1`, ""},
		{"everything passed on", `
main: import { a } from './b.mjs'
b: export * from './c.mjs'
c: export const a = 1`, ""},
		{"everything passed on but the default", `
main: import a from './b.mjs'
b: export * from './c.mjs'
c: export default 1`, "main: " + fmt.Sprintf(none, "b", "default")},
		{"everything under a name", `
main: import { c } from './b.mjs'
b: export * as c from './c.mjs'
c: export const a = 1`, ""},
		{"everything under a name, but not one of these", `
main: import { a } from './b.mjs'
b: export * as c from './c.mjs'
c: export const a = 1`, "main: " + fmt.Sprintf(none, "b", "a")},
		// Node says to this that the file contains conflicting star exports
		{"the same name from two", `
main: import { a } from './b.mjs'
b: export * from './c.mjs'; export * from './d.mjs'
c: export const a = 1
d: export const a = 1`, "main: " + fmt.Sprintf(none, "b", "a")},
		{"the same name from two, that nobody asks for", `
main: import * as b from './b.mjs'
b: export * from './c.mjs'; export * from './d.mjs'
c: export const a = 1
d: export const a = 1`, ""},
		{"the same name from two, and its own", `
main: import { a } from './b.mjs'
b: export * from './c.mjs'; export * from './d.mjs'; export const a = 2
c: export const a = 1
d: export const a = 1`, ""},
		{"the same variable from two", `
main: import { a } from './b.mjs'
b: export * from './c.mjs'; export * from './d.mjs'
c: export * from './e.mjs'
d: export { a } from './e.mjs'
e: export const a = 1`, ""},
		{"two that pass on everything of each other", `
main: import { a } from './b.mjs'
b: export * from './c.mjs'
c: export * from './b.mjs'; export const a = 1`, ""},
		{"two that pass on everything of each other, without the name", `
main: import { a } from './b.mjs'
b: export * from './c.mjs'
c: export * from './b.mjs'; export const b = 1`, "main: " + fmt.Sprintf(none, "b", "a")},
		{"the same name from two in a circle", `
main: import { a } from './b.mjs'
b: export * from './c.mjs'; export * from './d.mjs'
c: export * from './b.mjs'; export const a = 1
d: export * from './b.mjs'; export const a = 1`, "main: " + fmt.Sprintf(none, "b", "a")},
		// And to this that it detected a cycle
		{"two that pass on a name to each other", `
main: import './b.mjs'
b: export { a } from './c.mjs'
c: export { a } from './b.mjs'`, "b: " + fmt.Sprintf(none, "c", "a")},
		{"two that import each other", `
main: import { a } from './b.mjs'
b: import { b } from './c.mjs'; export const a = 1
c: import { a } from './b.mjs'; export const b = 1`, ""},
		{"a file that imports itself", `
main: import { a as b } from './main.mjs'; export const a = 1`, ""},
		{"a file that is not there", `
main: import './b.mjs'
b: import './c.mjs'
c: import './none.mjs'`, "c: Cannot find module './none.mjs'"},
		{"a file that is not there, after a circle", `
main: import './b.mjs'
b: import './c.mjs'; import './none.mjs'
c: import './b.mjs'`, "b: Cannot find module './none.mjs'"},
		{"a name in a file in CommonJS", `
main: import a, { b } from './b.cjs'; import * as c from './b.cjs'
b.cjs: b default`, ""},
		{"a name that a file in CommonJS lacks", `
main: import { a } from './b.mjs'
b: export * from './b.cjs'; export { c } from './b.cjs'
b.cjs: a default`, "b: " + fmt.Sprintf(strings.Replace(none, "mjs", "cjs", 1), "b", "c")},
	} {
		t.Run(c.name, func(t *testing.T) {
			files, first := newFiles(t, c.files)
			got := ""
			if stop := Link(files, first); stop != nil {
				got = stop.Why.(string)
			}
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			if again := Link(files, first); (again == nil) != (got == "") {
				t.Errorf("asked again it says %v", again)
			}
		})
	}
}

// A reason that is one only for some versions of Node gives way to one for all of them, and each
// file that imports the one with the reason has it too.
func TestUnsure(t *testing.T) {
	files, first := newFiles(t, `
main: import './b.mjs'; import './unsure.mjs'
b: import './c.mjs'
c: import './b.mjs'; import './d.mjs'
d: import './none.mjs'; import './unsure.mjs'
e: import './unsure.mjs'; import './f.mjs'
f: import './g.mjs'; export const a = 1
g: import { a } from './f.mjs'
h: import './i.mjs'
i: export const a = 1`)
	Link(files, first)
	for name, want := range map[string]string{
		"main": "d: Cannot find module './none.mjs'", "b": "d: Cannot find module './none.mjs'",
		"c": "d: Cannot find module './none.mjs'", "d": "d: Cannot find module './none.mjs'",
		"e": "e: maybe not './unsure.mjs'", "f": "", "g": "", "h": "", "i": "",
	} {
		got := ""
		if stop := Link(files, files.all[name]); stop != nil {
			got = stop.Why.(string)
			if want := strings.Contains(got, "maybe"); stop.Unsure != want {
				t.Errorf("%s: unsure is %v", name, stop.Unsure)
			}
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

// files are the files of a test. One that ends in .cjs has a list of its names.
type files struct{ all map[string]*File[string] }

func newFiles(t *testing.T, text string) (f files, first *File[string]) {
	f.all = map[string]*File[string]{}
	for line := range strings.Lines(strings.TrimSpace(text)) {
		name, code, _ := strings.Cut(strings.TrimSpace(line), ": ")
		file := &File[string]{Of: name, IsES: !strings.HasSuffix(name, ".cjs")}
		if file.IsES {
			parsed, err := jsread.Parse(name, code)
			if err != nil {
				t.Fatal(err)
			}
			file.Body = parsed.Body
		} else {
			file.Of = name + " " + code
		}
		if f.all[name] = file; first == nil {
			first = file
		}
	}
	return f, first
}

func (f files) Import(from string, at jsread.Stmt, name string) (*File[string], *Stop) {
	if From(at) != name {
		return nil, &Stop{Why: "this is not the statement for " + name}
	}
	if strings.Contains(name, "unsure") {
		return nil, &Stop{Why: fmt.Sprintf("%s: maybe not '%s'", from, name), Unsure: true}
	}
	if file := f.all[strings.TrimSuffix(strings.TrimPrefix(name, "./"), ".mjs")]; file != nil {
		return file, nil
	}
	return nil, &Stop{Why: fmt.Sprintf("%s: Cannot find module '%s'", from, name)}
}

func (f files) Name(from string, at jsread.Stmt, of, name string) *Stop {
	if of == "" || name == "*" || strings.Contains(of+" ", " "+name+" ") {
		return nil
	}
	return f.NoName(from, at, name)
}

func (files) NoName(from string, at jsread.Stmt, name string) *Stop {
	return &Stop{Why: fmt.Sprintf("%s: The requested module '%s' does not provide an export named '%s'", from, From(at), name)}
}
