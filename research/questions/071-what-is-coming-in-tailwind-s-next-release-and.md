---
id: 71
question: What is coming in Tailwind's next release, and what will go4wind need for it?
status: closed
reach: 4
impact: 3
effort: 2
from: Q54: go4wind follows Tailwind some weeks later
opened: 2026-12-24
distinct: Q54 is about the work of the last releases, this is about what is on Tailwind's main branch and not released yet
closed: 2026-12-24
because: answered
decision: wait
outcome: 51 fixes since 4.3.5, and nothing new. 22 of them touch the CSS. For 420 real stylesheets of Go projects the main branch writes the same bytes as 4.3.5, and only 8 of Tailwind's own tests differ from go4wind. So the port can wait for the release, and is small.
reopen: Tailwind 4.3.6 or 4.4 is released.
---

## Measured

[data/releases-2026-12-24.md](../data/releases-2026-12-24.md#what-is-on-tailwinds-main-branch) (S227), with Tailwind's main branch of 9 December 2026:

- All 420 stylesheets of public Go projects are the same as with 4.3.5, byte for byte.
- 8 of Tailwind's own tests give something else than go4wind does now: mixins in `@apply`, relative selectors in `@scope`, colors that are `inherit` with an opacity, and rare functions in brackets.
- `go4wind -watch` has none of the five mistakes that Tailwind repaired in its own watch mode.

## Reported

The changelog has 51 entries for the next release (S185): 22 for the CSS or its speed, 17 for bundlers and the watch mode, 9 for suggestions in editors, and 3 for the upgrade tool.

## Opinion

**Wait** for the release. The workflow for new releases will open an issue with what differs. Until then, following the main branch would make go4wind differ from the version that people have, and no real project would notice.

What there is to port then is small: 22 entries, four of which are only about speed.
