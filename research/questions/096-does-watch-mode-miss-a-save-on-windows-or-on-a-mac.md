---
id: 96
question: Does watch mode miss a save on Windows or on a Mac?
status: closed
reach: 3
impact: 3
effort: 3
from: The lab: 2,000 saves were tried on Linux only
opened: 2026-12-25
distinct: Q23 was measured on Linux only
closed: 2026-12-25
because: answered
decision: build
outcome: No. 180 quick saves in the three ways of editors were tried on Windows, on both kinds of Mac, on three BSDs and on Linux, and none was missed. A test repeats it with each change.
reopen: Somebody on Windows or on a Mac reports a save that didn't show up.
---

## Measured

[data/watch-2026-12-25.md](../data/watch-2026-12-25.md#no-save-was-missed) (S299):

- `TestWatchSaves` saves 60 times in each of three ways: over the old text, emptied first, and with a new file in the place of the old one. Each save has to be in the stylesheet. It passed on GitHub's machines with Windows, macOS on Intel's and on Apple's processors, FreeBSD, OpenBSD, NetBSD and Linux.
- Under Linux 2,000 saves in a row had been tried before, by the lab. None was missed.

## Opinion

The test came with the change that lets the system tell `go4wind` about a save (Q81), and that change made it necessary: each system has code of its own now. It is still a test on a computer that does nothing else. What a virus scanner does to it, only a person's own computer can show, which is part of Q100.
