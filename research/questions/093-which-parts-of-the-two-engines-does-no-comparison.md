---
id: 93
question: Which parts of the two engines does no comparison with Tailwind reach, and are they right?
status: closed
reach: 5
impact: 4
effort: 3
from: Q92: some suggestions were wrong although all tests passed, because no test had looked at them. The same can hold for parts of the engines
opened: 2026-12-25
distinct: Q3 and Q4 compared what real projects use, Q61 and Q72 files and plugins. None asked which code of go4wind no comparison has ever run
closed: 2026-12-25
because: answered
decision: build
outcome: 5.4% of the statements in the engines were run by no test. 3,430 cases written for them, compared with Tailwind from npm, showed eight faults, and 3.4% are left. One fault can hit people: a config written on Windows, with backslashes in its patterns, found no pages on Linux. The other seven need something that none of 1,247 real stylesheets and 600 configs has. All are corrected in PR 165.
reopen: Somebody finds a stylesheet that go4wind builds in another way than Tailwind, and the code for it is in the part that no comparison has run.
---

## Measured

[data/reach-2026-12-25.md](../data/reach-2026-12-25.md) (S293):

- **No test ran 2,520 of 46,924 statements.** After 323 cases for Tailwind 4 and 3,107 for Tailwind 3 it is 1,606. What is left is for errors of the disk, for limits, and for input that can't come.
- **Eight faults,** all with rare input but the first: `content: ['.\\views\\**\\*.html']` in a config for Tailwind 3 matched nothing on Linux and macOS.
- **Both minifiers:** 99,411 stylesheets that one change broke, and 2,734 written by hand. Four are different, and none of that matters to a browser.
- **Eleven functions** are called by nobody.

## Opinion

**Build:** done, in PR 165.

**Drop:** the last 3.4%. The faults got rarer with each round of cases. In the last round, six of 596 were different, and all six were the same thing, patterns for files.
