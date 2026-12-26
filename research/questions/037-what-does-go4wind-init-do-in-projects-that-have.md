---
id: 37
question: What does go4wind init do in projects that have Tailwind already?
status: closed
reach: 3
impact: 3
effort: 1
from: Q31: nearly every step of the README works for a newcomer, but what does the first one do in a project that has Tailwind already?
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: With the setup in the project's top folder it is right in nearly all. One project in five has it in a folder below, such as web/. There go4wind init writes a second config at the top, and its command gives another stylesheet in 82 of 112 projects and an error in 23. It should use the config that is there.
reopen: go4wind init has changed.
---

## Measured

[data/init-2026-12-24.md](../data/init-2026-12-24.md) (S183), 950 projects:

- **Setup at the top:** the command that `go4wind init` prints gives the same bytes as Tailwind in 407 of 428 projects with Tailwind 3 and in 281 of 328 with Tailwind 4. Nearly all of the others have a reason that it says or that is on purpose.
- **Setup in a folder below,** one project in five. With Tailwind 3 it writes a second config, without the project's settings, in 112 of 115. 82 of them get another stylesheet, 23 an error about a class that the project's own config has. It warns, but it has written the file by then, and with that file no build warns any more.
- 104 of the 112 have only one config, so there is nothing to ask.
- 16 more projects have a config below and no stylesheet that it finds. It sets them up for Tailwind 4.
- With the folder named, `go4wind init -cwd web` leads to the right stylesheet nearly always.

Since then `go4wind init` has changed, and was tried again on 26 December: [data/newfiles-2026-12-26.md](../data/newfiles-2026-12-26.md) (S404). It names the Node build in 332 of 413 public Go projects with a stylesheet for Tailwind, and in 450 of 518 popular projects of all kinds. Most of the others run Tailwind's own command. 14 projects could be built as it says without a database or a password, and each has the same CSS as before.

## Opinion

**Build,** in `go4wind init`:

1. If the top folder has no config and one folder below has one, that is the project's setup. Write nothing, say so, and print the command for it: `go4wind -cwd web -i src/input.css -o …`. The config also says that the project is for Tailwind 3.
2. If several folders have one, write nothing and name them, and ask for `-cwd`.
3. With Tailwind 4: if the stylesheet is in a folder that has a `package.json` with Tailwind in it, and the top folder has none, print the command with `-cwd` too. Tailwind runs there in such a project.
