# Do the docs answer what people ask?

On 25 December 2026 I collected what people ask about Tailwind in Go projects, and held it against the README and the pages in [docs](../../README.md#documentation), as they were on main at 77e4e70.

22 searches on GitHub, in projects in Go and in the trackers of Tailwind, templ, gomponents, Hugo, air, templUI and go-blueprint, gave 1,518 issues. 526 of them are by somebody who isn't a member of the project. Most of these are tasks and not questions. 51 are questions that somebody can have who builds a stylesheet with Tailwind in a Go project or a Hugo site, and one more is from a forum. I read these 52, and tried those with `go4wind` where the docs alone don't settle it.

**43 are answered,** by the docs or by a message of the program. **7 were not, and are now.** 2 have no answer.

## Answered

| What people ask | Where | The answer |
|---|---|---|
| How do I use Tailwind with templ, gomponents or html/template? | templ [#982](https://github.com/a-h/templ/issues/982), [#352](https://github.com/a-h/templ/issues/352), gomponents [#78](https://github.com/maragudk/gomponents/issues/78), go-blueprint [#186](https://github.com/Melkeydev/go-blueprint/issues/186) | [Start a project](../../README.md#start-a-project). For the pattern `*.{templ}` of #352, which matches nothing, `go4wind` says what to write |
| Which program do I install, and how, so that everybody has it? | go-blueprint [#295](https://github.com/Melkeydev/go-blueprint/issues/295), [#387](https://github.com/Melkeydev/go-blueprint/issues/387), shadcn-templ [#51](https://github.com/axadrn/shadcn-templ/issues/51), [#180](https://github.com/axadrn/shadcn-templ/issues/180) | [Install](../../README.md#install): it is a line in `go.mod`, with its version |
| Can Go build the stylesheet itself, or a framework do it for me? | gotailwindcss [#4](https://github.com/gotailwindcss/tailwind/issues/4), anna [#122](https://github.com/anna-ssg/anna/issues/122) | [Go package](../../docs/go.md#go-package), [Build it inside your app](../../docs/go.md#build-it-inside-your-app) |
| Why does a new class only show after Ctrl-F5, or after I start the app again? How do pages load by themselves? | templ [#667](https://github.com/a-h/templ/issues/667), [#875](https://github.com/a-h/templ/issues/875), [#1064](https://github.com/a-h/templ/issues/1064), iota-sdk [#865](https://github.com/iota-uz/iota-sdk/issues/865) | [Serve it from a Go web app](../../docs/go.md#serve-it-from-a-go-web-app), with `go4winddev` and with templ's own watch mode |
| Why does `--watch` end at once, or never rest? | modd [#129](https://github.com/cortesi/modd/issues/129), Hugo [#11275](https://github.com/gohugoio/hugo/issues/11275) | [Watch mode](../../docs/command.md#watch-mode): it goes on without a terminal, and writes the file only when the CSS changed |
| I followed a guide for Tailwind 3 and have Tailwind 4, or the other way round | GOTTH [#36](https://github.com/TomDoesTech/GOTTH/issues/36), templui-quickstart [#4](https://github.com/axadrn/templui-quickstart/issues/4), htmgo [#101](https://github.com/maddalax/htmgo/issues/101), Tailwind [#18547](https://github.com/tailwindlabs/tailwindcss/issues/18547) | [Tailwind 3 or 4](../../docs/config.md#tailwind-3-or-4): one program builds both and says which. For #18547 it says that the old config isn't used |
| Why have the components of a library no styles? | shadcn-templ [#9](https://github.com/axadrn/shadcn-templ/issues/9), [#568](https://github.com/axadrn/shadcn-templ/issues/568), iota-sdk [#834](https://github.com/iota-uz/iota-sdk/issues/834) | [Component libraries](../../docs/go.md#component-libraries): found through the imports, also in a workspace |
| Why does this class do nothing? | shadcn-templ [#423](https://github.com/axadrn/shadcn-templ/issues/423), [#467](https://github.com/axadrn/shadcn-templ/issues/467), pitha-trador [#74](https://github.com/ousiassllc/pitha-trador/issues/74), Tailwind [#16181](https://github.com/tailwindlabs/tailwindcss/issues/16181) | [Check class names](../../docs/check.md): put together at run time, no such color, no rule for it (`-strict`), a variant of a class that is no `@utility` |
| Can I have `tailwindcss/colors` or the plugin for `line-clamp` without Node? | goth-complete-setup [#1](https://github.com/ajaen4/goth-complete-setup/issues/1), jury [#359](https://github.com/hackutd/jury/issues/359) | [Config and plugins](../../docs/config.md#plugins) |
| Do I put the stylesheet in git, and is it up to date? | go-blueprint [#323](https://github.com/Melkeydev/go-blueprint/issues/323), Koffan [#150](https://github.com/PanSalut/Koffan/issues/150) | [Publish the stylesheet or not?](../../docs/go.md#publish-the-stylesheet-or-not) |
| The app can't find the stylesheet in a build with Nix | [NixOS forum](https://discourse.nixos.org/t/65894) | [In a Dockerfile](../../docs/go.md#in-a-dockerfile-or-a-github-workflow): it is in the binary |
| Hugo can't start Tailwind's program: from npx, pnpm or Bun, in a folder with a space, in a theme | Hugo [#7333](https://github.com/gohugoio/hugo/issues/7333), [#13221](https://github.com/gohugoio/hugo/issues/13221), [#13617](https://github.com/gohugoio/hugo/issues/13617), [#13821](https://github.com/gohugoio/hugo/issues/13821), [#13845](https://github.com/gohugoio/hugo/issues/13845), [#14824](https://github.com/gohugoio/hugo/issues/14824), [#14852](https://github.com/gohugoio/hugo/issues/14852), [#14854](https://github.com/gohugoio/hugo/issues/14854) | [In a Hugo site](../../examples/hugo): Hugo starts nothing then |
| Hugo shows no change of a component or of a layout | Hugo [#11009](https://github.com/gohugoio/hugo/issues/11009), [#13857](https://github.com/gohugoio/hugo/issues/13857) | The same guide |
| `@import "foo.css" layer(foo)` can't be found | Hugo [#14305](https://github.com/gohugoio/hugo/issues/14305) | The message says to write `./` in front of it |

## Not answered until now

Six of the seven are about editors and tools.

- **Neovim** (templ [#819](https://github.com/a-h/templ/issues/819), gomponents [#239](https://github.com/maragudk/gomponents/issues/239)). The docs said that `nvim-lspconfig` needs nothing for templ. Since [24 December 2026](https://github.com/neovim/nvim-lspconfig/pull/4618) that is wrong: it starts Tailwind's language server only next to a config or npm's `tailwindcss`. I tried it with Neovim 0.13 in a project with a `go.mod`, a stylesheet for version 4 and a templ file:

  | | Server | Completions |
  |---|---|---:|
  | As it is | doesn't start | 0 |
  | With the git folder as `root_dir` | starts | 19,274, with the project's own colour |
  | The same for a Go file with gomponents | doesn't start | 0 |
  | … with `go` in `filetypes`, `includeLanguages` and `classFunctions` | starts | 19,274, with the project's own colour |

- **Tailwind 3 in an editor** (templ [#348](https://github.com/a-h/templ/issues/348)). Tailwind's language server 0.16.0 shows nothing without a `tailwind.config.js`. With a `tailwind.config.json`, which `go4wind` reads, it shows nothing either. With a `tailwind.config.js` it has 11,534 completions for the same file.
- **GoLand** (gomponents-starter-kit [#48](https://github.com/maragudk/gomponents-starter-kit/issues/48)) wasn't in the docs at all, and 28% of Go developers use it. It has the server in it and wants Node and npm's `tailwindcss`. I couldn't try it here, so the docs say what JetBrains and the author of its templ plugin say.
- **Sorting class names** (templ [#1263](https://github.com/a-h/templ/issues/1263)). `go4wind` doesn't do it. rustywind 0.29.0 sorts `class="…"` in templ files without Node, but not in expressions or in Go code. The docs name it now.
- **Alpine** (go-blueprint [#404](https://github.com/Melkeydev/go-blueprint/issues/404)). Tailwind's usual program for Linux doesn't start in `golang:1.24-alpine`. `go tool go4wind` built a stylesheet with daisyUI and an app in `golang:1.27-alpine`: 31 seconds to compile, then 0.24 for the stylesheet. The docs say so now.
- **A stylesheet that doesn't load Tailwind** (gowebly [#73](https://github.com/gowebly/gowebly/issues/73), whose new projects had one for a while). No class has a style then. `go4wind` built it without a word, and so does Tailwind's own command. Its first line says so now. A warning would go too far: of 642 stylesheets that public Go projects name in a command, two have nothing of Tailwind. One is empty, which has a warning already, and the other is there on purpose, to be made smaller with `-minify`.

## Without an answer

- **Pages that aren't there** (kubernetto [#83](https://github.com/hmans/kubernetto/issues/83)). An `@source` names a folder that a Dockerfile hasn't copied, so the stylesheet lacks its classes. `go4wind` says it only when the stylesheet has no classes at all. Of 218 stylesheets for version 4, 36 have an `@source` that matches no file, and only one of these lacks classes, until a program fills it in. So a warning would be noise in one project of six ([Q39](../questions/039-how-often-does-a-content-pattern-or-source-match.md)).
- **The spelling that Tailwind 4 prefers,** such as `wrap-break-word` for `break-words` (kstack [#760](https://github.com/kstackhq/kstack/issues/760)). Tailwind's extension for editors says it, `go4wind check` doesn't. Both spellings give the same style.

## Tried and right

- **Folders and files with a space in their names** work in a build, in `check`, `-diff`, `init` and watch mode. `go4wind init` prints a command without quotes around such a name. None of 1,305 public stylesheets has one, so that stays.

## What this doesn't show

- What people ask elsewhere. Reddit, Hacker News, the forums of Go and Hugo and Discord can't be reached from here.
- Whether somebody finds the answer. Only people who use the docs can show that (Q100).
