---
id: 57
question: Do builds with Nix, ko, GoReleaser and Bazel work with gotw?
status: closed
reach: 2
impact: 3
effort: 3
from: Q25: Dockerfiles and GitHub workflows were tried, other ways to build were not
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: drop
outcome: Yes, as far as they are used. 85 of 948 projects have GoReleaser and 46 have Nix, and with both the stylesheet takes one line. go tool gotw also builds from a vendor folder, without a network. There is nothing to build.
reopen: Somebody reports such a build that fails.
---

## Measured

[data/install-2026-12-24.md](../data/install-2026-12-24.md#nix-goreleaser-ko-and-bazel) (S166):

- GoReleaser and Nix run a command before they build, so `go tool gotw …` is one line there. ko has 3 of the 948 projects, and Bazel 1.
- The way Nix builds, from a `vendor` folder and without a network, was tried: it works.
- `gotw` follows links to files and folders, which sandboxes use, the same as Tailwind.

## Opinion

**Drop.** Two more recipes in the README would help 1 in 7 projects save a minute. Whoever has such a file knows where its commands go.
