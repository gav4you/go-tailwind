# From Tailwind 3 to 4: notes

This package is a port of Tailwind's upgrade tool (`packages/@tailwindcss-upgrade`, 4.3.5, MIT). It is **not finished, and the work is paused** since 30 December 2026. No command uses it yet, so nothing in go4wind changes with it.

This page says what is there, how it was checked, what is missing, and what Tailwind's own tool gets wrong. The last part is of use for every other upgrade tool too: each point is a case to try.

## What is there

| | What it does | Compared with Tailwind's tool |
|---|---|---|
| `tailwind4/upgrade.go` | Class names and `theme(…)` | All of its own tests, and 18,183 class names |
| `safe.go`, `template.go` | Tells class names from other words in a template, and changes them there | Its 125 tests, and 6,000 random texts for both versions |
| `css.go`, `sheet.go` | Everything in a stylesheet: `@tailwind`, `@layer`, `@apply`, `@screen`, `@variants`, `theme()`, the color of borders | Its 97 stylesheets, and 18,000 random ones |
| `buckets.go` | The order of the parts of a stylesheet | The same |
| `internal/prettiercss` | Formats CSS as Prettier 3.9.6 does, because the tool formats what it changes | Prettier's own 157 tests, 365 real stylesheets, and 145,000 random ones |
| `config.go`, `plugins.go`, `tailwind4/upgrade_config.go` | Makes CSS of a config, or says why the config has to stay | Its own tests, and 2,500 random configs |
| `tailwind4/scanner/ignorer.go` | Says which files git leaves out | What git itself says |

Everything comes out the same, apart from the mistakes below that go4wind doesn't make. With `asTheTool` it makes those too, so that a test can compare all of the text.

The recordings are in `testdata/tailwind4/upgrade-*.json.gz`, and the scripts in `reference/upgrade` make them. `tool.mjs` says which corrections from after 4.3.5 are in the tool that they ran. A smaller number of the random cases stays as a test.

## What is missing

- **Which stylesheets belong together** (`analyze.ts`), which config belongs to which stylesheet (`link.ts`), and stylesheets with utilities and other rules, which become two (`split.ts`).
- **The config of PostCSS, and the versions in `package.json`** (`migrate-postcss.ts`, `packages.ts`).
- **The command** `go4wind upgrade`, and a function in package `go4wind`.
- **The test with whole projects.** `upgrade-projects.json.gz` has 73 runs of Tailwind's tool: the files of a project before, what changed, what the tool said, and which commands of npm, pnpm or Bun it ran. Nothing reads it yet.
- **Real projects.** [Question 9](../../research/questions/009-which-changes-from-version-3-to-4-can-be.md) has the list of 551 stylesheets that Tailwind's tool was tried with. It goes through for 380 of them.
- **What goes beyond Tailwind's tool:** daisyUI 4 to 5, `bg-opacity-50` and its like, which version 4 doesn't have, configs that stay today, and a list of the classes that look different afterwards.
- The documentation, `CREDITS.md` and `NOTICE` (Tailwind's tool, Prettier, postcss-values-parser, postcss-selector-parser, postcss-media-query-parser, css-units-list, emoji-regex, get-east-asian-width and narrow-emojis; all MIT), and the scorecard.

What was decided for that:

- First the same as Tailwind's tool, then better, with a switch in the tests that keeps the comparison exact.
- All changes are worked out in memory, and then all files are written or none (`internal/edit`). Without `-force` only files that git can bring back are changed.
- Nothing in the project is run, npm neither. The versions in `package.json` are changed in place, and the command says what to run.
- Files outside of the repository, in `node_modules` and those that git ignores are never changed.

## What Tailwind's own tool gets wrong

"Tried" means that the tool was run and did this. The others were found while its code was ported, so try them once before you rely on them.

### Projects

- **It writes to files that are not the project's.** A stylesheet outside of the repository, or in a package that no `.gitignore` names, is changed if a stylesheet of the project imports it. Tried. The library that it asks says "not ignored" for such a file, and the tool waits for an error.
- **It stops halfway.** Stylesheets are written before the templates are looked at. If the new stylesheet doesn't build, the tool ends with an error, and the project is half changed. That happens with npm when a plugin of the project itself imports `tailwindcss/plugin`, and when a class that is defined outside of `@layer` is used with `@apply`, which version 3 allows and version 4 doesn't.
- **Several stylesheets with `@tailwind` and one config** make it stop, if none of them has `@config`. Tried.
- **Without `node_modules/tailwindcss` it doesn't start,** so not for a project that uses the program without Node.
- **Paths of plugins** such as `./plugin.js` are looked up from the current folder, not from that of the config.

### Class names

- **With a prefix the sizes keep their old names:** `tw-shadow` becomes `tw:shadow` and not `tw:shadow-sm`, so elements look different.
- **`rounded-t-sm`, `rounded-tl-sm` and the like stay,** although `--radius-sm` is another size in version 4.
- **`bg-opacity-50`, `text-opacity-50` and the like stay,** although version 4 doesn't have them. It says nothing. 58 of 380 real projects have some.
- **Names with several capitals in a row get lost.** Of `bg-superRED` it makes a name with `super-r-e-d`, and of the config a variable with another one. `h-A_b` and `--height-A_b` don't fit together either. Tried.
- **The first class name** that a project has can be read before the tool knows the old names, and then stays.
- **It passes `.vue` with its dot to the scanner,** which knows `vue`. So what the scanner does for a language is not done: classes in `class:x` of Svelte, and in Pug, Slim, Haml, Clojure and Rust are not found.
- **One class name that it can't read** keeps the whole file as it is. It says nothing.
- **Long lines** take a time that grows with the square of their length.

### Stylesheets

- **`h1, .title {…}` in `@layer components` loses the `h1`.** Tried.
- **`.a, .bar.foo {…}` in `@layer utilities`** becomes `@utility foo { & .bar {…} }`, which means something else than `&.bar`. Tried.
- **`a.foo` becomes `&a`,** which browsers drop. `a&` is right. Tried.
- **A rule inside another one gets lost** if its class is one of the layer too.
- **Names that `@utility` doesn't allow,** such as `.Btn` or `.hover\:x`, become an `@utility` all the same, and the build stops at it.
- **`@font-face`, `@page` and plain declarations** in a layer are copied into each `@utility`.
- **`@variants` in `@layer utilities`** becomes a layer in a layer.
- **A brace on a line of its own** at the first rule leaves `@tw-bucket name { … }`, a mark of the tool itself, in the file. Tried.
- **A selector that it can't read** ends the changes to that stylesheet, and the half that is done is written.
- **CSS that Prettier can't read** makes the whole tool fail. With some it hangs, and from some a comment gets lost.
- **A border color with `/ <alpha-value>`** in the config is written into the CSS as it is, which is no valid color.
- **In a project that has version 4 already,** `@apply` is only brought up to date in the stylesheet that has `@import "tailwindcss"`, not in those that it imports.

### Configs

- **Plugins get lost** if the config is `const config = {…}; export default config`, if a function is around it, or if the key is in quotes, `'plugins'`. The tool then takes it for a config without plugins, and removes the file. The one with quotes was tried.
- **Options of a plugin get lost.** `'it\'s'` becomes `s`. `[]`, `undefined`, an object or a function are left out, if there is another option or a `require(…)`. Tried.
- **A comment in the list of plugins,** or an option in backticks, makes the config stay, although nothing is in the way.
- **`theme: { spacing: ({ theme }) => theme('spacing') }`** and the like are worked out with the theme of version 4. The scale of version 3 is lost, and a name from inside of Tailwind is written: `--radius-__CSS_VALUES__: 4`. A function with `({ colors })` gets the palette of version 4 too. Tried.
- **`screens: {}`** and other empty sections replace nothing in the CSS, while they do in the config.
- **A number as a value of `spacing`** makes it crash.
- **Patterns with `!` in `content`** are dropped. `@source not` is what they mean.
- **`{ raw: … }` in `content`** makes it stop. `@source inline(…)` can do that.
- **A text in `plugins`,** which version 3 passes over, makes it fail.
- **Screens as lists,** `[{ min, max }]`, become variables that make no sense.
