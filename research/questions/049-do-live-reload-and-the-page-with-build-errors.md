---
id: 49
question: Do live reload and the page with build errors work in an app with a strict Content-Security-Policy?
status: closed
reach: 2
impact: 3
effort: 1
from: Q41: the packages were measured, but not in an app that sets security headers
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Yes, with each policy that lets the app's own scripts, styles and connections through, as 4 of 5 of the projects that send one do. With nonces alone the script for live reload is blocked, and nothing in the README says what to do.
reopen: Somebody asks for a nonce in the tags.
---

## Measured

[data/policies-2026-12-24.md](../data/policies-2026-12-24.md) (S205), in Chromium with six policies:

- With `script-src`, `style-src` and `connect-src 'self'` everything works, also the page with build errors. go4wind needs no `unsafe-inline`.
- With a nonce as the only thing that lets scripts through, live reload doesn't work, because `Styles.Tags` can't add one.
- 129 of 950 projects have a policy in their Go code. 101 allow scripts from the app itself, and 12 only those with a nonce.

## Opinion

**Build**, one sentence in the README beside live reload: a page needs `'self'` for scripts, styles and connections while you develop, and with nonces only, add it there.

**Wait** with a nonce in the tags. It would be for 1 of 100 projects, and only while they develop.
