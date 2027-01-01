# Real Node projects, built with Tailwind and with go4wind

Measured on 30 December 2026 for Q139, with the packages of that morning, on Linux with 4 processors and 13 GB of memory. The owner agreed to install and build these eight projects on that day.

**Not measured again since.** What came into `main` after that morning, up to #321, is in the packages now. The small apps and the recorded builds were tried again with it, these eight projects and Tailwind's own 207 test builds were not.

**All eight get the same CSS from go4wind's packages as from Tailwind's:** 18 apps and websites with 202 CSS files, 12.6 MB together. Their builds take about as long as before, because Tailwind is a small part of them. Tailwind's own part takes about half the time in a first build and a fifth less after an edit, in the middle of 12 stylesheets.

## The projects

Each is large, active and known, and no two are built in the same way.

| Project | Commit | What builds it | Tailwind |
|---|---|---|---|
| [Open WebUI](https://github.com/open-webui/open-webui) | 8f8ff29 | SvelteKit, the plugin for PostCSS | 4 |
| [Documenso](https://github.com/documenso/documenso) | 1af8027 | React Router with Vite, and documentation in Next.js | 3 and 4 |
| [Immich](https://github.com/immich-app/immich) | 9fb8ce7 | SvelteKit, the plugin for Vite | 4 |
| [Dify](https://github.com/langgenius/dify) | be5df301 | Next.js pages on Vite, the plugin for Vite, a plugin for 5,000 icons | 4 |
| [Medusa](https://github.com/medusajs/medusa) | 850b5a45 | Vite with a preset of its own, and documentation in Next.js with webpack | 4 and 3 |
| [shadcn/ui](https://github.com/shadcn-ui/ui) | 00d00f6 | Next.js with Turbopack, `@apply` in 2.4 MB of its CSS | 4 |
| [Supabase](https://github.com/supabase/supabase) | 6450e244 | TanStack Start with Vite, and four apps in Next.js, one of them with webpack; plugins and a config in JavaScript | 4 |
| [cal.com](https://github.com/calcom/cal.com) | f54cedc | Next.js with Turbopack | 4 |

## The CSS

[`reference/npm/projects.mjs`](../../reference/npm/projects.mjs) installs a project with Tailwind's packages, builds it with its own commands, and does both again with go4wind's packages in their place. Only the versions in `package.json` change, and the overrides of the package manager. Tailwind's packages are set to 4.3.5 and 3.4.19 for this, the versions that go4wind matches. The script looks at what is installed, because npm can keep a package without a word, and then compares all CSS files of the finished app.

| | Files | KB | CSS | Tailwind | go4wind |
|---|---:|---:|---|---:|---:|
| Open WebUI | 43 | 571 | the same | 179 s | 162 s |
| Documenso, the app | 2 | 181 | the same | 69.4 s | 58.9 s |
| Documenso, documentation | 1 | 92 | the same | 47.4 s | 46.2 s |
| Immich | 30 | 390 | the same | 32.3 s | 27.2 s |
| Dify | 42 | 1,817 | the same | 81.6 s | 76.9 s |
| Medusa, dashboard | 1 | 121 | the same | 4.4 s | 2.9 s |
| Medusa, documentation | 3 | 125 | the same | 87.5 s | 85.0 s |
| Medusa, documentation of its components | 3 | 157 | the same | 81.0 s | 79.5 s |
| shadcn/ui, pages | 6 | 757 | the same | 125 s | 120 s |
| shadcn/ui, documentation | 4 | 678 | the same | 137 s | 134 s |
| shadcn/ui, components | 5 | 707 | the same | 77.5 s | 81.2 s |
| shadcn/ui, previews | 6 | 2,850 | the same | 29.1 s | 30.0 s |
| Supabase, Studio | 11 | 1,541 | the same | 47.4 s | 44.2 s |
| Supabase, design system | 5 | 352 | the same | 23.0 s | 20.1 s |
| Supabase, library of components | 5 | 424 | the same | 16.4 s | 14.7 s |
| Supabase, courses | 3 | 309 | the same | 11.3 s | 9.7 s |
| Supabase, website | 24 | 1,141 | the same | 242 s | 236 s |
| cal.com | 8 | 434 | the same | 124 s | 113 s |

- **The times are of one whole build each,** with nothing else running, and always with Tailwind first. Two builds of the same can be 20% apart: Immich with go4wind took between 27 and 33 s in four builds. So a single row says nothing. All together they say that go4wind makes these builds no slower.
- **Names of Svelte's own classes** are left out of the comparison. Svelte makes them of the path of the package, and pnpm has the versions of all packages in it.
- **shadcn/ui is built in four parts.** All pages at once need more than the 13 GB here, with Tailwind's packages too. **Supabase's website** is only compiled, because its pages ask Supabase for what they show in the last step.

## Tailwind's own part

A whole build says little about Tailwind, which is a second or two of it. So [`reference/npm/projects-css.mjs`](../../reference/npm/projects-css.mjs) builds the main stylesheet alone, with the plugin for PostCSS in a new process, and once more after a new class in one file, as in development. The times are the middle ones of five.

| | KB | First build: Tailwind | go4wind | After an edit: Tailwind | go4wind |
|---|---:|---:|---:|---:|---:|
| Open WebUI | 360 | 914 ms | 484 ms | 202 ms | 124 ms |
| Documenso, the app | 214 | 1,515 ms | 267 ms | 54 ms | 53 ms |
| Documenso, documentation | 109 | 601 ms | 132 ms | 40 ms | 32 ms |
| Immich | 204 | 315 ms | 133 ms | 75 ms | 59 ms |
| Dify | 1,394 | 1,461 ms | 1,072 ms | 325 ms | 302 ms |
| Medusa, dashboard | 151 | 426 ms | 197 ms | 100 ms | 77 ms |
| Medusa, documentation | 147 | 1,888 ms | 282 ms | 46 ms | 40 ms |
| Supabase, Studio | 579 | 1,191 ms | 669 ms | 293 ms | 248 ms |
| Supabase, website | 637 | 868 ms | 477 ms | 209 ms | 171 ms |
| cal.com | 420 | 788 ms | 308 ms | 193 ms | 140 ms |
| shadcn/ui | 723 | 872 ms | 413 ms | 262 ms | 185 ms |
| shadcn/ui, all its styles | 2,421 | 672 ms | 413 ms | 536 ms | 376 ms |

**The CSS is the same** in all 12 first builds, and after the edit in 10. The other two are the ones with Tailwind 3, Documenso's app and Medusa's documentation: there Tailwind puts a class that is new since the start behind the others for the same property, and in its right place only when the build starts again. go4wind gives what a new build of Tailwind gives, which the script compares with.

**Dify's first build gains least.** Its plugin has 5,000 icons, and it runs in Node with both.

## Linters and formatters

Three of the projects have checks that ask Tailwind about class names. They say the same with both:

- **shadcn/ui:** `prettier --check` with Tailwind's plugin, which sorts class names. All files are fine with both.
- **Dify:** its linter with `eslint-plugin-better-tailwindcss`. It has the same 47 suggestions with both, such as `h-5.25` for `h-[21px]`, and takes 74 s in place of 81 s.
- **Immich:** ESLint with the same plugin for its Svelte files, and TypeScript. Nothing to correct with both, and 61 s in place of 68 s.

## What the projects showed

The small apps had found none of these. All are corrected, or written down where nothing can be corrected:

- **npm keeps Tailwind.** Where Tailwind is installed already, `npm install` doesn't see that `package.json` now names another package under the same name and version. The first comparison of Documenso was one of Tailwind with itself. [The guide](../../docs/node.md#in-place-of-tailwinds-packages) and `go4wind init` give the two commands that work. pnpm, Yarn and Bun do it right.
- **Edits were slow with a large plugin.** go4wind set up all plugins again after each edit, so one in Dify took more than twice as long as with Tailwind. Now it keeps them, as Tailwind does.
- **The search for files with class names** took a tenth of a second in Dify, whose `.gitignore` has 270 lines. It takes half of that now.
- **A plugin that gives thousands of objects** as the values of its classes, as Dify's for icons, sent all of them from Node to Go, 12 MB. They stay in Node now, until a class needs one.

## Tailwind's own test builds

The repository of Tailwind has 207 tests that build small projects with its command and its plugins, besides two that it skips. With go4wind's packages from npm all 207 pass. The last one looks for a line that a plugin writes with `console.log()`, which go4wind shows since that day. With Tailwind's own packages one of them fails here, because its plugin for Vite gives a warning about source maps. The script for this is [`reference/tailwind4/whole-builds.mjs`](../../reference/tailwind4/whole-builds.mjs).

## Not measured

- **In a browser,** and in the dev servers of these projects. The edits above are in the plugin alone.
- **Windows and Macs,** as in [the first round](node-projects-2026-12-30.md#not-measured).
