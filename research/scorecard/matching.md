<!-- Made from matching.json by go run ./scorecard write. Change it there. -->

# Matching Tailwind

How much of what Tailwind has go4wind has too. [How the scores are made](README.md#how-the-scores-are-made).

## CSS of version 4

**99.8%.** The same input gives the same bytes as Tailwind 4.3.5.

| Section | Score | Counted | What is missing | Work |
|---|---:|---|---|---|
| Class names | 100% | 336,085 of 336,085 class names with the same CSS |  |  |
| Tailwind's own stylesheets | 99.7% | 2,316 of 2,321 stylesheets in its tests | Five with plugins that only a JavaScript engine can run. The add-on builds three of them | medium |
| Finding class names | 100% | 73,818 of 73,818 texts, folders and patterns with the same class names found |  |  |
| Source maps | 100% | 6,475 of 6,475 stylesheets with the same map |  |  |

- **Class names** is at 100% when: every class name that was recorded gives the same CSS. Measured on 2026-12-27. How: `go test ./tailwind4`.
- **Tailwind's own stylesheets** is at 100% when: every stylesheet in its tests gives the same CSS. Measured on 2026-12-27. How: `go test ./tailwind4`.
- **Finding class names** is at 100% when: the same class names are found in every one. Measured on 2026-12-27. How: `go test ./tailwind4/scanner ./tailwind4`.
- **Source maps** is at 100% when: every map is the same. Measured on 2026-12-27. How: `go test ./tailwind4`.

## CSS of version 3

**100%.** The same input gives the same bytes as Tailwind 3.4.19.

| Section | Score | Counted | What is missing | Work |
|---|---:|---|---|---|
| Class names | 100% | 173,898 of 173,898 class names with the same CSS |  |  |
| Tailwind's own stylesheets | 100% | 561 of 561 stylesheets in its tests |  |  |
| Random projects and prefixes | 100% | 1,297 of 1,297 projects and prefix cases |  |  |

- **Class names** is at 100% when: every class name that was recorded gives the same CSS. Measured on 2026-12-27. How: `go test ./tailwind`.
- **Tailwind's own stylesheets** is at 100% when: every stylesheet in its tests gives the same CSS. Measured on 2026-12-27. How: `go test ./tailwind`.
- **Random projects and prefixes** is at 100% when: every one gives the same CSS. Measured on 2026-12-27. How: `go test ./tailwind`.

## Small files and older browsers

**100%.** `-minify`, `-optimize` and `-browsers` give the same bytes as the tools that Tailwind uses.

| Section | Score | Counted | What is missing | Work |
|---|---:|---|---|---|
| Minified, version 4 | 100% | 85,188 of 85,188 class names and stylesheets |  |  |
| Minified, version 3 | 100% | 4,702 of 4,702 stylesheets, images and projects |  |  |
| Older browsers | 100% | 83,815 of 83,815 class names and stylesheets |  |  |

- **Minified, version 4** is at 100% when: every one is the same. Measured on 2026-12-27. How: `go test ./internal/lightningcss ./tailwind4`.
- **Minified, version 3** is at 100% when: every one is the same. Measured on 2026-12-27. How: `go test ./tailwind`.
- **Older browsers** is at 100% when: every one is the same. Measured on 2026-12-27. How: `go test ./internal/lightningcss`.

## Configs and plugins

**94.4%.** What a project brings along in JavaScript, read without an engine for it.

| Section | Score | Counted | What is missing | Work |
|---|---:|---|---|---|
| Tailwind's own plugins | 100% | 5 of 5 plugins written in Go |  |  |
| Configs | 100% | 4,324 of 4,324 configs and projects with imports that give the same CSS |  |  |
| Plugins from npm, version 3 | 91.7% | 100 of 109 plugins that go4wind builds without the add-on | Seven do more than can be read without an engine, and two bring another Tailwind along. The add-on builds them. [The kinds](../../STATUS.md#configs-and-plugins-that-go-cant-read), the most common first | large |

- **Tailwind's own plugins** is at 100% when: each of them is part of go4wind. Measured on 2026-12-27. How: [docs/config.md](../../docs/config.md#plugins).
  - There: typography, forms, aspect-ratio, container-queries, line-clamp
- **Configs** is at 100% when: every one gives the same CSS, or the same error. Measured on 2026-12-27. How: `go test ./tailwind ./tailwind4`.
- **Plugins from npm, version 3** is at 100% when: each builds without the add-on, with the same CSS. Measured on 2026-12-27. How: [NOTES.md](../../NOTES.md#config-without-node).

## Real projects

**97.8%.** Public projects, built by Tailwind and by go4wind.

| Section | Score | Counted | What is missing | Work |
|---|---:|---|---|---|
| The same stylesheet, every night | 100% | 950 of 950 stylesheets of 896 public Go projects |  |  |
| Without the add-on | 99.3% | 1,335 of 1,344 stylesheets of public Go projects | Nine have a config or a plugin that needs an engine for JavaScript, see [the pain points](../../STATUS.md#configs-and-plugins-that-go-cant-read) | large |
| Without a change in the command | 96.8% | 653 of 674 projects whose own build command gives the same with go4wind in it | Fifteen need the add-on, five had a daisyUI of their own that go4wind reads since then, and one was taken for the wrong version | small |
| Popular projects outside Go | 98.9% | 732 of 740 stylesheets | Three configs ask another program for their folders, one plugin in TypeScript could not be read then, and four are no real cases | small |

- **The same stylesheet, every night** is at 100% when: no difference that nobody can explain. Measured on 2026-12-27. How: `research/bench/run.sh`, each night. Eight more differ on purpose, see [known.txt](../bench/known.txt).
- **Without the add-on** is at 100% when: every project builds without the add-on. Measured on 2026-12-26. How: [data/progress.md](../data/progress.md).
- **Without a change in the command** is at 100% when: every command works as it is. Measured on 2026-12-25. How: [Question 20](../questions/020-do-the-commands-that-go-projects-run-today-work.md).
- **Popular projects outside Go** is at 100% when: every one gives the same CSS. Measured on 2026-12-26. How: [data/front-ends-2026-12-26.md](../data/front-ends-2026-12-26.md#popular-projects-outside-go).

## Command and watch mode

**84.4%.** Everything that Tailwind's command can do.

| Section | Score | Counted | What is missing | Work |
|---|---:|---|---|---|
| Options and commands | 79.3% | 23 of 29 options of the commands build, init and canonicalize, and the timings of DEBUG | --postcss and four options of init in version 3, and how long each step takes | medium |
| Watching | 100% | 9 of 9 situations after which the stylesheet has to be right |  |  |

- **Options and commands** is at 100% when: each does the same as with Tailwind. Measured on 2026-12-29. How: The list below, against its code.
  - There: `-i`, `-o`, `--watch`, `--poll`, `--minify`, `--optimize`, `--cwd`, `--map`, `--silent`, `--help`, `-i` in version 3, `-o` in version 3, `--watch` in version 3, `--poll` in version 3, `--content`, `--minify` in version 3, `--config`, `--no-autoprefixer`, `--help` in version 3, `canonicalize`, `canonicalize --css`, `canonicalize --format`, `canonicalize --stream`
  - Missing: `--postcss` in version 3, `init --esm`, `init --ts`, `init --postcss`, `init --full`, the timings of `DEBUG=tailwindcss`
- **Watching** is at 100% when: right after every one. Measured on 2026-12-28. How: Nine cases with both commands: new, changed and deleted files, an import that was missing, files outside of the folder, a mistake and its repair.
  - There: a new class in a page, a new file, a deleted file, a class that is gone, an edited stylesheet, an import that was missing, a stylesheet outside of the folder, a config outside of the folder, a mistake and its repair

## Builds with Node

**95.3%.** Vite, webpack, Next.js, PostCSS and programs in Node, with go4wind behind them.

| Section | Score | Counted | What is missing | Work |
|---|---:|---|---|---|
| Plugins for Vite, PostCSS and webpack | 100% | 420 of 420 recorded cases with the same answer |  |  |
| Whole front ends | 99.6% | 315 of 316 front ends of real projects | One reads a compiled program with npm's plugin, which go4wind leaves out on purpose | small |
| In development | 100% | 277 of 277 front ends without a fault after eleven steps each |  |  |
| Installed in place of Tailwind | 100% | 22 of 22 small apps, one for each common tool, with only their package.json changed |  |  |
| Real Node projects | 100% | 8 of 8 large projects that are built with npm's packages of go4wind |  |  |
| Programs next to Tailwind | 91.6% | 11 of 12 programs that say the same: for Prettier, linters, editors, mail and React Native | twin.macro uses the inside of Tailwind's compiler | large |
| What other packages load | 98.5% | 895 of 908 packages on npm that find all that they load of Tailwind | 13 load more files of the inside of version 3, most of them rarely used | medium |
| Answers to programs in Node | 100% | 118,778 of 118,778 calls of Tailwind's functions with the same answer |  |  |
| Configs and plugins that run in Node | 98.6% | 5,752 of 5,830 recorded builds with the same CSS | 59 change the theme while a plugin runs, and 19 are odd | medium |
| The command of version 3 in Node | 100% | 47 of 47 ways to call it that write the same files |  |  |
| Types for TypeScript | 100% | 6 of 6 settings of TypeScript without an error that Tailwind's packages don't have |  |  |

- **Plugins for Vite, PostCSS and webpack** is at 100% when: every case gives the same. Measured on 2026-12-27. How: `go test ./go4wind`.
- **Whole front ends** is at 100% when: every one writes the same CSS files. Measured on 2026-12-26. How: [Question 85](../questions/085-do-the-front-ends-of-real-go-projects-build-the.md).
- **In development** is at 100% when: none shows a fault after a step. Measured on 2026-12-26. How: [Question 85](../questions/085-do-the-front-ends-of-real-go-projects-build-the.md).
- **Installed in place of Tailwind** is at 100% when: every one gets the same CSS. Measured on 2026-12-30. How: `reference/npm/apps.mjs`.
- **Real Node projects** is at 100% when: every one gets the same CSS files, and its linters say the same. Measured on 2026-12-30. How: `reference/npm/projects.mjs`, with [these results](../data/real-node-projects-2026-12-30.md). It installs and runs what the projects name, so the owner has to agree for others.
- **Programs next to Tailwind** is at 100% when: every one says the same. Measured on 2026-12-30. How: `reference/npm/programs.mjs`.
- **What other packages load** is at 100% when: every one finds all. Measured on 2026-12-30. How: `reference/npm/survey.mjs`.
- **Answers to programs in Node** is at 100% when: every answer is the same, or better on purpose, as six are. Measured on 2026-12-30. How: `reference/npm/calls.mjs`.
- **Configs and plugins that run in Node** is at 100% when: every one gives the same, or better on purpose, as 17 do. Measured on 2026-12-30. How: `reference/npm/link.mjs`.
- **The command of version 3 in Node** is at 100% when: every one writes the same. Measured on 2026-12-30. How: `reference/npm/commands.mjs`.
- **Types for TypeScript** is at 100% when: in every one. Measured on 2026-12-30. How: `reference/npm/types.mjs`.

## Tailwind's other tools

**27.5%.** What Tailwind has beside the compiler.

| Section | Score | Counted | What is missing | Work |
|---|---:|---|---|---|
| Shorten class names | 100% | 1,909 of 1,909 Tailwind's tests for it |  |  |
| Upgrade from version 3 to 4 | 0% | 0 of 347 Tailwind's tests for it | The whole tool. In work, on top of the one that shortens | large |
| Sort class names | 100% | 6 of 6 abilities |  |  |
| Editors | 87.5% | 7 of 8 abilities of its language server | The highlighting, which is a part of Tailwind's extension for Visual Studio Code and not of its server | medium |
| In the browser | 0% | 0 of 2 scripts that build in the page | It runs in a browser already, with 3 MB to load. Tailwind has 270 KB for version 4 | medium |
| For other programs | 42.8% | 6 of 14 functions of the design system | The parts of a class, and the CSS as a tree. `tailwind4.Editor` has the CSS of one class and the values of the theme | small |

- **Shorten class names** is at 100% when: all of its tests pass. Measured on 2026-12-29. How: Count of `canonicalize-candidates.test.ts` and `canonicalize.test.ts`.
- **Upgrade from version 3 to 4** is at 100% when: all of its tests pass, and every project that its tool can move moves here too. Measured on 2026-12-28. How: Count of the tests in `@tailwindcss-upgrade`.
- **Sort class names** is at 100% when: order of the class names; in HTML and templ; in Go and JavaScript; in functions; in `@apply`; spaces and duplicates removed. Measured on 2026-12-29. How: The list below, against its code.
  - There: the order of the class names, in HTML and templ, in Go and JavaScript, in functions such as `cn()`, in `@apply`, without spaces and duplicates
- **Editors** is at 100% when: suggestions; the CSS of a class; colors; problems; repairs; links to files; sorting; the CSS above a list. Measured on 2026-12-30. How: The list below, against its code.
  - There: problems while typing, suggestions, the CSS of a class under the mouse, colors next to class names, repairs for problems, links to files, sorting
  - Missing: highlighting of `@theme` and the like
- **In the browser** is at 100% when: a page can load go4wind in place of either script. Measured on 2026-12-28. How: The list below, against its code.
  - Missing: the script for version 4, the script for version 3
- **For other programs** is at 100% when: each has its counterpart in Go. Measured on 2026-12-30. How: Count of the functions in `design-system.ts`.
  - There: `getClassList`, `getVariants`, `getClassOrder`, `resolveThemeValue`, `canonicalizeCandidates`, `candidatesToCss`
  - Missing: `parseCandidate`, `parseVariant`, `compileAstNodes`, `printCandidate`, `printVariant`, `getVariantOrder`, `trackUsedVariables`, `candidatesToAst`

## Keeping up

**61%.** Tailwind's releases and corrections, and those of the packages that are part of go4wind.

| Section | Score | Counted | What is missing | Work |
|---|---:|---|---|---|
| Newest releases | 100% | 2 of 2 versions |  |  |
| Corrections that wait for a release | 46% | 23 of 50 corrections on its main branches | Three belong to the upgrade, which is missing. 94% with [#248](https://github.com/gav4you/go-tailwind/pull/248) and [#249](https://github.com/gav4you/go-tailwind/pull/249), not merged yet | large |
| Packages that are part of go4wind | 82.3% | 14 of 17 packages at their newest version | tailwind-scrollbar, tailwindcss-rtl and Flowbite. Projects with a newer one get theirs | small |

- **Newest releases** is at 100% when: both follow the newest release. Measured on 2026-12-28. How: `tailwind-releases.yml`, every day.
  - There: 4.3.5, 3.4.19
- **Corrections that wait for a release** is at 100% when: each is right in go4wind, or built. Measured on 2026-12-29. How: The unreleased notes of both branches, each tried. Three more need nothing.
- **Packages that are part of go4wind** is at 100% when: each is at the newest version, or a note says why not. Measured on 2027-01-01. How: [CREDITS.md](../../CREDITS.md).
  - There: tailwindcss, @tailwindcss/typography, @tailwindcss/forms, @tailwindcss/aspect-ratio, @tailwindcss/container-queries, @tailwindcss/line-clamp, daisyUI, lightningcss, tw-animate-css, shadcn, tailwindcss-animate, tailwind-merge, browserslist, PostCSS
  - Missing: tailwind-scrollbar, tailwindcss-rtl, Flowbite

## Tests

**94.1%.** How much of the code and of the behavior the tests watch.

| Section | Score | Counted | What is missing | Work |
|---|---:|---|---|---|
| go4wind's own code | 94.8% | 63,927 of 67,432 statements that run in the tests | Most of it is in the small tools and the examples. The two engines have 97.8 and 94.5% | medium |
| Code of the add-on go4windjs | 92.1% | 5,511 of 5,982 statements that run in the tests | 471, spread over all of it. Most stand in for parts of Node, PostCSS and `Intl` that no plugin in the tests asks for, or write rare configs with `migrate` | medium |
| Tailwind's tests of stylesheets | 96% | 1,517 of 1,579 tests | 62, mostly about the order of class names and the inside of the compiler | small |
| Tailwind's tests of whole builds | 100% | 207 of 207 tests, with those that a loop makes |  |  |
| Planted mistakes | 98% | 51 of 52 small mistakes in the two engines and the minifier that a test notices | One in the estimate of how much memory a plugin takes | small |

- **go4wind's own code** is at 100% when: every statement runs in a test. Measured on 2026-12-28. How: `go test -coverpkg=./... -coverprofile=c.out ./...`, then `go run ./scorecard cover c.out`.
- **Code of the add-on go4windjs** is at 100% when: every statement runs in a test. Measured on 2026-12-28. How: The same in `go4windjs`, which has modules of its own to download, see [how](README.md#measure-it-again).
- **Tailwind's tests of stylesheets** is at 100% when: each runs here as well. Measured on 2026-12-28. How: `node count-tests.mjs` for version 4, 983 of 1,034. For version 3, 534 of 545, the names in `testdata/tailwind3/tests.json.gz` against the tests in its repository.
- **Tailwind's tests of whole builds** is at 100% when: each passes with go4wind's packages from npm in place of Tailwind's. Measured on 2026-12-30. How: `reference/tailwind4/whole-builds.mjs`. It changes what ten of them expect, where go4wind differs [on purpose](../../NOTES.md#tailwinds-tests-of-whole-builds).
- **Planted mistakes** is at 100% when: every one that changes something is noticed. Measured on 2026-12-28. How: `research/mutate` with 60 changes and the seed 20261228. Seven did not compile, and one changes nothing.

## Getting and using it

**32.6%.** What stands between somebody and the first build.

| Section | Score | Counted | What is missing | Work |
|---|---:|---|---|---|
| Installing | 0% | 0 of 4 ways that work | All four are prepared. The repository has to get its new name first, and then a button is pressed. npm needs an account | small |
| Systems | 100% | 7 of 7 systems that Tailwind's program is made for |  |  |
| Documentation | 96.1% | 50 of 52 real questions that the pages answer | Two | small |

- **Installing** is at 100% when: `go install`, the programs to download, the website, and npm. Measured on 2026-12-30. How: Tried.
  - Missing: `go install`, the programs to download, the website, npm
- **Systems** is at 100% when: a program for each. Measured on 2026-12-28. How: `release.yml`.
  - There: Linux x64, Linux arm64, Linux x64 with musl, Linux arm64 with musl, macOS x64, macOS arm64, Windows x64
- **Documentation** is at 100% when: every one has an answer. Measured on 2026-12-25. How: [Question 98](../questions/098-does-go4wind-s-documentation-answer-the-questions.md).

## Speed and memory

**92.4%.** At least as fast as Tailwind, with no more memory.

| Section | Score | Counted | What is missing | Work |
|---|---:|---|---|---|
| Whole builds | 100% | 8 of 8 cases where go4wind is as fast or faster |  |  |
| In Node builds and with icon sets | 88.2% | 15 of 17 cases where go4wind is as fast or faster | The first build with a plugin that draws two whole icon sets, 1.8 s against 1.7 in the add-on, and in go4wind itself all icons of a set for a page that uses one, 1.8 s against 1.0 | large |
| With go4wind from npm | 95.4% | 21 of 22 small apps that build as fast or faster | Next.js with resolveConfig in its pages, 1% to 4% slower, because each process starts the program for it | small |
| In real Node projects | 100% | 24 of 24 first builds and edits of a main stylesheet that are as fast or faster |  |  |
| Memory | 100% | 8 of 8 cases where go4wind takes as much or less |  |  |

- **Whole builds** is at 100% when: in every case. Measured on 2026-12-28. How: Both commands, small and large projects, versions 3 and 4, with and without minify.
- **In Node builds and with icon sets** is at 100% when: in every case. Measured on 2026-12-30. How: Two tables in [NOTES.md](../../NOTES.md) with 15 cases, and two in [question 83](../questions/083-can-a-first-build-with-icon-sets-be-as-fast-as.md).
- **With go4wind from npm** is at 100% when: in every one. Measured on 2026-12-30. How: `RUNS=5 node reference/npm/apps.mjs`.
- **In real Node projects** is at 100% when: in every one. Measured on 2026-12-30. How: `RUNS=5 node reference/npm/projects-css.mjs`, with [these results](../data/real-node-projects-2026-12-30.md#tailwinds-own-part).
- **Memory** is at 100% when: in every case. Measured on 2026-12-28. How: Both commands, as above.

## Left out

These can't sensibly reach 100%, so they count for nothing:

- **Plugins for PostCSS inside the build of version 3 (`--postcss`):** They are JavaScript of any kind. The packages for npm run them in Node. Without npm, go4wind imports files and adds prefixes itself, which is what most of them are for, and the option counts as missing.
- **Tests of the inside of its compiler:** About 2,100 tests of functions in JavaScript that have no counterpart here. What they are for shows in the CSS.
