# What GitHub runs

| Workflow | When | What it does |
|---|---|---|
| [`test`](test.yml) | each pull request, and `main` | All Go tests on Linux, on Windows, on ARM and with the oldest Go. |
| [`Node builds`](node-builds.yml) | the same | Builds in Node with Tailwind's plugins for PostCSS and Vite and with go4wind's, and compares. |
| [`Hugo`](hugo.yml) | the same, when an engine or the guide changes | Follows the guide in `examples/hugo` with the real Hugo. |
| [`Tailwind releases`](tailwind-releases.yml) | `main`, four times a day, with `nightly`, and pull requests that touch an engine | Compares the engines with the version of Tailwind that they name, and files an issue about a new one. |
| [`speed`](speed.yml) | pull requests that touch an engine, and `main` each week | Red when a benchmark takes 10% longer than before. |
| [`nightly`](nightly.yml) | each night | Compares the engines with the real tools on random input for an hour, and on [896 public projects](../../research/bench), on Windows too, and files an issue about what differs. Runs the tests with Go's race detector. |
| [`mac`](mac.yml) | four times a day, until the newest commit passed | The tests of `test`, on Macs. |
| [`systems`](systems.yml) | each week | The same tests on Linux with other processors, on FreeBSD, NetBSD and OpenBSD, and with Go's next version while there is a test version of it. |
| [`security`](security.yml) | `main`, each week, and pull requests that change Go modules or workflows | CodeQL, and known problems in Go and in the modules of `go4windjs`. |
| [`release`](release.yml) | started by `publish`, and each week as a trial | Builds `go4wind` and `go4windjs` for each system and tries them there. For a version that is tagged it also makes the release with them. |
| [`publish`](publish.yml) | when a person presses the button, never by itself | Looks whether the versions with a date in `CHANGELOG.md` are ready, tags them, and starts `release`. [RELEASING.md](../../RELEASING.md) says more. |
| [`Sync to Golang-Development-Project`](sync-to-golang-development-project.yml) | each push to `main` | Copies this repository into `projects/` of [Golang-Development-Project](https://github.com/gav4you/Golang-Development-Project). |

[`dependabot.yml`](../dependabot.yml) opens a pull request a week with new versions of the actions and of the Go modules.

## What to keep in mind

- **Machines.** GitHub's standard machines are free for a public repository, but only 20 jobs run at once, and 5 of them on Macs. So a pull request runs no more than what can go wrong with it, and nothing waits for a Mac.
- **Strangers.** Anyone's pull request can run the workflows in it. So they only may read (`permissions: contents: read`), a job that has to write says so itself, none that a pull request starts has a secret (only the sync has one, `HUB_TOKEN`, and it runs on `main` alone), and none uses `pull_request_target`.
- **Actions** are pinned to a commit, since a tag can be moved. Dependabot updates the commit and the comment beside it. All are GitHub's own but the one in `systems.yml`; don't use another's where it could change what people download.
- **To try a change** of a workflow, run it on your branch from the Actions tab. While a new one is not on `main`, that needs your branch in its `push` trigger; take it out again before the merge.
- [`actionlint`](https://github.com/rhysd/actionlint) and [`zizmor`](https://docs.zizmor.sh) find mistakes and unsafe settings: run both after a change.
