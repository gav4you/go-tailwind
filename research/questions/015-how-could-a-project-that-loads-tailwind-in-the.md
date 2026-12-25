---
id: 15
question: How could a project that loads Tailwind in the browser get a real build in one step?
status: closed
reach: 3
impact: 3
effort: 2
from: Q2: one in five projects has no build at all
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: With go4wind it already can, and nobody says so. One command gives the same bytes as Tailwind for all 180 projects that have no settings, and for the rest a small program can take the settings out of the page. A section in the README comes first, then go4wind init.
reopen: Few people use the command once it is described, or the script gets settings that a program can't take out.
---

## Measured

[data/browser-2026-12-24.md](../data/browser-2026-12-24.md) (S103):

- 247 of 1,361 public Go projects with Tailwind (18%) have the script and no other way to get Tailwind. 229 of them are on version 3.
- 207 give it no settings. 28 have a `tailwind.config` object, 10 plugins in the address, 5 a style element.
- With these settings written into files, `go4wind` builds the same bytes as Tailwind for all 255 stylesheets that Tailwind can build, without a JavaScript engine.
- 5 projects put class names together while the app runs. Only these would lose styles.
- The script is 75 KB compressed for version 4 and 123 KB for version 3. Half of the stylesheets have at most 4.3 KB. A page of a shop shows after 440 instead of 956 ms on a phone.

## Reported

GitHub's search finds 24 issues and pull requests in Go projects that name the script and production. About half of them are about getting rid of it. Five that say why:

- The script makes the pages useless in closed networks (S105), and without the other server there are no styles at all (S107).
- The content security policy has to allow a script from outside and inline styles (S104, S106).
- Pages show without styles for a moment (S104, S107), and every page compiles its styles again (S108).
- Tailwind warns in the console and in its documentation: not for production (S22, S106, S108).

What they did about it: one put Node into its Docker build (S106), one committed the CSS that the standalone program writes (S105), one gives up Tailwind for plain CSS rather than add a build (S107). One regrets that its promise of "no frontend build step" is gone (S104).

## Opinion

These projects chose the script to have no build. So the way out has to be as short as the script. With `go generate` it can keep that promise: the build is a line in a Go file, and needs neither Node nor a program to download.

1. **A section in the README, "From the browser script".** For version 4, `go4wind -o static/styles.css`. For version 3, the same with `-tailwind 3 -content './**/*.{templ,go,html}'`. Then a `<link>` in place of the script. This is all that 3 in 4 of them need.
2. **`go4wind -tailwind 3` without a config should look at the files as version 4 does.** Today it writes a stylesheet without classes and ends without an error. Tailwind 3 does that too, but it helps nobody.
3. **`go4wind init`** for the others: find the script, write the settings into a config and an input file, build once, and say which line to put in place of the script. It should name the class names that are put together while the app runs. The program that did it for the measurement has 250 lines.
