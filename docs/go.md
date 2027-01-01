# In a Go app

[All pages](../README.md#documentation)

## Go package

    go get github.com/gav4you/go4wind@latest

Package `go4wind` does the same as [the command](command.md), for Tailwind 3 and 4. For example, `internal/gencss/main.go`:

```go
package main

import (
	"log"

	"github.com/gav4you/go4wind/go4wind"
)

func main() {
	err := go4wind.Write(go4wind.Options{
		Input:  "input.css",
		Minify: true,
	}, "static/app.css")
	if err != nil {
		log.Fatal(err)
	}
}
```

Run it with `go generate` by adding this line to a Go file in the project's root folder:

```go
//go:generate go run ./internal/gencss
```

For Tailwind 3 it uses the [config](config.md#config-for-tailwind-3) in the current folder; `ConfigPath` names another file, and `Config` takes a Go value. `go4wind.Write` leaves the file alone when the CSS hasn't changed. `go4wind.Build` returns the CSS instead of writing it, and [`go4wind.Diff`](#publish-the-stylesheet-or-not) compares it with the file that is there.

A framework can put the input CSS together itself, from the project's stylesheet and rules of its own, and give it as a text in `InputCSS`. The paths in it start from the folder of `Input`, which then only stands for a file, or from `Dir` if there is no `Input`. Such a build still reads the files that the stylesheet names. [`go4wind.BuildText`](#build-it-inside-your-app) reads none.

## Serve it from a Go web app

`http.FileServer` sends an embedded stylesheet uncompressed, and with nothing that lets a browser keep it, so every page loads all of it again. Package `go4windhttp` compresses it, and browsers load it once. This gets the package, and the command `go4wind`:

    go get -tool github.com/gav4you/go4wind/cmd/go4wind@latest

**If your app serves a folder with its files already,** the stylesheet gets a line of its own, and the pages stay as they are:

```go
//go:embed static/app.css
var css string

mux.Handle("GET /static/", http.FileServerFS(files)) // as before
mux.Handle("GET /static/app.css", go4windhttp.New("/static/", css))
```

With each page, a browser then only asks whether the stylesheet has changed. The file can also have another name than `app.css`. With chi the line is the same, and with other routers:

| Router | The line |
|---|---|
| echo | `e.GET("/static/app.css", echo.WrapHandler(go4windhttp.New("/static/", css)))` |
| fiber 2 | `app.Get("/static/app.css", adaptor.HTTPHandler(go4windhttp.New("/static/", css)))`, above the line for the folder |
| fiber 3 | `app.Get("/static/app.css", go4windhttp.New("/static/", css))`, above the line for the folder |
| gorilla/mux | `r.Handle("/static/app.css", go4windhttp.New("/static/", css))`, above the line for the folder |
| gin | `r.GET("/app.css", gin.WrapH(go4windhttp.New("/", css)))`, and `/app.css` in your pages. gin takes no address inside a folder that it serves |

**In a new app,** `go4windhttp` can choose the address too. Then browsers don't even ask:

```go
import _ "embed"

//go:generate go tool go4wind -i input.css -minify -o app.css

//go:embed app.css
var appCSS string

func main() {
	styles := go4windhttp.New("/styles/", appCSS)
	mux := http.NewServeMux()
	mux.Handle("GET /styles/", styles)
	// ...
}
```

Pages link to it with `<head>{{.Styles.Tags}}</head>` in html/template, or `<head>@styles</head>` in templ. The address contains a hash of the CSS (`/styles/app.cd34492492f8.css`), so browsers keep the file for good and still get the new one after a deploy. It is sent gzipped, unless middleware around it compresses.

In development, `go4winddev.New` takes the place of `go4windhttp.New`:

```go
styles := go4winddev.New(ctx, "/styles/", go4wind.Options{
	Input:  "input.css",
	Minify: true,
})
```

This is the same for Tailwind 3 and 4. All files in the folder that the app runs in are scanned, or for version 3 those that the `content` of your [config](config.md#config-for-tailwind-3) names. In development, `SourceMap: true` in place of `Minify` lets the developer tools of the browser show which line of your CSS a style comes from.

`go4winddev` builds the stylesheet from its sources, again whenever you save one of them, and open pages follow:

- new styles show without loading the page again;
- the page loads again when a template changes or the app restarts, but not by itself when it is the answer to a form, because that would send the form once more;
- an error in the CSS or in a template shows in the page until it is fixed, or until you close the message.

This also works with htmx and Turbo, and on a phone in the same network, if the app listens on `:8080` instead of `localhost:8080`.

From version 1.2 on, a page that is wider than the phone it is open on says why. Such a page can be moved to the side, and a part of it is always cut off. On a computer it looks right, unless you make the window narrower than 640 pixels. The message at the bottom has the element that makes the page so wide, and a class with which it fits. `go4winddev` has tried that in the page before it says so:

    This page is 218 pixels wider than the window, because of

    <nav class="flex gap-6">

    With "flex-wrap" it fits.

It goes when the page fits. If something else is too wide as well, it says so, and names that next. If you close it, it stays away in this tab.

A phone shows all of a page very small when its `<head>` lacks `<meta name="viewport" content="width=device-width, initial-scale=1">`. Then `md:flex` is on, and nobody can read the text. Such a page says that too, and [`go4wind check`](check.md) finds it in your templates.

An iPhone makes the whole page larger when someone taps a field to write in whose text is smaller than 16 pixels, as with `text-sm`, and leaves it so. No other phone does that, and no browser on a computer, so it is easy to miss. The page says so when you tap such a field, on each phone, and also in Chrome on a computer while it acts as one:

    On an iPhone the page gets larger when someone taps this field, and stays so, because its text has 14 pixels and not 16:

    <input name="email" class="w-full border text-sm">

    With "text-base md:text-sm" in place of "text-sm" it stays as it is.

[`examples/webapp`](../examples/webapp) does both, with Tailwind 4. Try it with `go run . -dev` in that folder, then edit `templates/index.html` or `input.css`.

Good to know:

- Run `go generate` before `go build`. The example has a test that fails when `app.css` [is out of date](#publish-the-stylesheet-or-not).
- If git doesn't ignore `app.css`, keep Tailwind 4 from [scanning it](config.md#tailwind-4): write `@source not "./app.css";` in `input.css`, or name the folder with your templates, `@import "tailwindcss" source("./templates");`. The second leaves your Go code out too. If a package has classes in it, add a line such as `@source "./page";`.
- `go4winddev` brings the CSS engine, 11 to 15 MB, into the binary. To leave it out of production, put the two calls in files with opposite build tags (`//go:build dev` and `//go:build !dev`), each in a function that returns a `*go4windhttp.Styles`. Then develop with `go run -tags dev .`.
- Put files that your app writes next to its code, such as sessions and uploads, into `.gitignore`. Tailwind scans all others, so pages load again when one changes. With a config for Tailwind 3, no pattern in `content` may match them. If that happens again and again, the page stops and names the file. JSON, CSV and binary files, such as a database, don't make pages load again.
- With templ, run `templ generate --watch --proxy=http://localhost:8080 --cmd="go run -tags dev ."` and open the address it prints. Edits of `.templ` and Go files then show by themselves too.
- With [air](https://github.com/air-verse/air), you don't need its proxy. Pages notice by themselves that the app was restarted.
- The stylesheet is under `/styles/`, so write addresses in `url()` in full: `url(/images/logo.svg)`.
- If your app sends a `Content-Security-Policy`, it has to allow `'self'` in `script-src`, `style-src` and `connect-src` for `go4winddev`. With nonces alone, the browser blocks the script that follows your edits. In production `style-src 'self'` is enough.
- From version 1.2 on, `styles.ThemeSwitch = true` puts [a script for a light and a dark page](themes.md#a-switch-for-the-theme) into `styles.Tags()`. It remembers what somebody chose, and sets it before the page shows. A policy then needs `script-src 'self'` in production too.
- If each customer of your app has a color, one stylesheet is enough. From version 1.2 on, [`go4windcolor.Shades`](themes.md#a-color-for-each-customer) makes the shades of a color while the app runs.

## Component libraries

Import a Go package of components made with [templ](https://templ.guide) or [gomponents](https://www.gomponents.com), and the classes it uses are in your stylesheet, with Tailwind 3 and 4. You don't have to list the library in `content` or with `@source`, wherever it is: the module cache, `vendor`, a `go.work` workspace or a `replace` directory. `go4wind` follows what your Go and templ files import, and scans the `.templ`, `.go` and `.js` files of the packages that components come from. Packages you don't import are left out.

- This needs the project's `go.mod`. It also needs the `go` command if you use `vendor` or a workspace, or if a library has yet to be downloaded. You get a warning for each package that can't be looked at, because its classes may be missing.
- Your theme applies to the library too. If it uses its own colour names, such as `bg-primary`, add them to your config or `@theme`.
- A module that has class names but no such components isn't scanned. List its files in `content`, or with Tailwind 4 [by their path in Go](#the-stylesheet-of-a-library).
- [templUI's guide](https://github.com/templui/templui/blob/v1.13.4/internal/service/content/docs/how-to-use.md) has a step for imported components that asks Go for the folder of the module and puts it into a stylesheet. With `go4wind` you don't need that step.
- `-no-libraries` (`NoLibraries: true` in Go) turns this off.

### The stylesheet of a library

Some libraries have a stylesheet that their components need. From version 1.2 on, a stylesheet for Tailwind 4 can import it by its path in Go, the way your code imports a package. If you use [shadcn-templ](https://github.com/axadrn/shadcn-templ) as a module, your `globals.css` begins like this, with the theme that `shadcn-templ init` writes below it:

```css
@import "tailwindcss";
@import "github.com/axadrn/shadcn-templ/v2/assets/css/tw-animate.css";
@import "github.com/axadrn/shadcn-templ/v2/assets/css/shadcn-tailwind.css";
@import "github.com/axadrn/shadcn-templ/v2/assets/css/styles/style-nova.css" layer(base);
```

You get the files of the version in `go.mod`, wherever the module is. If you don't have it yet, `go4wind` downloads it. The [guide of shadcn-templ](https://github.com/axadrn/shadcn-templ/blob/v2.0.4/internal/service/content/docs/import-workflow.md) has a script instead that asks Go for the folder and writes it into `sources.generated.css`, because Tailwind's own command can't find files by such a name. With `go4wind` you need neither.

`@source "github.com/acme/kit/emails";` adds the classes in other files of a module, in a folder or by a pattern.

- When there is no such file, the message says why, for example that no module in `go.mod` has such a path.
- What Tailwind itself finds goes first: a package in `node_modules` by the same name, or for `@source` a folder next to your stylesheet.
- Tailwind's extension for editors goes on without such a stylesheet, so it doesn't show the classes that need it. [`go4wind lsp`](editors.md), from version 1.2 on too, does.
- Addresses in `url()` stay as the library wrote them, unless a [Node build](front-ends.md#in-a-node-build) rewrites them. So serve its fonts and pictures yourself.
- `go mod tidy` takes a module out of `go.mod` when no Go file of yours imports a package of it.
- With `vendor`, Go copies only the folders of packages that you import. `go4wind` takes other files from the module cache.

## Publish the stylesheet or not?

A finished stylesheet, such as `static/app.css`, can be in your repository, or be made again for each build of the program.

**Publish it if people get your project with `go install`, or import it.** Go runs no other command then, so the file has to be there. But nothing says that it is out of date: of 381 public Go projects that publish theirs, 28 do so without classes that their pages use. So check it in CI. Take the command that builds it, and add `-diff`:

    $ go4wind -i input.css -o static/app.css -optimize -diff
    views/device.templ:95:58: "text-xl" is not in static/app.css
    static/app.css:1:1: "mt-3" and "text-lg" are not needed any more
    go4wind: static/app.css is out of date; without -diff, this command writes it again

It writes nothing. The exit status is 1 when the file is not what the command would write, and 2 when it could not build.

- With Tailwind 4, take `-optimize` in place of `-minify`. A minified stylesheet is one long line, so git can't merge the changes of two people. It usually saves less than 2 KB once the server compresses the file, as [`go4windhttp`](#serve-it-from-a-go-web-app) does. But don't leave out both: some styles then don't work in the older browsers that Tailwind supports. In Chrome before 120, for example, text with a gradient (`bg-clip-text`) is a coloured box. With Tailwind 3 you need neither.
- If git can't merge the stylesheet, merge the other files first. Then run the command again, and add the file that it writes.
- If CI finds a difference and your computer doesn't, CI has another version of `go4wind`, or not all files: new ones that are not in git yet, or those that `templ generate` makes. `go tool go4wind` takes the version [from `go.mod`](../README.md#install).

It can also be one of your tests:

```go
func TestStylesheet(t *testing.T) {
	res, err := go4wind.Diff(go4wind.Options{Input: "input.css", Optimize: true}, "static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
}
```

**Otherwise leave it out:** put it in `.gitignore`, and build it before `go build`, [also in Docker and on GitHub](#in-a-dockerfile-or-a-github-workflow). Then name the file itself in the code, `//go:embed static/app.css`, so that a build without it stops. With `//go:embed static` such a build goes through when the folder has other files, and the pages have no styles.

## In a Dockerfile or a GitHub workflow

`go4wind` comes with the project's Go modules, so there is no stage and no step for Node. These examples are for a project that has it [in `go.mod`](../README.md#install) and its stylesheet [not in git](#publish-the-stylesheet-or-not).

A `Dockerfile` for an app that has its stylesheet in the binary:

```dockerfile
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go tool go4wind -version
COPY . .
RUN go tool go4wind -i input.css -o static/app.css -minify
RUN CGO_ENABLED=0 go build -o /app .

FROM scratch
COPY --from=build /app /app
ENTRYPOINT ["/app"]
```

`go tool go4wind -version` compiles `go4wind` before the project's own files are there. Docker keeps that until `go.mod` changes, so the stylesheet takes less than a second when you build the image again. Other tools in `go.mod`, such as [esbuild](moving.md#what-else-node-did), can be compiled there too. The stylesheet has to come after `COPY . .`, because only classes in files that are there get their CSS.

The image needs Go 1.24 or later, also if your own code doesn't. An older one doesn't know the `tool` line in `go.mod`, and stops with `unknown directive: tool`. Go's images don't get a newer Go by themselves. The smaller `golang:1.27-alpine` works as well.

If a stage with Node builds a front end, it can get its CSS from `go4wind` too: [this is how](front-ends.md#in-a-dockerfile).

A workflow, such as `.github/workflows/test.yml`:

```yaml
on: [push, pull_request]
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version-file: go.mod
      - run: go tool go4wind -i input.css -o static/app.css -minify
      - run: go tool go4wind check -i input.css
      - run: go test ./...
```

`setup-go` keeps what Go compiles for the next run, so `go4wind` too. The step with `check` fails when a class name [is wrong](check.md), and GitHub shows that at its line in the pull request.

Without Go, take the program from a [release](https://github.com/gav4you/go4wind/releases). This puts it into the current folder:

    curl -fsSL https://github.com/gav4you/go4wind/releases/latest/download/go4wind-linux-x64.tar.gz | tar -xz --strip-components=1 go4wind-linux-x64/go4wind

On a server with less than 1 GB of memory, Go can stop while it compiles `go4wind`, with `compile: signal: killed`. With `GOGC=25 GOFLAGS=-p=1` in front of the command, such as `GOGC=25 GOFLAGS=-p=1 go generate ./...`, less than 400 MB are enough, and it takes about half as long again. The program from a release needs no compiling, and builds most stylesheets with 64 MB.

**Or have no such file at all:** the app can [build the stylesheet when it starts](#build-it-inside-your-app), from the templates in its binary. That works with `go install` too, and nothing can be out of date.

## Build it inside your app

`go4wind.BuildText` makes a stylesheet for Tailwind 4 from texts, in a running app. It reads nothing from the disk, and nothing in the texts is run.

### When the app starts

```go
//go:embed input.css
var inputCSS string

//go:embed templates
var templates embed.FS

// stylesheet builds the CSS for the classes in the templates.
func stylesheet() (string, error) {
	var pages []string
	err := fs.WalkDir(templates, ".", func(path string, file fs.DirEntry, err error) error {
		if err != nil || file.IsDir() {
			return err
		}
		page, err := templates.ReadFile(path)
		pages = append(pages, string(page))
		return err
	})
	if err != nil {
		return "", err
	}
	res, err := go4wind.BuildText(go4wind.TextOptions{CSS: inputCSS, Content: pages, Minify: true})
	return res.CSS, err
}
```

Call it once, and serve the result with [`go4windhttp.New`](#serve-it-from-a-go-web-app). That takes 10 to 100 ms at each start, and makes the binary 8 to 11 MB larger. [`examples/embedded`](../examples/embedded) is a small app that does it:

    go run github.com/gav4you/go4wind/examples/embedded@latest

If your input CSS imports other stylesheets of yours, embed all of them, and give them to `BuildText` as `FS`. In `CSS`, paths then start from the root of `FS`, and in an imported stylesheet from its own folder:

```go
//go:embed css
var styles embed.FS

res, err := go4wind.BuildText(go4wind.TextOptions{
	CSS:     `@import "./css/input.css";`,
	FS:      styles,
	Content: pages,
	Minify:  true,
})
```

- Embed all files that have class names. With templ these are the `.templ` files, and the `.go` files if they have some too. [Component libraries](#component-libraries) are not in your folders, so an app that imports one needs a finished stylesheet.
- `//go:embed css` leaves out files whose names start with `_` or `.`. If you have some, write `//go:embed all:css`.
- `@plugin` can only name the [plugins that are part of go4wind](config.md#tailwind-4). Another one is an error, and so are `@config` and the `@import` of an npm package or a file of a Go module. From version 1.2 on, `tw-animate-css` and `shadcn/tailwind.css` work, because they are part of go4wind too.
- Call `stylesheet` in a test as well. Then you see a mistake in `input.css` before the app starts with it.
- While you work on the app, `go4winddev.New` [follows your edits](#serve-it-from-a-go-web-app), as for any other app.

### For pages from a database

No command can find the classes in the pages of a CMS, because they are in no file. Build the stylesheet again when somebody saves a page, with the texts of all pages as `Content`. If there is an error, keep the stylesheet that you have.

To give each customer other colours you don't need a stylesheet for each. The classes use the variables of the theme, so each page can set its own: `<style>:root { --color-brand: #0f766e }</style>`.

### For texts of people you don't know

A few lines can ask for more CSS than fits into the memory, and a text with a million brackets inside each other can end a Go program that reads it. `BuildText` returns an error for both, so nobody can stop your app that way. Three things are up to you:

- **Limit the length of the texts, and how many builds run at once.** A harmful text of 100 KB can still take three seconds and 1 GB, and one of 1 MB ten seconds and 3 GB.
- **Put only files into `FS` that they may see,** if they write the stylesheet too. An `@import` can show them each one.
- **Decide who may change your pages.** A class name can hold any CSS, such as `bg-[url(https://example.com/a.png)]`. So a page with the stylesheet can look different, and load pictures from anywhere. The CSS can't end the `<style>` element that you put it in.

## Merge conflicting classes

A component has classes of its own and takes more from the page that uses it. When the two contradict each other, such as `px-4` and `p-3`, the order in the stylesheet decides which one counts, not the page. `Merge` leaves out the classes that later ones replace:

```go
styles.Merge("px-4 py-2 bg-brand", "p-3") // "bg-brand p-3"
```

`styles` is the one from [the web app above](#serve-it-from-a-go-web-app), in a variable of the package. A button in templ:

```templ
templ Button(class string) {
	<button class={ styles.Merge("px-4 py-2 bg-brand", class) }>
		{ children... }
	</button>
}
```

And in html/template:

```html
<button class="{{.Styles.Merge "px-4 py-2 bg-brand" .Class}}">Send</button>
```

What a class does is read from your stylesheet. So your theme, your plugins and your own utilities work without any settings, with Tailwind 3 and 4.

If something else serves your stylesheet, use package `go4windmerge` directly. It also takes one that Tailwind's own command made, minified or not:

```go
var merger = go4windmerge.New(appCSS) // once: it reads the whole stylesheet

merger.Merge("px-4 py-2 bg-brand", "p-3")
```

In [shadcn-templ](https://github.com/axadrn/shadcn-templ) all components merge through `utils.CN`. There, `return merger.Merge(flattenClasses(classes)...)` is the whole function. In templUI it is `utils.TwMerge`, with `return merger.Merge(classes...)`.

Good to know:

- A class goes when the ones after it set everything it sets, under the same variants. So `px-4 pl-8` stays as it is, and so does `p-2 hover:p-4`. The others keep their order.
- Classes that aren't in the stylesheet stay. With Tailwind 4, so do your own classes that are no utilities, such as those in `@layer components`.
- daisyUI's components replace each other, so `btn btn-primary btn-error` becomes `btn btn-error`. They replace no utilities. With [`@import "go4wind/fixes.css";`](fixes.md) from version 1.2 on, your own classes in `@layer components` do the same, as with Tailwind 3.
- When a class is missing in a page, `Explain` takes the same lists and tells which later classes replaced it.
- It takes about 2 µs for a button with 25 classes.
- Version 1.1 is the first that has it.

## Sizes and colors of a component

A button in three sizes and two colors needs no package of its own. A type with a constant for each size, and a map with the classes, are enough:

```templ
type Size int

const (
	Medium Size = iota // the first one is for a button that doesn't say
	Small
	Large
)

var sizes = map[Size]string{
	Small:  "px-3 py-1 text-sm",
	Medium: "px-4 py-2 text-base",
	Large:  "px-6 py-3 text-lg",
}

type Color int

const (
	Blue Color = iota
	Red
)

var colors = map[Color]string{
	Blue: "bg-blue-600 text-white hover:bg-blue-700",
	Red:  "bg-red-600 text-white hover:bg-red-700",
}

type Look struct {
	Size  Size
	Color Color
	Class string // more classes, for this button only
}

templ Button(look Look) {
	<button class={ styles.Merge("rounded-md font-medium", sizes[look.Size], colors[look.Color], look.Class) }>
		{ children... }
	</button>
}
```

A page only says what it needs:

```templ
templ Page() {
	@Button(Look{}) {
		Save
	}
	@Button(Look{Size: Large, Color: Red, Class: "px-8"}) {
		Delete
	}
}
```

The second button has `px-8` and no `px-6`, because [`Merge`](#merge-conflicting-classes) leaves out what `Class` replaces.

With html/template, a method gives the classes, and the template has `<button class="{{.Classes}}">`:

```go
func (look Look) Classes() string {
	return styles.Merge("rounded-md font-medium", sizes[look.Size], colors[look.Color], look.Class)
}
```

Classes that only one combination has, or a component with several elements, are maps too:

```templ
type SizeAndColor struct {
	Size  Size
	Color Color
}

var both = map[SizeAndColor]string{
	{Small, Red}: "font-bold uppercase",
}

var cards = map[Size]struct{ Box, Title string }{
	Medium: {Box: "p-4", Title: "text-lg"},
	Large:  {Box: "p-6", Title: "text-xl"},
}

templ Card(size Size, title string) {
	<div class={ cards[size].Box }>
		<h2 class={ cards[size].Title }>{ title }</h2>
		<button class={ colors[Red], both[SizeAndColor{Small, Red}] }>Close</button>
	</div>
}
```

Good to know:

- A misspelled size doesn't compile, and [`go4wind check`](check.md) finds a misspelled class. From version 1.2 on it also finds one that stands alone in such a map.
- The build finds the classes in the maps, and `go4wind sort` sorts them. Write each one out, because `"bg-" + color + "-600"` makes no CSS.
- A function with a `switch` does the same as a map.

In JavaScript there are packages for this, such as `cva` and `tailwind-variants`. What they call `variants` are the maps here, `defaultVariants` is the first constant of each type, `compoundVariants` is `both`, and `slots` are the fields of `cards`.
