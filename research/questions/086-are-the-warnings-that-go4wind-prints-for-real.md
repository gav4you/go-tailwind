---
id: 86
question: Are the warnings that go4wind prints for real projects right, and do they say what to do?
status: closed
reach: 4
impact: 3
effort: 1
from: Q82: a warning told 29 projects to go get a package of their own
opened: 2026-12-24
distinct: Q40 was about errors, on mistakes that were made up. This is about warnings, on all real projects
closed: 2026-12-24
because: answered
decision: build
outcome: All warnings about the 1,020 stylesheets are right, but one said nothing about what to do and one gave wrong advice. Both are fixed with #130.
reopen: Somebody reports a warning that is wrong or doesn't help.
---

**Measured** (S283)

- 148 of the 1,020 stylesheets of public Go projects get a warning about the project itself. I found none that is wrong.
- All 21 that name another folder to build in are right: run there, each stylesheet has its classes. The pages that 8 others name exist and have classes.
- 26 said to `go get` a package that is the project's own. Now they say that a tool such as sqlc has to run first.
- 50 name a config for Tailwind 3 that Tailwind 4 doesn't use. For 28 of 48 it is a leftover, and the stylesheet is the same with it. Now the warning says that the file can go.
- 7 name the `@import` of a font that comes too late. With Tailwind 4 there was no such warning, though 5 stylesheets have the same mistake. This led to Q87.

**Not measured:** warnings about packages of other modules. My copies of the projects lack parts of these, and the builds had no network.
