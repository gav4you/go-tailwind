---
id: 109
question: Which rules in a project's own CSS switch the classes of Tailwind off, and can go4wind say so?
status: closed
reach: 4
impact: 4
effort: 2
from: found in the trial for question 13
opened: 2026-12-25
distinct: Q13 is about two classes of one element, Q87 about declarations that no browser reads, Q44 about own CSS that no page uses
closed: 2026-12-25
because: answered
decision: build
outcome: Any rule in no layer does, because Tailwind 4's classes are all in one. 293 of 432 public stylesheets have such rules, 23,869 in all, and 74 of them in 38 stylesheets take the effect from a class on a page. With #200 `go4wind check` names these, with a class that they hit and the layer they belong into.
reopen: Somebody reports a rule that go4wind names and that does no harm, or CSS that a page links separately turns out to be the more frequent cause.
---

## Measured

[Own rules that switch Tailwind 4's classes off](../data/layers-2026-12-25.md) (S333), over 462 stylesheets of public Go projects with version 4:

- **One in twelve has it.** 20 of these 38 have one such rule, and the most is 8. 14 of them passed the check before without any problem.
- **It is visible.** Among the 74 are a dark mode that never shows, a table that is missing on large screens, and pages without any spacing.
- **None of the 210 classes that `go4wind` calls dead has an effect in Chromium.** 43 more are dead that it doesn't find, because it only looks at rules for elements and classes.
- **The advice works.** With the rule in the layer that the message names, the class has its effect again. For the classes of daisyUI that is a layer of its own, because in `components` the rule would lose against daisyUI.
- **It costs little:** 3% more processor time for a check, and nothing for a build without a rule for `*`.

## Reported

- Tailwind's maintainers know it as "an unfortunate side effect" of cascade layers, and answer the same question since February 2025 (S329, S330). The way out is always the same: put the rules into a layer.
- A template for apps had a reset in no layer, and the projects that were made from it wrote `!hidden` to get around it (S331).
- ESLint, Biome and Stylelint have a rule for it, and each reports every rule that is in no layer (S326, S327, S328). None of them looks at the pages.

## Opinion

**Build:** it is the most frequent visible mistake that the check did not know, it can be told without guessing, and a tool that reads both the CSS and the pages is the only one that can tell the 74 rules from the other 23,795. Stylesheets that a page links separately stay out: 85 of 99 findings in them would be wrong, because they belong to other pages.
