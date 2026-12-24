---
id: 4
question: Which differences from real Tailwind show up when popular open-source projects are built with go4wind?
status: closed
reach: 5
impact: 5
effort: 4
from: first list
opened: 2026-12-23
closed: 2026-12-24
because: answered
decision: build
outcome: None. gotwjs writes the same bytes as Tailwind for all 75 stylesheets of 13 popular projects. gotw alone writes 58 and can't build 17, mostly because of a handful of functions of JavaScript and of icon plugins.
reopen: A project is reported whose stylesheet differs, or a new minor version of Tailwind is out and the numbers get worse.
---

## Measured

[data/popular-2026-12-24.md](../data/popular-2026-12-24.md) (S101), with main at 4bed0a4:

- shadcn/ui, Supabase, cal.com, Dify, Documenso, Medusa, Immich, Open WebUI, Logseq, Plausible, Filament, Chatwoot and Wagtail. Tailwind builds 75 of their stylesheets, 30 with version 3 and 45 with version 4.
- `gotwjs`: all 75 the same. `gotw`: 58 the same, 0 differ, 17 not built.
- Half of the stylesheets take 42 ms with version 3 and 18 ms with version 4, against 381 and 151 ms with Tailwind.
- **Tailwind is faster in four cases,** all with an icon plugin. The worst is Chatwoot: 13 seconds with `gotwjs`, 4.9 with Tailwind.

[data/progress.md](../data/progress.md), all public Go projects, with the same main: `gotwjs` writes the same bytes for 1,342 of 1,344 stylesheets, `gotw` for 1,311. The other two of `gotwjs` are the same as well when the project's path has no dot.

Well-known Go projects, among them Gitea, Tailscale, Coder, Ollama and Memos ([S60](../data/projects-2026-12-24.md)): all 24 the same with `gotwjs`. The last two mistakes were found here and in autobrr and Dify, and are fixed: a package that brings a Tailwind 3 of its own got the colours of version 4, and the engine couldn't list folders within folders.

## Opinion

- Correctness is what sets go4wind apart from every other attempt in Go or Rust, and it now holds for projects that are larger than most in Go. It can be said in the README with these numbers.
- Build: `Object.keys`, `.entries`, `.fromEntries`, `.forEach` and `.startsWith` in the reader of `gotw`. They are 13 of the 44 stylesheets that `gotw` can't build.
- Wait: icon plugins in Go. They are the largest single group, 9 of 44, and the only place where `gotwjs` is slower than Node. But only 9 of 1,361 Go projects have one.
