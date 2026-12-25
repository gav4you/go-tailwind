---
id: 62
question: Which exported names and options of go4wind's packages would we regret after version 1.0.0?
status: closed
reach: 4
impact: 4
effort: 2
from: Version 1.0.0 waits for its name only, and what is exported then has to stay
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Little. The README says what version 1 keeps, and from the branch of 1.0.0 to main nothing of that was removed. Three things should be done before the tag: hide the two fields of tailwind.Obj, take one app's plugin out of the public list, and let a test watch over the promised names.
reopen: Somebody outside the project uses a name that is hard to keep.
---

## Measured

[data/api-2026-12-24.md](../data/api-2026-12-24.md) (S237):

- Go's `apidiff` finds 13 additions in the packages that are kept, and nothing removed or changed. No test watches over it.
- `tailwind.Obj` has the exported fields `Keys` and `M`, which show how it works inside. A mistake on main today came from reading one of them. 18 places outside of the package use them.
- The plugin `postiz-child`, two variants of a single app, is in the help, in the README and in `tailwind.PluginNames`.

## Reported

- The Go team advises to add functions, fields and second interfaces, because nothing exported can be changed later (S236). The packages are laid out for that.

## Opinion

**Build,** and before v1.0.0 is tagged, because afterwards the first two can't be done any more:

1. Hide `Obj.Keys` and `Obj.M`. The methods for them are there.
2. Take `postiz-child` out of the public list. That app's config has the two variants itself, and `go4wind` reads it.
3. A test with a list of the promised names, as Go has for itself in `api/go1.txt`. It fails when one is missing or different.

A sentence in the README should say that `-pipeline next` follows Next and may change with it.
