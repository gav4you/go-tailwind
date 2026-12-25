---
id: 12
question: Do people need several stylesheets from one go4wind command?
status: closed
reach: 2
impact: 2
effort: 2
from: Tailwind discussion 7698, 31 votes
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: drop
outcome: Hardly anybody in Go. 12 of 738 projects build several stylesheets of one app, and they run the command once for each. With go4wind a second run costs 20 to 30 ms, and a second watcher 15 MB.
reopen: Somebody asks for it in go4wind, or a framework needs many stylesheets from one watcher.
---

## Measured

- 12 of 738 public Go projects (1.6%) build several stylesheets of one app, and 2 of them watch several at the same time (S95).

## Reported

- The wish has 31 votes at Tailwind since 2022 and no answer. It is from somebody whose app has several parts (S36).

## Opinion

- Running `go4wind` twice does the job: two lines in a Makefile, or `go4wind -watch … & go4wind -watch …`. From Go, `go4wind.Watch` can run in as many goroutines as there are stylesheets.
- An option for it would need answers to small questions, such as how to name the outputs and what happens when one of them fails. Nobody has asked for that here.
