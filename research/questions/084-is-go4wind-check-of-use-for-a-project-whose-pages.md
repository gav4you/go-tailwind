---
id: 84
question: Is go4wind check of use for a project whose pages are in React, Vue or Svelte?
status: closed
reach: 4
impact: 3
effort: 2
from: Q80: four of five new Go projects with Tailwind have a front end in JavaScript
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Yes. It finds mistakes in 41 of 88 stylesheets for such pages, and of more than 100 names that I read only one was wrong, which #130 corrects. A plugin for ESLint reports 1,973 names in 55 front ends where go4wind check reports 84. Nine of ten of these are the project's own classes. What is left to do is to say so on the page about front ends.
reopen: A front end shows false alarms, or a plugin for ESLint or Biome learns to tell a project's own classes from mistakes.
---

## Measured

[data/frontcheck-2026-12-24.md](../data/frontcheck-2026-12-24.md) (S285):

- **It finds something in 4 of 10.** 28 of 69 projects have wrong classes in their front ends, mostly colors that the theme lacks, typing mistakes, and components from shadcn without the plugin that they need.
- **It is right.** Of more than 100 names that I read, one was a false alarm, a string in a type of TypeScript.
- **It misses little.** The plugin for ESLint finds four names more that are mistakes, one of them in ten projects, because shadcn's own component has it.
- **Hardly anybody has something like it.** One of these projects has a plugin for ESLint that could tell, and about one in 200 files called `package.json` with Tailwind on GitHub.

## Reported

The plugin's page says that it reports every class that Tailwind doesn't know, and that one lists one's own classes as patterns to ignore (S284).

## Opinion

**Build** two small things: the correction for types (#130), and a sentence on the page about front ends, because nobody expects a tool from Go's side to check React pages. A plugin for ESLint isn't worth building. Who wants to see mistakes while typing needs it in the editor, and there [the existing tools](../data/editors-2026-12-24.md) are.
