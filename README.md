# go-tailwind

Tailwind CSS in pure standard Go (no cgo, no JS engine, no wasm).

Goal: take a Tailwind config and the class names used in templates, and write the same stylesheet real Tailwind writes.

- First target: Tailwind 3.4.17 (the version Postiz v2.26.4 ships), using Postiz's own `apps/frontend/tailwind.config.cjs` from github.com/gitroomhq/postiz-app at tag v2.26.4.
- Success: Go's output matches real Tailwind's output byte for byte for the same config and content. Any difference is listed with its cause.

Status: byte-identical to Tailwind 3.4.17 on all five reference sheets, and to the stylesheet Postiz v2.26.4 ships (Tailwind, then the lightningcss minify of Next's Turbopack build, ported to Go). See NOTES.md.

## Use

Command:

    go run github.com/gav4you/go-tailwind/cmd/gotw -c tailwind.json -content "./**/*.templ,./**/*.go" -i input.css -pipeline next -o static/app.css

From Go (for example a generator run by `go:generate`):

    err := gotw.Write(gotw.Options{
        ConfigPath: "tailwind.json",       // the resolved config as JSON
        Content:    gotw.TemplContent,     // ./**/*.templ and ./**/*.go
        Input:      "input.css",
        Pipeline:   gotw.Next,             // or gotw.CLI, gotw.PostCSS
    }, "static/app.css")

`next` runs the Go port of the lightningcss minify Next 16 applies. It is checked byte for byte against npm lightningcss 1.33.0 on Postiz's sheet, Tailwind's full utility set, Tailwind's whole variant list as templ content, and Bootstrap, Pico, Open Props and Bulma. Hand-written CSS or arbitrary values outside that can print unminified where upstream would rewrite them; known gaps include `light-dark()`, the lab/lch/oklch/`color()`/`color-mix()` colour spaces and math functions other than `calc()`/`min()`/`max()`/`clamp()` (full list in NOTES.md, decision 10c). A path that is not ported returns an error, not CSS. `postcss` is plain Tailwind output.

There is no JavaScript engine, so `tailwind.config.js` is not loaded directly: export its resolved form to JSON once with `reference/export-config.cjs`, and enable plugins by name from the Go ports (`gotw -h` lists them).

## Check class names

`gotw check` finds misspelled and unknown classes in your templates and code, and suggests the right one:

    $ gotw check -c tailwind.json -content "./**/*.templ,./**/*.go" -i input.css
    views/home.templ:4:15: unknown class "flx"; did you mean "flex"?
    views/home.templ:4:25: unknown class "p-13"; did you mean "p-12", "p-14" or "p-[3.25rem]"?
    views/home.templ:5:15: unknown variant "hovr" in "hovr:underline"; did you mean "hover:underline"?
    gotw: 3 problems in 2 files

The exit status is 1 when there are problems and 2 when it could not check. Files named after the flags are checked instead of the content globs.

It can also be one of your tests. Put this in the project's root folder, for example in `classes_test.go`:

```go
func TestClasses(t *testing.T) {
	res, err := gotw.Check(gotw.Options{
		ConfigPath: "tailwind.json",
		Content:    gotw.TemplContent,
		Input:      "input.css",
	}, gotw.CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
}
```

It looks at class attributes, at the arguments of class helpers such as `templ.KV`, `clsx` and `cn`, and at other strings that are plainly lists of classes. templ, Go, HTML, JSX, Vue and Svelte files all work.

**Your own classes** are known when a stylesheet or a `<style>` element in the project has a rule for them, or when a script looks them up. Any other class is reported if it looks like one of Tailwind's, such as `mb-22`, `hover:btn` or `bg-primary`. A name like `card-title` is left alone.

| Flag | In Go | Meaning |
|---|---|---|
| `-css` | `CSS` | Globs of more stylesheets with classes you use: one in `node_modules`, or one that has the classes of a JavaScript plugin. |
| `-ignore` | `Ignore` | Classes not to report. `*` stands for any text: `-ignore "js-*,htmx-*"`. |
| `-strict` | `Strict` | Report every class that has no rule, `card-title` too. |
| `-json` | | Print the problems as JSON. |

### In an editor

**Visual Studio Code:** put this in `.vscode/tasks.json`. The task "Check class names" then lists the problems in the Problems panel.

```json
{
	"version": "2.0.0",
	"tasks": [
		{
			"label": "Check class names",
			"type": "process",
			"command": "gotw",
			"args": ["check", "-c", "tailwind.json", "-content", "./**/*.templ,./**/*.go", "-i", "input.css"],
			"problemMatcher": { "base": "$go", "owner": "gotw", "source": "gotw" }
		}
	]
}
```

**Vim and Neovim:** with this setting, `:make` lists the problems, and `:cnext` goes to the next one.

    :set makeprg=gotw\ check\ -c\ tailwind.json\ -content\ './**/*.templ,./**/*.go'\ -i\ input.css
