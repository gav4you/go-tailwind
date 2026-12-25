---
id: 33
question: How do Go apps serve their stylesheet, and what goes wrong with caches and go:embed?
status: closed
reach: 5
impact: 3
effort: 3
from: Q26: 109 projects embed their stylesheet
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Two in three of the projects that embed their stylesheet send it again in full for every page, because Go's file server gives browsers nothing to go by. 18 others keep it for a day to a year at an address that never changes, so visitors get old styles after a deploy. go4windhttp does both right, even in one line for the address that is there. The README should show that line.
reopen: Go sends an ETag for embedded files, or apps ask for the same for their other files.
---

## Measured

[data/serving-2026-12-24.md](../data/serving-2026-12-24.md) (S188):

- An embedded stylesheet from `http.FileServer` is loaded in full for each page view, tested in Chromium. It has no date, no `ETag` and no compression.
- 397 of 1,323 projects embed their stylesheet. In 257 of them (65%) nothing changes that. The one in the middle is 29 KB, a tenth are larger than 123 KB.
- 18 projects make the opposite mistake: a browser may keep the file for a day to a year, and the address stays the same after a deploy.
- `mux.Handle("GET /static/app.css", go4windhttp.New("/static/", css))` puts both right in an app that has its static files already: 33 KB in place of 238, then "304 Not Modified". No page has to change. The file has to be called `app.css` until pull request 92 is in, and with gin the address has to be outside of the folder with the static files.

## Reported

Embedded files have no date, because Go drops the dates of files in modules (S190). An `ETag` for them is accepted for Go, and a fix waits for review since May 2026 (S189). So this part will go away one day. Compression and an address that can be kept for good will not.

## Opinion

**Build, documentation only.** `go4windhttp` is right, but the README shows it only for an app that gives up its own address and changes its pages. It should say first what is wrong with `http.FileServer`, and show the one line. With echo and fiber the same handler works too, and with gin at an address outside of the folder, wrapped as in the table at the end of the page. That is worth a table in the README, because 64 projects embed with one of these.

**Drop:** a file server for all static files. There are packages for that, such as hashfs, and it has nothing to do with Tailwind.
