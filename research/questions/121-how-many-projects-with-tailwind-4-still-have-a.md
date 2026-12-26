---
id: 121
question: How many projects with Tailwind 4 still have a config of version 3 that nothing reads, and does go4wind say what they lose?
status: closed
reach: 3
impact: 3
effort: 2
from: question 112: one of its projects has a config of version 3 left over that loads the plugin, and version 4 doesn't read it
opened: 2026-12-26
distinct: Q32 names what a class needs when it is missing. This one starts at the config: what is in it that no stylesheet gets
closed: 2026-12-26
because: answered
decision: build
outcome: 49 of 407 projects with Tailwind 4 have a config that nothing reads, and 27 of their 48 stylesheets stay the same with it. In seven projects the pages use classes that only this config has. The check reported 23 such places in six of them and gave a wrong reason. Now it names the config and the line that loads it, and that line brings all 23 back (#226).
reopen: Somebody is told to load a config that breaks their pages, or Tailwind looks for configs by itself again.
---

## Measured

[Configs that Tailwind 4 doesn't read](../data/unread-2026-12-26.md) (S395), an update of the first row in S283:

- **12 of 100 projects with Tailwind 4 have one, and most don't need it.** Of the 48 stylesheets that build with the config, 27 stay the same and 10 get other values.
- **In seven projects the pages use classes that only the config has.** For these the check had "did you mean "text-primary"?" or "the theme has no color", so the hint led away from the cause.
- **The line in the new message is right in all 23 places** of six projects, and no other finding on 1,020 stylesheets is new or gone.
- In the seventh project the check says nothing about 12 classes, because one page loads Tailwind's script with the same colors. That is a question of its own (Q128).

## Reported

- "JavaScript config files are still supported for backward compatibility, but they are no longer detected automatically in v4" is what Tailwind's guide says (S368). Its command says nothing when there is one.
- One project lost its colors and its font this way (S396). In two others the config is a leftover, one with all its values in the stylesheet (S397) and one with five colors that no page uses (S398).

## Opinion

**Build it.** It is a small change to a message that was wrong. The check already knew that the class is missing, and the file with the answer is in the project.

A message about each unread config would be too much: for half of the projects it is only a file to delete, and the build says so already.
