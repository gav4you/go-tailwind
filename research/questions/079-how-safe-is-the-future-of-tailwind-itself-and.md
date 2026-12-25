---
id: 79
question: How safe is the future of Tailwind itself, and what would go4wind do without it?
status: closed
reach: 5
impact: 4
effort: 1
from: Q71: go4wind is worth as much as the Tailwind that it follows
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: drop
outcome: Safer than at the start of the year. Shopify bought the company in September, keeps the MIT License and the team, and changes go into Tailwind as before. New releases have become rarer, 11 this year after 39 last year, which makes it easier to follow. If Tailwind stopped, go4wind would go on working as it is.
reopen: Shopify changes the licence or the team, or Tailwind announces a version 5.
distinct: Q54 was about the work to keep up with Tailwind, and this is about whether Tailwind goes on
---

**Tailwind has a home again, and go4wind doesn't need it to go on working.** Q54 looked at the work that it takes to follow Tailwind. This is about whether there will be something to follow.

## Measured

- npm lists 39 releases for 2025 and 11 for 2026. There was none from 16 July to 2 November, and then two in one week (S266).
- 669 changes were merged in 2025. In 2026 there were 69 in the first quarter, 107 in the second, 47 until the sale and 100 since then (S267). Half of these 100 come from people outside the two who lead the project. One person wrote most of the rest.
- Nothing in the open changes points to a version 5 or to other CSS. They are corrections, faster watching and the tool that shortens class names (S267).

## Reported

- In January the company dismissed 75% of its engineers. Its revenue was down by close to 80%, because fewer people came to the documentation, while Tailwind was used more than ever (S228).
- On 9 September Shopify bought it: "Everything will always be MIT-licensed, and our team will continue to lead and maintain these projects". The paid components, Tailwind Plus, are closed to new customers (S225).

## Opinion

**Nothing to build.** What it means for go4wind:

- **It follows a project that is alive,** used 110 million times a week by npm's count (S225), and moves slowly enough to follow. The daily comparison with the newest Tailwind takes care of the rest.
- **It would survive without it.** `go4wind` has the whole of versions 3 and 4 in it, under licences that nobody can take back, and its tests have the expected stylesheets with them.
- **One person carries most of Tailwind now.** go4wind has one maintainer too. That is a risk for both, and no reason to choose the one or the other.
- **Whoever wants ready-made components can't buy Tailwind's any more.** That speaks for the free ones that Go projects import, such as templUI and daisyUI, and `go4wind` builds both without Node.
