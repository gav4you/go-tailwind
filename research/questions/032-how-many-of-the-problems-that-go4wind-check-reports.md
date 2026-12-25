---
id: 32
question: How many of the problems that go4wind check reports in real projects are real mistakes?
status: closed
reach: 4
impact: 4
effort: 3
from: PR 63, 72 and 74: go4wind check has grown, and a check that is often wrong gets turned off
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Nearly all, 216 of 217 read by hand. Without a report, authors put only one in seven right, and five in six are still there. But 55% of the reports need a line in the stylesheet, a color or a plugin, and the message says only "unknown class". It should name the color or the plugin that is missing.
reopen: Users report false alarms, or the message names what is missing and it can be tested with real projects.
---

## Measured

[data/check-2026-12-24.md](../data/check-2026-12-24.md) (S191):

- 216 of 217 reports, chosen by chance from 86 projects, are right. NOTES.md had 199 of 200 before.
- In 245 projects with several released versions, authors put 14% of the mistakes right and took 3% out. 83% are still there, half of them for at least 78 days. None of these authors had seen a report.
- 44 of the 59 corrections, in nine projects, were in the stylesheet. 15, in twelve projects, were in the page.
- In the newest versions of 878 projects, 382 have 1,641 different classes without CSS. 743 are a color that the theme lacks (157 projects) and 158 a class of a plugin that go4wind has (40 projects). For both, the message is only `unknown class "…"`.

## Reported

Nobody has reported a false alarm or asked for another message. There is no release yet, so hardly anybody can have used `go4wind check`.

## Opinion

**Build:** a reason in the message for these two kinds. For example:

```
unknown class "bg-muted": the theme has no color "muted"
unknown class "animate-in": it is in the plugin tailwindcss-animate, which input.css doesn't load
```

go4wind knows both already: which utilities take a color, and what its own plugins make. The first one helps in 157 of the 382 projects with reports, the second in 40.

**Drop:** suggestions for classes that lack the space between them, such as `p-3bg-red-500`. There is one in all projects.

**Drop:** the one false alarm, a TypeScript type in front of an object with class names. It happens once in 1,641 reports.
