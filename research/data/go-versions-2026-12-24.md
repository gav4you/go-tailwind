# Which Go versions projects with Tailwind use

Measured on 2026-12-24. go4wind needs Go 1.24, the first version with `go get -tool` and `go tool`. The newest is 1.27. The Go team itself supports the last two, 1.26 and 1.27.

## What the projects declare

The `go` line in the `go.mod` of the 928 public projects whose stylesheets we compare, by the year of their newest version. Projects with a release number have no date there.

| Newest version | Projects | Go 1.24 or later | Older |
|---|---:|---:|---:|
| 2026 | 167 | 152 (91%) | 15 |
| 2025 | 150 | 55 (37%) | 95 |
| 2024 and before | 338 | 0 | 338 |
| with a release number | 273 | 218 (80%) | 55 |

148 of the 928 have a `tool` line already.

## What other packages for web apps need

Their newest releases, as the Go module proxy has them:

| Go 1.26 | Go 1.25 | Go 1.24 | Older |
|---|---|---|---|
| templ, templUI, Echo 4, Fiber 3, air, golang.org/x/net | Gin, Echo 5 | chi, Datastar's package for Go, gotailwind | esbuild, tailwind-merge-go |

## What happens in an older project

`go get -tool github.com/gav4you/go4wind/cmd/go4wind`, in a project that says `go 1.22`:

    go: upgraded go 1.22 => 1.24
    go: added github.com/gav4you/go4wind v1.1.0

After that `go tool go4wind` works. Go 1.21 and later fetch a newer Go by themselves when a project needs it.

The official Docker images don't, because they set `GOTOOLCHAIN=local`. 126 of 926 projects have both an older `go.mod` and an older image, such as `golang:1.22`. Their next build would stop with "unknown directive: tool", as [tried later](moving-2026-12-24.md) with Go 1.22, or with "go.mod requires go >= 1.24" if they only import a package of go4wind. Among the 166 that changed in 2026 it's 6.

## What this doesn't show

- Private projects, which may move more slowly.
- Which Go the developers have installed.
