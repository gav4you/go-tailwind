# A landing page built with go4wind

24 December 2026, at commit 2d885bb. A one-page site with a sign-up form was moved from hand-written CSS to Tailwind 4 classes, built with `go4wind` and served with `go4windhttp` from a Go server. Nothing in this repository was changed for it.

## What worked

- `go4wind -tailwind 4 -i input.css -minify` built the page on the first try: 14.8 KB of CSS, from a stylesheet with `source(none)`, two `@source` lines, `@theme` with `--color-*: initial`, `@font-face`, `@layer base` and five `@utility` rules.
- The new page matches the old one. At 360, 768 and 1280 pixels, in Chromium 159, headings, labels, buttons, the form fields and the footer have the same position, size and colours. Section heights differ by 1 pixel at most, apart from sections whose text or drawing was changed on purpose.
- Variants did the work of a script: `group-has-[#task-0:checked]:flex` switches between three examples, and `has-checked:`, `has-focus-visible:`, `peer-[:not(:empty)]:hidden` and `empty:hidden` style the form.
- Classes in a Go struct were found, with `@source "./content.go"`.
- `go4windhttp.New` and `Tags` worked under a strict policy, `style-src 'self'`, with no inline styles.
- `go4wind check` reported 0 problems in 4 files, and a test that compares `go4wind.Build` with the built file catches a stale stylesheet.

## What got in the way

1. **The install commands in the README don't work yet.** `go get github.com/gav4you/go4wind@latest` fails, because the repository is still called `go-tailwind`. `RELEASING.md` has the rename as its first step. Until then this works in a project's `go.mod`:

       require github.com/gav4you/go4wind v0.0.0
       replace github.com/gav4you/go4wind => github.com/gav4you/go-tailwind v0.0.0-20261224113828-2d885bbafae4

   A line about it in the README would save the first users the search.
2. **A page that has to be one file needs its own step.** For a preview without a server, the stylesheet and the font have to be inside the HTML. `go4windhttp.Styles` gives a link tag only, so the app embedded `app.css` itself and replaced the font's address with a data URI. An option for that would help with previews and emails.

## Not tested

`go4winddev`, Tailwind 3, plugins, component libraries, and browsers other than Chromium.
