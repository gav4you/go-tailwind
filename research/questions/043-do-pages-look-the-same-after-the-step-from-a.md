---
id: 43
question: Do pages look the same after the step from a project's own Tailwind version to that of go4wind?
status: closed
reach: 5
impact: 3
effort: 3
from: Q30: the first build is also a step to the newest Tailwind
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Yes, but for the font. Of 24,000 elements from real pages none looks different with 3.4.19 than with 3.4.1 and later, and hardly any with 4.3.5 than with 4.1.18 and later. But Tailwind 4.3.3 has another default font, and 4 of 10 projects with version 4 would get it with their first build. Nothing tells them that this isn't a mistake of go4wind.
reopen: A new version of Tailwind changes how a class looks, or somebody's page looks different after the step to go4wind.
---

## Measured

[data/looks-2026-12-24.md](../data/looks-2026-12-24.md) (S200), in Chromium with 17 versions of Tailwind from npm:

- **Version 3:** 0 of 11,995 elements change from 3.4.1, 3.4.3, 3.4.10 or 3.4.17 to 3.4.19. From 3.3.7 it is 73, and each of them has a class that only 3.4 knows, such as `size-4`. 256 of 280 projects have a 3.4.
- **Version 4:** 0 of 11,998 change from 4.3.0 to 4.3.5, and 12 from 4.1.18, all because of `scrollbar-none` and `scrollbar-thin`, which are new. From 4.0.0 it is 103, most of them in ways that nobody sees.
- **The font:** 234 of 420 stylesheets for version 4 show Tailwind's default font. Of 210 projects whose version is known, 81 show it and are older than 4.3.3.

## Reported

- The font was changed in 4.3.3 for Windows in Japanese (S202). People saw it on Ubuntu and in the pictures that their tests take, not on macOS, and asked why it came in a patch release. A maintainer gave the lines that bring the old font back (S201).

## Opinion

**Build**, a few lines of text and no code: say in "Moving a project from Node" that the first build is also a step to 3.4.19 or 4.3.5, that pages look the same from 3.4 and 4.1 on, and that the default font is another one since 4.3.3, with the lines that keep the old one. `go4wind init` could say it to the projects that it concerns: the header of their old stylesheet names the version, and the new one shows if the default font is in use.

**Drop:** older versions of Tailwind as an option of go4wind. There is next to nothing that they would show in another way.
