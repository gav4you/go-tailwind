# AI assistants

[All pages](../README.md#documentation)

An assistant such as Claude Code, Cursor, Copilot or Codex knows Tailwind, but not your project: the names of your colors, the classes in your own stylesheets, and which version you have. So it writes `text-primary` where your theme has `text-brand`, or a class that only exists in another version. It knows little about `go4wind` either. Four things help:

- [**A skill**](#a-skill), from version 1.2 on: a text that it loads by itself when it works on styles. It says how to build and check them, and what goes wrong most often.
- [**A server that it can ask**](#a-server-that-it-can-ask), from version 1.2 on. It tells the assistant which classes there are, and what is wrong with the ones that it wrote.
- [**A text in `AGENTS.md`**](#a-text-for-agentsmd) that says how your stylesheet is made.
- [**This documentation**](#the-documentation-in-one-text), which `go4wind` can print from version 1.2 on.

## A skill

Most assistants look for [skills](https://agentskills.io) in a folder of the project. They know from the start what each is for, and read the rest of it when their work calls for it. From version 1.2 on, `go4wind` has one, and these lines put it into your project:

    go tool go4wind docs skill -o .claude/skills/go4wind/SKILL.md   # Claude Code
    go tool go4wind docs skill -o .agents/skills/go4wind/SKILL.md   # Codex, Cursor, Copilot, Gemini CLI and others

Commit the file, so that everybody who works on the project has it. After an update of `go4wind`, run the line again. The skill says which version it is from.

It has what an assistant should know before it writes a class name:

- which command builds the stylesheet, and that `go4wind check` finds mistakes,
- what goes wrong most often in public projects, such as a color that the theme doesn't have,
- which names of Tailwind 3 do nothing or something else in Tailwind 4, and which are new there,
- where to look up the rest.

It adds nothing to your stylesheet, although Tailwind 4 looks for class names in it.

[GitHub's command](https://cli.github.com) can fetch the skill too, and knows the folders of some 50 assistants: `gh skill install gav4you/go4wind go4wind --agent claude-code`. With `--scope user`, it is there for all of your projects.

**The skill or the text for `AGENTS.md`?** The skill is the same in all projects. [The text for `AGENTS.md`](#a-text-for-agentsmd) is about yours, because it names your files, and an assistant always reads it. With both, it knows most.

## A server that it can ask

From version 1.2 on, `go4wind mcp` answers the questions of an assistant about the class names in your project, for Tailwind 3 and 4 and without Node. It speaks the Model Context Protocol (MCP), as most assistants do. There are four questions:

| Question | Answer |
|---|---|
| `find_classes` | The classes that do the same as some CSS, by the names of your theme. Or, for words, the classes that have them in their name or their CSS. |
| `explain_classes` | What classes do in your project, which of them don't exist, and which have no effect next to the others. |
| `show_theme` | The colors, sizes, breakpoints and classes that your project has besides Tailwind's own, and what it lacks. |
| `check_files` | What [`go4wind check`](check.md) finds in files or folders, such as those that the assistant has just written. |

You ask your assistant for a page, as always. It asks the server when it needs to, and corrects what `check_files` reports. The server looks at your files for each question, so it knows of a new color or class at once. If the stylesheet has a mistake, the answers say so, and the rest of the stylesheet still counts.

**Without the server:** an assistant that can run commands gets the same answers from [`go4wind find`, `explain` and `theme`](explain.md), and from [`go4wind check`](check.md). There is nothing to set up for that, and [the skill](#a-skill) tells it about them. The server answers faster, because it reads the project only once.

### Set it up

These lines are for a project that has `go4wind` from version 1.2 on [in its `go.mod`](../README.md#install). They work for everybody who works on it, so commit the file. Run `go tool go4wind -version` once before, because Go compiles the command at its first start, and some assistants don't wait that long.

If you [installed](../README.md#install) `go4wind` instead, the command is `go4wind`, and its only argument is `mcp`.

**Claude Code:** run this in the folder of the project.

    claude mcp add --scope project go4wind -- go tool go4wind mcp

It writes the file `.mcp.json`:

```json
{
	"mcpServers": {
		"go4wind": { "command": "go", "args": ["tool", "go4wind", "mcp"] }
	}
}
```

**Cursor** reads the same text from `.cursor/mcp.json`, **Gemini CLI** from `.gemini/settings.json`, and **Junie**, the assistant in GoLand, from `.junie/mcp/mcp.json`.

**Visual Studio Code** has another word in it. The file is `.vscode/mcp.json`:

```json
{
	"servers": {
		"go4wind": { "command": "go", "args": ["tool", "go4wind", "mcp"] }
	}
}
```

**Codex** reads `.codex/config.toml` in a project that you trust, or the one in your home folder:

```toml
[mcp_servers.go4wind]
command = "go"
args = ["tool", "go4wind", "mcp"]
```

**Others** need to know that it is a server over standard input and output (stdio), and the command.

The lines for Claude Code are tried. Those for the others follow their documentation.

### What it answers

This is a project with a theme and a class of its own:

```css
@import "tailwindcss";

@theme {
  --color-brand: #3f3cbb;
  --color-card: #ffffff;
  --spacing-gutter: 18px;
}

@layer components {
  .btn { @apply rounded-lg bg-brand py-2 text-white; }
}
```

`find_classes` turns the CSS of a design into the names that this project has for it:

    > find_classes: background: white; padding: 18px; border-radius: 12px
    rounded-xl bg-card p-gutter

    bg-card { background-color: #ffffff; }
      the same: bg-white
    p-gutter { padding: 18px; }
    rounded-xl { border-radius: 0.75rem /* 12px */; }

If several names do the same, the one that your project uses most comes first. Whole rules work too:

    > find_classes: .card { padding: 18px } .card:hover .title { color: #3f3cbb } @media (min-width: 768px) { .card { display: flex } }
    .card: group p-gutter md:flex
    .card .title: group-hover:text-brand

    p-gutter { padding: 18px; }
    md:flex { @media (width >= 48rem /* 768px */) { display: flex; } }
    group-hover:text-brand { @media (hover: hover) { :is(:where(.group):hover &) { color: #3f3cbb; } } }

If no class does it, the answer has the nearest ones.

`explain_classes` says what is there, and what is not:

    > explain_classes: btn md:p-gutter text-primary px-4 px-6
    btn { border-radius: 0.5rem /* 8px */; background-color: #3f3cbb; padding-block: 0.5rem /* 8px */; color: #fff; }
      It is a class of the project, with rules in input.css
    md:p-gutter { @media (width >= 48rem /* 768px */) { padding: 18px; } }
    text-primary: there is no such class: the theme has no color "primary"
    px-4 { padding-inline: 1rem /* 16px */; }
    px-6 { padding-inline: 1.5rem /* 24px */; }

    On the same element:
    - "px-4" has no effect next to "px-6", which comes later in Tailwind's CSS

`show_theme` lists what is special about the project. With one of its parts, such as `colors` or `breakpoints`, it has Tailwind's own too:

    > show_theme
    The project has Tailwind CSS 4.3.5 with input.css.

    colors, as in bg-brand, text-brand and border-brand:
      brand: #3f3cbb
      card: #ffffff

    spacing, as in p-gutter, gap-gutter and w-gutter:
      gutter: 18px

    classes that Tailwind knows nothing of, for which there are no variants:
      btn

`check_files` finds what went wrong in this file:

```templ
package views

templ Home() {
	<main class="bg-card p-gutter">
		<a class="btn px-4 px-6" href="/">Start</a>
		<p class="text-brnd">Hello</p>
	</main>
}
```

    > check_files: views/home.templ
    views/home.templ:5:17: "px-4" has no effect next to "px-6", which comes later in Tailwind's CSS
    views/home.templ:6:13: unknown class "text-brnd"; did you mean "text-brand"?

### Which project it is about

The server looks for stylesheets that load Tailwind 4, and for configs of Tailwind 3, in the folder that is open in the assistant or that it starts in. If there are several, the assistant can name a file, and the answer is about the project of that file. To choose yourself, add options to the command:

- `-cwd web` for a folder, which can also be outside of the one that is open,
- `-i web/input.css` or `-c web/tailwind.config.js` for a stylesheet or a config, if the server should not look for them itself,
- `-css`, `-plugins`, `-ignore`, `-forbid` and `-strict`, as [for `go4wind check`](check.md).

If a config needs [`go4windjs`](config.md#configs-that-run-code), start `go4windjs mcp`.

### What it can do with your files

It never writes a file, and an assistant can only ask about files in the folder of the project. It doesn't look through all of your home folder, unless you name that with `-cwd`. It runs [nothing from the project](limits.md#projects-you-dont-trust) either. Its answers go to the assistant that started it, and nowhere else.

## A text for `AGENTS.md`

An AI assistant reads a file such as `AGENTS.md` or `CLAUDE.md` before it changes a project. This text tells it how the stylesheet is made, and how to find its own mistakes:

```md
## Stylesheet

`go tool go4wind` makes `static/app.css` from `input.css` and the class names in the pages. After a change of any of these, run:

    go tool go4wind -i input.css -o static/app.css -optimize
    go tool go4wind check -i input.css

The second command names classes that have no CSS, such as misspelled ones. `go4wind` is in `go.mod`, so there is nothing to install, and it needs no Node.

- Write class names in full. `"text-" + color` gives no CSS.
- Never edit `static/app.css`, and commit it together with the pages. If it has a conflict in git, solve those in the pages, then run the first command again.
- `go tool go4wind -i input.css -o static/app.css -optimize -diff` writes nothing, and says whether the file is out of date.
- `go tool go4wind theme` lists the colors, sizes and classes that only this project has. `go tool go4wind find "padding: 18px"` names the class for some CSS.
- `go tool go4wind docs` lists the pages of its documentation, such as `config`. `go tool go4wind docs config` prints that one.
```

It is for a project that has `go4wind` [in `go.mod`](../README.md#install). The names of the files are those that [`go4wind init`](../README.md#start-a-project) uses, so change them if yours are others. With Tailwind 3, leave out `-optimize`. If the stylesheet is [not in git](go.md#publish-the-stylesheet-or-not), leave out the lines about conflicts and about `-diff`. The last two lines are for version 1.2 or later.

Tailwind 4 looks for class names in these files too. This text adds nothing to your stylesheet, but others can, such as the one that daisyUI has for assistants. `go4wind check` [says so](check.md).

## The documentation in one text

From version 1.2 on, `go4wind docs` prints these pages. They are part of the program, so they fit the version that you have, and it takes no network to read them.

    go4wind docs                  # lists the pages and their parts
    go4wind docs config           # prints a page
    go4wind docs config#plugins   # prints a part of one
    go4wind docs all              # prints everything in one text

An assistant that can run commands reads what it needs by itself. The skill and the text above tell it how. If yours only takes files, give it everything in one:

    go4wind docs all -o go4wind.md

Don't leave that file in a project with Tailwind 4, or name it in `.gitignore`. Tailwind takes the class names in its examples for yours, and the stylesheet gets some 20 KB larger.
