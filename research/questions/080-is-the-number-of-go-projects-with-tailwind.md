---
id: 80
question: Is the number of Go projects with Tailwind growing, and with which version do new ones start?
status: closed
reach: 4
impact: 3
effort: 1
from: Q75: nobody has looked if the number of people who could use go4wind grows
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: wait
outcome: Yes, fast, but not where go4wind helps most. New Go projects that name Tailwind went from 495 to 8,454 in a half-year within two years. Four of five of them have a front end in React, Vue or the like now, where Node is there anyway. Those that make their pages only in Go went from about 300 to 1,600. Three of four new projects start with Tailwind 4.
reopen: in June 2027, with the same searches
---

## Measured

- Of 10,000 new Go repositories on GitHub, 30 named Tailwind in their README in the second half of 2024, 90 a year later and 240 now (S275).
- In a sample of 919 of them, 92 of 117 with Tailwind have a front end in JavaScript now. In 2023 it was 25 of 139 (S276).
- Projects with only templates of Go: about 190 new ones in the second half of 2023, 300 a year later, 600 in 2025 and 1,600 now. The last number can be anything from 1,100 to 2,200.
- 90 of 117 new projects start with Tailwind 4, and 19 of the 25 without a JavaScript front end.
- New repositories for htmx or templ aren't more than in 2024.

## Opinion

The number that grows sixteenfold is not the number that counts. A project with React builds its stylesheet with the rest of the front end, and `go4wind`'s plugin for Vite saves it nothing that it would miss. For go4wind the second number counts: projects that write HTML in Go. That one doubles each year, on a small base.

**What follows for go4wind:** Tailwind 4 comes first, since only one of four new projects starts with version 3. Version 3 stays important for those that exist. And a page that explains go4wind should speak to people who write their pages in Go, not to everybody with Go and Tailwind.
