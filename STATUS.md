# Where things stand

As of **30 December 2026**. This page is for whoever goes on from here, person or agent, without having been part of it so far. It says what is finished, what waits for what, and what comes next. [AGENTS.md](AGENTS.md) says how work is done here.

It gets old. Look at [the open pull requests](https://github.com/gav4you/go-tailwind/pulls) and [issues](https://github.com/gav4you/go-tailwind/issues) first, and change this page in the same pull request that changes what it says.

## In short

- **The CSS is Tailwind's.** `main` writes the same bytes as Tailwind 4.3.5 and 3.4.19, the newest releases, for all but a few recorded cases, and every check of `main` passes. The random tests of each night find a rare difference now and then, see [below](#2-what-the-random-tests-found).
- **Nothing is published yet.** Versions 1.0.0 and 1.1.0 are ready and wait for the owner. What `main` has beyond them is for 1.2.0.
- **The goal since 27 December 2026** is everything that Tailwind has, and more. [The scorecard](research/scorecard/README.md) measures it, with an area for each kind of thing.
- **In work:** [Tailwind's other tools](#1-tailwinds-other-tools), the area with the largest hole. `go4wind canonicalize` and `go4wind sort` are finished, and the language server for editors waits in #273. The upgrade from version 3 to 4 is being built. Beyond Tailwind's tools, a server that AI assistants can ask about class names waits in #274, and the documentation in one text for them in #275.

If you start now: look at which pull requests were merged since, and bring [the scorecard](research/scorecard/README.md#how-to-go-on) and this page up to date for each. Then go on with [what comes next](#what-comes-next).

## Open pull requests

The owner merges, nobody else. All of them come from `main`.

| | What it does | Checks | What it waits for |
|---|---|---|---|
| [#244](https://github.com/gav4you/go-tailwind/pull/244) | Reads and writes CSS as PostCSS 8.5.35 does | pass | The owner's merge |
| [#245](https://github.com/gav4you/go-tailwind/pull/245) | Never empties the stylesheet while writing it | pass | The owner's merge |
| [#246](https://github.com/gav4you/go-tailwind/pull/246) | Reads plugins that put marks of their own on CSS nodes | pass | The owner's merge |
| [#248](https://github.com/gav4you/go-tailwind/pull/248) | Tailwind's corrections for version 4 that are not released yet | red on purpose | Tailwind's release after 4.3.5. Then [these steps](research/tailwind-next.md#on-the-day-of-the-release) |
| [#249](https://github.com/gav4you/go-tailwind/pull/249) | The same for version 3 | red on purpose | Tailwind 3.4.20, then the same steps |
| [#247](https://github.com/gav4you/go-tailwind/pull/247) | Keeps private sponsorships out of the logs of the workflow for sponsors | pass | An independent review, which `CLAUDE_REVIEW_SPONSOR_TRIAGE.md` on its branch describes, then the owner's merge |
| [#254](https://github.com/gav4you/go-tailwind/pull/254) | Corrects the crash of `go4wind check` at classes such as `[color:red]/50` | pass | Whoever opened it calls it ready, then the owner's merge |
| [#272](https://github.com/gav4you/go4wind/pull/272) | Keeps pages and builds right while a front end changes, in Vite, webpack, esbuild and Bun | see there | The owner's merge |
| [#273](https://github.com/gav4you/go-tailwind/pull/273) | Adds `go4wind lsp`, which helps with class names in editors | see there | The owner's merge |
| [#274](https://github.com/gav4you/go-tailwind/pull/274) | Adds `go4wind mcp`, which answers AI assistants about class names | see there | #273, then the owner's merge |
| [#275](https://github.com/gav4you/go-tailwind/pull/275) | Adds `go4wind docs`, which prints the documentation, also in one text for AI assistants | see there | #274, then the owner's merge |
| [#168](https://github.com/gav4you/go-tailwind/pull/168) | Copies this repository into another one after each change | passed on an older `main`, in conflict now | Whether the owner still wants it, and a secret that only the owner can add |

244, 245 and 246 merge into each other without a conflict, and their tests pass together. 244 and 249 both change one recording, and [the steps](research/tailwind-next.md#on-the-day-of-the-release) say what to do about it. These are in conflict with `main` since 30 December: 244 and 246 in `CHANGELOG.md`, 248 in `tools/releases/engines.go`, in the list `otherScripts`, and 254 on this page. Keep the lines of both sides. 249 and `main` both change `testdata/random/tailwind3.json.gz`. Take the one of `main` and let `reference/fuzz/tailwind3.mjs` record it again with the new Tailwind. After each merge, take the numbers under `waiting` in the scorecard's data over into its scores.

## What only the owner can do

1. **Give the repository its name, `go4wind`.** Go can't install a version before that. [RELEASING.md](RELEASING.md#next-versions-100-and-110) has the rest.
2. **Publish 1.0.0 and 1.1.0** with the button of the workflow `publish`. The name is the only thing that it still misses, tried on 27 December.
3. **Turn on the website:** GitHub Pages, from the branch `website`. It has finished files only. The program that makes them is not in this repository, so ask the owner for it. The site needs a new build on the day of the release, because it says that the install commands start to work then.
4. **Turn on private reports** of security problems, under Settings, which [SECURITY.md](SECURITY.md) asks for.

**Until both versions are out, leave the branch `research` as it is, and don't merge `main` into it.** GitHub lets a workflow tag a commit only as long as some branch has the same workflows as that commit. `main` has one more since 26 December, and `research` is a branch that still has the old ones. For the same reason nobody changes `.github/workflows` on `main` until then. After that, `node-builds.yml` needs `make-bun-fixtures.mjs` beside `make-webpack-fixtures.mjs`, in the job that runs Node and in the one that runs Bun.

## What comes next

[How to pick](research/scorecard/README.md#how-to-go-on) has the rules. As things are, this is the order:

### 1. Tailwind's other tools

They are at 19.5% on [the scorecard](research/scorecard/matching.md#tailwinds-other-tools). Each needs the ones before it:

| | Tailwind's own | Size of the original | State |
|---|---|---:|---|
| **Shorten class names,** as in `mt-2 mb-2` to `my-2` | `canonicalize-candidates.ts` and three helpers | 5,200 lines | Finished. "Shorter class names" in [tailwind4/NOTES.md](tailwind4/NOTES.md) says how it works, how it was compared and where it differs on purpose |
| **Upgrade a project from version 3 to 4** | `packages/@tailwindcss-upgrade` | 6,000 lines | Begun on 28 December, on a branch that is not pushed yet. So ask the owner before you start with it. [Question 9](research/questions/009-which-changes-from-version-3-to-4-can-be.md) says where Tailwind's fails and what is safe |
| **Sort class names** in files | prettier-plugin-tailwindcss | small | Finished. "Sorted class names" in [NOTES.md](NOTES.md#sorted-class-names) says how it works, how it was compared and which lists it leaves alone |
| **A language server for editors** | @tailwindcss/language-server | 10,000 lines | Finished, and waits in #273. "The language server" in [NOTES.md](NOTES.md#the-language-server) says how it works, how it was compared and where it differs on purpose. Visual Studio Code needs an extension to start it, and there is none: that takes a little JavaScript, and an account of the owner at Microsoft's marketplace |
| **Tailwind in the browser** | `packages/@tailwindcss-browser` | 340 lines | Open. go4wind runs there already, but is 3 MB to load, against 270 KB. [Question 67](research/questions/067-could-go4wind-run-in-the-browser-for-a-page-where.md) |

They are ports, so start from Tailwind's repository at the tag of the version that `main` matches, `v4.3.5`. Three small things belong to them: the functions of the design system for other programs, the places of class names in a file, which are only inside go4wind today (`internal/classfind`), and how long each step of a build took (`DEBUG=tailwindcss`).

### 2. What the random tests found

[Issue 243](https://github.com/gav4you/go-tailwind/issues/243) has what the nights of 26 and 27 December found, each with the command that shows it again. The night of 28 December found nothing. What they found in how configs are read and how their files load is corrected. The most useful of the rest first:

1. **`go4wind check` crashes on the class `[a:0]/0`** with Tailwind 3. A build does not. #254 corrects it.
2. **A stylesheet for Tailwind 4 that stops the build** with "Custom media query … is not defined", where Tailwind builds it. It takes a `@custom-media` inside a rule, so it is rare.
3. **`go4windjs migrate` stops** at some made-up plugins. #246 corrects that.
4. **Only other bytes, with the same look:** source maps, a comment in an attribute selector, SVG images, a data URL with a letter that doesn't belong there, and rules for very old browsers.

Besides, the script that makes random folders, `reference/tailwind4/trees.mjs`, stops at line 180 with the seed 16407. That ends the part "scanner" of the nightly run, without a difference in go4wind.

### 3. Known and not corrected

- **`go4wind check` can pass on one computer and fail in a fresh copy.** It takes the classes of a stylesheet that git ignores, such as a finished one in `out/`, as proof that a class has CSS. Try it with a class that only such a file has.
- **A range in a pattern for the content,** such as `{1..3}`, [stops with an error](docs/limits.md) that says what to write.
- `list.split()` of PostCSS before about 8.4.19 treats escapes outside of quotes in another way.

### 4. After that

The lowest areas of [the scorecard](research/scorecard/README.md#the-scores). On the side of beating Tailwind these are [themes and design](research/scorecard/gaps.md#themes-and-design) and [Tailwind's known mistakes](research/scorecard/gaps.md#tailwinds-known-mistakes). [New CSS without classes](research/scorecard/gaps.md#new-css-without-classes) was the lowest, and has [a stylesheet](docs/extra-classes.md) now that fills most of its gaps. What is left there is hardly in any public project: "More classes" in [NOTES.md](NOTES.md) has the numbers. Look there before you add another class.

## Branches

Only these are in use: `main`, those of the open pull requests, `research`, which has nothing that `main` lacks but has to stay for now, as said above, and `website`. The others are of pull requests that are merged or closed, and can go once both versions are out.
