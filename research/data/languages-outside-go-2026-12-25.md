# The same CSS for projects outside of Go

Measured on 25 December 2026, for Q91. All stylesheets that `go4wind` is compared with so far belong to Go projects. Their pages are in templ, `html/template` and Go strings, and they set Tailwind up in the ways that Go developers do. Projects in Ruby, Rust, Elixir and Python use Tailwind without Node too, with Tailwind's own program. So they show whether `go4wind` was made to fit the projects that it was tested with.

**It was not. All 188 stylesheets that can be compared are the same to the byte:** 113 for Tailwind 4 and 75 for Tailwind 3.

## The projects

225 stylesheets of 147 public projects:

| | Where they come from | Projects | Tailwind 4 | Tailwind 3 |
| --- | --- | ---: | ---: | ---: |
| Ruby | packages for Rails, 87 looked at | 41 | 26 | 21 |
| Rust | packages from crates.io about Tailwind, leptos or dioxus, 3,017 looked at | 77 | 46 | 43 |
| Elixir | repositories with Phoenix, among them the start app of each of its versions from 1.7.0 to 1.8.19 | 14 | 45 | 28 |
| Python | repositories with Django, FastAPI and Flask | 15 | 13 | 3 |

Their pages are in ERB, Slim, Haml, HEEx, Jinja, the templates of Django, and in the macros of leptos, dioxus and maud.

## Against Tailwind's own program

Tailwind 4.3.5, minified, with nothing installed from npm, as these projects run it:

| | Stylesheets | The program builds | `go4wind` builds | The same bytes |
| --- | ---: | ---: | ---: | ---: |
| Ruby | 26 | 23 | 23 | 23 of 23 |
| Rust | 46 | 38 | 38 | 38 of 38 |
| Elixir | 45 | 41 | 44 | 41 of 41 |
| Python | 13 | 11 | 12 | 11 of 11 |
| **Together** | **130** | **113** | **117** | **113 of 113** |

- **`go4wind` builds four that the program can't.** They name `daisyui` or `tailwindcss-animate`, which are not installed. `go4wind` has them itself.
- **13 build with neither**, because a file or a package is missing.
- **Phoenix works as it is.** Since version 1.8.8 its start app imports a stylesheet and names a plugin that are found through the variable `NODE_PATH` only. `go4wind` reads it. With Tailwind's command from npm in Node 23 or later, such an app stops with "The plugin … does not accept options".
- Not minified, the files differ in one thing: the program writes the base styles with other quotes and line breaks than the package from npm, and `go4wind` writes them as the package does.

Tailwind 3.4.19 from npm, not minified:

| | Stylesheets | The same bytes | No config | Builds with neither |
| --- | ---: | ---: | ---: | ---: |
| Ruby | 21 | 11 | 6 | 4 |
| Rust | 43 | 35 | 5 | 3 |
| Elixir | 28 | 27 | 1 | 0 |
| Python | 3 | 2 | 1 | 0 |
| **Together** | **95** | **75** | **13** | **7** |

All 75 with a config that builds are the same. Without a config, Tailwind 3 finds no classes and says so, and `go4wind` looks for them in the project by itself, on purpose. One of those 13 stops with `go4wind` for that reason: it finds a class that a rule needs, and the theme lacks its color. Another has its config in a folder of its own. With `-c` it is the same to the byte.

## How many such projects there are

What GitHub's search for code finds, which counts files and not projects, forks left out:

| | Files |
| --- | ---: |
| `Gemfile` with `tailwindcss-rails` | 21,760 |
| `Gemfile` with `tailwindcss-ruby` | 6,240 |
| Settings of Phoenix for Tailwind | 2,112 to 3,240 |
| `composer.json` with `symfonycasts/tailwind-bundle` | 936 |
| `Cargo.toml` with the setting for Tailwind of cargo-leptos | 421 |
| `pyproject.toml` with `pytailwindcss` or `django-tailwind-cli` | 282 |

Rails alone has more of them than Go. All of these languages have a package that downloads Tailwind's own program and runs it, so nobody there lacks a way without Node.

## `go4wind check` on them

It ends for 200 of the 225 stylesheets. The others are those that don't build, or whose patterns match no file. It reports 415 different mistakes. I read them all:

- **Two were false alarms**, both in the code of another language: `::HostInterface`, the name of a class in Ruby, and `@active,` from a condition in Elixir. Both are corrected.
- **For 12 of 198 names, the class that it suggested was the wrong one.** That is [a question of its own](suggestions-2026-12-25.md), and it is corrected.

## What this doesn't show

I chose packages and repositories that search finds, not whole Rails apps. The four languages stand for the ways to write pages there, not for all of them.
