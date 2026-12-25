---
id: 74
question: What do companies check before they add a Go module, and how does go4wind do in it?
status: closed
reach: 3
impact: 3
effort: 2
from: Q50: companies look at licences. What else do they look at?
opened: 2026-12-24
distinct: Q50 is about licences and Q19 about harmful projects
closed: 2026-12-24
because: answered
decision: build
outcome: Code, tests, licence and dependencies pass every written rule. What is missing is small: a way to report a weakness in private, a sentence on what happens if go4wind is given up, and two files for the scorecard. One maintainer, no users and an age of four days only change with time.
reopen: A company says why it did not take go4wind.
---

**A careful reader finds the code in better order than that of most modules, and the project younger than any rule likes.** What is missing and can be mended takes an hour.

## Measured

[data/companies-2026-12-24.md](../data/companies-2026-12-24.md) (S256), with the points of the Open Source Security Foundation (S257), Kubernetes (S259), GitLab (S260) and the CNCF (S261):

- go4wind brings no other modules along, its tests reach 95.4% of the statements, `govulncheck` finds nothing, and importing it costs less than a millisecond.
- Google's capslock confirms that `go4windmerge` can't touch files, programs or the network, that `go4windhttp` only answers requests, and that `go4wind` has no network of its own and starts only `go list` (S262).
- There is no `SECURITY.md`, and private reports are switched off on GitHub. 144 of the 200 most popular Go projects have such a file.
- The scorecard that deps.dev shows would give 5.7 of 10 after the release, 7.4 with three small files, and 8.2 once the repository is 90 days old (S258).

## Reported

- Kubernetes asks if a module is maintained, if it is needed at all, if it is the original, and looks for `init` functions (S259). GitLab wants each new module argued for (S260).
- In the Go survey of 2025, people judge a module by activity, quality, recent use and the organizations behind it (S175). go4wind has the first two.
- 59% look more closely at packages that an AI has made, says a survey of a company that sells tools for that (S263).

## Opinion

**Build before 1.0.0 is announced:**

1. `SECURITY.md`: what counts as a weakness, with a link to the README's section on projects that you don't trust, and the link to GitHub's private report. The owner has to switch these reports on, under Settings, Advanced Security. That fits next to the rename that is waiting anyway.
2. One sentence in the README: if go4wind should ever be given up, Tailwind's own command writes the same stylesheet from the same files. It is the best answer to a young project with one maintainer, and nothing else in the README says it.
3. The file with the signatures next to the programs of a release, and `osv-scanner.toml` next to the lock files of the tests, with the reasons.

**Up to the owner:** a sentence on how go4wind was made. The commits say that an AI wrote most of it. Whoever finds that alone may feel misled, and whoever reads it together with the nightly comparison learns why it can be trusted all the same. Several places where Go developers look ask for it too (Q27).

**Drop** the badge, a second maintainer in name only, and anything else that would only improve a number.
