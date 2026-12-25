---
id: 20
question: Do the commands that Go projects run today work when go4wind takes the place of tailwindcss?
status: closed
reach: 5
impact: 5
effort: 2
from: question 7
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: No. go4wind takes all options in 39% of 798 projects. The rest stop, nine in ten because of --minify, and "go4wind build -i in.css -o out.css" writes no file without saying so. The minifier is there and only needs its option.
reopen: go4wind takes all of Tailwind's options, and people still have to change their commands.
---

## Measured

[data/commands-2026-12-24.md](../data/commands-2026-12-24.md) (S95), on the published state of 798 public Go projects that run Tailwind's command:

- `go4wind` knows all options in 208 of 481 projects with version 3 and in 105 of 317 with version 4.
- 436 projects (55%) minify with `--minify` or `-m`. `go4wind` stops: "flag provided but not defined: -minify". This option alone would take it from 39% to 85%, and all names of Tailwind's options together to 96%.
- 57 write `tailwindcss build …`. `go4wind build …` ignores the options behind the word, prints a stylesheet to the terminal and ends without an error.
- 20 write `--input` or `--output` in full, 19 `--watch=always`, 12 `--config`. All stop.
- 9 give `--clean`, which Tailwind never had. It ignores options that it doesn't know, in both versions.
- For version 4 the minifier already writes the same bytes as `--minify`. For version 3, where Tailwind uses cssnano, it makes files that are 3% smaller after gzip.

## Reported

- Nobody has reported this, because nobody outside uses `go4wind` yet. It is what a newcomer would meet first.

## Opinion

- Take all names of Tailwind's options, short and in full: `--input`, `--output`, `--minify` and `-m`, `--config`, `--watch=always`, `--poll`, `--optimize`, `--map`, `--silent`, `--postcss`, and the word `build`.
- Say it in one line, and go on, when an option does nothing: those that Tailwind 4 ignores (`-c`, `--content`), and those that nobody knows. A word that isn't an option should be an error if it isn't `build` or `check`.
- "Write go4wind where it says tailwindcss" is the shortest guide there can be. It is worth more than any new feature on the list.
