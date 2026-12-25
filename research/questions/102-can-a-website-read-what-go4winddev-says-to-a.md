---
id: 102
question: Can a website read what go4winddev says to a developer who visits it?
status: closed
reach: 2
impact: 4
effort: 1
from: Q99: the app in development also answers other computers, and Vite's development server had such a hole (CVE-2025-24010)
opened: 2026-12-25
distinct: Q19 is about a project that does harm, this one about a website that somebody visits while they develop
closed: 2026-12-25
because: answered
decision: drop
outcome: No. The app allows no other website to read it, and the browser refused all seven ways that were tried.
reopen: go4winddev gets a WebSocket, or answers with headers that let other websites read it.
---

## Measured

[data/preview-2026-12-25.md](../data/preview-2026-12-25.md#from-another-website) (S307): a page of another website tried `EventSource`, `fetch` with and without permission, a link and a script tag, on the messages, the stylesheet and the script. It learned nothing of what the app says. The stylesheet loads by a link, but its rules can't be read.

## Reported

Vite's development server let every website read it until January 2025 (S310). It allowed all of them by default, and its WebSocket didn't ask where a connection came from. A browser has no such rule for a WebSocket, but it has one for the server-sent events that `go4winddev` uses.

## Opinion

Nothing to build. That a website can reach the developer's own computer at all, with a name that it points there, is a matter of the app and the browser: then it could read every page of the app, not just what `go4winddev` adds.
