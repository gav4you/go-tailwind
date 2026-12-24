---
id: 51
question: What do Tailwind's licence and brand rules ask of a port with another name?
status: closed
reach: 5
impact: 4
effort: 2
from: Q27: the places where people find tools ask who is behind them
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: A name of its own, and nothing that looks like an endorsement. go4wind does both, and the README says that Tailwind Labs isn't behind it. Only the repository still has a name that the rules speak against, go-tailwind, which is one more reason to rename it.
reopen: Tailwind Labs or Shopify change the rules, or ask a port to change its name.
distinct: Q50 is about the licences of the code, this is about the name
---

## Measured

[data/licences-2026-12-24.md](../data/licences-2026-12-24.md#tailwinds-name) (S221): all 43 licence texts are in the repository, and so is Tailwind's for both versions. None of the 197 descriptions in Tailwind's documentation, which is not open source, is in it.

## Reported

- Tailwind's rules ask for "your own brand name", and forbid names that emphasize the brand (S223). A name of the form "something for Tailwind CSS" is allowed.
- Three searches found no open-source project that was asked to change its name. A maintainer of Nuxt's module had doubts about "Nuxt Tailwind", and it was merged anyway (S224).
- Tailwind Labs belongs to Shopify since September 2026. The code stays MIT (S225).

## Opinion

**Build**, which is almost nothing:

- The rename to go4wind, which version 1.0.0 waits for already.
- A description for the repository on GitHub, which has none now. "Tailwind CSS 3 and 4 in pure Go, without Node" fits the rules, and people find projects by it.
