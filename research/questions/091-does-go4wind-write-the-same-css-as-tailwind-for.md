---
id: 91
question: Does go4wind write the same CSS as Tailwind for projects in Ruby, Python, Elixir and Rust?
status: closed
reach: 3
impact: 4
effort: 3
from: The runs over all real projects: they are all in Go, so other template languages and other ways to set Tailwind up never turn up
opened: 2026-12-25
distinct: Q42 was about the template languages that Go projects use
closed: 2026-12-25
because: answered
decision: drop
outcome: Yes. All 188 stylesheets that can be compared are the same to the byte, in Ruby, Rust, Elixir and Python, with pages in ERB, HEEx, Jinja and the macros of leptos and dioxus. go4wind builds four more than Tailwind's own program. So it was not made to fit the Go projects that it is tested with. Nothing has to be built for it, and those languages have a package each that runs Tailwind's program.
reopen: Somebody uses go4wind outside of Go and gets another stylesheet, or asks for a package for Rails, Phoenix or Django.
---

## Measured

[data/languages-outside-go-2026-12-25.md](../data/languages-outside-go-2026-12-25.md) (S290):

- **Tailwind 4:** Tailwind's own program builds 113 of 130 stylesheets, and `go4wind` writes the same bytes for each of them when minified. `go4wind` builds four more, because it has daisyUI and `tailwindcss-animate` itself.
- **Tailwind 3:** all 75 of 95 that have a config and build are the same. 13 have no config, where `go4wind` looks for classes by itself on purpose, and 7 build with neither.
- **Phoenix, from 1.7.0 to 1.8.19,** works as it is, with the stylesheet and the plugin that it finds only through `NODE_PATH`.
- **`go4wind check` had two false alarms** among 415 different mistakes, and 12 wrong suggestions among 198.

## Opinion

**Drop:** a package for other languages. Rails alone has more projects with Tailwind than Go, but `tailwindcss-ruby`, Phoenix's `tailwind`, `pytailwindcss` and cargo-leptos all run Tailwind's own program without Node already. `go4wind` is smaller and faster than that program ([Q3, Q5](../README.md)). I have not looked for whether somebody there wants that.

The value is in the test: these projects are new to `go4wind`, and none of them showed a mistake in its CSS.
