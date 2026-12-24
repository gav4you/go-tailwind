---
id: 20
question: Do the commands that Go projects run today work when gotw takes the place of tailwindcss?
status: closed
reach: 5
impact: 5
effort: 2
from: question 7
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Now they do. At first gotw took all options in 39% of 798 projects, and stopped in the rest, nine in ten because of --minify. It has the options since, and 97% of 674 projects get the same stylesheet when only the program's name changes.
reopen: Someone has to change more than the name, and not because of a plugin that is a program.
---

## Measured

[data/commands-2026-12-24.md](../data/commands-2026-12-24.md) (S95), on the published state of 798 public Go projects that run Tailwind's command:

- `gotw` knows all options in 208 of 481 projects with version 3 and in 105 of 317 with version 4.
- 436 projects (55%) minify with `--minify` or `-m`. `gotw` stops: "flag provided but not defined: -minify". This option alone would take it from 39% to 85%, and all names of Tailwind's options together to 96%.
- 57 write `tailwindcss build …`. `gotw build …` ignores the options behind the word, prints a stylesheet to the terminal and ends without an error.
- 20 write `--input` or `--output` in full, 19 `--watch=always`, 12 `--config`. All stop.
- 9 give `--clean`, which Tailwind never had. It ignores options that it doesn't know, in both versions.
- For version 4 the minifier already writes the same bytes as `--minify`. For version 3, where Tailwind uses cssnano, it makes files that are 3% smaller after gzip.

- Again with main at f9d4d78, which has all these options and a minifier for both versions: 653 of 674 projects get the same stylesheet from their own command with `gotw` in it. 463 files are the same bytes, 190 are version 3 files that are minified in another way, 8% smaller in the middle.
- 15 of the 21 others have a plugin or a config that is a program, which `gotwjs` runs. Five have an older daisyUI of their own. One has a stylesheet that `gotw` takes for the wrong version.

## Reported

- Nobody has reported this, because nobody outside uses `gotw` yet. It is what a newcomer would meet first.

## Opinion

- Take all names of Tailwind's options, short and in full: `--input`, `--output`, `--minify` and `-m`, `--config`, `--watch=always`, `--poll`, `--optimize`, `--map`, `--silent`, `--postcss`, and the word `build`.
- Say it in one line, and go on, when an option does nothing: those that Tailwind 4 ignores (`-c`, `--content`), and those that nobody knows. A word that isn't an option should be an error if it isn't `build` or `check`.
- "Write gotw where it says tailwindcss" is the shortest guide there can be. It is worth more than any new feature on the list.
