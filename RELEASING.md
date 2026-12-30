# Releasing

[CHANGELOG.md](CHANGELOG.md) has the notes of each version, and [the README](README.md#versions) says what a version promises.

**A tag is the release.** From then on Go can hand that version out, and nobody can take it back: the [Go module proxy](https://proxy.golang.org) keeps what somebody fetched, even when the tag or the whole repository is gone. So everything is settled, tested and tried before the tag, and then a person makes it with a button on GitHub.

A release has two Go modules with the same version: go4wind itself, and the add-on in `go4windjs/`. They always come out together, because the add-on uses internal packages of go4wind, and an older one may not build with a newer go4wind.

## Next: versions 1.0.0 and 1.1.0

The first two versions come out at the same moment. Both are prepared, and somebody who had no part in that has checked them with a real project. GitHub has tested exactly these commits, and they get the tags:

| Commit | Tag | Passed on GitHub |
|---|---|---|
| `332152d5fc392019a1d9a0048cbe202c93803ebb` | `v1.0.0` | [test](https://github.com/gav4you/go-tailwind/actions/runs/51798994588), [release](https://github.com/gav4you/go-tailwind/actions/runs/51798997030), [security](https://github.com/gav4you/go-tailwind/actions/runs/51798999460), [mac](https://github.com/gav4you/go-tailwind/actions/runs/51799002090) |
| `a0a1e346ef31b9544535c51df3c1347e6c2b333d` | `go4windjs/v1.0.0` | the same code, with version 1.0.0 in the `go.mod` of the add-on |
| `13beb9c4ba2b3cb3a05a69081c4c58728a4b3327` | `v1.1.0` | [test](https://github.com/gav4you/go-tailwind/actions/runs/51799265158), [release](https://github.com/gav4you/go-tailwind/actions/runs/51799267710), [security](https://github.com/gav4you/go-tailwind/actions/runs/51799270026), [mac](https://github.com/gav4you/go-tailwind/actions/runs/51799272567), [systems](https://github.com/gav4you/go-tailwind/actions/runs/51799275015) |
| `20bc3296f8693b423965ebef6d4b555ef8c7a508` | `go4windjs/v1.1.0` | the same code, with version 1.1.0 in the `go.mod` of the add-on |

Two steps are left, both for the owner, in this order:

1. Give the repository its new name, `go4wind`, in the [settings](https://github.com/gav4you/go-tailwind/settings). Go can't install a version before that.
2. Press the button, as [below](#publish-it).

## Prepare a version

1. **Write down what is new in the API.** `go run ./tools/api` adds the new names, options and plugins to [tools/api/v1.txt](tools/api/v1.txt). Read them once more, because every later release of version 1 has to keep them: a test fails when one is gone or has changed.
2. **Make its commits** on a branch of its own:

       git fetch origin
       git switch --create release-1.2.0 origin/main
       tools/publish/publish.sh prepare v1.2.0

   - "Version 1.2.0" has the date in `CHANGELOG.md`, and the version in the line with `go run` in [the README](README.md#install). It will get the tag `v1.2.0`.
   - "go4windjs v1.2.0" has the add-on with that version, and without the `replace` in its `go.mod`, because `go install` refuses that. It will get the tag `go4windjs/v1.2.0`.
   - "Go on after version 1.2.0" puts the `replace` back, with which the add-on is built with the code next to it. It opens the next version in `CHANGELOG.md`.
3. **Have GitHub test exactly the first of them.** Push it alone, and start the workflows `test` and `release` for the branch, under Actions. When both are in the list, push the other two:

       git push origin HEAD~2:refs/heads/release-1.2.0
       git push origin release-1.2.0

   `release` builds the programs for each system, and tries those for Linux, macOS and Windows there. Now and then GitHub has no free Mac, and gives up on that job after a quarter of an hour: run the failed jobs again then.
4. **Merge the branch into `main`,** with a merge commit. A squash or a rebase would make other commits, which nobody has tested. Leave the branch there until the version is out: GitHub lets a workflow tag a commit only if a branch has the same workflows as that commit.
5. **Look whether all is ready.** Run the workflow [`publish`](.github/workflows/publish.yml) with a tick at "Only look whether everything is ready". It publishes nothing. It installs the version from a copy of the repository, and turns red when something is missing. The summary of the run then names all of it, each with a title that says what kind it is:

   | Title | What it means |
   |---|---|
   | Not prepared | No version in `CHANGELOG.md` has a date yet. Steps 1 to 4 come first. |
   | Already published | Each version with a date has its tags. |
   | Wrong preparation | Commits of a version are missing, or are not what `prepare` makes. |
   | Not verified | The workflow `test` or `release` has not passed for exactly this commit, or the version can't be installed. |
   | Wrong name | The repository is not called `go4wind`, so Go would not find the version. |

If `main` already has something that should wait for a later version, make the branch at the last commit that belongs in this one, and take over only fixes, with `git cherry-pick -x`. What you correct on the branch has to come to `main` too, each time as a commit of its own. The checks don't run for such a branch by themselves. When it is merged, `CHANGELOG.md` can have a conflict: keep the notes for the later version, and take the date.

## Publish it

**A person does this,** because it can't be undone, and no script or bot may: on GitHub, under Actions, choose [publish](https://github.com/gav4you/go4wind/actions/workflows/publish.yml) and press "Run workflow". This is for all versions that have a date in `CHANGELOG.md` and no tag yet. It

- looks once more whether everything is ready, and stops before the first tag if anything is missing,
- tags the versions and their add-ons, all at the same moment,
- installs them as anybody would, and
- starts the workflow `release`, which makes the release on GitHub, with the notes and the programs. They are built and tried again for that, so it takes half an hour.

If something goes wrong after the tags:

- **A release on GitHub is missing.** The version is out anyway, and works with `go install`. Correct `release.yml` on `main`, and run the workflow `release` with the version as its tag and a tick at "Publish the release".
- **A version has a mistake.** Never move the tag: Go's proxy keeps the first one, and everybody who gets the other sees an error. Release the next version.

## The packages for npm

[Node projects](docs/node.md) get go4wind from npm. **Nothing of it is there yet,** and the first time is the owner's: it takes an account on [npmjs.com](https://www.npmjs.com), and an organization with the name `go4wind` there, which is free of charge for public packages. The name `go4wind` was free on 30 December 2026.

    go run ./tools/npm -version 1.2.0 -o /tmp/npm

makes all 28 packages, with the programs for 17 systems. `/tmp/npm/order.txt` has them in the order in which they have to go up, each with its tag: `go4wind` after its programs, and then the packages that need it. For each line:

    npm publish /tmp/npm/FILE --access public --tag TAG

- **Publish them after the release on GitHub,** with the same version, because their pages lead there.
- **A stand-in, such as `@go4wind/vite`, has the version of Tailwind.** npm takes each version once, for good. So publish it only when Tailwind has a new version, or when it is not there yet.
- **Try them before,** as if they were published: `node reference/npm/registry.mjs /tmp/npm npm install go4wind`. [NOTES.md](NOTES.md#packages-for-npm) has the scripts that compare them with Tailwind's.
- **Later a workflow can do it.** npm lets a workflow of a repository publish without a password, once the packages exist and the owner allows it in their settings. It then also shows from which commit a package was made.

## Between releases

GitHub shows the documentation of `main`, and people install the latest release. So what the README tells them to type first has to work with that release, and what it doesn't have yet needs a "From version 1.2 on" where it is described. [A test](tools/api/docs_test.go) finds the options, commands and names of Go that lack this. It goes by the list from step 1, so that list has to be on `main` before anything for the next version is. A page about something new can say it once, in its first lines.

## Licences

- The project's own code is under the [Apache License 2.0](LICENSE). `internal/lightningcss/` stays under [MPL-2.0](internal/lightningcss/LICENSE).
- A program that is built from this code has other people's code in it, so whoever hands it on has to add their licences. They are all in [NOTICE](NOTICE). `go run ./tools/notice` makes it from [CREDITS.md](CREDITS.md) and `licenses/`, and a test fails when it is out of date.
- Test data under other licences, such as the AGPL-3.0 files made from Postiz, is listed in [THIRD-PARTY.md](THIRD-PARTY.md). The licence texts are kept with the data.
- `testdata/` and `go4windjs/testdata/` have a `go.mod` of their own, so the released Go modules leave them out. The source archive that GitHub adds to a release still contains them, licence texts included.
