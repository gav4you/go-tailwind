---
id: 39
question: How often does a content pattern or @source match no file, and is that a mistake?
status: closed
reach: 4
impact: 3
effort: 2
from: Q35: rules for assistants name patterns that silently cover nothing
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Often, in 30% of the version 3 projects, and next to other patterns it does no harm. It is a line left over from Tailwind's documentation. Only when no pattern matches are all classes missing, in 6% of them, and then go4wind says nothing where Tailwind 3 warns. So one warning for that, and none for single patterns. Built in PR 99.
reopen: People report classes that are missing because of one pattern among several, and go4wind check didn't name the page.
---

## Measured

[data/messages-2026-12-24.md](../data/messages-2026-12-24.md) (S193):

- 227 of 957 patterns in `content` match no file, in 161 of 534 stylesheets for version 3. For `@source` in version 4 it is 65 of 425, in 35 of 208.
- 129 of the 161 have other patterns that match. One of these lost classes because of the empty one, and `go4wind check` names its pages already.
- In 32 stylesheets no pattern matches, and the stylesheet has no classes. 21 of them match when the command starts in another folder.
- With version 4 no class is lost, because it reads the whole folder anyway.

## Reported

108 issues and pull requests on GitHub quote the warning of Tailwind 3, one of them in a repository in Go.

## Opinion

**Build:** a warning when a stylesheet asks for classes and gets none, for both versions. It should name the patterns and the folder they start from, and say when they match from the folder above:

```
warning: no page has a class: "content" in tailwind.config.js matches no file here.
Its patterns match from the folder above: run go4wind there with -c web/tailwind.config.js
```

`go4wind init` works out the second line already. The warning would show up in 44 of 970 stylesheets, and all 44 have no classes.

**Drop:** a message for each pattern without files. It would be wrong 128 times out of 129.
