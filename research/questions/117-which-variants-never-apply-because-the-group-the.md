---
id: 117
question: Which variants never apply because the group, the peer or the dark class that they need is nowhere in the project?
status: closed
reach: 4
impact: 3
effort: 3
from: question 112, which left out classes that need a class on another element
opened: 2026-12-26
distinct: Q112 is about a class that needs another one on the same element, this one about variants such as group-hover, peer-checked and dark, which need something elsewhere in the page
closed: 2026-12-26
because: answered
decision: drop
outcome: It happens a lot and hardly matters. About 380 classes with peer and 600 with group have no such element in the same file, but nearly all are leftovers of copied components, or the group is in another component. Something is missing on the page in about eight places of six projects. The dark theme was the exception, and became question 124.
reopen: Somebody reports a mistake with group or peer that cost time, or a way to follow components from file to file makes the certain cases visible.
---

## Measured

[Classes that wait for a `group` or a `peer` that isn't there](../data/peer-2026-12-26.md) (S392), in 949 public Go projects:

- **Nowhere in the project** is the `peer` for 165 classes in 32 projects and the `group` for 49 in 11. They are like `peer-disabled:cursor-not-allowed` on a label whose field is never disabled.
- **Not in the same file** is the `group` for 595 of 2,932 classes. It can be around the component, so this says little.
- **In the wrong place** is the `peer` in about eight places of six projects, where a check mark or a menu never shows.

## Opinion

**Drop it.** A rule would name hundreds of classes, and about eight of them are worth a look. Whoever sees such a list once ignores the next one. The few real mistakes show as soon as somebody clicks the checkbox.
