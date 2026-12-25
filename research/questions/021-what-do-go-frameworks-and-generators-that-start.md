---
id: 21
question: What do Go frameworks and generators that start Tailwind's program need to use go4wind's package in its place?
status: closed
reach: 4
impact: 4
effort: 3
from: Q14: 49 of 179 repositories that start Tailwind from Go
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Very little. Four of them build with go4wind's package after 110 new lines in place of 590, give the same CSS, and have the first stylesheet after 5 to 45 ms. What stops them is that go4wind has no release, so nobody can put it in a go.mod. After that comes an input that is a text in place of a file. Only a handful of these frameworks have users, so it is worth no more than that.
reopen: A framework tries it and lacks something else.
---

## Measured

[data/frameworks-2026-12-24.md](../data/frameworks-2026-12-24.md) (S137): GoWDK, OpenRun, Pola and Gothic, changed in a copy.

- 590 lines of Go go away and 110 come in. The download, the names of the systems, the process and its log file are gone.
- GoWDK's own site and a page of Pola get the same bytes. OpenRun's page with daisyUI has the same rules with other quotes, as Tailwind's npm package writes them. Gothic's page for version 3 has the same bytes, but not when it is minified.
- The first stylesheet is there after 5 to 45 ms. With Tailwind's program it takes 90 to 1,747 ms. After a save both take about as long.
- `--watch` of Tailwind's program ends without a stylesheet when its input is closed, as it is for a program that Go starts. Pola's watch mode never worked for this reason. `go4wind -watch` goes on.
- The framework's program gets 7 to 8 MB larger.

## Reported

- go-blueprint, with 8,986 stars the most used starter for Go, downloads the latest program of Tailwind in each new project (S130). When that became 4.0, the projects had no styles (S128). In Alpine it doesn't start (S129).
- Andurel's download failed on macOS because of a name (S135). It keeps a checksum for each system now (S134).
- Gothic waits 4 seconds for the first stylesheet, because it can't know when it is there (S133).
- OpenRun has to download daisyUI too, and to stop the program together with its children (S118). GoWDK writes its input into a temporary folder (S131), and its author wants one supervisor for all programs, after nine kinds of defects (S132).
- Pola takes care to not run a program of somebody else (S120).
- That watch mode ends with its input was made on purpose, so that no process stays behind (S136). Inside a Go program that can't happen.

## Opinion

1. **The release comes before everything else.** Each framework and starter needs a version that `go.mod` can name. Until then the 76 projects here can't use go4wind even if they want to.
2. **One option for an input that is a text,** with the folder that its imports start from. It is the function that Q14 asks for, made so that it can also look for class names in files.
3. **An example for `go4wind.Watch` that writes the file,** because all four needed the same lines.
4. **No packages for single frameworks.** Hugo has its guide (Q10). Of the others only go-blueprint, OpenRun and Andurel have more than 200 stars, and Andurel's second version builds its pages with Vite (S134). Offering them a change is a choice of the project's owner.
