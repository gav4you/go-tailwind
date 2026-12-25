# Frameworks that start Tailwind's program

49 public Go projects start Tailwind's program for the people who use them, and 27 more write a new project that does. What would they gain with go4wind's package, and what does it lack for them? Four of them were changed to use it, in a copy. Measured on 2026-12-24 with main at 4bed0a4.

## Who they are

By stars on GitHub: Hugo 90,996, Wave Terminal 22,870, go-blueprint 8,986, esm.sh 4,203, OpenRun 1,018, Andurel 229, go-react-ssr 187, gsxui 75, GoWDK 53, goreact 48, bespoke 30, goshtoso 26, Gothic 18. All others have 16 or fewer. So only a handful have users, and Hugo needed a guide more than a package ([its page](hugo-2026-12-24.md)).

## What Tailwind's program costs them

From their code and their issues:

- **The version.** go-blueprint's Makefile downloads the latest one. When that became 4.0, new projects had [no styles](https://github.com/Melkeydev/go-blueprint/issues/371).
- **The system.** go-blueprint's program [doesn't start](https://github.com/Melkeydev/go-blueprint/issues/404) in `golang:1.24-alpine`. Its Makefile gives every Mac the one for Intel. Andurel first asked for `darwin`, where Tailwind [says `macos`](https://github.com/mbvlabs/andurel/pull/328). OpenRun stops the program and its children in one way on Unix and in another on Windows.
- **Trust.** Andurel keeps a checksum for each system. Pola searches no further than the project's own folder, so that it never runs a program out of somebody else's ("build-time RCE", says its comment).
- **Watch mode without a terminal.** `--watch` ends at once when nobody can type into it, with exit status 0 and without a stylesheet, in 3.4.17 and in 4.3.5. A Go program that starts it and doesn't know this gets nothing, as Pola does. It has to be `--watch=always`, as OpenRun's comments explain.
- **When is it done?** Gothic waits [4 seconds](https://github.com/felipegenef/gothicframework/blob/7355c42/cmd/hotReload.go) before it opens the browser, because it can't know. Pola's `Watch` takes a function to call after each build, and never calls it.
- **daisyUI.** Tailwind's program has none, so OpenRun downloads two more files.
- **Care for processes.** GoWDK's author wants [one supervisor](https://github.com/cssbruno/GoWDK/issues/685) for all the programs it starts: time limits, cancelling, children that stay behind, secrets in the environment.

## Four frameworks with go4wind

| | Tailwind | Lines out | Lines in | First stylesheet before | After | The CSS |
|---|---|---:|---:|---:|---:|---|
| [GoWDK](https://github.com/cssbruno/GoWDK/blob/1982db3/addons/tailwind/tailwind.go), its documentation site | 4 | 81 | 12 | 141 ms | 15 ms | same bytes |
| [OpenRun](https://github.com/openrundev/openrun/blob/ea06b7f/internal/app/dev/styling.go), a page with daisyUI and a theme | 4 | 186 | 38 | 205 ms | 19 ms | same rules, other quotes |
| [Pola](https://github.com/polagonow/pola/blob/8d88f5c/css/tailwind/tailwind.go), a small page | 4 | 98 | 27 | 90 ms, and none in watch mode | 5 ms | same bytes |
| [Gothic](https://github.com/felipegenef/gothicframework/blob/7355c42/pkg/helpers/tailwind.go), its first project | 3 | 225 | 33 | 1,747 ms, and it waits for 4 seconds | 45 ms | same bytes, but not when minified |

- What goes away is the download, the cache of programs, their names for each system, starting and stopping a process, a log file and the fixed wait. Their tests for all that would go too, and are not counted.
- "Other quotes": Tailwind's program without Node writes `'Segoe UI'` where the npm package and go4wind write `"Segoe UI"`.
- After a save, both take about as long. In half of 45 saves on a small page it was 31 ms with `go4wind.Watch` and 54 ms with Tailwind's program, and with daisyUI 44 and 55 ms. The slowest took 143 and 60 ms.
- The framework's program gets 7 to 8 MB larger: OpenRun from 99.5 to 107.1 MB, Gothic from 17.9 to 25.2 MB. Tailwind's program has 43 MB for version 3 and 109 MB for version 4, on each computer. Wave Terminal takes 27 MB of npm packages along for it, and Node.
- `go.mod` gets one line, because go4wind has no dependencies. All of them ask for a newer Go than it needs.
- They would lose their users' own plugins in JavaScript, which only the add-on `go4windjs` runs. 6 of 420 public projects with version 4 have one, or a daisyUI file of their own.

## What the package lacks

1. **A release.** Nobody can put go4wind in a `go.mod` today: the module's name is not yet the repository's name, and there is no version. Everything else here is small beside that.
2. **An input that is a text.** GoWDK writes a file with `@import` and `@source` lines into a temporary folder only because `go4wind.Options` takes a file's name. A CMS and the other programs that build while they run [need the same](runtime-2026-12-24.md). With the text goes a folder that its imports start from. That covers lists of sources too, as `@source` lines.
3. **Tailwind's minified bytes for version 3.** A project that keeps its stylesheet in git would see it change once.
4. **Writing the file in watch mode.** All of them need the same four lines around `go4wind.Watch`: look at the error, write the file, maybe create its folder. An example in the documentation is enough.

## Starters

go-blueprint and Andurel write a Makefile or a list of tools into a new project. For them go4wind is a command: `go get -tool` puts it into `go.mod`, with a checksum, for every system, and `go tool go4wind` takes the options they pass already. The download has 1.6 MB instead of 109. The first start compiles for 13.5 seconds, later ones take 0.08. A release is all that is missing.

## Desktop apps with Wails

[Wails](https://github.com/wailsapp/wails) makes desktop apps with a window for the page and Go behind it. GitHub's code search finds 5,848 files `wails.json`. I looked at 300 repositories taken at random from the 549 that it shows, and 264 of them are apps with a `go.mod` beside that file.

| | Apps |
|---|---:|
| All | 264 |
| with Tailwind in the front end's `package.json` | 88 (33%) |
| … and React (51), Vue (18), Svelte (13), Solid (2) or Preact (2) | 86 |
| … and no framework | 2 |

Version 4 has 53 of the 88. 219 of the 264 build with Vite.

So these developers have Node for their front end in any case, and Tailwind's plugin for Vite is one line there. `go4wind` would replace nothing.
