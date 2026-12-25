---
id: 73
question: What does somebody need to report a wrong stylesheet so that it can be repeated?
status: closed
reach: 3
impact: 3
effort: 2
from: A first release brings the first strangers, and the repository has no form for a report
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Sent to the coordinator on 24 December 2026: a form for reports and three lines in the README before 1.0.0 is announced, and later a command that writes the report
reopen: The first reports from strangers lack something that the form doesn't ask for
---

**The stylesheet, the config and a list of the class names are enough for a wrong rule. A missing class also takes the line of the page that has it.** go4wind asks for none of this today.

## Measured

- For 982 stylesheets of public Go projects, a report was written that has the stylesheet with its imports, the config, and one page with nothing but the class names that made a rule. Built in an empty folder, `go4wind` writes the same bytes from all 982 as from the projects. Tailwind's own command does so for 963 of 967 (S250).
- Half of these reports have less than 3.1 KB, and nine of ten less than 34 KB. 916 of 982 fit into the text of one issue on GitHub (S250). Larger ones can be attached as a text file, up to 25 MB (S255).
- What a list of names can't show is a class that `go4wind` doesn't find in a page while Tailwind does. That is the reason for three of the four that differ (S250).
- `go4wind -diff` already names the place where two stylesheets differ, or the classes that only one of them has. But the README doesn't say what to do then, and the repository has no form for a report (S250).

## Reported

- Prettier tells people not to fill in its form by hand, but to let its playground write the report (S251). Biome asks for the output of `biome rage` (S252). Clang writes the files for a report by itself (S253).
- Tailwind had to ask for a reproduction with these words in 134 of 4,963 reports, and 911 have a link to its playground (S254). go4wind has no playground (Q67).

## Opinion

The main claim of go4wind is that the bytes are the same. A person who finds other bytes is the most useful visitor that it can have, and today nothing tells them where to go. The form is half an hour of work and should be there before 1.0.0 is announced: what is wrong with the lines of `-diff`, the line of the page if a class is missing, the stylesheet, the config, and the output of `go4wind -version`.

A command such as `go4wind -report report.txt` is worth about 150 lines in a later release. It would let people report from a private project, because no text of a page is in the file. It is not urgent: nobody outside has sent a report yet.
