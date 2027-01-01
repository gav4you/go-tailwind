# Where things stand

As of **1 January 2027**. This page is for whoever goes on from here, person or agent, without having been part of it so far. It says what is finished, what waits for what, and what comes next. [AGENTS.md](AGENTS.md) says how work is done here.

It gets old. Look at [the open pull requests](https://github.com/gav4you/go-tailwind/pulls) and [issues](https://github.com/gav4you/go-tailwind/issues) first, and change this page in the same pull request that changes what it says.

## In short

- **The CSS is Tailwind's.** `main` writes the same bytes as Tailwind 4.3.5 and 3.4.19, the newest releases, for all but a few recorded cases, and every check of `main` passes, but for [a test on Macs](#3-known-and-not-corrected). The random tests of each night find a rare difference now and then, see [below](#2-what-the-random-tests-found).
- **Nothing is published yet.** Versions 1.0.0 and 1.1.0 are ready and wait for the owner. What `main` has beyond them is for 1.2.0.
- **The goal since 27 December 2026** is everything that Tailwind has, and more. [The scorecard](research/scorecard/README.md) measures it, with an area for each kind of thing.
- **In work:** [Tailwind's other tools](#1-tailwinds-other-tools), the area with the largest hole. `go4wind canonicalize`, `go4wind sort` and `go4wind lsp`, the language server for editors, are finished. The upgrade from version 3 to 4 is being built. Beyond Tailwind's tools there are `go4wind mcp`, a server that AI assistants can ask about class names, `go4wind explain`, `find` and `theme`, which answer the same questions in a terminal, `go4wind docs`, which prints the documentation in one text for them, and [a skill](skills/go4wind/SKILL.md) that teaches them to use go4wind. Since 30 December [themes and design](research/scorecard/gaps.md#themes-and-design) are in work too, one gap after the other, each in a pull request of its own. What is finished is on the pages for [themes](docs/themes.md) and [long texts](docs/typography.md).
- **Finished on 30 December:** [Tailwind's known mistakes](research/scorecard/gaps.md#tailwinds-known-mistakes). `@import "go4wind/fixes.css"` corrects [43 of them](docs/fixes.md), and the other two are crashes that go4wind never had. When Tailwind releases one of these corrections, [these steps](research/tailwind-next.md#corrections-that-go4wind-has-already) are to be done.

If you start now: look at which pull requests were merged since, and bring [the scorecard](research/scorecard/README.md#how-to-go-on) and this page up to date for each. Then go on with [what comes next](#what-comes-next).

## Handover of 1 January 2027

`main` has not changed since 30 December (`83ab28d`). What is new since then is on branches.

**To review, in this order:**

1. **The upgrade from Tailwind 3 to 4,** `go4wind upgrade`, is finished on the branch [`claude/upgrade-3-to-4`](https://github.com/gav4you/go-tailwind/tree/claude/upgrade-3-to-4), and has no pull request yet. The seven mistakes that the first review found are corrected there since 1 January, and today's `main` is merged in. ["Where the review stands"](https://github.com/gav4you/go-tailwind/blob/claude/upgrade-3-to-4/NOTES.md#where-the-review-stands) in its notes says what changed, and what is still to do before it goes into `main`: to compare the pages in a real browser once more. That branch also brings the lines about the upgrade [below](#1-tailwinds-other-tools) up to date, which still say here that the work is not pushed.
2. **go4wind for Node,** as npm packages, comes on a branch of its own. It is not there yet.
3. **Faster builds with Vite** are in [#248](https://github.com/gav4you/go-tailwind/pull/248) since 1 January, as [one commit](https://github.com/gav4you/go-tailwind/commit/6346c424). A build for the browser and the server makes each stylesheet once in place of twice, as Tailwind's pull request 20810 does. GitHub has not run its checks on it, because #248 is in conflict with `main`.

**To merge, by the owner, in this order:** [#244](https://github.com/gav4you/go-tailwind/pull/244), [#245](https://github.com/gav4you/go-tailwind/pull/245), [#246](https://github.com/gav4you/go-tailwind/pull/246), and then [#320](https://github.com/gav4you/go-tailwind/pull/320). The first three are finished, and drafts until the owner says otherwise. They have today's `main` or fit it, all their checks pass, and all tests pass with the three together on `main`. Among themselves they can go in any order.

**#320 needs one line after #244.** Both add a name to the list `notEachNight` in `tools/releases/searches_test.go`, `postcss` and `tokens`. Keep both names.

**Versions 1.0.0 (`332152d`) and 1.1.0 (`13beb9c`) are ready and not published:** on 1 January there is no tag and no release. On that day `tools/publish/publish.sh check` ran on `main`: both versions and their add-ons can be installed from a copy of the repository, and build a stylesheet. [Below](#what-only-the-owner-can-do) is what has to stay as it is until then.

## Open pull requests

The owner merges, nobody else. All of them come from `main`.

| | What it does | Checks | What it waits for |
|---|---|---|---|
| [#244](https://github.com/gav4you/go-tailwind/pull/244) | Reads and writes CSS as PostCSS 8.5.35 does | pass | The owner's merge |
| [#245](https://github.com/gav4you/go-tailwind/pull/245) | Never empties the stylesheet while writing it | pass | The owner's merge |
| [#246](https://github.com/gav4you/go-tailwind/pull/246) | Reads plugins that put marks of their own on CSS nodes | pass | The owner's merge |
| [#320](https://github.com/gav4you/go-tailwind/pull/320) | Makes a theme of what a design program has saved: `go4wind theme -tokens` | pass | The owner's merge, after #244 |
| [#302](https://github.com/gav4you/go-tailwind/pull/302) | Finds text that has nearly the color of what is behind it | pass | It is a draft, and begun only: the rule for `go4wind check` is missing |
| [#290](https://github.com/gav4you/go-tailwind/pull/290) | A second port of the upgrade from version 3 to 4 | pass, in conflict now | Paused, and not to be merged as it is. Its recordings of Tailwind's tool are of use to check [the finished one](#handover-of-1-january-2027) with |
| [#248](https://github.com/gav4you/go-tailwind/pull/248) | Tailwind's corrections for version 4 that are not released yet | red on purpose, in conflict now | Tailwind's release after 4.3.5. Then [these steps](research/tailwind-next.md#on-the-day-of-the-release) |
| [#249](https://github.com/gav4you/go-tailwind/pull/249) | The same for version 3 | red on purpose, in conflict now | Tailwind 3.4.20, then the same steps |
| [#247](https://github.com/gav4you/go-tailwind/pull/247) | Keeps private sponsorships out of the logs of the workflow for sponsors | pass | An independent review, which `CLAUDE_REVIEW_SPONSOR_TRIAGE.md` on its branch describes, then the owner's merge. Only after versions 1.0.0 and 1.1.0 are out, because it changes a workflow |
| [#168](https://github.com/gav4you/go-tailwind/pull/168) | Copies this repository into another one after each change | passed on an older `main`, in conflict now | Whether the owner still wants it, and a secret that only the owner can add. Only after versions 1.0.0 and 1.1.0 are out, because it adds a workflow |

244, 245 and 246 merge into each other and into `main` without a conflict. 244 and 249 both change one recording, and [the steps](research/tailwind-next.md#on-the-day-of-the-release) say what to do about it. 248 is in conflict with `main` in 16 files, most of them in `tailwind4` and `go4wind`. [Its page](research/tailwind-next.md#on-the-day-of-the-release) says how the corrections and `main` belong together, and in the list `otherScripts` of `tools/releases/engines.go` the lines of both sides stay. 249 and `main` both change `testdata/random/tailwind3.json.gz`. Take the one of `main` and let `reference/fuzz/tailwind3.mjs` record it again with the new Tailwind. After each merge, take the numbers under `waiting` in the scorecard's data over into its scores.

## What only the owner can do

1. **Publish 1.0.0 and 1.1.0** with the button of the workflow `publish`. Nothing is missing for it: the repository has its name, `go4wind`, since 30 December, and the workflow's own check passed on that day. [RELEASING.md](RELEASING.md#next-versions-100-and-110) has the steps.
2. **Turn on the website:** GitHub Pages, from the branch `website`. It has finished files only. The program that makes them is not in this repository, so ask the owner for it. The site needs a new build on the day of the release, because it says that the install commands start to work then.
3. **Turn on private reports** of security problems, under Settings, which [SECURITY.md](SECURITY.md) asks for.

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

### 2. What the random tests found

[Issue 243](https://github.com/gav4you/go-tailwind/issues/243) has what the nights from 26 to 29 December found, each with the command that shows it again. With the open pull requests above all of it is corrected, or it was a matter of the comparison. ["Random input, every night"](NOTES.md#random-input-every-night) says what it was. A night that finds something new opens an issue like it.

### 3. Known and not corrected

- **`go4wind check` can pass on one computer and fail in a fresh copy.** It takes the classes of a stylesheet that git ignores, such as a finished one in `out/`, as proof that a class has CSS. Try it with a class that only such a file has.
- **The workflow `mac` has failed on `main` since the evening of 30 December,** in `TestThemeErrors`. In a folder such as `/tmp` or `/var`, which is a link to one in `/private` on a Mac, `go4wind theme` names a file wrong in its messages: `/privatein.css` in place of `in.css`. `said` in `go4wind/mcpserver.go` takes the folder out of a message before the one that it links to, and the second ends with the first. The other way round would be right. Versions 1.0.0 and 1.1.0 have neither the code nor the test.
- `list.split()` of PostCSS before about 8.4.19 treats escapes outside of quotes in another way.
- **With `-minify` a color can be another one than without,** as with Tailwind's own command, because Lightning CSS works out `color-mix()` and `oklch(from …)` in another way than browsers. `color-mix(in oklab, #3f3cbb 50%, black)` is `#121146` in Chrome, and with `-minify` a much stronger blue. `oklch(from #3f3cbb80 l c h)` is no longer half transparent. It is only so where the color is there as a number and not as a variable. "The theme in a program" in [NOTES.md](NOTES.md#the-theme-in-a-program) says what is different, and `mixLikeBrowsers` has it right.

### 4. After that

The lowest areas of [the scorecard](research/scorecard/README.md#the-scores). On the side of beating Tailwind the lowest is [themes and design](research/scorecard/gaps.md#themes-and-design), in work since 30 December, and then [the step from one version to the next](research/scorecard/gaps.md#from-one-version-to-the-next), which needs [the upgrade](#1-tailwinds-other-tools) first. What a theme can do beyond Tailwind's is behind `@import "go4wind/theme.css"`, and [tailwind4/NOTES.md](tailwind4/NOTES.md#a-theme-that-can-do-more) says why it is an import, and which forms the language server of Tailwind's extension can live with. [New CSS without classes](research/scorecard/gaps.md#new-css-without-classes) was the lowest, and has [a stylesheet](docs/extra-classes.md) now that fills most of its gaps. What is left there is hardly in any public project: "More classes" in [NOTES.md](NOTES.md) has the numbers. Look there before you add another class.

[Tailwind's known mistakes](research/scorecard/gaps.md#tailwinds-known-mistakes) are at 100%, and people go on reporting new ones. For another one: write the correction in both languages, in `tailwind4/` behind `corrected` and in `reference/tailwind4/fixes.patch`, record it again, and add a case to `TestFixes` and a line to [the page](docs/fixes.md). [The notes](tailwind4/NOTES.md#corrected-mistakes) say how the parts belong together.

## Branches

Only these are in use: `main`, those of the open pull requests, `claude/upgrade-3-to-4`, which has the upgrade, `research`, which has nothing that `main` lacks but has to stay for now, as said above, and `website`. The others are of pull requests that are merged or closed, and can go once both versions are out.
