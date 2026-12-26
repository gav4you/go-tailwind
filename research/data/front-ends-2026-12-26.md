# Real front ends again: builds, development servers and popular projects

Measured on 25 and 26 December 2026, for Q85 and Q4. It goes on where [the first page](front-ends-2026-12-25.md) stopped, with `main` of 25 December.

**315 of 316 front ends of public Go projects write the same CSS files as with Tailwind's plugin. In development, 261 of 277 have the same styles after each of eleven steps, two have better ones, and none of the other 14 shows a fault in `go4wind`. Of the stylesheets of 520 popular projects outside Go, 732 of 740 are the same with `go4wind` alone.**

## Built again

All 321 front ends that build with Tailwind's own plugin, but for five that have their CSS only in JavaScript files. The one that differs does so on purpose: `go4wind` takes no words out of compiled programs. Seven of the 14 that needed `go4windjs` no longer do.

## In development

Each front end ran its own development server twice from the same files, with Tailwind's plugin and with the one of `go4wind`, without network. Chromium opened the page. Then a script did what somebody does who works on it, in eleven steps:

1. a new class in two components on the page, in one that is not on the page, and in a new file
2. a rule in the main stylesheet, a class there that doesn't exist, and the correction of that
3. a save of the config, after which the server starts again
4. another new class after each of these

After each step all stylesheets of the page were compared, and also whether the page loaded again, what the server said, and whether the page showed the mistake.

| | Front ends |
| --- | ---: |
| Compared | 277 |
| The same after each step | 261 |
| Better with `go4wind` | 2 |
| Different | 14 |
| Not compared: no development server, no stylesheet on the page, or a server that doesn't run here with either | 44 |

- **231 of the 261 are the same to the byte in all steps.** In 29 Tailwind's plugin remembers something from the build before: it puts an empty line before some rules, or keeps rules of the same rank in the order in which they first came. `go4wind` always gives what a new build gives, and so do both in production. In the last one the page shows other components after the server has started again.
- **The 14 others:** in six, Tailwind's plugin gives other results too when it runs twice. In three it answers with the old stylesheet and no error after a mistake, and `go4wind` keeps on saying what is wrong. Two are broken without files that a generator makes. In three something comes at another time.

**What it found,** and what is corrected:

| | Front ends | Pull request |
| --- | ---: | ---: |
| With Tailwind 3 and a PostCSS from before July 2026, some rules had other spaces and empty lines around them | 29 | [208](https://github.com/gav4you/go-tailwind/pull/208) |
| Vite 5 and 6 don't update the stylesheet when a file changes that the page has not loaded yet. That is so with Tailwind's plugins too, and `go4wind` now does it with the one for Vite | 6 | [211](https://github.com/gav4you/go-tailwind/pull/211) |
| A comment with `@tailwind` made Vite load a stylesheet again after each save | 1 | [204](https://github.com/gav4you/go-tailwind/pull/204) |

**Time** from the save to the new stylesheet in the page, in milliseconds. Half of the front ends took less:

| | Front ends | Tailwind's plugin | `go4wind` |
| --- | ---: | ---: | ---: |
| Start of the server | 277 | 405 | 316 |
| A new class in a component | 242 | 112 | 113 |
| An edit of the stylesheet | 264 | 152 | 71 |
| The correction of a mistake | 263 | 161 | 77 |

With a new class most of the time isn't Tailwind's: the script looks for it every 15 ms, and Vite and React bring the component first. So nobody will feel a difference there.

## Popular projects outside Go

Projects on GitHub with many stars and Tailwind in their `package.json`. `go4wind -i` took the place of Tailwind's command for each stylesheet with Tailwind in it. The packages that it needs were installed, and nothing else.

| | Tailwind 4 | Tailwind 3 |
| --- | ---: | ---: |
| Projects with stylesheets that can be built alone | 343 | 177 |
| Stylesheets | 565 | 233 |
| Tailwind's command builds | 523 | 217 |
| The same with `go4wind` | 522 | 210 |
| The same with `go4windjs`, also minified | 523 | 210 |
| Time of Tailwind's command, half took less | 0.65 s | 0.95 s |
| Time of `go4wind`, half took less | 0.09 s | 0.06 s |

- **The one with Tailwind 4** has a plugin in a config in TypeScript that `go4wind` couldn't load at the time. Since [pull request 207](https://github.com/gav4you/go-tailwind/pull/207) a small case with the same plugin builds.
- **The seven with Tailwind 3:** three configs ask Nx for the folders of the workspace, which takes Nx itself. The other four are no real cases, such as an empty config, or a stylesheet that is for Tailwind 4.
- **Of the 58 that Tailwind's command doesn't build alone,** most import a file that the project's own build makes.
