---
id: 92
question: Does go4wind check suggest the right class for a wrong one?
status: closed
reach: 4
impact: 3
effort: 2
from: Q91: in 225 stylesheets of projects outside of Go, 12 of 198 names got a wrong suggestion from go4wind check, such as max-w-sm for min-w-sm
opened: 2026-12-25
distinct: Q32 asked whether the reports are right, Q45 whether mistakes are found. Neither looked at the class that is suggested in place of the wrong one
closed: 2026-12-25
because: answered
decision: build
outcome: 46 of 707 different suggestions were for another thing than the name says, 145 places in 57 of 1,096 projects. They are corrected with #130, and go4wind check now says why a color with an opacity has no CSS in Tailwind 3.
reopen: Somebody reports a suggestion that is wrong, or a new kind of name comes up that many projects get wrong.
---

**Measured** (S291)

- `go4wind check` made 4,104 suggestions for 394 of 1,096 real projects: 949 in Go and 147 in Ruby, Rust, Elixir and Python. All 707 different ones were read by hand. 46 were wrong.
- Two kinds did the opposite of what was meant. `min-w-sm` got `max-w-sm`, and `xs:block` got `max-sm:block`.
- Most wrong ones came from one idea: the nearest name by its letters. It works for typing errors, and fails for names of another framework or of a sister of the class.
- With the corrections 717 different suggestions are left, and none is known to be wrong. 13 false alarms are gone as well, and 14 mistakes are found that were not before.

**Not measured:** what authors take in the end. They corrected 15 of 532 mistakes in the same place, which is too few to say.
