---
id: 19
question: What must hold so that go4wind can build a project that nobody trusts?
status: closed
reach: 2
impact: 4
effort: 2
from: Q10: Hugo's four advisories
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: The most important part holds already. go4wind runs nothing of a project, while Tailwind gives a project's code every right on the computer. What is left is small. Promise it and keep it with a test, end the four crashes, and add an option that keeps reading inside one folder. That a build ends can't be promised, with Tailwind neither.
reopen: Somebody builds strangers' projects with the package inside a server, or a project gets go4wind to start or to change something.
---

## Measured

[data/trust-2026-12-24.md](../data/trust-2026-12-24.md) (S117), 75 projects written to do harm:

- **Code of a project:** `go4wind` never runs it. `go4windjs` runs it, and lets it read files and the environment, but not write, start programs or use the network. Tailwind allows all of that, with Node and in its programs without Node.
- **Without any code, all three are alike:** a project can put any text file that the user can read into its stylesheet, and values of the environment. If the output file is a link, the build overwrites what it points to.
- **Time and memory:** 44 of the projects are after these. `go4wind` doesn't get through 26 of them, Tailwind through 23.
- **Four of them crash `go4wind`,** such as a config with a million lists inside each other. A Go program that uses the package can't catch that.
- None of the 1,052 real projects of the bench has harmful code in its 1,815 build configs. None of their 1,045 Tailwind configs reads the environment.

## Reported

- Hugo had four advisories for this in 2026. It runs Tailwind, Babel and PostCSS for sites whose themes come from the internet. First they ran without limits (S54), then Tailwind could start a shell (S51), and twice a site could get out of the sandbox (S52, S53).
- Three smaller Go programs guard themselves. OpenRun refuses characters in styles that could make Tailwind "read or run arbitrary files" (S118). nadaprod never gives Tailwind the config of a stranger, only the values that it read from it, and runs it in an empty folder without rights (S119). Pola doesn't take a program from a folder above the project (S120).
- It happens. 26 npm packages of one campaign in 2026 wait until Tailwind loads the config, so leaving out install scripts doesn't help (S109, S110). Another one hid its code in the build configs of 1,951 public repositories (S111).
- Some leave Tailwind's packages for this reason: one went from 197 packages to 48 (S115), one commits the built stylesheet with its checksum (S116).
- Go promises that "neither fetching nor building code will let that code execute, even if it is untrusted and malicious" (S112).
- Tailwind is adding limits of its own (S113). For the library that reads version 3's selectors, too much time is a bug and not a vulnerability (S114).

## Opinion

This is the best argument for go4wind after "you don't need Node", and it is written nowhere. Go developers know the promise that their own tools make. `go4wind` keeps it for the stylesheet too.

1. **Promise it in the README, and keep it with a test:** "`go4wind` runs nothing from your project, and writes only the stylesheet." Say next to it what is not promised: what the stylesheet can contain, and that `go4windjs` does run code. The projects of this folder can be the test.
2. **No crash.** The readers for configs and for CSS, and the minifier, should stop with an error at a depth that no person writes.
3. **An option that keeps a build inside one folder.** It reads no file outside of it, also not through a link, only regular files, and doesn't follow a link for the output. Go's `os.Root` does most of that. `process.env` can be left with `NODE_ENV` for everybody, because no config here uses it.
4. **No limits for time and memory in the package, for now.** Whoever builds strangers' projects has to stop Tailwind from outside too, as nadaprod does after 60 seconds (S119). Run `go4wind` as a process of its own, with limits.
5. **Tell those who need it.** Hugo could take its sandbox away for sites that use `go4wind`. That step is up to the project's owner (Q10).
