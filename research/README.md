# Research

This folder is where go4wind decides what to build. It holds questions, their answers, measurements and small experiments. Nothing here ships: it is a Go module of its own. An idea that proves itself becomes a normal change to go4wind, and one that doesn't keeps a note that says why.

## What to build next

Three larger ideas were on the table: more speed, features that only a tool for Go can have, and moving projects from version 3 to 4 in pure Go. This is the order that the answers below lead to, as of 24 December 2026.

1. **Release it.** Nobody can put go4wind in a `go.mod` today, because the repository has another name than the module, and no version. 49 frameworks and site generators in Go and 27 starters run Tailwind's program for the people who use them. In a trial, four of them needed 110 lines for go4wind in place of 590 (Q21).
2. **Promise that `gotw` runs nothing from a project, and keep it with a test.** Tailwind gives a project's code every right on the computer, and in 2026 attackers made use of that. `gotw` already runs none of it, and says so nowhere. Four crashes have to go, and an option that keeps reading inside one folder is missing (Q19).
3. **A way out of the browser script.** 18% of the Go projects with Tailwind have no build at all and load Tailwind in the browser. For 3 in 4 of them one command of `gotw` gives the same CSS as Tailwind. That needs a section in the README, and later a `gotw init` that takes over the settings in the page (Q15).
4. **Say why a class is missing.** 8% of the version 3 projects have pages whose classes never reach a stylesheet, and Tailwind doesn't say so. It is also what beginners ask about: no styles, and no hint why (Q17). The opposite happens too: for one version 4 project in 40, a single file that is no page makes up to 85% of the stylesheet, such as daisyUI's own plugin or a text for AI assistants (Q24).
5. **A class merger that reads the stylesheet.** Go projects use one already, but it is made for version 3, doesn't know their theme, and crashes on classes of daisyUI 5. One that reads the stylesheet gets the page right more often than npm's own (Q16).
6. **A stylesheet from a text in place of a file,** for apps whose pages come from a database or an AI, and for frameworks that put the input together themselves. Eight Go projects start Tailwind's program while they run, with hundreds of lines around it. go4wind's engine does it inside the app in a tenth of the time (Q14, Q21).
7. **Small things that others leave out:** programs to download for FreeBSD, RISC-V and other systems (Q11), and a few functions of JavaScript in the reader for configs (Q4).

Done since the first list:

- **The same CSS as Tailwind.** `gotwjs` writes the same bytes for all 1,344 stylesheets of public Go projects, and `gotw`, which has no JavaScript engine, for 1,313 ([progress](data/progress.md)). For 13 [popular projects outside Go](data/popular-2026-12-24.md), such as shadcn/ui and Supabase, it is 75 and 58 of 75 (Q4).
- **The options of Tailwind's own command,** which 6 in 10 of the projects that run it need (Q20).
- **Speed.** Large projects build in a third of the time they took (Q5).
- **The [guide for Hugo sites](../README.md#in-a-hugo-site)** (Q10), and one for [class names in editors](../README.md#in-an-editor) (Q7).

What the answers speak against:

- **A language server of our own, or a command that sorts classes:** Tailwind's server works in templ files without npm packages, and rustywind sorts nearly all class lists there without Node (Q7).
- **Class names that the compiler checks:** three packages offer them, and no other public package uses them (Q6).
- **A stylesheet for each page:** half of the sites send 8.7 KB of CSS, once (Q8).
- **An upgrade tool, for now:** one could do better than Tailwind's, which fails for 3 in 10 Go projects. But of the templ projects that changed in 2026, 311 are on version 4 and 63 still have a build with version 3, and `gotw` builds version 3 too (Q9).

## Answered

<!-- closed -->
| | Question | Answer | Decision |
|---|---|---|---|
| Q1 | [What do Go web developers complain about when they use Tailwind?](questions/001-what-do-go-web-developers-complain-about-when.md) | Node only for Tailwind, watchers that miss changes or get in each other's way, a standalone program that behaves differently on each platform, and classes that are missing without a word. go4wind solves the first three by what it is. The fourth needs a way to ask why a class is there or not, which is the next question. | **build** |
| Q2 | [How are Go projects with Tailwind set up today: which version, installed how, with which plugins?](questions/002-how-are-go-projects-with-tailwind-set-up-today.md) | Projects have moved to version 4, and one in three has Node only for Tailwind. Version 4 has to work in the gotw command with typography, forms and daisyUI and without Node; other plugins matter to 1 in 20. | **build** |
| Q3 | [How does go4wind compare with the other ways to build Tailwind, on correctness, speed and size?](questions/003-how-does-go4wind-compare-with-the-other-ways-to.md) | go4wind is the most correct engine that isn't Tailwind's own, and the smallest step from npm. It is not the fastest, and for version 4 not the most complete, Rocketwind is both. Finish typography, forms, daisyUI and @config for version 4, and the speed fixes of Q5, before anything new. | **build** |
| Q4 | [Which differences from real Tailwind show up when popular open-source projects are built with go4wind?](questions/004-which-differences-from-real-tailwind-show-up-when.md) | None. gotwjs writes the same bytes as Tailwind for all 75 stylesheets of 13 popular projects. gotw alone writes 58 and can't build 17, mostly because of a handful of functions of JavaScript and of icon plugins. | **build** |
| Q5 | [Where does the time go in large builds, and what can be cached or run in parallel?](questions/005-where-does-the-time-go-in-large-builds-and-what.md) | Small and middle-sized projects are fast enough, 27 to 38 ms. Large ones lose their time in three places that are easy to fix, reading files one after another, asking Go for component libraries, and a slow search in the step for prefixes. A cache is not needed. | **build** |
| Q6 | [Do Go developers want class names that the compiler checks?](questions/006-do-go-developers-want-class-names-that-the.md) | No sign of it. Three Go packages offer it, and no public package of anybody else uses them. What people miss is a warning about a wrong class, and gotw check gives that without another way to write classes. | **drop** |
| Q7 | [What is missing in editors for class names in templ and Go files?](questions/007-what-is-missing-in-editors-for-class-names-in.md) | Only a page in our README. Tailwind's own language server works in templ and gomponents after one setting, also in a project without npm packages. A server of our own, or a command that sorts classes, would repeat what is there. | **build** |
| Q8 | [Does removing unused styles for each page make real sites faster?](questions/008-does-removing-unused-styles-for-each-page-make.md) | No. Half of the version 4 sites send 8.7 KB of CSS, version 3 sites less, and only on the first visit. Two thirds of them fit into what a server sends before it waits for the browser. One stylesheet for each page would save next to nothing there and lose the browser's cache. | **drop** |
| Q9 | [Which changes from version 3 to 4 can be automated safely without Node?](questions/009-which-changes-from-version-3-to-4-can-be.md) | Nearly all of it could be, and better than Tailwind's own tool does it, which fails for 3 in 10 Go projects. But few need it. 63 public templ projects that still build with version 3 changed in 2026, and go4wind builds version 3 without Node, so nobody has to move. For now a page with the seven renames is enough. | **wait** |
| Q10 | [Can go4wind give Hugo sites a way to build Tailwind without Node again?](questions/010-can-go4wind-give-hugo-sites-a-way-to-build.md) | Yes. gotw beside Hugo builds such a site today without Node, and our engine inside a copy of Hugo wrote the same CSS in 43 ms in place of 192. Write a guide for Hugo sites now; typography for version 4 has to be on main first for half of the themes. Offering the engine to Hugo's maintainers is a choice of the project's owner. | **build** |
| Q11 | [Which systems can't run the official standalone program, and are people stuck there?](questions/011-which-systems-can-t-run-the-official-standalone.md) | All but Linux, macOS and Windows x64. FreeBSD's users have been stuck for four years. go4wind builds for all 25 systems tried and writes the same stylesheets on six other kinds of processors. What is left to do is to add those systems to the release's list of files. | **build** |
| Q12 | [Do people need several stylesheets from one gotw command?](questions/012-do-people-need-several-stylesheets-from-one-gotw.md) | Hardly anybody in Go. 12 of 738 projects build several stylesheets of one app, and they run the command once for each. With gotw a second run costs 20 to 30 ms, and a second watcher 15 MB. | **drop** |
| Q13 | [Should gotw check also find classes that contradict each other, as IntelliSense does?](questions/013-should-gotw-check-also-find-classes-that.md) | It is rare. One class list in 900 has two classes that set the same properties, and at least a third of those are meant. It is worth a rule only once gotw check reads version 4 and has everything for it at hand. | **wait** |
| Q14 | [Do Go apps need stylesheets that are built while the app runs, for each account or theme?](questions/014-do-go-apps-need-stylesheets-that-are-built-while.md) | Few do, but for them there is nothing good. Not for the colours of each account, because variables do that without a build. But where people or an AI write the pages, eight Go projects start Tailwind's program with hundreds of lines around it. go4wind's engine does the work inside the app, ten times as fast and with 2 MB in place of 76. It only needs one small function that takes texts and gives the stylesheet. | **build** |
| Q15 | [How could a project that loads Tailwind in the browser get a real build in one step?](questions/015-how-could-a-project-that-loads-tailwind-in-the.md) | With gotw it already can, and nobody says so. One command gives the same bytes as Tailwind for all 180 projects that have no settings, and for the rest a small program can take the settings out of the page. A section in the README comes first, then gotw init. | **build** |
| Q16 | [Is a class merger in Go worth having next to tailwind-merge-go?](questions/016-is-a-class-merger-in-go-worth-having-next-to.md) | Yes, and it is small. The package that nearly everybody uses is made for version 3 but used with version 4, crashes on classes of daisyUI 5, and doesn't know a project's theme. A trial that reads the app's stylesheet knows it, and gets the page right more often than npm's own merger. The idea isn't new, but the one package that has it can't read version 4. | **build** |
| Q17 | [How can someone find out why a class is missing from the stylesheet, or why it is there?](questions/017-how-can-someone-find-out-why-a-class-is-missing.md) | Today by guessing. 8% of the version 3 projects have pages with Tailwind classes that are in none of their stylesheets, because no content pattern covers the page, and Tailwind never says so. gotw check should name such pages, and names that are put together while the app runs. | **build** |
| Q18 | [Do Go programs need values of the theme, such as colours for emails and charts?](questions/018-do-go-programs-need-values-of-the-theme-such-as.md) | Some do. 6% of the public projects have three or more of Tailwind's colours as numbers in Go files. They change so rarely that copying them works, and nobody in Go asks for more. | **wait** |
| Q19 | [What must hold so that go4wind can build a project that nobody trusts?](questions/019-what-must-hold-so-that-go4wind-can-build-a.md) | The most important part holds already. gotw runs nothing of a project, while Tailwind gives a project's code every right on the computer. What is left is small. Promise it and keep it with a test, end the four crashes, and add an option that keeps reading inside one folder. That a build ends can't be promised, with Tailwind neither. | **build** |
| Q20 | [Do the commands that Go projects run today work when gotw takes the place of tailwindcss?](questions/020-do-the-commands-that-go-projects-run-today-work.md) | Now they do. At first gotw took all options in 39% of 798 projects, and stopped in the rest, nine in ten because of --minify. It has the options since, and 97% of 674 projects get the same stylesheet when only the program's name changes. | **build** |
| Q21 | [What do Go frameworks and generators that start Tailwind's program need to use go4wind's package in its place?](questions/021-what-do-go-frameworks-and-generators-that-start.md) | Very little. Four of them build with go4wind's package after 110 new lines in place of 590, give the same CSS, and have the first stylesheet after 5 to 45 ms. What stops them is that go4wind has no release, so nobody can put it in a go.mod. After that comes an input that is a text in place of a file. Only a handful of these frameworks have users, so it is worth no more than that. | **build** |
| Q22 | [Do Go developers want to write emails with Tailwind's classes, which need inline styles?](questions/022-do-go-developers-want-to-write-emails-with.md) | No sign of it. Of 65 projects with HTML for their mails, none uses Tailwind's classes in it. The one framework that had a compiler for it took it out again. Who wants it can do it today with version 3, three settings and go-premailer. | **drop** |
| Q23 | [What does watch mode cost while nobody saves anything, and does it ever miss a save?](questions/023-what-does-watch-mode-cost-while-nobody-saves.md) | Little in nearly all projects. Half of them have 19 files or fewer, where gotw needs less than 1% of one core and Tailwind nothing, and a save shows after a tenth of a second or less with both. With thousands of files Tailwind is clearly better, 0.08 seconds against 0.6. Each of them misses one rare kind of save, not the same one. Nobody asked for more, so this can wait. | **wait** |
| Q24 | [How many projects scan minified or generated files, and should gotw warn about them?](questions/024-how-many-projects-scan-minified-or-generated.md) | Nearly half of the version 4 projects do, and for most it costs a millisecond and a few hundred bytes. So a warning for each such file would only be noise. But for one project in 40, a single file that is no page makes a fifth or more of the stylesheet, up to 85%. It is mostly daisyUI's plugin, or its text for AI assistants. gotw check can name that file and the line that leaves it out. | **build** |
| Q26 | [How many projects publish a stylesheet that lacks classes which their pages use?](questions/026-how-many-projects-publish-a-stylesheet-that-lacks.md) | 28 of 381, or 7%. And of 318 projects that don't publish theirs, 28 can't be compiled without it and 78 come out with no styles at all. Go projects wrote about each of these cases in 2026. gotw should be able to say that a stylesheet is out of date and which classes it lacks, and the README should say when to publish it. An app that builds its own stylesheet when it starts has none of these problems, and only a Tailwind in Go can offer that. | **build** |
<!-- /closed -->

## Next, best first

<!-- open -->
| | Question | Score | Reach | Impact | Effort | Where it came from |
|---|---|---|---|---|---|---|
| Q25 | [What does a Go developer have to do and wait for until gotw runs, and which way fits a project best?](questions/025-what-does-a-go-developer-have-to-do-and-wait-for.md) | 10.0 | 5 | 4 | 2 | the survey: each project installs Tailwind in its own way |
| Q27 | [Where do Go developers find a tool like this, and what do those places ask for?](questions/027-where-do-go-developers-find-a-tool-like-this-and.md) | 7.5 | 5 | 3 | 2 | Q21: nobody outside uses gotw yet |
| Q28 | [Do the component libraries for templ work with gotw when somebody follows their guides?](questions/028-do-the-component-libraries-for-templ-work-with.md) | 5.3 | 4 | 4 | 3 | Q2: 1 in 4 templ projects has one |
<!-- /open -->

The score is reach × impact ÷ effort. Reach is how many Go developers a question is about, impact is how much the answer can change what gets built, and effort is the work to answer it, each from 1 to 5. They are estimates, and only there to put the questions in an order.

## How it works

**One log.** Each question is a file in [`questions/`](questions), and everything that was read, run or measured is a row in [`sources.csv`](sources.csv). The command `rlog` keeps both, and refuses what is there already:

    go run ./rlog find hugo standalone        # look here before starting anything
    go run ./rlog ask -from "…" -reach 4 -impact 5 -effort 2 "Can a Hugo site build Tailwind without Node?"
    go run ./rlog add -q 1 -kind issue https://… "Its title" "What it says"
    go run ./rlog next                        # what to take next

**The rules**, which `go run ./rlog check` and the tests enforce:

1. No question twice, not in other words either, and no source twice, however its address is written.
2. A question closes for one of two reasons: it is *answered*, with sources for the answer, or it is *exhausted*, when the last five sources added nothing new.
3. A closed question ends in a decision: **build** it, **drop** it, or **wait**. It names the new evidence that would open it again. Without that, it stays closed.
4. When a question closes, the one with the highest score is next. Whatever turns up along the way goes into the list as a question of its own, with where it came from.

**Facts and opinions apart.** In each answer, *Measured* is what a script here can repeat, *Reported* is what people wrote, with a link, and *Opinion* is a conclusion drawn from the two.

**Other people's work.** Projects that were tested are named with their version, but none of their code or CSS is copied here.
