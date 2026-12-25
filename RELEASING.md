# Releasing

Nothing is tagged or published yet. The first release is v1.0.0. [CHANGELOG.md](CHANGELOG.md) has its notes, and [the README](README.md#versions) says what a version promises.

**Pushing a tag is the release.** From then on Go can hand that version out, and nobody can take it back: the [Go module proxy](https://proxy.golang.org) keeps what somebody fetched, even when the tag or the whole repository is gone. So settle everything before the tag.

## Before v1.0.0

1. **Rename the repository on GitHub** to `go4wind`, under Settings, General. The code has that import path already, and Go only finds a module in a repository with the same name. Then give it a description and topics, on its front page next to "About", because GitHub's search only looks at these and the name: "Tailwind CSS 3 and 4 in pure Go, without Node", and `tailwindcss`, `go`, `golang`, `css`, `templ` and `hugo`.
2. **Look at the public API once more,** because version 1 promises to keep it. [tools/api/v1.txt](tools/api/v1.txt) lists it, and `go doc -all ./go4wind` prints that of a package with its documentation.
3. **Start from the right commit.** What belongs in v1.0.0 was settled on 24 December 2026: commit `5acb806`, then only fixes, the last changes to the public API, the programs for more systems, the licences in [NOTICE](NOTICE), and what the documentation promises about [projects you don't trust](docs/limits.md#projects-you-dont-trust). Everything else that came to `main` later is for v1.1.0. So make this release on a branch, as described below.
4. **Release v1.1.0 on the same day.** GitHub shows the README of `main`, which tells people to install the latest release and to type `go4wind init`. v1.0.0 doesn't have that. What belongs in v1.1.0 was settled on 24 December 2026 as well: commit `64e38a0`, then only corrections. Everything else is for v1.2.0. [This is how to do both](#two-releases-on-one-day).

## Each release

A release has two Go modules with the same version: go4wind itself, and the add-on in `go4windjs/`. Always release both. The add-on uses internal packages of go4wind, so an older one may not build with a newer go4wind.

If `main` already has something that should wait for a later version, make a branch at the last commit that belongs in this one. Do the steps there instead of on `main`, and take over only fixes. The checks don't run there by themselves: start the workflow `test` for the branch, under Actions. What you correct on the branch has to come to `main` too, each time as a commit of its own. When the release is out, put its date into the `CHANGELOG.md` of `main`, and take the branch in with `git merge -s ours`. That changes no file, but makes the tag a part of `main`. Without it, `go get …@main` would give a version that is older than the release.

1. **Write down what is new in the API.** `go run ./tools/api` adds the new names, options and plugins to [tools/api/v1.txt](tools/api/v1.txt). Read them once more, because every later release of version 1 has to keep them: a test fails when one is gone or has changed.
2. **Date the notes.** In `CHANGELOG.md`, replace "(not released yet)" in the heading with the date, such as `## v1.0.0 (2027-01-04)`. Put the version into the line with `go run` in [the README](README.md#install) too. Merge all of this to `main`, and wait until all its checks have passed.
3. **Try the programs.** On GitHub, under Actions, run the workflow `release` on `main` without a tag. It builds the programs for each system, and tries those for Linux, macOS and Windows there. Now and then GitHub has no free Mac, and gives up on that job after a quarter of an hour: run the failed jobs again then.
4. **Tag that commit:**

       git fetch origin
       git switch --detach origin/main
       git tag -a v1.0.0 -m v1.0.0
       git push origin v1.0.0

5. **Publish it on GitHub.** The tag starts the same workflow, which now also makes a draft of the release, with the notes and the programs. Read the draft under Releases, and publish it.
6. **Try it** from another folder:

       go install github.com/gav4you/go4wind/cmd/go4wind@v1.0.0
       go4wind -version

7. **Tag the add-on,** on a commit that only the tag has. `go install` refuses a module with a `replace` in its `go.mod`, which `main` needs to build the add-on with the code next to it.

       cd go4windjs
       go mod edit -dropreplace=github.com/gav4you/go4wind -require=github.com/gav4you/go4wind@v1.0.0
       go mod tidy
       go test ./...
       git commit -am "go4windjs v1.0.0"
       git tag -a go4windjs/v1.0.0 -m "go4windjs v1.0.0"
       git push origin go4windjs/v1.0.0

8. **Try that too:** `go install github.com/gav4you/go4wind/go4windjs/cmd/go4windjs@v1.0.0`
9. **Open the next version** on `main`: a new section in `CHANGELOG.md`, and in `go4windjs/` the version just released with `go mod edit -require=github.com/gav4you/go4wind@v1.0.0`.

## Two releases on one day

Nobody should get v1.0.0 from `@latest` for longer than a minute. So make both ready on the branch of v1.0.0 before the first tag:

1. Do steps 1 to 3 for v1.0.0 on its branch.
2. Go on there with v1.1.0. The merge changes no file, but makes v1.0.0 a part of v1.1.0:

       git switch --detach 64e38a0
       git merge -s ours -m "Connect version 1.0.0 with main" origin/<branch>

   Take over the corrections with `git cherry-pick -x`, and do steps 1 to 3 for v1.1.0. The notes for v1.0.0 get their date here too.
3. Push the tag v1.0.0, and v1.1.0 right after it. Then do steps 5 to 8 for v1.0.0 and for v1.1.0, in this order, because GitHub calls the last one that is published the latest.
4. Merge the branch into `main`. Only `CHANGELOG.md` can have a conflict: keep the notes for v1.2.0, and take the two dates.

## Between releases

GitHub shows the documentation of `main`, and people install the latest release. So what the README tells them to type first has to work with that release, and what it doesn't have yet needs a "From version 1.2 on" where it is described. [A test](tools/api/docs_test.go) finds the options, commands and names of Go that lack this. It goes by the list from step 1, so that list has to be on `main` before anything for the next version is.

## Licences

- The project's own code is under the [Apache License 2.0](LICENSE). `internal/lightningcss/` stays under [MPL-2.0](internal/lightningcss/LICENSE).
- A program that is built from this code has other people's code in it, so whoever hands it on has to add their licences. They are all in [NOTICE](NOTICE). `go run ./tools/notice` makes it from [CREDITS.md](CREDITS.md) and `licenses/`, and a test fails when it is out of date.
- Test data under other licences, such as the AGPL-3.0 files made from Postiz, is listed in [THIRD-PARTY.md](THIRD-PARTY.md). The licence texts are kept with the data.
- `testdata/` and `go4windjs/testdata/` have a `go.mod` of their own, so the released Go modules leave them out. The source archive that GitHub adds to a release still contains them, licence texts included.
