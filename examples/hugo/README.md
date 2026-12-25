# Tailwind CSS in a Hugo site, without Node

`go4wind` builds the stylesheet from the files of your site, and Hugo serves it like any other file in `assets`. While you work, `hugo server` shows each change by itself. Tailwind 3 and 4 both work.

You need [Hugo](https://gohugo.io/installation/) 0.146 or later, and [`go4wind`](../../README.md#install), which is installed with Go. Hugo's own function for Tailwind, [`css.TailwindCSS`](https://gohugo.io/functions/css/tailwindcss/), is not used here, because it runs Tailwind's command from npm and so needs Node.

The folder [`site`](site) is a small site that is set up this way.

## Set it up

This is for Tailwind 4. With [Tailwind 3](#tailwind-3), two files are different.

**1. Your stylesheet** goes in [`assets/css/main.css`](site/assets/css/main.css):

```css
@import "tailwindcss";
@plugin "@tailwindcss/typography";

@theme {
  --color-leaf: #2f7d4f;
}
```

The typography plugin is a part of `go4wind`, so there is nothing to install for it. It styles the HTML that Hugo makes from Markdown, inside an element with the class `prose`.

**2. The link to it.** `go4wind` will write the finished stylesheet to `assets/css/site.css`. Link that in [`layouts/_partials/css.html`](site/layouts/_partials/css.html):

```go-html-template
{{ with resources.Get "css/site.css" }}
  {{ if hugo.IsDevelopment }}
    <link rel="stylesheet" href="{{ .RelPermalink }}">
  {{ else }}
    {{ with . | fingerprint }}
      <link rel="stylesheet" href="{{ .RelPermalink }}" integrity="{{ .Data.Integrity }}" crossorigin="anonymous">
    {{ end }}
  {{ end }}
{{ else }}
  {{ errorf "assets/css/site.css is missing: run go4wind first" }}
{{ end }}
```

**3. The pages.** Use the partial in the `<head>` of [`layouts/baseof.html`](site/layouts/baseof.html):

```go-html-template
    {{ partial "css.html" . }}
```

**4. What git leaves out.** These lines go in [`.gitignore`](site/.gitignore):

```
/.hugo_build.lock
/assets/css/site.css
/public/
/resources/
```

They count for the stylesheet too, because Tailwind 4 looks for classes in all files that git doesn't ignore. Without `/public/`, a class that you have removed would stay in the stylesheet as long as an old page has it.

## Work on the site

Run these two side by side, `go4wind` first:

    go4wind -i assets/css/main.css -o assets/css/site.css -watch
    hugo server

Save a layout, a page or the stylesheet, and the browser shows the change after about half a second.

Classes are found in every file of the site: in layouts and shortcodes, and also in Markdown, such as `## Where to look {.text-leaf}`.

## Publish it

    go4wind -i assets/css/main.css -o assets/css/site.css
    hugo

- **Where only Hugo runs,** such as a host without Go, keep `site.css` in git: take its line out of `.gitignore`, and add `@source not "./site.css";` to `main.css`.
- **To make the stylesheet smaller,** add `-minify` to the `go4wind` command. With Tailwind 4, don't add Hugo's `minify` to the partial for that: Hugo 0.173 shortens the `rotate: 0deg` of the class `rotate-0` to `rotate: 0`. That is not valid CSS, so browsers ignore it.

## Tailwind 3

The stylesheet, [`assets/css/main.css`](tailwind3/assets/css/main.css), is this one:

```css
@tailwind base;
@tailwind components;
@tailwind utilities;
```

The theme is in [`tailwind.config.js`](tailwind3/tailwind.config.js), next to `hugo.toml`. Classes are found only in the files that `content` names:

```js
/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ['./layouts/**/*.html', './content/**/*.{md,html}'],
  theme: {
    extend: {
      colors: { leaf: '#2f7d4f' },
    },
  },
  plugins: [require('@tailwindcss/typography')],
}
```

Everything else is the same, the commands too.

## Themes

`go4wind` can build the stylesheet of a theme for your site, with the classes of the theme and those of your own pages. In these commands, `NAME` is the folder of the theme. Its stylesheet may have another name.

With Tailwind 4:

    go4wind -i themes/NAME/assets/css/main.css -o assets/css/site.css

With Tailwind 3, name the theme's config as well, and the files with classes, because most configs name only those of the theme:

    go4wind -c themes/NAME/tailwind.config.js -content "./{layouts,content,themes}/**/*.{html,js,md}" -i themes/NAME/assets/css/main.css -o assets/css/site.css

The rest depends on the theme:

- **It has a finished stylesheet,** as Congo and Blowfish do, with only the classes that the theme itself uses. Write yours to the same place in your own `assets`, because Hugo takes a file of the site before one of the theme. For these two that is `-o assets/css/compiled/main.css`.
- **It calls `css.TailwindCSS` or `css.PostCSS`** in its `layouts`. Both need Node, and the first makes Hugo stop with `access denied: "tailwindcss" is not whitelisted`: since version 0.165, Hugo runs Tailwind's command only for sites that allow it. Copy the file with the call to the same place in your own `layouts`, and put the code of step 2 there instead of the call.
- **It is a Hugo module,** so its files aren't in the folder of your site. `hugo mod vendor` puts a copy in `_vendor`; run it again after each update of the theme. In the commands, write `_vendor/github.com/OWNER/NAME` for `themes/NAME`, and `_vendor` for `themes`.
- **Its stylesheet has `source(none)`,** and so looks for classes only in the files that it names. Import it in your own `assets/css/main.css`, and build from that:

      @import "../../themes/NAME/assets/css/main.css";
      @source "../..";

A stylesheet can't be built this way if it is itself a template, which the theme passes to `resources.ExecuteAsTemplate`, or if it imports files from other Hugo modules. Some themes also need a [plugin](../../docs/config.md#plugins) that `go4wind` doesn't have.

## Classes that a template puts together

Tailwind finds only classes that are written out, so not the `text-red-700` that `text-{{ .color }}-700` may become. Either name those classes in the stylesheet:

    @source inline("text-{red,green}-700");

Or let Hugo list the classes of all pages in `hugo_stats.json`, where `go4wind` finds them. This goes in `hugo.toml`:

    [build.buildStats]
    enable = true

With Tailwind 3, add `'./hugo_stats.json'` to `content` for this. While you work, nothing else changes. To publish, run `go4wind` and `hugo` twice, because Hugo writes the list only when it has made the pages.
