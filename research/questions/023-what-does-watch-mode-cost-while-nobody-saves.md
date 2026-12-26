---
id: 23
question: What does watch mode cost while nobody saves anything, and does it ever miss a save?
status: closed
reach: 4
impact: 3
effort: 2
from: Q21: both watchers side by side, and S19
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: wait
outcome: Little in nearly all projects. Half of them have 19 files or fewer, where go4wind needs less than 1% of one core and Tailwind nothing, and a save shows after a tenth of a second or less with both. With thousands of files Tailwind is clearly better, 0.08 seconds against 0.6. Each of them misses one rare kind of save, not the same one. Nobody asked for more, so this can wait.
reopen: Someone with thousands of files uses go4wind, or reports a warm laptop or a save that go4wind missed.
---

## Measured

[data/watching-2026-12-24.md](../data/watching-2026-12-24.md) (S146), eight projects with 12 to 6,655 files, next to Tailwind's own programs:

- **While nothing happens,** `go4wind` takes 0.4 to 0.9% of one core up to about 100 files, 3.3% with 545 and 5.3% with 6,655. Tailwind takes 0 to 0.7%. Tailwind needs three to four times the memory.
- **From a save to the stylesheet:** 0.07 to 0.10 seconds against 0.06 in projects of the usual size, and 0.59 against 0.08 in the largest one. For version 3 with 316 files it is the other way round, 0.08 against 0.25.
- **What is missed:** `go4wind` never sees a save that keeps the old time and size of the file. Tailwind 4 never sees a page in a new folder when both appear at once.
- Tailwind keeps every class that was ever there until it is started again. `go4wind`'s stylesheet is always that of a clean build.
- **Front ends that build with `vite build --watch`:** each save arrives in 41 of 50 with `go4wind`'s plugin, new files too. With Tailwind's own a new file arrives in four ([data/newfiles-2026-12-26.md](../data/newfiles-2026-12-26.md), S404).

## Reported

- Tailwind's watch mode may never finish its first build when Watchman is installed (S19). It doesn't see changes in folders that Windows shares with a container (S73, S148), and on some computers with WSL none at all (S84). It ends when its input is closed, unless `--watch=always` is given (S74).
- That a page in a new folder is missed is known in the package that Tailwind watches with, and a repair is proposed (S147).
- templ's watch mode once took a whole core after some hours, and was repaired (S149).
- Nobody was found who left a tool because its watch mode takes a few percent of a core.

## Opinion

1. **Looking at the files is the right way for `go4wind`.** It works the same on every system, on network drives and in containers, where most complaints about Tailwind's watch mode come from. It is worth saying so in the README, next to the price.
2. **If someone needs it to be faster in a very large project,** let the system's messages only say "look now", and keep one look each second for what they miss. Then a message that never comes costs a second and no save.
3. **Correct the number in `NOTES.md`:** 1 to 2% of one core holds up to about 300 files.
