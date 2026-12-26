---
id: 113
question: Which sizes do nothing because the element is a part of the text, such as w-4 on a <span>, and can go4wind check say so?
status: closed
reach: 4
impact: 4
effort: 4
from: question 112: the developer tools of Firefox name it, and the trial there left it out
opened: 2026-12-26
distinct: Q112 is about a class that needs another class on the same element. This one is about the kind of the element and of its parent: a <span> has a width in a flex container and none in a line of text
closed: 2026-12-26
because: answered
decision: drop
outcome: Widths and heights do nothing in 90 places of 22 from 949 projects where no CSS of the project could change that. Half of these are icons that a script replaces, where the size works, and most of the others do no harm. The few that do have truncate as well, and the rule for question 114 finds them.
reopen: Somebody asks for it, or a trial finds a kind of size that does harm on a part of the text in many projects.
---

## Measured

[Sizes on an element that is a part of the text](../data/inline-2026-12-26.md) (S356), over 1,020 stylesheets of 949 public Go projects:

- **Few elements can be judged and are a part of a line:** 12,540 of 472,029 with classes.
- **A width or a height does nothing in 116 places of 35 projects,** and in 90 places of 22 projects no CSS of the project could change that.
- **Half of these 90 are right in the page:** 44 are empty elements, nearly all of them icons that a script puts there. Most of the other 46 are `w-full` on a link or a label, or `w-fit`.
- **`flex-1`, `shrink-0` and `col-span-*` outside of flex and grid** are more common, 1,548 places in 97 projects. For 134 of them, in 59 projects, no CSS of the project could be the reason. It can't be told whether something is missing there or left over.

## Reported

- Firefox's developer tools say it for one element at a time (S354).

## Opinion

**Drop it.** A report would be true and of little use, and for icons that a script draws it would be wrong. A test that fails because of `w-full` on a link costs more than it gives. The same machinery is worth it for texts that are not cut off ([Q114](114-which-texts-with-truncate-are-not-cut-when-they.md)), because that breaks a page.
