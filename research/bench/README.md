# Real projects, every night

[`projects.csv`](projects.csv) names 896 public Go modules that make their styles with Tailwind. They have 958 stylesheets that Tailwind can build from the files in the module. [`run.sh`](run.sh) builds them all with Tailwind, `go4wind` and `go4windjs`, as they are and minified, and compares the results byte for byte:

    research/bench/run.sh /tmp/bench /tmp/results

GitHub does so [every night](../../.github/workflows/nightly.yml), and for any branch on which you start that workflow. The page of each run has the numbers. What differs and is not in [`known.txt`](known.txt) goes into an issue, together with what random input finds.

The same run then builds them with `go4wind` on Windows, and compares with what Tailwind wrote on Linux.

To see where one stylesheet differs, or to build it again after a change:

    cd research
    go run ./compare diff -ref tailwind.min -got go4wind.min -only templui_templui -n 10 /tmp/bench/4
    go run ./compare build -tool go4wind.min -program "go4wind -no-libraries -minify" -only templui_templui /tmp/bench/4

## The upgrade from Tailwind 3 to 4

[`upgrade.sh`](upgrade.sh) moves those of the projects that have Tailwind 3 to Tailwind 4 with `go4windjs upgrade`, without changing them, and counts how many come through and how many look as before:

    research/bench/upgrade.sh /tmp/bench

It needs what `run.sh` has downloaded. To compare with Tailwind's own tool, run that first with [`upgrade-real.mjs`](../../reference/tailwind4/upgrade-real.mjs), whose first lines say how, and then `TestUpgradeTheirs` in `go4wind`, which works out how the projects look after it.

## What to know

- **It runs strangers' programs.** Configs and plugins are programs, and Tailwind and `go4windjs` run them. So `run.sh` runs the builds without network and as a user without rights. `go run ./compare build` alone doesn't.
- **The projects** are the ones that [the survey](../data/setup-2026-12-24.md) found, in the versions of that day. Two are left out, because their patterns read all other projects too. None of their files are in this repository.
- **Tailwind, daisyUI and the other plugins that are ported to Go** come in the versions of [`reference/package.json`](../../reference/package.json) and [`reference/tailwind4/package.json`](../../reference/tailwind4/package.json), so an update of an engine changes them here too. The rest are in `v3` and `v4`.
- **Whoever changes on purpose what an engine writes** adds the stylesheets that differ since then to `known.txt`, and says why.
