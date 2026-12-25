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
closed: 2026-12-25
because: answered
decision: build
outcome: Yes, on main since pull request 177. The system tells go4wind about a save. With 6,655 files it shows up after 59 ms, which took 272, and Tailwind's command needs 55. With 300 files go4wind is faster than Tailwind's command.
reopen: Somebody's saves show up late or not at all, or the 3 to 5% of a core before the first save bother someone with thousands of files.
---

## Measured

[data/watch-2026-12-25.md](../data/watch-2026-12-25.md) (S299):

- **In made-up projects** with 50 to 6,655 files a save is in the stylesheet after 30 to 59 ms. With version 1.1 it took 66 to 272, and with Tailwind's command it takes 55 in all of them.
- **In the two largest real projects** it is 0.07 and 0.27 seconds on a busy machine, in place of 0.28 and 1.04.
- **No save is missed** in 180 quick ones, on Linux, Windows, macOS and three BSDs.

On the day before (S146), of 982 stylesheets of public Go projects 25 read more than 1,000 files, 7 more than 2,000, and one project more than 5,000.

## Opinion

The first answer to this question was to leave it: one project of 937 would notice, and code for each system is a risk in a part that is easy to break. Another thread built it all the same, and the numbers are better than expected: small projects gain too, and waiting costs next to nothing after the first save. The risk was met with a test on each system, and by going on to look at the files where the system says nothing.
