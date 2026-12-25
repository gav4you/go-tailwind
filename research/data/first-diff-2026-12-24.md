# The first `git diff` after a build with `go4wind`

Measured on 2026-12-24 with go4wind from main at 996e3c4. 374 public Go projects publish 384 stylesheets that Tailwind wrote, and `go4wind` builds them ([how they were found](published-2026-12-24.md)). What would their people see in `git diff` after they ran `go4wind` in place of Tailwind for the first time?

    go run ./compare first DIR

The new stylesheet is minified if the old one is. The first line of the old one says which version of Tailwind wrote it.

## Results

230 stylesheets are not minified:

| Written by | Stylesheets | Nothing changes, or only the version's name | Half of them: changed lines in the diff | Lines of the file that are replaced |
|---|---:|---:|---:|---:|
| Tailwind 4.3.5, the newest | 2 | 2 | 0 | 0% |
| 4.3.0 to 4.3.4 | 15 | 0 | 72 | 6% |
| 4.0 to 4.2 | 51 | 0 | 710 | 18% |
| 3.4.15 to 3.4.17 | 20 | 12 | 2 | 0% |
| 3.4.14 | 6 | 0 | 169 | 3% |
| 3.1 to 3.4.13 | 134 | 0 | 284 | 14% |
| unknown | 2 | 0 | | |

154 are minified to one line or a few. There the diff only says that the file is another one, unless nothing changes:

- **All 8 that Tailwind 4.3.5 wrote stay as they are, byte for byte.** So for all 10 stylesheets of strangers from that version, minified or not, the first build with `go4wind` changes nothing.
- **6 of the 7 that Tailwind 3.4.19 wrote stay as they are too**, since main at e6ee741, where `go4wind` minifies for version 3 as Tailwind's own command does. The seventh is out of date: its pages have other classes than when it was built, and Tailwind's own command changes it in the same way, byte for byte.

**Only 17 of 384 come from the newest version.** For all others the first build with `go4wind` is also a step to a newer Tailwind, and that is what changes the file. For version 3 it is at least 220 lines from 3.4.13 or older, because the variables at the beginning and the way to write colours are different. The same diff comes from Tailwind's own command in its newest version, and `go4wind` doesn't say so.

## What this doesn't show

- Part of the changes are classes that people added or removed since they built the file the last time. 28 of 381 lack classes that their pages use.
- Nobody was asked what they think when they see it.
