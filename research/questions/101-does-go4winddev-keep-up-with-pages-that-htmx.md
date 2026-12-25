---
id: 101
question: Does go4winddev keep up with pages that htmx, Datastar, Turbo or Alpine change?
status: closed
reach: 4
impact: 3
effort: 2
from: "Q99: the live preview was only tried with pages that load as a whole. 856 of 1,303 public projects with Tailwind have htmx in their pages"
opened: 2026-12-25
distinct: Q99 is about what is between the page and the app, this one about scripts that change a page without loading it
closed: 2026-12-25
because: answered
decision: build
outcome: Mostly. New styles, templates and restarts show with all seven scripts. But with htmx 1 and 2, Back showed the old text after a template had changed, the message about a mistake went away with the next link, and tags in the body slowed a page down with each link. All three are corrected in PR 189. 856 of 1,303 projects have htmx, so it was worth it.
reopen: htmx, Turbo or Datastar gets a version that changes pages in another way, or somebody reports a page that doesn't follow.
---

## Measured

[data/htmx-2026-12-25.md](../data/htmx-2026-12-25.md) (S308):

- 856 of 1,303 public Go projects with Tailwind have htmx in their pages, 244 Alpine, 52 Datastar, 7 Turbo and 2 Unpoly. 180 use `hx-boost` and 209 `hx-push-url`.
- Seven of these scripts were tried in Chromium with two pages: htmx 1.9, 2.0 and 4.0, Turbo, Unpoly, Alpine and Datastar.
- Before the correction, Back showed an old page with htmx 1.9 and 2.0. The message about a mistake went away with htmx and Turbo. With the tags in the body, six links led to four connections.
- Afterwards everything works with all seven, with the tags in the head and in the body.

## Reported

- With boosted links, an open page keeps its old stylesheet after a deployment. The author of htmx names the header `HX-Refresh` for that (S309).

## Opinion

**Build** the three corrections, which take a few lines in the script. **Drop** anything for pages that stay open during a deployment: that is the same with every stylesheet, and htmx has its answer.
