---
id: 66
question: Which claims about go4wind can be shown to anybody in a minute, and which are wrong or out of date?
status: closed
reach: 4
impact: 3
effort: 2
from: Q27: guides and lists want to know what a tool does better, and each claim has to hold
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: The main claim can be shown to anybody: build with Tailwind's own command, and let go4wind -diff compare. For 950 of 969 real stylesheets it says that they are the same. The README doesn't say how. One claim is out of date, because the engine now makes a program 9 to 14 MB larger, not 7 to 10.
reopen: Somebody shows that a claim in the README is wrong.
---

## Measured

[data/readme-2026-12-24.md](../data/readme-2026-12-24.md#the-claims-checked-again) (S178):

- `go4wind -diff` was tried on what Tailwind's own command wrote for 969 stylesheets. With `-no-libraries` it calls 950 up to date, says for 12 what is different, and names 7 configs that need `go4windjs`.
- The example apps grow by 11.7 and 13.5 MB with the engine, and by 8.7 and 9.9 MB without debug information. The README says 7 to 10 and about 10.
- Two sentences in `NOTES.md` are out of date: that no other Go project has an engine for version 3, and what waiting costs in large projects.

## Opinion

**Build,** all of it words:

1. Near the top of the README, the two commands with which everybody can compare on their own project. No other claim is as easy to check, and it takes a minute.
2. The sizes in the sections on serving and on building inside an app.
3. The two sentences in `NOTES.md`.
