# Releasing v0.1.0

Nothing is tagged or published yet. The release notes are in [CHANGELOG.md](CHANGELOG.md).

## Why v0.1.0

It is the first release, and in Go a v0 version makes no promise that the API stays the same. That fits while the [known limits](README.md#known-limits) are being closed. The Tailwind version (3.4.19) is in the release notes, not in the version number.

## Settle first

A Go release can't be taken back. Once someone has fetched a version, the [Go module proxy](https://proxy.golang.org) can keep serving it after the tag, or the whole repository, is deleted. So settle these before tagging:

1. **Decide on the name.** Tailwind Labs' [brand page](https://tailwindcss.com/brand) asks other products not to lead with the Tailwind name, and suggests "X for Tailwind CSS" instead. The name is part of the import path, so changing it after a release breaks every import.

2. **Decide whether the working notes belong in a release:** `PM-DECISIONS.md` and `NOTES.md`.

## Licences

- The project's own code is under the [Apache License 2.0](LICENSE). `lightningcss/` stays under [MPL-2.0](lightningcss/LICENSE).
- Test data under other licences, such as the AGPL-3.0 files made from Postiz, is listed in [THIRD-PARTY.md](THIRD-PARTY.md). The licence texts are kept with the data.
- `testdata/` has its own `go.mod`, so the released Go module leaves it out. The source archive that GitHub adds to a release still contains it, licence texts included.

## Then release

1. In `CHANGELOG.md`, replace "(proposed, not released)" with the date.
2. Merge to `main` and wait for the `test` workflow to pass there.
3. Tag that commit: `git tag -a v0.1.0 -m v0.1.0`, then `git push origin v0.1.0`.
4. On GitHub, create a release from the tag, with the v0.1.0 section of `CHANGELOG.md` as its text.
5. Check it from another folder: `go install github.com/gav4you/go-tailwind/cmd/gotw@v0.1.0`.
6. Release the add-on, which is a Go module of its own and needs the version just tagged. `go install` refuses a module that has a `replace`, so take that out first. In `gotwjs/`:

       go mod edit -dropreplace=github.com/gav4you/go-tailwind -require=github.com/gav4you/go-tailwind@v0.1.0
       go mod tidy

7. Merge that to `main`, and tag it `gotwjs/v0.1.0` in the same way. Check it: `go install github.com/gav4you/go-tailwind/gotwjs/cmd/gotwjs@v0.1.0`.
8. In the README, install the add-on with that command. For further work, `go mod edit -replace=github.com/gav4you/go-tailwind=../` in `gotwjs/` makes it use the code next to it again.
