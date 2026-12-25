---
id: 14
question: Do Go apps need stylesheets that are built while the app runs, for each account or theme?
status: closed
reach: 2
impact: 3
effort: 2
from: Q3: it is Rocketwind's main reason to exist
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Few do, but for them there is nothing good. Not for the colours of each account, because variables do that without a build. But where people or an AI write the pages, eight Go projects start Tailwind's program with hundreds of lines around it. go4wind's engine does the work inside the app, ten times as fast and with 2 MB in place of 76. It only needs one small function that takes texts and gives the stylesheet.
reopen: An app wants more than that, such as a stylesheet that grows with each request, or somebody uses the function for thousands of accounts.
---

## Measured

[data/runtime-2026-12-24.md](../data/runtime-2026-12-24.md) (S121):

- 179 public repositories have a Go function that starts Tailwind. 8 of them do it while they run: Wave Terminal (22,870 stars), esm.sh (4,203), go-react-ssr (187), and five that hardly anybody knows yet. 49 are frameworks and site generators that do it for the people who use them.
- Inside a Go program, half of the 243 projects with files up to 1 MB take 13 ms and 2 MB of memory, 9 of 10 at most 29 ms and 6 MB. Tailwind's program takes 136 ms and 76 MB for the same half.
- 414 of 420 stylesheets have the same bytes as Tailwind's, as with `go4wind`.
- The engine makes a program 5.1 MB larger.
- go4wind doesn't offer this today: `go4wind.Build` wants files, and the parts that take texts are documented as open to change.

## Reported

- A CMS says why the usual build isn't enough: "CMS content lives in the database, invisible to it" (S122). An AI site builder, a site host and a Django site have the same problem (S123, S119, S124).
- Their code is mostly there to keep a foreign program in check: a folder and files for each build, timeouts, killing child processes that stay, a queue because "two at once next to the server overflow a 256 MB VM" (S123), up to 1,293 lines (S124).
- Wave Terminal takes npm packages along and runs them with Electron, for apps in Go (S125).
- The two public projects that use another engine in Go do it for this: text and class names in, a minified stylesheet out (S126).
- For the colours of each customer nobody needs a build: apps set the variables in the page (S127).
- Rocketwind names stylesheets built inside an app as a use of its own (S39).

## Opinion

Something that only an engine in Go can do for Go apps, and cheap, because all parts are there.

1. **One function that takes texts**, for version 4: the stylesheet, pages or class names, and whether to minify. It reads no file, takes only the plugins that are written in Go, and runs no code. So it is safe with text from strangers as well (Q19), as long as the app limits its size.
2. **No more than that.** No cache, no handler that builds for each request, nothing for accounts. The apps have these already, and each in its own way.
3. **A paragraph in the README** with two cases: pages from a database, and a theme for each customer, which needs only variables.
4. **What comes out of it for the next question:** the 49 frameworks and generators have more users than these eight. What would they need to take go4wind's package in place of the program?
