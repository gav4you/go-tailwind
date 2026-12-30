# Scorecard

How far go4wind is, one area at a time. go4wind is to have everything that Tailwind has, and more. So there are two sides, and they are never added up, because one that is far ahead would hide what the other lacks:

- **[Matching Tailwind](matching.md):** how much of what Tailwind has go4wind has too.
- **[Beating Tailwind](gaps.md):** how many of the things that people miss in Tailwind go4wind gives them.

An area is something to work on for a while and then leave behind at 100%, or as close to it as it goes. Pick one, and [this is how to go on](#how-to-go-on).

## The scores

"Before" is the score of the last time that they were recorded. "With what waits" counts pull requests that are built and not merged yet.

<!-- scores -->

### Matching Tailwind: 81.9%

| Area | Score | Before | With what waits | Weakest section |
|---|---:|---:|---:|---|
| [CSS of version 4](matching.md#css-of-version-4) | 99.8% | 99.8% |  | Tailwind's own stylesheets, 99.7% |
| [CSS of version 3](matching.md#css-of-version-3) | 100% | 100% |  | none |
| [Small files and older browsers](matching.md#small-files-and-older-browsers) | 100% | 100% |  | none |
| [Configs and plugins](matching.md#configs-and-plugins) | 94.4% | 94.5% |  | Plugins from npm, version 3, 91.7% |
| [Real projects](matching.md#real-projects) | 97.8% | 97.8% |  | Without a change in the command, 96.8% |
| [Command and watch mode](matching.md#command-and-watch-mode) | 84.4% | 84.4% |  | Options and commands, 79.3% |
| [Builds with Node](matching.md#builds-with-node) | 99.7% | 99.7% |  | Whole front ends, 99.6% |
| [Tailwind's other tools](matching.md#tailwinds-other-tools) | 27.5% | 12.6% |  | Upgrade from version 3 to 4, 0% |
| [Keeping up](matching.md#keeping-up) | 60% | 60% | 87.2% | Corrections that wait for a release, 46% |
| [Tests](matching.md#tests) | 94.1% | 71.5% |  | Code of the add-on go4windjs, 92.1% |
| [Getting and using it](matching.md#getting-and-using-it) | 32.6% | 32.6% |  | Installing, 0% |
| [Speed and memory](matching.md#speed-and-memory) | 92.1% | 75% |  | In Node builds and with icon sets, 88.2% |

### Beating Tailwind: 42.5%

226 gaps are on the list, made on 2026-12-28. go4wind fills 110 of them. The list can never be complete.

| Area | Score | Before | With what waits | Weakest section |
|---|---:|---:|---:|---|
| [New CSS without classes](gaps.md#new-css-without-classes) | 39.6% | 0.8% |  | States and conditions, 14.2% |
| [Tailwind's known mistakes](gaps.md#tailwinds-known-mistakes) | 5% | 5% |  | Colors, shadows and gradients, 0% |
| [Finding class names](gaps.md#finding-class-names) | 62.5% | 62.5% | 73.6% | Files that should not be read, 50% |
| [Telling you what is wrong](gaps.md#telling-you-what-is-wrong) | 74.3% | 52% |  | Pages that some people cannot use, 63.3% |
| [Building and watching](gaps.md#building-and-watching) | 44.2% | 36.1% | 45.4% | What a build can write, 16.6% |
| [Writing and sharing classes](gaps.md#writing-and-sharing-classes) | 32.9% | 12.5% |  | Shorter to write, 27.2% |
| [Themes and design](gaps.md#themes-and-design) | 2.7% | 2.7% |  | Colors and tokens, 0% |
| [Where the CSS is used](gaps.md#where-the-css-is-used) | 33.3% | 16.6% |  | Mails, pictures and terminals, 0% |
| [Safe and everywhere](gaps.md#safe-and-everywhere) | 38.8% | 38.8% |  | Getting it, 12.5% |
| [Editors and AI assistants](gaps.md#editors-and-ai-assistants) | 62.5% | 17.3% |  | Editors, 50% |
| [Go apps](gaps.md#go-apps) | 89.2% | 83.9% |  | Serving and working, 85.7% |
| [From one version to the next](gaps.md#from-one-version-to-the-next) | 25% | 25% |  | The step from 3 to 4, 0% |
<!-- /scores -->

[history.csv](history.csv) has all scores since the first ones, of 28 December 2026.

## How the scores are made

- **A section** counts one thing, and its score is how much of it is there: 653 of 674 projects are 96.8%. Nothing is estimated. What nobody has measured says so, with what would measure it, and counts for nothing.
- **An area** lies halfway between the average of its sections and the weakest of them. With three sections at 100% and one at 0% it is 37.5% and not 75%, so that many small things that are done can't hide a large one that is missing.
- **A side** is the average of its areas. Read it together with its weakest area.
- **100% is all of it.** Scores are rounded down, so 99.9% never shows as 100%.
- **What can't sensibly reach 100%** is left out, and [both](matching.md#left-out) [pages](gaps.md#left-out) say what and why.

For the gaps there are three more rules:

- go4wind fills a gap, which counts as 1, in part, which counts as a half, or not at all.
- **A gap about many counts more than one about few.** It counts 3 times with 50 votes, a tenth of the projects that were looked at, or a tool with 5,000 stars that people use because of it. It counts twice with 20 votes, 3 of 100 projects or 1,000 stars. All others count once, also when nobody has counted. The largest number decides.
- **A solution that changes the CSS** which go4wind shares with Tailwind is marked with "switch". That the CSS is the same, byte for byte, is what everybody can check about go4wind, so such a solution is something that people switch on. Without the switch nothing changes.

The list of gaps can never be complete. It says when it was made and where each gap comes from.

## How to go on

**Pick the next area** by three things, in this order:

1. Whether somebody misses it: the column "Counts" in [gaps.md](gaps.md), and on the side of Tailwind each thing that its own command or tools do and go4wind doesn't.
2. What it unlocks. The tool that shortens class names, for example, is needed by the upgrade, the sorting, a language server and repairs.
3. The work. Several small ones in one area are worth more than one in each.

Then look into [the questions](../README.md), whether one of them has measured it already, and into `NOTES.md` for what was tried before.

**A score goes up when all of this is true:**

- It is merged into `main`. What waits in a pull request goes into `waiting`.
- A test would fail without it. For something that Tailwind has too, the test compares with what Tailwind writes, for all of its own test cases that there are.
- Somebody can find it in `docs/`, and `NOTES.md` says how it was checked.
- For a solution with a switch, a test shows that nothing changes without the switch.

A score also goes down: when Tailwind has something new, when a new gap is found, or when a number turns out to be wrong. That is no failure, and leaving it as it was would be one.

**Update afterwards:**

1. The numbers in [matching.json](matching.json), with the day in `measured`, or the gap in [gaps.json](gaps.json).
2. The scores and the tables, in `research/`:

       go run ./scorecard record
       go test ./scorecard

   The test fails when a table is older than its data, when a score has changed and `history.csv` doesn't know it, and when a gap has no source.
3. The question in [the log](../README.md), if there is one, with the new decision.

Two pull requests that both change a score are in conflict here, in `README.md` and `history.csv`. When you merge `main` into your branch, take its version of both and make them new:

    git checkout --theirs research/scorecard/README.md research/scorecard/history.csv
    (cd research && go run ./scorecard record)

`go run ./scorecard json` prints everything with its scores, for a page or another tool.

## Measure it again

`matching.md` says for each section how it was counted. Most of the numbers are the recorded cases that the tests compare, and [NOTES.md](../../NOTES.md#how-it-is-checked) has the full list with the versions. This is what takes more than a test:

- **The code that the tests run.** In the root of the repository, then in `research/`:

      go test -count=1 -coverpkg=./... -coverprofile=/tmp/cover.out ./...
      go run ./scorecard cover /tmp/cover.out

  It says so for each package too. `go tool cover -func` shows less than there is, because each package's tests count apart in such a profile.

  The add-on is a module of its own, so it is measured by itself. It needs Go 1.26 or newer, and the first run downloads the seven modules that its `go.mod` names, such as the JavaScript engine. The tests take about 40 seconds, need no Node, and change nothing outside of temporary folders. In `go4windjs/`, then in `research/`:

      go test -count=1 -coverpkg=./... -coverprofile=/tmp/js.out ./...
      go run ./scorecard cover /tmp/js.out

  On 28 December 2026 all of them passed, on Linux with Go 1.27.5 and without Node. [matching.md](matching.md#tests) has the numbers.
- **Planted mistakes.** `go run ./mutate -n 20 -cover /tmp/cover.out COPY PACKAGE TESTS...` changes the code in 20 places, one at a time, and says which change no test notices. Look at each of those: some change nothing. [Question 95](../questions/095-would-the-tests-notice-a-mistake-in-one-of-the.md) has a longer run.
- **Tailwind's own tests.** `reference/tailwind4/` and `reference/harvest-tailwind-tests.cjs` record the stylesheets in them. For version 4, `node scorecard/count-tests.mjs` counts the tests, with those that a loop makes, and how many of them are recorded; its first lines say what it needs. For version 3, count them in `tests/` of its repository, against the names in the record. Version 4's tests of whole builds are in `integrations/`, and `reference/tailwind4/whole-builds.mjs` runs them with `go4wind`. Its first lines say what it needs too.
- **Corrections that wait for a release.** The part "Unreleased" in Tailwind's `CHANGELOG.md`, on the branch of version 4 and on that of version 3. Each entry comes with a test, and that is tried in go4wind.
- **Speed and memory.** The same small project and one with 2,000 files, with both commands. The small one nine times and the large one three times, and the middle one counts. The CSS has to be the same.

**The gaps** come from these places, all of them public:

- Tailwind's open [issues](https://github.com/tailwindlabs/tailwindcss/issues) and [pull requests](https://github.com/tailwindlabs/tailwindcss/pulls), and those of its extension for editors, typography, forms and the plugin for Prettier. The small cases in [reports.json](reports.json) show 53 of these reports. This builds each with both commands and names the cases where the two differ, or stop with an error:

      go run ./scorecard reports node_modules/.bin/tailwindcss go4wind

  As long as a case is not named, both write the same CSS. When a new version of Tailwind corrects one, it shows up here.
- The [ideas](https://github.com/tailwindlabs/tailwindcss/discussions/categories/ideas?discussions_q=is%3Aopen+category%3AIdeas+sort%3Atop) with the most votes, down to 20 votes.
- [MDN's data](https://github.com/mdn/browser-compat-data) about what browsers can do, next to the properties that Tailwind's classes set. Of 440 properties that all browsers have, 263 have a class.
- Tools that people use next to Tailwind, with their stars on GitHub.
- [The questions](../README.md) about public Go projects.

## What the scores don't show

- **Rare differences.** The sections about CSS count recorded cases, and all of these are right. The random tests of each night try new ones, and find a difference now and then. [STATUS.md](../../STATUS.md#2-what-the-random-tests-found) has what is open.
- **Gaps that nobody has reported.** A gap is on the list when there is a source for it.

## Decisions

- **Everything that Tailwind has, and more** (27 December 2026). Until then go4wind built what enough Go projects would gain from, and the questions decided against an upgrade tool, a command that sorts and a language server. Now they are missing pieces like others. What the questions found out about them still holds, and says what to do better than Tailwind's own.
- **Two sides, never added up** (27 December 2026), because they answer two questions: can I switch without losing anything, and what do I gain?
- **What Tailwind corrects gets corrected here** (27 December 2026), for version 3 too. A correction comes out when Tailwind releases it, because until then the bytes would differ.
- **Other CSS only with a switch** (27 December 2026), see [above](#how-the-scores-are-made).
- **The weakest section counts for half of an area** (28 December 2026). An average alone would have given "Tests" 87%, while 84 of Tailwind's 190 tests of whole builds had never been tried.
