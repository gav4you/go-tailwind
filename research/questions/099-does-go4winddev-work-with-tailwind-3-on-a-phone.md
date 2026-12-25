---
id: 99
question: Does go4winddev work with Tailwind 3, on a phone, and with an app behind another server?
status: closed
reach: 3
impact: 3
effort: 2
from: Issue 162: what the scenarios did not try. What they did try showed three faults in go4winddev
opened: 2026-12-25
closed: 2026-12-25
because: answered
decision: build
outcome: Yes, with three corrections. Tailwind 3 behaves like version 4 in all 37 situations. Behind sixteen servers and tools it works, but behind Vite and Browsersync a page never noticed a restart, and behind older versions of air no new styles came through. On an emulated iPhone a page whose connection had died never came back, and on Android only after 31 seconds. Now it takes four to five. Built in PR 186.
reopen: Somebody reports a server, a tunnel or a phone with which open pages don't follow.
---

## Measured

[data/preview-2026-12-25.md](../data/preview-2026-12-25.md) (S307):

- **Behind another server:** nginx, Caddy, Traefik, templ, air, Vite, Browsersync and Go's `ReverseProxy`, some in several ways. New styles show after about 50 ms and a restart within 1.1 seconds. Behind Vite and Browsersync it takes 2.0, where the page never noticed.
- **On a phone:** on an emulated iPhone and an emulated Android phone, a page that was in the background for a minute catches up within two seconds. After its connection had died it takes 3.7 and 4.5 seconds.
- **With Tailwind 3** all 37 situations end as with version 4.
- air could not start the app again in 7 of 12 tries, because the faster watch mode (Q81) kept the port for 15 ms. That was never in a release.

## Reported

- air's proxy held back what the app had sent until more came. It was corrected there in January 2026 (S306).

## Opinion

**Build**, and it is done: the app says its state every two seconds, so that a page can tell a quiet connection from a dead one. That costs next to nothing in development and isn't there in production.
