# The board

go4wind had a research log before it had this lab, and [that log](../research/README.md) stays the place for
its questions, answers and measurements. This page only says where the thirteen questions of the
[handbook](README.md) stand, with a link to each answer, and what the lab would ask next.

- [What we trust](#what-we-trust)
- [Where it stands](#where-it-stands)
- [What the lab would ask next](#what-the-lab-would-ask-next)

## What we trust

| | |
|---|---|
| **This decides what is right** | Tailwind's own programs, 3.4.19 and 4.3.5. For the same project, the stylesheet has to have the same bytes |
| **This has to fail** | A build with a mistake that we planted. `go4wind check` was tried with [4,817 of them](../research/questions/045-how-many-wrong-classes-does-go4wind-check-miss-and.md), but the engines never were |
| **This says how good it is** | How many of [1,344 public stylesheets](../research/data/progress.md) have the same bytes, how many can't be built, and how long a build takes |

## Where it stands

It is **ready** when it has passed gates 1 to 4, and every question in this table is answered. The gates
are those of the [handbook](README.md#6-the-order-of-operations).

On 25 December 2026, **five of the thirteen are answered and six are partly.**

| Gate | Question | Answered? | Known so far | What is missing |
|---|---|---|---|---|
| 1. The problem is real | 1. Who has this problem, and what does it cost them? | **Yes** | Of 2,551 public projects with templ, 1,258 use Tailwind, and 30% of these need Node for nothing else ([Q2](../research/questions/002-how-are-go-projects-with-tailwind-set-up-today.md)). Without Node it's a program of 43 to 109 MB, and half of the builds take 119 ms or more ([Q3](../research/questions/003-how-does-go4wind-compare-with-the-other-ways-to.md)). [Q1](../research/questions/001-what-do-go-web-developers-complain-about-when.md) has what people say | |
| | 2. What do they use today, and how good is that? | **Yes** | Tailwind's two programs and four other packages for Go went through [the same stylesheets](../research/data/engines-2026-12-24.md) | |
| | 3. What is the smallest thing that would already help? | No | In a trial, 13 of 14 real projects could be moved at the first try ([Q82](../research/questions/082-what-stands-in-the-way-of-somebody-who-moves-a.md)). But nobody uses it yet, because no version is out | One project of somebody else that builds with it |
| | 4. Which result would make us stop? | No | Each closed question says what would open it again. Nothing says what would end the project | A sentence from its manager |
| 2. It is right | 5. Does it give the same answer as something that we trust? | Partly | `go4windjs` writes the same bytes for all but 8 of the 1,344 stylesheets, and does better in those 8. `go4wind` alone does so for 1,323, and can't build 9. With random input, the nightly run [still finds rare differences](https://github.com/gav4you/go-tailwind/issues/161) | Nights in a row without one, and planted mistakes: see [below](#what-the-lab-would-ask-next) |
| | 6. When it can't give the right answer, does it say so? | Partly | The [known limits](../docs/limits.md#known-limits) stop with an error, and the messages for 40 usual mistakes were read one by one ([Q40](../research/questions/040-when-a-build-with-go4wind-fails-does-the-message-say.md)) | A copied shadcn/ui theme stops without saying [how to go on](https://github.com/gav4you/go-tailwind/issues/160) |
| 3. It is reliable | 7. How often does it fail? | Partly | 1,000 builds in a row gave the same bytes, and in watch mode none of 2,000 saves was missed ([issue 162](https://github.com/gav4you/go-tailwind/issues/162)) | The same on Windows and on a Mac |
| | 8. What happens when something around it breaks? | Partly | Branches that change while it watches, links to nowhere and files that it can't read are no problem ([issue 162](https://github.com/gav4you/go-tailwind/issues/162)). It runs nothing of a project that is made to do harm ([Q19](../research/questions/019-what-must-hold-so-that-go4wind-can-build-a.md)) | Three accidents with live reload are open: [155](https://github.com/gav4you/go-tailwind/issues/155), [156](https://github.com/gav4you/go-tailwind/issues/156) and [157](https://github.com/gav4you/go-tailwind/issues/157) |
| 4. It is better | 9. Where is it better, and where is it worse? | **Yes** | [Six cases](../docs/moving.md#when-tailwinds-own-command-is-the-better-choice) in which Tailwind's own program is the better choice are in the documentation ([Q55](../research/questions/055-when-is-tailwind-s-own-program-the-better-choice.md)). Half of the builds for version 4 take 13 ms, where Tailwind's program takes 119 | |
| | 10. How far does it go? | Partly | A project with 2,713 files builds in 0.24 seconds ([Q5](../research/questions/005-where-does-the-time-go-in-large-builds-and-what.md)). The [limits](../docs/limits.md#known-limits) say where it stops | A server with 512 MB of memory [can't compile it](https://github.com/gav4you/go-tailwind/issues/158), and the documentation doesn't say so |
| 5. It works on real devices | | Partly | The tests run on GitHub's Linux, Windows, Mac and ARM computers. Live reload was tried there in Chrome, Edge, Firefox and Safari | A developer's own computer, with its editor and its virus scanner |
| 6. Others can use it | 11. Can a stranger use it? | Partly | Every step of the README was tried from nothing ([Q31](../research/questions/031-do-the-steps-in-the-readme-work-as-they-are.md)), but by its makers. And `go get` works only when a version is out | Somebody who didn't build it, with nothing but the documentation |
| | 12. Can a stranger repeat our results? | **Yes** | [Two commands](../README.md) compare it with Tailwind on any project ([Q66](../research/questions/066-which-claims-about-go4wind-can-be-shown-to.md)) | |
| 7. It is watched | 13. What will break it next year? | **Yes** | GitHub looks for new versions of Tailwind four times a day, compares with 896 public projects every night, and tries Go's next version every week ([what runs when](../.github/workflows/README.md)) | |

## What the lab would ask next

The [next questions](../research/README.md#next-best-first) are in the log, with their order. These come from
the table above and aren't in it yet:

| Question | How we find out | What it needs |
|---|---|---|
| Which result would make us stop? | One sentence, written down before the next large piece of work. The log says that most other ports ended because nobody kept up with Tailwind ([Q54](../research/questions/054-how-much-work-is-it-to-keep-up-with-tailwind.md)) | **Its manager** |
| Would the tests notice a mistake in an engine? | A program changes a random number or comparison in `tailwind4`, a few hundred times, and runs the tests and the comparison with public projects. One went unnoticed there already, because [the count stayed the same](../research/data/progress.md) | Nothing |
| Does watch mode miss a save on Windows or on a Mac? | The 2,000 saves of [issue 162](https://github.com/gav4you/go-tailwind/issues/162) again on both, because each system reports changed files in its own way | Nothing |
| Can a stranger move a project to it? | They do it with nothing but the documentation, and write down where they got stuck | A version that is out, and **a person** who didn't build it |

A good question can have an answer that you won't like. `go run ./rlog ask` in the folder `research` adds it to
the log and gives it a number.

The folder [experiments](experiments) is empty, because measurements are kept in the log, and GitHub repeats
nothing here. This folder has a `go.mod` of its own, so nothing in it ends up in go4wind.
