---
id: 56
question: Does go4wind check read the class names in attributes of Alpine, Datastar and Vue?
status: closed
reach: 4
impact: 2
effort: 2
from: Q42: only template languages were looked at, not what scripts in pages do with classes
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: drop
outcome: Yes, 99% of 17,500 class names in such attributes. It doesn't read two rare spellings, data-class:name of Datastar and the commands of hyperscript, and only 1 of 671 names there is wrong.
reopen: Somebody reports a wrong class in such an attribute.
---

## Measured

[data/misses-2026-12-24.md](../data/misses-2026-12-24.md#class-names-in-the-attributes-of-alpine-vue-datastar-and-hyperscript) (S207), in the pages of 950 public Go projects:

- `:class`, `x-transition:enter`, `data-class="{…}"` and `classList.add` are read, with 98% to 100% of the names in them.
- `data-class:font-bold="$open"` is in 10 projects, and `_="toggle .hidden on #menu"` in 33. The check reads neither. Of 671 names there, one is a mistake that it would report.
- Tailwind itself doesn't see the class in `data-class:font-bold`. All ten projects have it somewhere else too, so nothing is missing in them.

## Opinion

**Drop.** Two more spellings to read, for one more mistake found in 950 projects, isn't worth the code.
