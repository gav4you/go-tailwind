---
id: 26
question: How many projects publish a stylesheet that lacks classes which their pages use?
status: closed
reach: 4
impact: 4
effort: 3
from: Q24: files that nobody meant, the other way round
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: 28 of 381, or 7%. And of 318 projects that don't publish theirs, 28 can't be compiled without it and 78 come out with no styles at all. Go projects wrote about each of these cases in 2026. go4wind should be able to say that a stylesheet is out of date and which classes it lacks, and the README should say when to publish it. An app that builds its own stylesheet when it starts has none of these problems, and only a Tailwind in Go can offer that.
reopen: The option is there and nobody uses it, or Go gets a way to run a generator before a build.
---

## Measured

[data/published-2026-12-24.md](../data/published-2026-12-24.md) (S150), 699 projects that build their stylesheet with a command:

- **Published, 381 projects:** 28 lack classes that their pages use, half of them 9 or fewer. 28 check in CI or in a script that it is up to date. 152 are minified to one line.
- **Not published, 318 projects:** 109 put the file into the program. Without it 28 don't compile, and 78 compile and have no styles.
- Minifying saves 0.7 KB of 9.2 for version 4 once the file is sent compressed.

## Reported

- **Out of date, and nothing said so.** "A Tailwind class existed in a template but in no stylesheet, so the element rendered unstyled. `go build`, `go vet`, the admin-UI lint and the full test suite all passed over it" (S151). Another project found a table that lost its alignment (S152).
- **Not published:** after a guard for the missing file, "a fresh clone cannot run `go build ./...` or `go test ./...`", and `go install` of a version fails too (S153). Another one served binaries whose stylesheet was a 404 (S154). A third has a script of 144 lines that writes the missing files into Go's module cache (S165).
- **Published, and in the way:** "constant rebuild churn and large merge conflicts" (S155). One project had conflicts in almost every pull request and dropped Tailwind, for that among other reasons (S156).
- **The check has a price.** One needs Node and `npm ci` for each `make check` (S157). With version 4 it fails because of files that git doesn't know yet, which Tailwind scans too (S151, S158).

## Opinion

1. **An option that builds, writes nothing, and ends with an error if the file on disk is another one,** as `go mod tidy -diff` does. It should name the classes that are missing and where they are used: "static/app.css is out of date: `text-xl` in views/device.templ:95 has no style". The parts for that are in `go4wind check` already. It needs neither Node nor git.
2. **A short section in the README: publish the stylesheet or not?** Publish it if anybody installs the program with `go install` or imports the module, and check it in a test or in CI. Don't minify it then, so that git can merge it. Otherwise leave it out, and name the file itself in `//go:embed` and not only its folder, so that a build without it stops.
3. **The third way is the one that only go4wind has:** an app that has its templates in it can build the stylesheet when it starts, in 20 to 80 milliseconds. Then there is no generated file, nothing to check, and `go install` works. It costs about 5 MB in the program. Q14 found few projects that build while they run. This is a better reason for the same function.
