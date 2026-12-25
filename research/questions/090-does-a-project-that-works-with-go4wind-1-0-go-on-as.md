---
id: 90
question: Does a project that works with go4wind 1.0 go on as it is with 1.1 and 1.2?
status: closed
reach: 5
impact: 4
effort: 1
from: CHANGELOG.md: what works with version 1.0 goes on as it is
opened: 2026-12-25
closed: 2026-12-25
because: answered
decision: drop
outcome: Yes. No project loses its build, 959 of 965 real stylesheets are the same to the byte in 1.0 and 1.1, and the other 6 differ for reasons that the notes give. Options and Go code keep working. go4wind check, as one of a project's tests, starts to fail in 38 of 458 projects, which the notes say too. There is nothing to build. The branch for 1.0.0 needs two fixes and two changes of the API that came after its commit.
reopen: A later version changes the CSS of a real project without a line in the notes.
---

## Measured

[data/versions-2026-12-25.md](../data/versions-2026-12-25.md) (S288):

- **CSS:** 1.0 and 1.1 build 965 stylesheets alike, 959 of them byte for byte. 19 more build with 1.1 and none less. From 1.1 to `main` all 984 are the same.
- **Options and Go code:** nothing is gone, except six fields of package `tailwind` that `5acb806` still has. They have to go before 1.0.0 is tagged.
- **`go4wind check`:** of 458 projects that pass with 1.0, 30 get reports of true mistakes, and 8 stop because they have no classes to check. 15 others pass now that failed before.

## Opinion

**Drop** it, because the promise holds and the notes say what differs. The numbers are good for the announcement: "we built 965 real stylesheets with both versions". They come from `main` before the releases, so do it once more with the tagged commits.
