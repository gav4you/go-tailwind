---
id: 46
question: Do pages with daisyUI look the same after the step from a project's own daisyUI to the one built into go4wind?
status: closed
reach: 3
impact: 3
effort: 2
from: Q43: the same question for Tailwind, whose answer is yes
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Nearly. From daisyUI 4.10 on no component looks different, from 5.5 on 1 of 20 does, by a few pixels, and from 5.0 on 1 of 8. Only from daisyUI 3 is it another look, for 4 of 10 components, and go4wind warns about that already.
reopen: The versions that go4wind has built in fall far behind, or somebody's page looks different after the step to go4wind.
distinct: daisyUI has versions of its own, and Q43 was only about Tailwind's classes
---

## Measured

[data/daisyui-2026-12-24.md](../data/daisyui-2026-12-24.md) (S203): pictures of 2,634 components from the templates of 123 projects, with 16 older versions of daisyUI and the two that go4wind has built in.

- **To 4.12.24:** 0 of 991 look different from 4.10.2 and later, 40 (4%) from 4.5.0 and 421 (42%) from 3.9.4. Of 81 projects with version 3 or 4, 58 have 4.10 or later and 5 have version 3.
- **To 5.8.3:** 8 of 1,643 (0.5%) look different from 5.7.50, 77 (5%) from 5.5.14, 172 (10%) from 5.1.13 and 219 (13%) from 5.0.43. By eye it is a shift of a few pixels in nearly all of them: breadcrumbs by four, tabs by eight. 48 of 63 projects with version 5 have one before 5.6.
- go4wind warns when a project has another major version, which is right.

## Opinion

**Build**, one sentence beside the one about Tailwind's version (Q43): components look the same from daisyUI 4.10 on, and with version 5 some shift by a few pixels.

**Drop:** older versions of daisyUI in go4wind. The add-on `go4windjs` runs the one that a project has, for whoever needs each pixel.
