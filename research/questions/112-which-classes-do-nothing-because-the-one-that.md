---
id: 112
question: Which classes do nothing because the one that they need is missing, and can go4wind check say so?
status: closed
reach: 4
impact: 3
effort: 3
from: questions 13, 109 and 111, which left out classes that lose against nothing and still do nothing; browsers show these in their developer tools as inactive
opened: 2026-12-26
distinct: Q13, Q109 and Q111 are about classes that lose against another class or rule. This one is about a class that needs another one on the same element, such as gap-4 without flex
closed: 2026-12-26
because: answered
decision: build
outcome: Those on form fields that are written for the plugin @tailwindcss/forms, in a project that does not load it. In 749 places of 75 from 949 projects the border and the ring never show and checkboxes keep the browser's color. #212 reports them with the classes that work, and Chromium contradicts none of the 268 different fields. Other classes that need a second one, such as gap-3 without flex, mostly do no harm.
reopen: Somebody reports a finding that is wrong, or asks for a rule about one of the kinds that are left out.
---

## Measured

[Form fields that need a plugin the project doesn't load](../data/forms-2026-12-26.md) (S355), over 1,020 stylesheets of 949 public Go projects with versions 3 and 4:

- **749 places in 75 projects are written for the plugin, and the project doesn't load it.** 73 of the 75 name it nowhere. The border and the ring never show, and checkboxes with `text-blue-600` stay in the browser's own color.
- **Chromium agrees in every case.** None of the 268 different fields looks different without the classes, and all 253 look different with the ones that the message names.
- **Other classes that need a second one do little harm:** `gap-3` without `flex` in 478 places, `top-0` without a position in 170, the color of a border without a border on other elements in 115. There it can't be told whether something is missing or left over.
- **Three other tools say nothing** about these fields, with all of their rules turned on.

## Reported

- The plugin's own page shows how to "change a checkbox color using text color utilities" (S351). The standards let a page change how a text field is drawn, but not a checkbox (S352, S353).
- Projects find it by eye, one at a time: ten text fields (S346), seven fields in a site whose config for version 3 is no longer read (S347), the rings of all controls (S348), a checkbox in the wrong blue (S349). With the option `strategy: "class"` the fields have no border either (S350).
- Firefox's developer tools say it for some properties, for one element at a time (S354). The color of a border is not among them.

## Opinion

**Build it for form fields and nothing else.** The mistake is easy to make, because the class is right and only works somewhere else, and the page looks nearly right. For the rest a report would be true and of little use, and a test that starts to fail for it would be a nuisance.
