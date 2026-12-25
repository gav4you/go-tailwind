---
id: 30
question: What does somebody see in git diff after the first build with go4wind, and can they tell where it comes from?
status: closed
reach: 5
impact: 4
effort: 2
from: Q26: 381 projects publish their stylesheet
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Nothing, if the newest Tailwind wrote the file before. All 10 stylesheets of that kind stay the same, byte for byte. But 95% come from an older version, and then hundreds of lines change, because the build is also a step to the newest Tailwind. Nobody can tell that from what go4wind prints. One line would do, when it replaces a file that names another version. Built in PR 105.
reopen: go4wind says it, and people still ask.
---

## Measured

[data/first-diff-2026-12-24.md](../data/first-diff-2026-12-24.md) (S177), 384 stylesheets that 374 projects publish:

- 17 of them are from Tailwind 4.3.5 or 3.4.19. All 10 from 4.3.5 stay the same.
- From 3.4.15 to 3.4.17, half of the diffs show only the version's name.
- From 3.4.13 and older, each diff has at least 220 changed lines, half have 284. From 4.0 to 4.2, half have 710.
- The minified files of version 3 changed also when 3.4.19 wrote them, because `go4wind` minified those in another way. Since main at e6ee741 it doesn't, and 6 of these 7 stay as they are. The other one is out of date.

## Opinion

1. **Build: one line when `go4wind` replaces a stylesheet that names another version of Tailwind in its first line.** For example `static/app.css is from Tailwind 4.1.18, and this is 4.3.5. So lines that you didn't touch can change.` It comes once, because the new file names the new version. It is the moment when somebody decides whether they can trust `go4wind`, and without that line the blame falls on it.
2. **Build: two sentences in the README,** next to "In place of Tailwind's command": the first diff can be large if the file is from an older Tailwind, and who wants to see that `go4wind` changes nothing builds with Tailwind 4.3.5 first.
3. That strangers' files come out the same to the last byte is the best proof that go4wind has. It can be said in the README in one line.
