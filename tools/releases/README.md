# Releases of Tailwind

This repository has an engine for version 3 of Tailwind CSS in `tailwind/`, and one for version 4 in `tailwind4/`. Each writes exactly what one release of Tailwind writes, and each gets the releases of its own major version. This command finds the releases that an engine does not match yet and shows what differs. It changes no Go code: what Tailwind changed is ported by hand.

## What runs by itself

The workflow [Tailwind releases](../../.github/workflows/tailwind-releases.yml) runs after each change of `main`, four times a day, and with [`nightly`](../../.github/workflows/nightly.yml):

1. `check` asks npm for the newest releases of version 3 and 4. When both engines match them, that is all.
2. `compare` brings a copy of the repository to the new release, builds everything with the engine as it is, and writes a report.
3. `issues` files the report as an issue, one for each engine. The next runs bring it up to date, and close it when the engine has caught up. If you close it yourself, it stays closed until the next release. A version 5 gets an issue too.

In a pull request that touches an engine, its data or its recordings, the workflow runs `compare 3` and `compare 4`: each engine against the version that it names. The check fails when the engine is not the same as that version, and also when a file is not what the scripts write with it. An update of an engine is merged after that check has passed.

GitHub starts some scheduled runs late or never. The page of the workflow has a button to start one by hand. When nothing has happened in the repository for 60 days, GitHub turns the schedule off, and the same page has a button to turn it on again.

## Bring an engine to a new release

You need Node for this. The issue about the release says which files of Tailwind's source have changed, and what differs.

1. `go run ./tools/releases update <version>` installs the release in `reference/`, or in `reference/tailwind4/` for version 4. It writes the engine's data and all recordings again, and changes the version in the code.
2. Port the changes to Go, until `go test ./...` passes, here and in `go4windjs/`. A build that Tailwind now does like the engine, although it is in the list of known gaps in `internal/recorded`, fails too: take it off the list. When Tailwind itself now crashes on an input, the recording has an error such as `Cannot read properties of undefined`: move the input to a Go test that says what the engine does instead. For version 4, `reference/tailwind4/whole-builds.mjs` also runs Tailwind's tests of whole builds with `go4wind`, in about 4 minutes.
3. Change the version where the documentation has it (`git grep -F <old version>`), and say in the engine's notes what the release changed.
4. Open a pull request. The workflow records everything once more and compares.

The stylesheets made from Postiz in `testdata/ref/` cannot be recorded without its source, which is not in the repository. `update` only changes the version in their first line. When Tailwind builds one of their class names in a new way, a test fails, and [NOTES.md](../../NOTES.md) says how to make them.

## Changes that Tailwind has not released yet

An engine can have changes of Tailwind's main branch before they are released, in a branch of this repository that waits for the release. For version 4:

- [testdata/tailwind4/next](../../testdata/tailwind4/next) has a file with examples for each pull request of Tailwind. `node reference/tailwind4/next.mjs <folder>` writes what the npm packages in that folder make of them, installed with `npm install tailwindcss@insiders @tailwindcss/node@insiders @tailwindcss/oxide@insiders`. It also names the examples that are the same in the release. `TestNext` compares.
- The recordings name the last release, but where such a change makes another result, they have that one. So `go test ./...` passes, and `compare 4` and the workflow for Node builds fail until the release is out.
- Then `update <version>` records everything with the release. If a test fails after it, Tailwind has left a change out or made another one. The files in `next` can stay: they are examples like the others.

## Commands

    go run ./tools/releases check
    go run ./tools/releases compare 3.4.20
    go run ./tools/releases compare insiders
    go run ./tools/releases update 3.4.20

`compare` takes a few minutes. It leaves the repository as it is, and prints the report. `-o` writes it to a file, `-json` adds one with all that is known, and `-keep` leaves the copy in place, to look around in it. `insiders` is the newest state of Tailwind's main branch, so it shows what the next version 4 will bring. On GitHub, "Run workflow" does the same for any version.

## What is compared

- **Tailwind's own tests:** every stylesheet in them that npm can build again, with its config. Error messages count too.
- **Class names:** for version 3, the values and variants in `reference/make-class-fixtures.cjs`, through every utility that takes any value. For version 4, all that Tailwind lists, and random ones.
- **The Go tests** of the whole repository, with the new recordings. They have the rest: `@apply`, configs, imports, the scanners, the minify steps of both versions, whole projects.

A script in `reference/` that records something has to be in the lists in `engines.go`; a test checks that. It gets the version from the npm package that is installed, and has to write the same file each time, on any computer.

A build that never ends, or takes more than 4 GB of memory, counts as a difference, and does not stop the others.
