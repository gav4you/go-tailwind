# What companies check before they add a Go module

Question: what do the written rules ask for, and how does go4wind do in them today?

The rules are those of the Open Source Security Foundation (its [guide](https://github.com/ossf/wg-best-practices-os-developers/blob/main/docs/Concise-Guide-for-Evaluating-Open-Source-Software.md) has 36 points), of [Kubernetes](https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/vendor.md), [GitLab](https://gitlab.com/gitlab-org/gitlab/-/blob/master/doc/development/go_guide/_index.md) and the [Cloud Native Computing Foundation](https://github.com/cncf/foundation/blob/main/policies-guidance/allowed-third-party-license-policy.md). go4wind was measured on 24 December 2026 at `e789111`, before its first release.

## In order

| What they ask | go4wind |
|---|---|
| Does it bring other modules along? (three of the four) | None. `go.mod` has no `require`. The add-on `go4windjs` has 4, and 3 behind them |
| Licence (all four) | Apache-2.0, and MPL-2.0 for the minifier. What comes into an app is in the README, and `NOTICE` has all texts. The CNCF takes Apache-2.0 without a review. MPL-2.0 is not on its list, so a program with `go4wind` inside needs an exception there, and one with `go4windhttp` or `go4windmerge` does not |
| Is it the original, or a fork? Is there one with nearly the same name? | The original. No other project on GitHub has `go4wind` in its name |
| Tests that run by themselves, and what they reach | On every change, on Linux, Windows and ARM, a few times a day on Macs, and each week on three BSDs and more processors. They reach 95.4% of the statements. Each night 958 stylesheets of public projects are compared with Tailwind's |
| Known weaknesses | None: `govulncheck` finds nothing. It runs on `main` and each week |
| Static analysis | CodeQL runs on `main` and each week. `staticcheck` has 12 remarks, and 6 of them are functions that nobody calls. `gosec` has 842: 750 of them are about writes into memory, which can't fail. None of the others that I read is a weakness |
| Is the interface stable? | [A list](../../tools/api/v1.txt) of everything that version 1 keeps, and a test that fails when something in it changes |
| What does it do on a computer? Does it start or send something? | See below |
| Does it do work as soon as it is imported (`init`)? | 0.1 ms for `go4windhttp` and `go4windmerge`, 0.7 ms for `go4wind` |
| Unfinished places | 1 `TODO` in 120,000 lines |
| Are the releases signed? | The programs will be, with GitHub's attestations. There is no release yet |
| Are the tools of the build pinned? | All actions by their hash, with rights to read only |

Google's [capslock](https://github.com/google/capslock) follows all calls and lists what a package is able to do:

| Package | Network | Start programs | Files | Unsafe memory, C, system calls |
|---|---|---|---|---|
| `go4windmerge` | no | no | no | no |
| `go4windhttp` | answers requests | no | no | no |
| `tailwind`, `tailwind4` | no | no | yes | no |
| `go4wind` and the command | no | `go list` | yes | no |

This agrees with what the documentation promises about [projects that you don't trust](../../docs/limits.md#projects-you-dont-trust).

## Missing, and small

| What they ask | go4wind | What it takes |
|---|---|---|
| **Is there a way to report a weakness?** (the foundation's guide, and its scorecard) | No. There is no `SECURITY.md`, and GitHub's private reports are switched off. The only way is a public issue | One file and one setting |
| **What happens if it is given up?** | The README doesn't say. The answer is better than for most modules: go back to Tailwind's own command. The stylesheet, the config and the classes are Tailwind's, so it writes the same bytes from them. Only component libraries from Go modules need a line with `@source` then | One sentence |
| Signed releases, for the scorecard | It only looks for a signature file next to the programs, and doesn't know GitHub's attestations. So signed releases would count as not signed | The file that `actions/attest` writes, added to the release |
| Known weaknesses, for the scorecard | It also reads the lock files of the tests. The npm packages that go4wind is compared with have 6 (`postcss-selector-parser`, `css-what`, `domutils`). The plugins of Tailwind and Iconify need these versions | A file `osv-scanner.toml` next to each, with the reason |

Of the 200 most popular Go projects, 144 have a `SECURITY.md`, 119 of their own and 25 for their whole organization. Half of these have fewer than 170 words. 60 point to GitHub's private reports, and 75 name a mail address. templ, gomponents, templUI, Hugo, chi, echo, fiber and Wails have one. Tailwind, daisyUI, esbuild, lightningcss, tdewolff/minify, tailwind-merge-go, gotailwind and gin don't.

## What only time can change

| What they ask | go4wind |
|---|---|
| More than one maintainer | One |
| Age, and use by others | 4 days old. No stars, no known users |
| Changes that another person has read | None |
| Best practices badge | None. The owner can fill in the form |

The commits say openly that nearly all code was written by Claude, an AI, and merged by the owner. In a survey by Cloudsmith, 59% said in 2025 that they look more closely at packages that an AI has made. Cloudsmith sells tools for that, and I could only read a summary.

## The scorecard

The [scorecard](https://github.com/ossf/scorecard) of the same foundation gives a number from 0 to 10, which [deps.dev](https://deps.dev) shows for every Go module. Its program ran on the files of the repository. What it needs GitHub or the internet for was worked out by hand from [its rules](https://github.com/ossf/scorecard/blob/main/docs/checks.md).

| Check | Weight | After 1.0.0 as it is | With the small things |
|---|---:|---:|---:|
| Workflows without dangerous patterns | 10 | 10 | 10 |
| No programs in the repository | 7.5 | 10 | 10 |
| Updates of dependencies | 7.5 | 10 | 10 |
| Rights of the workflows | 7.5 | 10 | 10 |
| Known weaknesses | 7.5 | 4 | 10 |
| Protected branch | 7.5 | 3 | 3 |
| Signed releases | 7.5 | 0 | 10 |
| Read by another person | 7.5 | 0 | 0 |
| Maintained (0 until it is 90 days old) | 7.5 | 0 | 0 |
| Static analysis | 5 | 10 | 10 |
| Random input | 5 | 10 | 10 |
| Pinned dependencies | 5 | 9 | 9 |
| Security policy | 5 | 0 | 10 |
| Tests on each change | 2.5 | 10 | 10 |
| Licence | 2.5 | 10 | 10 |
| Contributors | 2.5 | 0 | 0 |
| Badge | 2.5 | 0 | 0 |
| **Together** | | **5.7** | **7.4** |

After 90 days it is 8.2, because the point about maintenance begins to count.

## What this doesn't show

- capslock can't follow every call that goes through an interface or a function value.
- The rules are what is written down. How often somebody really goes through them, nobody has measured. In the Go survey of 2025, people named activity, quality, recent use and the organizations behind a module.
- The scorecards of similar projects couldn't be read from here.
