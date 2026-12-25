---
id: 89
question: What do plugins and configs say on the console that go4wind keeps to itself?
status: closed
reach: 3
impact: 3
effort: 1
from: Q83: a plugin for icons that finds no icon says so on the console, and go4wind shows nothing
opened: 2026-12-25
closed: 2026-12-25
because: answered
decision: build
outcome: Nearly nothing that a user needs, but one message matters. When a plugin for icons finds no icon with a name, it says so with console.error, and with Tailwind 4 the build can end right after that. go4wind then only said "Cannot convert undefined or null to object". Now warnings and errors of plugins are passed on, and greetings with console.log are not.
reopen: Somebody needs what a plugin or a config writes with console.log.
---

## Measured

[data/console-2026-12-25.md](../data/console-2026-12-25.md) (S289):

- **In 1,050 builds of real projects** npm's Tailwind printed one message of a plugin that a user needs, and in about 160 projects a greeting of daisyUI.
- **Four plugins in 5 of 937 projects** can write a warning or an error during a build. None of the 608 configs does.
- **The one project** with a missing icon set doesn't build with Tailwind 4 either. But Tailwind says which set is missing, and `go4wind` didn't.

## Opinion

**Build** it, which is done in [#130](https://github.com/gav4you/go-tailwind/pull/130) with 70 lines. Few projects have such a plugin. But in these, one wrong letter in a page ends the build, and nobody would find it from the message that `go4wind` gave.
