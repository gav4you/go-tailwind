---
id: 107
question: Could go4wind check correct what it finds by itself, and who would want that?
status: closed
reach: 3
impact: 3
effort: 3
from: Q105: 7,985 findings of go4wind check in 449 public projects. A third of them name one class to write instead, and people have to do that by hand
opened: 2026-12-25
distinct: Q92 read whether the suggestions are right, Q9 is about the step from version 3 to 4
closed: 2026-12-25
because: answered
decision: drop
outcome: It could, and hardly anybody would gain. The median project with such findings has two places to correct. In the ten with the most places the suggested class is wrong for three of four, because the theme lacks a color or something else was meant. None of four linters for Tailwind corrects unknown classes by itself.
reopen: Somebody asks for it, or go4wind gets a command that moves a project to Tailwind 4 (Q9), where the same names change in many files.
---

## Measured

[The classes that `go4wind check` suggests](../data/suggestions-2026-12-25.md#could-it-write-them-into-the-files) (S291), over the 949 public Go projects with a stylesheet of their own:

- **A third of the findings** name exactly one class to write instead: 2,637 of 7,976, in 294 projects.
- **The median project has two such places,** with the same name in both, and 225 of the 294 have at most five.
- **In the ten projects with the most places,** which have 59% of all, the suggestion is right for 362 of 1,550. For 954 the templates are right and the theme lacks a shade or writes a color so that it takes no opacity. For 234 something else was meant.
- **Authors choose for themselves.** Where they corrected a wrong class in a later version, it was another one than `go4wind check` suggests in 12 of 15 places.

## Reported

- ESLint tells the authors of rules to correct by themselves only what doesn't change how a program behaves, and otherwise to suggest (S324). A corrected class changes the page.
- The linters for Tailwind follow that. eslint-plugin-better-tailwindcss has a correction for 12 of its 15 rules, and none for unknown classes (S321). oxlint-tailwindcss names the class to write, for the editor to take over (S322). tailwind-lint corrects only spellings that give the same CSS (S323).
- A wrong correction hides the mistake. For a percentage that oxlint-tailwindcss didn't know, it offered another, "which moves the gradient stop and leaves the lint green" (S322).
- Three searches in GitHub's issues for people who want this brought up none among the first results.

## Opinion

**Drop.** The output of `-json` has the file, the line, the column and the suggestions, so that a script or an assistant can do it for a project that needs it.

**What follows:** a project with hundreds of findings doesn't need an option that writes. It needs to see that they have few causes, and that is question 108.
