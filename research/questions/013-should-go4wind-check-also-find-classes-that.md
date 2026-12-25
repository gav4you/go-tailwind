---
id: 13
question: Should go4wind check also find classes that contradict each other, as IntelliSense does?
status: closed
reach: 3
impact: 3
effort: 2
from: Tailwind discussion 5698, 37 votes
opened: 2026-12-23
closed: 2026-12-24
because: answered
decision: wait
outcome: It is rare. One class list in 900 has two classes that set the same properties, and at least a third of those are meant. It is worth a rule only once go4wind check reads version 4 and has everything for it at hand.
reopen: go4wind check works with version 4.
---

## Measured

With `go run ./compare conflicts -n 60 DIR`, on the 311 public projects with version 4 whose stylesheet go4wind builds. It uses the rule of the editor extension: two classes in one attribute set the same properties under the same conditions. Attributes that choose between classes with `{{if}}` are left out.

| | |
|---|---:|
| Class attributes with two classes or more | 144,962 |
| … with classes that contradict each other | 162 (0.11%) |
| … the same, in one project's test page that shows every class | 108 |
| … with the same class twice | 63 |
| Projects with at least one of the first kind | 56 of 311 |

Of 60 taken at random when there were 150, 18 have a display class next to `hidden` or `htmx-indicator`, which a script takes away again. 5 are `outline outline-2`, as one writes it in version 3. Most of the others look like slips: `flex inline-flex`, `font-extrabold font-bold`, `px-3 px-2`.

## Reported

- 37 votes for such warnings at build time (S35), not done by Tailwind in five years.
- The editor extension has the rule, and in templ files it only works with extra settings (S6, S7).

## Opinion

- A tool that says nothing in four of five projects, and is wrong every third time in the fifth, doesn't earn trust. `go4wind check` should first be right about unknown classes.
- What people meet far more often are contradictions between a component's own classes and those that are passed to it. No checker sees these, because they come together when the page is built. That is question 16.
