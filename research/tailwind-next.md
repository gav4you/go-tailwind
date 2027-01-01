# Tailwind's next release

Tailwind has corrected about fifty things in version 4 and two in version 3 that it has not released yet. Those that change what go4wind has are ready in two pull requests. They wait, because until the release `main` has to match 4.3.5 and 3.4.19.

- **[#248](https://github.com/gav4you/go-tailwind/pull/248), branch `claude/tailwind-next`,** for the version after 4.3.5. Compared on 27 December 2026 with Tailwind's main branch at `e4b450a2` of 9 December, which was still the newest on 1 January 2027.
- **[#249](https://github.com/gav4you/go-tailwind/pull/249), branch `claude/tailwind3-next`,** for the version after 3.4.19. Version 3 releases separately, so merge it only when 3.4.20 is out.

Both have the `main` of 1 January 2027, with all that was merged on that day.

When both are merged, this page can go.

## On the day of the release

[tools/releases](../tools/releases/README.md) has the general steps, and files an issue on that day. For version 4, on the branch of #248:

1. **Compare Tailwind's changelog with the table below.** If Tailwind left something out, take its commit back with `git revert`. If there is something new, port it.
2. **Merge `main` into the branch, then run `go run ./tools/releases update <version>`** with Node 24. It installs the release, changes the version in the code and writes all recordings again, also those that the branch has from the development build.
3. **Run `go test ./...`,** in the root and in `go4windjs/`. A test that fails now means that the release is not the same as the development build was.
4. **Change the version in the documentation:** `git grep -F 4.3.5`. Leave it where it is part of a measurement with a date, as in most of `research/`. In `NOTES.md`, "What differs from @tailwindcss/webpack" has a line about `@variant` that npm's loader does right in the next version.
5. **Add the lines for the changelog** from below.
6. **Try addresses between two drives** on a real Windows computer ([20683](https://github.com/tailwindlabs/tailwindcss/pull/20683)): a stylesheet on `C:` that imports one on `D:` with `url(./a.png)` in it. So far that was only compared as text.
7. **Fit [the corrections](#corrections-that-go4wind-has-already)** behind `go4wind/fixes.css` to the release.
8. **Update [the scorecard](scorecard/README.md)** ("Keeping up") and [STATUS.md](../STATUS.md).
9. **Tell the owner that it can be merged,** when the checks pass. Until step 2 some are red, because they compare with 4.3.5: "Compare with Tailwind 4", "Node" and "Bun". That is expected.

For version 3 it is the same on the branch of #249, with `update 3.4.20`. Its red checks are "Compare with Tailwind 3" and "Node". Then also run `node export-flowbite.cjs` in `reference/`, because the list of the classes in Flowbite's scripts gets shorter by one.

If `main` is in conflict with one of the branches again:

- **Recordings** (`testdata/…json.gz`): take those of `main`. `update` writes them again. Before the release they have to be recorded with the development build, or with the two corrections put into npm's 3.4.19 by hand.
- **`tailwind4/`:** many functions of `main` belong to `fixes`, as in `f.isValidArbitrary(value)`, and some have one more argument on the branch. Keep both, as in `f.isValidArbitrary(value, false)`.
- **The list `otherScripts` in `tools/releases/engines.go`:** keep the lines of both.

Whoever has a plugin file for Vite, PostCSS or webpack from `go4wind` gets the corrections for these only by writing it again.

## Corrections that go4wind has already

`@import "go4wind/fixes.css"` corrects 43 mistakes of Tailwind 4.3.5, 38 of them as in pull requests that were open then ([CREDITS.md](../CREDITS.md#tailwind4-mit) lists these). [The notes](../tailwind4/NOTES.md#corrected-mistakes) say how that works. So with each release:

1. **Look which of them it has.** Tailwind's changelog names the pull requests, but some mistakes may be corrected in another one. `go run ./scorecard reports` ([how](scorecard/README.md#measure-it-again)) builds a small case for most of them.
2. **Take away the condition** in the Go code, such as `if f.corrected`: a search for the number finds it. What is behind it is for everybody now. What Tailwind has released can differ from the pull request, and then the release is right.
3. **Take its line out of [docs/fixes.md](../docs/fixes.md),** and its case out of `TestFixes` in `tailwind4/fixes_test.go`.
4. **Fit `reference/tailwind4/fixes.patch` to the release.** On the branch of #248 it fits `e4b450a2` already, so there is little to do if Tailwind released that. In a checkout of Tailwind at the new tag: `git apply --3way fixes.patch`, correct what is in conflict, drop what the release has, run Tailwind's own tests and its type check, and write the patch again with `git diff <tag> -- packages/tailwindcss`.
5. **Record what it gives:** `node fixes.mjs <checkout>` in `reference/tailwind4/`, with the release in `node_modules`. Until then `TestFixesRecorded` compares with the version before, and can fail.

If the time is short, a release can come out without steps 4 and 5: `go4wind` without the import has nothing to do with them.

## What was compared

- Before, 11 of 2,319 stylesheets in Tailwind's tests and 121 of 80,061 class names came out differently from the development build. Now none does, and none of 8,998 random stylesheets, 90,000 random class names, 2,659 random configs and 80,000 random texts.
- Of 152,702 class names, 913 have other CSS on the branch than on `main`. Each one changes in the commit of a correction.
- The plugins for Vite and PostCSS build 5,324 and 5,285 stylesheets, none different. The loader for webpack builds 4,766, and 11 of them differ, which Rsbuild builds with a Tailwind 4.3.5 of its own.
- There is no development build of version 3. So its two corrections were put into npm's 3.4.19 by hand: 12,000 random texts are the same, and 3,600 random projects but for the fifth digit of one color, which is so on `main` too.
- All of this ran with Node 22, not 24.

On 1 January 2027, with the new `main`:

- Tailwind's development build got the stylesheets and class names of all recordings again, and gives what the branch gives, also where `main` has new ones: shorter class names, and the places of rules in source maps.
- The corrections behind `go4wind/fixes.css` were put into `e4b450a2`, and `go4wind` with the import writes the same as that one. Of Tailwind's own 5,626 tests 96 fail with them, each because a correction changes what the test expects: 73 of them have the new condition of `hover:` in them.
- One of the corrections was half there already: `bg-inherit/50` makes no CSS in Tailwind's next version, but `text-[unset]/50` still does.

## Commits for version 4

| Commit | What it does | Tailwind's pull request |
|---|---|---|
| `faec6ae` | Test fixes that Tailwind has not released yet |  |
| `373632a` | Start relative selectors in a scope rule with its root | [20671](https://github.com/tailwindlabs/tailwindcss/pull/20671) |
| `002c2f4` | Read `/*` in an unquoted `url()` as part of the address | [20699](https://github.com/tailwindlabs/tailwindcss/pull/20699) |
| `800b6fe` | Let a CSS mixin in an apply rule have spaces in its arguments | [20725](https://github.com/tailwindlabs/tailwindcss/pull/20725) |
| `03c683d` | Match the names of math functions as a whole, in any case | [20727](https://github.com/tailwindlabs/tailwindcss/pull/20727) |
| `ebbf1ad` | Take abs() and sign() for math functions | [20716](https://github.com/tailwindlabs/tailwindcss/pull/20716) |
| `149a961` | Add no spaces around math signs in quoted text | [20615](https://github.com/tailwindlabs/tailwindcss/pull/20615) |
| `a57be80` | Ignore class names that would start a comment in the CSS | [20690](https://github.com/tailwindlabs/tailwindcss/pull/20690) |
| `f6b9de5` | Write a space before the value of an arbitrary gradient | [20690](https://github.com/tailwindlabs/tailwindcss/pull/20690) |
| `4af7518` | Ignore class names with `</style` in them | [20691](https://github.com/tailwindlabs/tailwindcss/pull/20691) |
| `fe04cbc` | Ignore values that end in a backslash | [20805](https://github.com/tailwindlabs/tailwindcss/pull/20805) |
| `837c0ca` | Ignore arbitrary properties whose name can't be one | [20813](https://github.com/tailwindlabs/tailwindcss/pull/20813) |
| `81c54fb` | Make no CSS for inherited colors with an opacity | [20679](https://github.com/tailwindlabs/tailwindcss/pull/20679) |
| `1775f3f` | Remove the class justify-baseline | [20721](https://github.com/tailwindlabs/tailwindcss/pull/20721) |
| `01c159b` | Take the padding of a container for a screen that is no breakpoint | [20523](https://github.com/tailwindlabs/tailwindcss/pull/20523) |
| `67bab04` | Find classes in Ruby that goes on over several lines in Haml | [20635](https://github.com/tailwindlabs/tailwindcss/pull/20635) |
| `80976d6` | Keep the whole address of a file on another drive of Windows | [20683](https://github.com/tailwindlabs/tailwindcss/pull/20683) |
| `91bfeba` | Keep what follows a ? or a # in an address as it is | [20803](https://github.com/tailwindlabs/tailwindcss/pull/20803) |
| `d0154f8` | Minify in webpack's production mode | [20723](https://github.com/tailwindlabs/tailwindcss/pull/20723) |
| `c2629e8` | Keep watching after a mistake with PostCSS | [20395](https://github.com/tailwindlabs/tailwindcss/pull/20395) |
| `a011beb` | Compare the Vite plugin with Tailwind's next version | [20678](https://github.com/tailwindlabs/tailwindcss/pull/20678), [20623](https://github.com/tailwindlabs/tailwindcss/pull/20623), [20810](https://github.com/tailwindlabs/tailwindcss/pull/20810) |
| `e63789b` | Share the class names between the environments of a build with Vite | [20678](https://github.com/tailwindlabs/tailwindcss/pull/20678) |
| `f5bd5e1` | Put what comes after the utilities together as Tailwind's next version does | [20680](https://github.com/tailwindlabs/tailwindcss/pull/20680), [20688](https://github.com/tailwindlabs/tailwindcss/pull/20688) |
| `65068f5` | Record what the fixes change |  |
| `4fd6c91` | Record the messages of the Vite plugin again |  |
| `6346c42` | Build each stylesheet once for all environments of a build with Vite | [20810](https://github.com/tailwindlabs/tailwindcss/pull/20810) |

The merge of `main` on 1 January 2027 comes after these. It also has `fixes.patch` and its recording for the next version.

A correction can be taken back with its commit. `65068f5`, `4fd6c91` and the merge have the recordings, so run step 2 after that.

## Commits for version 3

| Commit | What it does | Tailwind's pull request |
|---|---|---|
| `b2bfe9f` | Find variants with quotes behind other variants with Tailwind 3 | [20374](https://github.com/tailwindlabs/tailwindcss/pull/20374) |
| `50a8180` | Allow a minus before theme() in brackets with Tailwind 3 | [19928](https://github.com/tailwindlabs/tailwindcss/pull/19928) |
| `a6f45f6` | Record what the two fixes change |  |

The merge of `main` on 1 January 2027 comes after these, with two recordings made again.

## Nothing to do here

[The scorecard](scorecard/matching.md#keeping-up) counts the lines of the changelogs, each tried by itself. This list has Tailwind's pull requests, so the numbers are not the same.

- **Right already, tried:** [20692](https://github.com/tailwindlabs/tailwindcss/pull/20692), [20693](https://github.com/tailwindlabs/tailwindcss/pull/20693), [20694](https://github.com/tailwindlabs/tailwindcss/pull/20694), [20700](https://github.com/tailwindlabs/tailwindcss/pull/20700), [20736](https://github.com/tailwindlabs/tailwindcss/pull/20736), [20746](https://github.com/tailwindlabs/tailwindcss/pull/20746), [20762](https://github.com/tailwindlabs/tailwindcss/pull/20762), [20763](https://github.com/tailwindlabs/tailwindcss/pull/20763), [20446](https://github.com/tailwindlabs/tailwindcss/pull/20446), [20795](https://github.com/tailwindlabs/tailwindcss/pull/20795), [20623](https://github.com/tailwindlabs/tailwindcss/pull/20623).
- **Part of Tailwind's other tools:** shorter class names ([20697](https://github.com/tailwindlabs/tailwindcss/pull/20697), [20698](https://github.com/tailwindlabs/tailwindcss/pull/20698), [20715](https://github.com/tailwindlabs/tailwindcss/pull/20715), [20719](https://github.com/tailwindlabs/tailwindcss/pull/20719), [20720](https://github.com/tailwindlabs/tailwindcss/pull/20720), [20737](https://github.com/tailwindlabs/tailwindcss/pull/20737), [20756](https://github.com/tailwindlabs/tailwindcss/pull/20756)) and the upgrade ([20436](https://github.com/tailwindlabs/tailwindcss/pull/20436), [20745](https://github.com/tailwindlabs/tailwindcss/pull/20745), [20807](https://github.com/tailwindlabs/tailwindcss/pull/20807)). The first are in [#251](https://github.com/gav4you/go-tailwind/pull/251) already, and the others belong to [the upgrade](../STATUS.md#1-tailwinds-other-tools).
- **Not in go4wind:** a crash of a Node module on Windows ([20471](https://github.com/tailwindlabs/tailwindcss/pull/20471)) and types for TypeScript ([20708](https://github.com/tailwindlabs/tailwindcss/pull/20708)).
- **Only about speed in Tailwind:** [20680](https://github.com/tailwindlabs/tailwindcss/pull/20680) and [20688](https://github.com/tailwindlabs/tailwindcss/pull/20688). Two rare differences in the CSS come with them, and are in the branch.

## Lines for the changelog

- `go4wind` is at Tailwind <version>. Among its fixes: a class such as `bg-[red/*]` no longer comments out the rest of the stylesheet, `text-[abs(var(--size))]` sets the font size, `@apply --card(red, 2rem)` works, and `> .item` in a `@scope` is no longer lost when the CSS is minified. `justify-baseline` is gone, because browsers know no such value.
- With PostCSS and Tailwind 4, webpack goes on to watch after a mistake in a stylesheet. With `webpack --mode production` the CSS is minified. Vite builds the same CSS for the browser and the server, and only once. Write the plugin file again for these three.
- A class with `</style` in it is ignored, so that a program can put the stylesheet into a page safely.

## Seen on the way, not changed

- `go4wind -watch` goes on when its input closes. Tailwind's command ends then.
- A project with Tailwind's development build (`0.0.0-insiders…`) counts as one for version 3 when nothing else in it says 4.
- `go4wind check` now reports `[data-on='a'][data-b='c:d']` in a Go string as an unknown class, because Tailwind makes no CSS for it any more.
