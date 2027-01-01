# Where things stand

As of **30 December 2026**. This page is for whoever goes on from here, person or agent, without having been part of it so far. It says what is finished, what waits for what, and what comes next. [AGENTS.md](AGENTS.md) says how work is done here.

It gets old. Look at [the open pull requests](https://github.com/gav4you/go-tailwind/pulls) and [issues](https://github.com/gav4you/go-tailwind/issues) first, and change this page in the same pull request that changes what it says.

## In short

- **The CSS is Tailwind's.** `main` writes the same bytes as Tailwind 4.3.5 and 3.4.19, the newest releases, for all but a few recorded cases, and every check of `main` passes. The random tests of each night find a rare difference now and then, see [below](#3-what-the-random-tests-found).
- **Nothing is published yet.** Versions 1.0.0 and 1.1.0 are ready and wait for the owner. What `main` has beyond them is for 1.2.0.
- **The goal since 27 December 2026** is everything that Tailwind has, and more. [The scorecard](research/scorecard/README.md) measures it, with an area for each kind of thing.
- **In work:** [Tailwind's other tools](#1-tailwinds-other-tools), the area with the largest hole. `go4wind canonicalize`, `go4wind sort` and `go4wind lsp`, the language server for editors, are finished. The upgrade from version 3 to 4 is being built. Beyond Tailwind's tools there are `go4wind mcp`, a server that AI assistants can ask about class names, `go4wind explain`, `find` and `theme`, which answer the same questions in a terminal, `go4wind docs`, which prints the documentation in one text for them, and [a skill](skills/go4wind/SKILL.md) that teaches them to use go4wind. Since 30 December [themes and design](research/scorecard/gaps.md#themes-and-design) are in work too, one gap after the other, each in a pull request of its own. What is finished is on the pages for [themes](docs/themes.md) and [long texts](docs/typography.md).
- **Finished on 30 December:** [Tailwind's known mistakes](research/scorecard/gaps.md#tailwinds-known-mistakes). `@import "go4wind/fixes.css"` corrects [43 of them](docs/fixes.md), and the other two are crashes that go4wind never had. When Tailwind releases one of these corrections, [these steps](research/tailwind-next.md#corrections-that-go4wind-has-already) are to be done.
- **New: [Node projects](docs/node.md)** can use go4wind through packages for npm. They are built and tested, also on [eight large projects](research/data/real-node-projects-2026-12-30.md), and [not published](RELEASING.md#the-packages-for-npm). [What is left](#2-node-projects).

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
| [#168](https://github.com/gav4you/go-tailwind/pull/168) | Copies this repository into another one after each change | passed on an older `main`, in conflict now | Whether the owner still wants it, and a secret that only the owner can add |

244, 245 and 246 merge into each other without a conflict, and their tests pass together. 244 and 249 both change one recording, and [the steps](research/tailwind-next.md#on-the-day-of-the-release) say what to do about it. These are in conflict with `main` since 30 December: 244 and 246 in `CHANGELOG.md`, and 248 in `tools/releases/engines.go`, in the list `otherScripts`. Keep the lines of both sides. 249 and `main` both change `testdata/random/tailwind3.json.gz`. Take the one of `main` and let `reference/fuzz/tailwind3.mjs` record it again with the new Tailwind. After each merge, take the numbers under `waiting` in the scorecard's data over into its scores.

## What only the owner can do

1. **Publish 1.0.0 and 1.1.0** with the button of the workflow `publish`. Nothing is missing for it: the repository has its name, `go4wind`, since 30 December, and the workflow's own check passed on that day. [RELEASING.md](RELEASING.md#next-versions-100-and-110) has the steps.
2. **Turn on the website:** GitHub Pages, from the branch `website`. It has finished files only. The program that makes them is not in this repository, so ask the owner for it. The site needs a new build on the day of the release, because it says that the install commands start to work then.
3. **Open an account on npm** with the organization `go4wind`, and [publish the packages for npm](RELEASING.md#the-packages-for-npm), after the release on GitHub that they belong to.
4. **Turn on private reports** of security problems, under Settings, which [SECURITY.md](SECURITY.md) asks for.

**Until both versions are out, leave the branch `research` as it is, and don't merge `main` into it.** GitHub lets a workflow tag a commit only as long as some branch has the same workflows as that commit. `main` has one more since 26 December, and `research` is a branch that still has the old ones. For the same reason nobody changes `.github/workflows` on `main` until then. After that, `node-builds.yml` needs `make-bun-fixtures.mjs` beside `make-webpack-fixtures.mjs`, in the job that runs Node and in the one that runs Bun.

## What comes next

[How to pick](research/scorecard/README.md#how-to-go-on) has the rules. As things are, this is the order:

### 1. Tailwind's other tools

They are at 27.5% on [the scorecard](research/scorecard/matching.md#tailwinds-other-tools). Each needs the ones before it:

| | Tailwind's own | Size of the original | State |
|---|---|---:|---|
| **Shorten class names,** as in `mt-2 mb-2` to `my-2` | `canonicalize-candidates.ts` and three helpers | 5,200 lines | Finished. "Shorter class names" in [tailwind4/NOTES.md](tailwind4/NOTES.md) says how it works, how it was compared and where it differs on purpose |
| **Upgrade a project from version 3 to 4** | `packages/@tailwindcss-upgrade` | 6,000 lines | Begun on 28 December, on a branch that is not pushed yet. So ask the owner before you start with it. [Question 9](research/questions/009-which-changes-from-version-3-to-4-can-be.md) says where Tailwind's fails and what is safe |
| **Sort class names** in files | prettier-plugin-tailwindcss | small | Finished. "Sorted class names" in [NOTES.md](NOTES.md#sorted-class-names) says how it works, how it was compared and which lists it leaves alone |
| **A language server for editors** | @tailwindcss/language-server | 10,000 lines | Finished. "The language server" in [NOTES.md](NOTES.md#the-language-server) says how it works, how it was compared and where it differs on purpose. Visual Studio Code needs an extension to start it, and there is none: that takes a little JavaScript, and an account of the owner at Microsoft's marketplace |
| **Tailwind in the browser** | `packages/@tailwindcss-browser` | 340 lines | Open. go4wind runs there already, but is 3 MB to load, against 270 KB. [Question 67](research/questions/067-could-go4wind-run-in-the-browser-for-a-page-where.md) |

They are ports, so start from Tailwind's repository at the tag of the version that `main` matches, `v4.3.5`. Three small things belong to them: the functions of the design system for other programs, the places of class names in a file, which are only inside go4wind today (`internal/classfind`), and how long each step of a build took (`DEBUG=tailwindcss`).

### 2. Node projects

The owner asked for them on 29 December 2026, as "the best measure" of go4wind, and with one rule: [Go does the work, everywhere](AGENTS.md#what-it-is-for). [NOTES.md](NOTES.md#packages-for-npm) says how they work and which scripts to run after a change, and [question 139](research/questions/139-can-node-projects-use-go4wind-in-place-of-tailwind.md) what was measured. [Eight real projects](research/data/real-node-projects-2026-12-30.md) get the same CSS as with Tailwind, and so do Tailwind's own 207 test builds.

The work is on the branch `claude/go4wind-for-node`, for review, with `main` of 31 December (`83ab28d6`) in it. Merging it, and everything on npm, is the owner's.

**Not tried again on this version:** the eight real projects and the 207 test builds. They ran on the morning of 30 December, and what came into `main` from then on is in the packages now. `reference/npm/projects.mjs` runs the projects, and it installs and runs what they list, so ask the owner first on a computer that matters.

Left to do, the most useful first:

1. **32 recorded projects that differ in Node,** all made up, and recorded for `main` on 30 December. `reference/npm/link.mjs` shows them. In 12, a file changes a variable after it has exported it (`let n = 1; export { n }; n = 2`), and the files that import it keep the value of before. In 9, a file runs more often with Tailwind, because its loader lets Node try first. 9 are in `TestConfigs4` with `(corrected)` in their names, one is in `TestRandomProjects`, and one lists what a JSON file gives.
2. **Plugins that change the theme while they run.** go4wind doesn't see that when they run in Node. `tailwind.Twins` is the way to do it, and `changesTheme` in `internal/nodejs/recorded_test.go` has the 59 cases.
3. **The checks on GitHub.** [`reference/npm/jobs.yml`](reference/npm/jobs.yml) has the jobs for `node-builds.yml` that run all of this after each change, also on Windows. Put them there once 1.0.0 and 1.1.0 are out, because until then nothing in `.github/workflows` on `main` should change.
4. **`resolveConfig` in a web page** needs [one other import](docs/node.md#in-a-page), because Go can't run there. The other way would be a part of Tailwind in JavaScript, which only the owner can decide.

### 3. What the random tests found

[Issue 243](https://github.com/gav4you/go-tailwind/issues/243) has what the nights from 26 to 29 December found, each with the command that shows it again. With the open pull requests above all of it is corrected, or it was a matter of the comparison. ["Random input, every night"](NOTES.md#random-input-every-night) says what it was. A night that finds something new opens an issue like it.

### 4. Known and not corrected

- **`go4wind check` can pass on one computer and fail in a fresh copy.** It takes the classes of a stylesheet that git ignores, such as a finished one in `out/`, as proof that a class has CSS. Try it with a class that only such a file has.
- `list.split()` of PostCSS before about 8.4.19 treats escapes outside of quotes in another way.
- **With `-minify` a color can be another one than without,** as with Tailwind's own command, because Lightning CSS works out `color-mix()` and `oklch(from …)` in another way than browsers. `color-mix(in oklab, #3f3cbb 50%, black)` is `#121146` in Chrome, and with `-minify` a much stronger blue. `oklch(from #3f3cbb80 l c h)` is no longer half transparent. It is only so where the color is there as a number and not as a variable. "The theme in a program" in [NOTES.md](NOTES.md#the-theme-in-a-program) says what is different, and `mixLikeBrowsers` has it right.

### 5. After that

The lowest areas of [the scorecard](research/scorecard/README.md#the-scores). On the side of beating Tailwind the lowest is [themes and design](research/scorecard/gaps.md#themes-and-design), in work since 30 December, and then [the step from one version to the next](research/scorecard/gaps.md#from-one-version-to-the-next), which needs [the upgrade](#1-tailwinds-other-tools) first. What a theme can do beyond Tailwind's is behind `@import "go4wind/theme.css"`, and [tailwind4/NOTES.md](tailwind4/NOTES.md#a-theme-that-can-do-more) says why it is an import, and which forms the language server of Tailwind's extension can live with. [New CSS without classes](research/scorecard/gaps.md#new-css-without-classes) was the lowest, and has [a stylesheet](docs/extra-classes.md) now that fills most of its gaps. What is left there is hardly in any public project: "More classes" in [NOTES.md](NOTES.md) has the numbers. Look there before you add another class.

[Tailwind's known mistakes](research/scorecard/gaps.md#tailwinds-known-mistakes) are at 100%, and people go on reporting new ones. For another one: write the correction in both languages, in `tailwind4/` behind `corrected` and in `reference/tailwind4/fixes.patch`, record it again, and add a case to `TestFixes` and a line to [the page](docs/fixes.md). [The notes](tailwind4/NOTES.md#corrected-mistakes) say how the parts belong together.

## Branches

Only these are in use: `main`, those of the open pull requests, `research`, which has nothing that `main` lacks but has to stay for now, as said above, and `website`. The others are of pull requests that are merged or closed, and can go once both versions are out.
