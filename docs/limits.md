# Safety and limits

[All pages](../README.md#documentation)

## Projects you don't trust

`go4wind` runs nothing from the project that it builds, and writes only the stylesheet. It works out the values in a config and its plugins itself. For that it knows the [part of JavaScript](config.md#what-it-reads-in-a-javascript-or-typescript-config) that computes with numbers, texts and lists, which can't change a file or start a program, and it stops with an error at any other code. Go makes the same promise for [fetching and building code](https://go.dev/blog/supply-chain).

With Node, Tailwind runs the config and every package that it loads, and these can do all that you can do. It happens: in April 2026 harmful code was found in [1,951 public repositories](https://github.com/OpenSourceMalware/PolinRider), mostly hidden behind the end of a build config such as `tailwind.config.js`. From July to October, 26 plugins were published on npm for [fake job interviews](https://osv.dev/vulnerability/MAL-2026-18082): the config of the project that people got to work on loaded one of them, and harmful code with it.

[Tests](../cmd/go4wind/untrusted_test.go) with harmful projects keep the promise. If you find a way around it, please [report it in private](../SECURITY.md). This is all that `go4wind` does:

- **It writes one file,** the stylesheet, and the source map if you name a file for it. If the project has a link in one of these places, it has to lead to a file with the same extension, so that nobody gets `go4wind` to overwrite your `.bashrc`. [`go4wind init`](../README.md#start-a-project) only creates files that aren't there yet, and names them. [`go4wind canonicalize -files -write`](canonicalize.md#in-your-files) changes class names in your templates and code, if git could bring the files back. [`go4wind sort -write`](sort.md) only puts them in order.
- **Its servers only read.** From version 1.2 on, [`go4wind lsp`](editors.md) and [`go4wind mcp`](assistants.md) answer the editor or the assistant that started them, over standard input and output, and never write a file. An assistant can only ask about files in the folder of the project.
- **It may start one program,** `go list`, to find [component libraries](go.md#component-libraries) and their stylesheets in a workspace, in `vendor` or in a module that you don't have yet. That runs nothing from the project either. It downloads what `go.mod` asks for, and in a workspace it notes the checksums in `go.work.sum`. With `-no-libraries`, `go4wind` starts nothing and doesn't use the network.

It can't protect you from everything:

- **What is in the stylesheet.** A stylesheet can import any text file that you can read, also outside of the project, and its text can end up in the result. On Linux that includes your environment, if a stylesheet for Tailwind 4 imports `/proc/self/environ`. A config or a plugin can do the same with JSON, SVG and stylesheets, and with the names of files. So look at the result before you publish it.
- **Time and memory.** A project can use up all that there is, as it can with Tailwind. Where that matters, run `go4wind` with limits, such as in a container. For stylesheets that people send to your app, there is [a function with limits](go.md#for-texts-of-people-you-dont-know).
- **Programs that do run code.** The command [from npm](node.md) runs a config in Node if it can't read it, unless you start it with `GO4WIND_NODE= npx go4wind`. [`go4windjs`](config.md#configs-that-run-code) runs the config. Its engine can't write files, start programs or use the network, but the code can read all your files and the whole environment. A [Node build](front-ends.md#in-a-node-build) that gets its stylesheet from `go4wind` still runs the project's code itself.

## Known limits

These stop with an error:

- More than 1,000 levels of brackets inside each other, with Tailwind 4 more than 100 MB of CSS, and nested rules that get far too long with `-minify` or `-optimize`, such as more than 3 MB out of a few lines.
- A range in a content glob for Tailwind 3 that has more than 1,000 parts, or something else than whole numbers or letters at its ends, such as `{A..z}`. `{1..3}` and `{a..e}` work from version 1.2 on.
- Configs that run code, and JavaScript plugins that do, other than those [that are part of go4wind](config.md#plugins). The add-on [`go4windjs`](config.md#configs-that-run-code) builds with them, or [rewrites them](moving.md#rewrite-a-config-that-runs-code) for `go4wind`.
- `safelist` patterns with `\p{...}`, `\u{...}`, the `v` flag, modifiers such as `(?i:...)` or something rarer that [the notes](../NOTES.md#config-settings) list.
- In a browserslist config: shares of use in one country (`> 1% in US`) or in your own statistics, `supports …`, `extends …` and versions of Electron.
- With a config from `reference/export-config.cjs`: an arbitrary opacity such as `bg-brand/[0.33]` on a colour function that calculates with the opacity. The export only has its results for the opacities of the theme.

`next` is checked byte for byte against npm lightningcss 1.33.0 on Postiz's sheet, Tailwind's full utility set and all its variants, Bootstrap, Pico, Open Props, Bulma, 734 cases of modern colours, lightningcss's own 2,614 test inputs, and hundreds of thousands of random rules. There are no known differences. The last digit of 1 in 1,000 calculated colours depends on the system with npm's, which takes sines and powers from the C library: here it is always that of a Linux with glibc 2.41 or newer. If something fails in the minifier, you get an error, not CSS.

With Tailwind 4, `-minify`, `-optimize` and `-browsers` leave out CSS that is not valid, such as a rule with a mistake in its selector, as Tailwind's own command does. When a declaration is not valid, such as `color: var(...)`, those before it in the same rule are lost with it, although browsers would read them. In `@theme` that can be most of the theme. A warning names the file and the line. `next` does the same, with Tailwind 3 too.

With Tailwind 4, a missing `)` between the rules, as in `@media (width >= 640px {`, takes the rest of the file along, as in Tailwind's own command. There is a warning about that too.

Mistakes of Tailwind itself are the same here, because the CSS is. From version 1.2 on, [one line](fixes.md) corrects 43 of them for Tailwind 4.

With Tailwind 3, `-minify` is checked byte for byte against Tailwind's command and cssnano 6.1.2, the minifier in it: on Tailwind's full utility set, Bootstrap, Pico, Open Props, Bulma, lightningcss's test inputs, 330 commands of public projects, and more than a million random stylesheets and images. It differs [on purpose](../NOTES.md#the-minifier-for-tailwind-3) where cssnano stops with an error or makes a mistake, which only CSS that is wrong or very rare leads to. An SVG image that has a `<style>` in it, such as Pico's for something that loads, stays as it is.
