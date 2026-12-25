---
id: 36
question: What does a compiled Go program in the project folder do to the stylesheet, and how often is one there?
status: closed
reach: 3
impact: 3
effort: 2
from: Q31: a program that go build leaves in the project folder is scanned like a page
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Tailwind 4 reads it like a page. After a plain go build that happens in 6 of 10 projects, and after 1 in 7 of their own build commands. Without daisyUI it adds next to nothing, with daisyUI 19 to 163 KB, because its class names are ordinary words. Each MB takes 10 ms, and a class that is gone from the pages stays for good if the stylesheet is part of the program. go4wind should leave compiled programs out.
reopen: Somebody has class names in a compiled program and nowhere else.
---

## Measured

[data/programs-2026-12-24.md](../data/programs-2026-12-24.md) (S180), 254 projects, and real programs of 29 of them:

- **How often:** `go build ./cmd/server` leaves a program that Tailwind reads in 133 of 218 projects. With the project's own command it is 27 of 187. GitHub's own list of files to ignore (S181) has nothing for such a program, as it has no extension on Linux and a Mac.
- **Size:** 32 bytes to 2.7 KB more CSS in 21 projects without daisyUI, 19 to 163 KB in 8 projects with it. An app with `go4winddev` in it, or `go4wind` itself in `bin/`, turns 5 KB into 97.
- **Time:** 100 ms for 10 MB, 0.9 seconds for 80 MB, with each new program. Tailwind needs a little less.
- **Old classes stay.** With `go:embed` each program has the stylesheet of the one before in it. A class that is in no page any more was still there after three rounds.

`go4wind` and Tailwind do the same in all of this. Tailwind's documentation says that it leaves out binary files (S182), but it knows them only by their extension.

## Opinion

1. **Build: `go4wind` leaves out a file that begins with the bytes of a program** for Linux, Mac or Windows. It is the one place where the same stylesheet as Tailwind's is not what anybody wants, and for Go projects it is a normal place to be in. Component libraries that are in the program are found anyway, through the imports. NOTES.md and the README should name the difference.
2. It makes `go4wind` faster than Tailwind in the one case where it is slower today, and watch mode calm next to a tool such as air.
3. **Drop:** a remark in `go4wind check`. If the program is left out, there is nothing to say.
