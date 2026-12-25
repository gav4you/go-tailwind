---
id: 81
question: Can a save show up as fast as with Tailwind's own command in a project with thousands of files?
status: closed
reach: 2
impact: 3
effort: 3
from: Q55: the README names large projects in watch mode as a case where Tailwind's own command is better
opened: 2026-12-24
distinct: Q23 was about the cost while nothing changes and about missed saves
closed: 2026-12-24
because: answered
decision: drop
outcome: Nearly, with a few lines more. But only one of 937 projects has so many files that somebody would notice.
reopen: Somebody with thousands of files finds watch mode slow.
---

**Measured** (S146)

- With 3,395 files a save shows up after 0.16 seconds, and with 6,655 files after 0.59. Tailwind's program takes 0.06 and 0.08.
- Of 982 stylesheets of public Go projects, 25 read more than 1,000 files, and 7 more than 2,000. Only one project has more than 5,000.
- `go4wind` looks at the files over and over, and rests 50 times as long as a look takes. In the largest project that is most of the time that a save takes.

**Opinion**

- It could look at the files that were saved last every tenth of a second, and at the others as now. These are mostly the ones that are saved again. That is a small change, but watch mode has many cases that are easy to break, and one project of 937 isn't worth that.
- Notifications from the system, as Tailwind uses them, need code of their own for each system, and miss changes on network drives and in some containers. They aren't worth it for this either.
