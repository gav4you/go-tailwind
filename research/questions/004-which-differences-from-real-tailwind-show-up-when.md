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
outcome: None. go4windjs writes the same bytes as Tailwind for all 75 stylesheets of 13 popular projects. go4wind alone writes 60 and can't build 15, all because of packages from npm that are programs, icon plugins most of all.
reopen: A project is reported whose stylesheet differs, or a new minor version of Tailwind is out and the numbers get worse.
---

## Measured

[data/popular-2026-12-24.md](../data/popular-2026-12-24.md) (S101), with main at 53daa82:

- shadcn/ui, Supabase, cal.com, Dify, Documenso, Medusa, Immich, Open WebUI, Logseq, Plausible, Filament, Chatwoot and Wagtail. Tailwind builds 75 of their stylesheets, 30 with version 3 and 45 with version 4.
- `go4windjs`: all 75 the same. `go4wind`: 60 the same, 0 differ, 15 not built.
- Half of the stylesheets take 29 ms with version 3 and 11 ms with version 4, against 354 and 145 ms with Tailwind.
- **Tailwind is faster in four cases,** all with an icon plugin. The worst is Chatwoot: 12 seconds with `go4windjs`, 4.8 with Tailwind.

[data/progress.md](../data/progress.md), all public Go projects, with the same main: `go4windjs` writes the same bytes for 1,342 of 1,344 stylesheets, `go4wind` for 1,323. The other two of `go4windjs` are the same as well when the project's path has no dot.

Well-known Go projects, among them Gitea, Tailscale, Coder, Ollama and Memos ([S60](../data/projects-2026-12-24.md)): all 24 the same with `go4windjs`. The last two mistakes were found here and in autobrr and Dify, and are fixed: a package that brings a Tailwind 3 of its own got the colours of version 4, and the engine couldn't list folders within folders.

**Two days later, with many more of them** ([S366](../data/front-ends-2026-12-26.md)): of the stylesheets of 520 popular projects that Tailwind's command builds, `go4wind` alone writes 522 of 523 the same with Tailwind 4, and 210 of 217 with version 3. Half take less than 0.09 and 0.06 seconds, against 0.65 and 0.95 with Tailwind.

## Opinion

- Correctness is what sets go4wind apart from every other attempt in Go or Rust, and it now holds for projects that are larger than most in Go. It can be said in the README with these numbers.
- Built: `Object.keys`, `.entries`, `.fromEntries`, `.forEach` and `.startsWith` in the reader of `go4wind` (53daa82). 14 more stylesheets of these two groups come out.
- Build: the lines that esbuild puts in front of a package. 14 of the 30 that are left stop there.
- Wait: icon plugins in Go. They are the largest single group, 9 of 30, and the only place where `go4windjs` is slower than Node. But only 9 of 1,361 Go projects have one.
