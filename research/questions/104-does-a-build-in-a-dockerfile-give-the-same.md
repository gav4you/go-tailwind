---
id: 104
question: Does a build in a Dockerfile give the same stylesheet as one in the project's folder?
status: closed
reach: 3
impact: 4
effort: 3
from: Q26, and a project whose stylesheet lacked classes because its image had no Go files at that moment (S304). 142 of 1,303 public Go projects name Tailwind in a Dockerfile
opened: 2026-12-25
distinct: Q26 is about the stylesheet that is in git. This is about the one that a Dockerfile builds
closed: 2026-12-25
because: answered
decision: build
outcome: In 137 of 144 public Dockerfiles, yes. The other seven copy only a part of the project into a stage for the stylesheet, and their pages lack between 4 and 1,025 classes. go4wind warns about six of them. It needs no such stage, so one sentence in the docs is all that is missing: the pages have to be copied first.
reopen: Somebody builds with go4wind in an image, lacks classes, and got no warning.
---

## Measured

[data/docker-2026-12-25.md](../data/docker-2026-12-25.md) (S315):

- 153 of 1,303 projects build their stylesheet in a Dockerfile. 144 of these builds were repeated with the files that the image has at that moment.
- 130 have all pages, and none of them lacks a class. 14 have only some, and seven of these 14 lack classes that their pages use.
- In four of the seven the stylesheet has no class of a page at all.

## Reported

- A project's `@source` named a folder with Go files that its Dockerfile didn't copy. The stylesheet had hardly any classes, and there was no error (S304).

## Opinion

**Build** one sentence in the docs, next to the Dockerfile there: what is not copied yet gets no CSS. The rest is done. `go4wind` says when it finds no class and when a package that the pages import isn't there, and it runs in the stage with the whole project.
