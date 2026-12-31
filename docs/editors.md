# In an editor

[All pages](../README.md#documentation)

From version 1.2 on, `go4wind lsp` helps you write class names in your editor: in templ files, templates and Go code too, for Tailwind 3 and 4, without Node.

- **Suggestions** while you type, each with its CSS and color. The names that projects use most and your own colors come first, and the classes in your own stylesheets are there too. Short forms work: `ic` finds `items-center`, and `mt4` finds `mt-4`.
- **The CSS of a class** under the mouse, with its sizes in pixels. For one of your own it shows the rules and their file.
- **Colors** next to the classes that have one.
- **Problems** where they are, many with a repair: what [`go4wind check`](check.md) finds, mistakes in your stylesheet, and classes that have a [shorter name](canonicalize.md).
- **Class names in order.** An action sorts a list, or all of a file, as [`go4wind sort`](sort.md) does.
- **Easier to read.** If you want, the editor can [hide long lists](#hide-long-lists), and show [the parts of a name](#colors-for-the-parts-of-a-name) in different colors.
- **In stylesheets** it does all this for `@apply`. It knows your theme in `var(--…)` and `theme(…)`, and leads from a name in `@import` or `@source` to the file.

It is a language server: your editor starts it, talks to it and shows its answers. It works with [Neovim](#neovim), [Vim](#vim), [Emacs](#emacs), [Helix](#helix), [Zed](#zed), [Sublime Text](#sublime-text), [GoLand](#goland-and-other-editors-of-jetbrains) and others. [Visual Studio Code](#visual-studio-code) has no extension for it yet.

## Set it up

From version 1.2 on. Your editor has to find the command:

    go install github.com/gav4you/go4wind/cmd/go4wind@latest

That puts it into the folder `bin` below the one that `go env GOPATH` prints, and your `PATH` has to have that folder. If `go4wind` is [in your `go.mod`](../README.md#install) and you start the editor in your project, you can write `"go", "tool", "go4wind", "lsp"` where the lines below have `"go4wind", "lsp"`. Then the editor and your build use the same version.

It goes on next to other language servers, such as gopls and the one of templ. Only turn off Tailwind's, or you get most things twice.

The lines for Neovim 0.9, Vim and Emacs are tried. Those for the other editors follow their documentation.

### Neovim

In `init.lua`, for Neovim 0.11 and newer:

```lua
vim.lsp.config("go4wind", {
  cmd = { "go4wind", "lsp" },
  filetypes = { "templ", "html", "gotmpl", "go", "css" },
  root_markers = { "go.mod", ".git" },
  settings = { tailwindCSS = {} },
})
vim.lsp.enable("go4wind")
```

In an older one:

```lua
vim.api.nvim_create_autocmd("FileType", {
  pattern = { "templ", "html", "gotmpl", "go", "css" },
  callback = function()
    vim.lsp.start({
      name = "go4wind",
      cmd = { "go4wind", "lsp" },
      root_dir = vim.fs.dirname(vim.fs.find({ "go.mod", ".git" }, { upward = true })[1]),
      settings = { tailwindCSS = {} },
    })
  end,
})
```

If you have a front end too, add the types of its files, such as `typescriptreact`, `vue` or `svelte`.

### Vim

With [ALE](https://github.com/dense-analysis/ale), for HTML:

```vim
call ale#linter#Define('html', {
\  'name': 'go4wind',
\  'lsp': 'stdio',
\  'executable': 'go4wind',
\  'command': '%e lsp',
\  'project_root': {b -> fnamemodify(ale#path#FindNearestFile(b, 'go.mod'), ':h')},
\})
```

### Emacs

With Eglot, which is part of Emacs 29 and newer:

```elisp
(with-eval-after-load 'eglot
  (add-to-list 'eglot-server-programs
               '((templ-ts-mode html-mode css-mode) . ("go4wind" "lsp"))))
```

Eglot runs one server for each kind of file. With lsp-mode, `go4wind` runs next to the one of templ:

```elisp
(with-eval-after-load 'lsp-mode
  (add-to-list 'lsp-language-id-configuration '(templ-ts-mode . "templ"))
  (lsp-register-client
   (make-lsp-client :new-connection (lsp-stdio-connection '("go4wind" "lsp"))
                    :activation-fn (lsp-activate-on "templ" "html" "css")
                    :add-on? t
                    :server-id 'go4wind)))
```

### Helix

In `languages.toml`:

```toml
[language-server.go4wind]
command = "go4wind"
args = ["lsp"]

[[language]]
name = "templ"
language-servers = ["templ", "go4wind"]

[[language]]
name = "html"
language-servers = ["vscode-html-language-server", "go4wind"]

[[language]]
name = "css"
language-servers = ["vscode-css-language-server", "go4wind"]
```

### Zed

Zed knows Tailwind's server, and can start another one in its place. In `settings.json`, with the path that `which go4wind` prints:

```json
{
	"lsp": {
		"tailwindcss-language-server": {
			"binary": { "path": "/home/me/go/bin/go4wind", "arguments": ["lsp"] }
		}
	},
	"languages": {
		"Templ": { "language_servers": ["tailwindcss-language-server", "..."] },
		"Go": { "language_servers": ["tailwindcss-language-server", "..."] }
	}
}
```

### Sublime Text

With the package [LSP](https://packagecontrol.io/packages/LSP), under Preferences: LSP Settings:

```json
{
	"clients": {
		"go4wind": {
			"enabled": true,
			"command": ["go4wind", "lsp"],
			"selector": "text.html | source.css"
		}
	}
}
```

### GoLand and other editors of JetBrains

With the plugin [LSP4IJ](https://plugins.jetbrains.com/plugin/23257-lsp4ij): under Languages & Frameworks > Language Servers, add a server with the command `go4wind lsp`. In the tab Mappings, name the files: `*.templ`, `*.html`, `*.css`.

### Visual Studio Code

It starts a language server only from an extension, and there is none for `go4wind` yet. [Tailwind's extension](#tailwinds-own-language-server) has a server of its own.

### Any other

Tell it to start `go4wind lsp` for the files that have class names. What an editor needs to know of a language server, such as the letters that open the suggestions, it says itself.

## Which stylesheet a file goes with

From version 1.2 on, `go4wind lsp` looks through the folder that is open for stylesheets that load Tailwind 4 and for configs of Tailwind 3. A file goes with the one whose sources or `content` have it, and if there are several, with the nearest. In a stylesheet with `@reference` the classes are those of the one that it names.

It reads files as they are in your editor, before you save them too, and notices what changes on the disk.

A mistake in the stylesheet, such as an `@apply` with a class that doesn't exist or a line that you are still writing, is reported at its place, and all the rest still counts: a color or a class that you have just written there is known at once, before you save it. Only when nobody can tell how the file goes on, as with a string or a comment that has no end, `go4wind lsp` goes by the stylesheet from before that.

To choose yourself, name the stylesheet or the config in the [settings](#settings), or in the command: `go4wind lsp -i web/input.css`. If there are several, say which files each is for:

```json
{
	"tailwindCSS.experimental.configFile": {
		"web/input.css": "web/**",
		"admin/tailwind.config.js": ["admin/**", "shared/*.templ"]
	}
}
```

If a config needs [`go4windjs`](config.md#configs-that-run-code), start `go4windjs lsp`.

## Hide long lists

From version 1.2 on, `go4wind lsp -fold 60` tells your editor where a list of class names has 60 characters or more, and the editor can hide it like the body of a function: `class="…"`. That goes for attributes, for strings in Go and JavaScript, and for `@apply`. Put the option after `lsp` in the lines [above](#set-it-up).

- **Sublime Text** hides the lists when it opens a file, with `"initially_folded": ["region"]` in the settings of LSP.
- **Zed** needs `"document_folding_ranges": "on"`.
- **Emacs** needs lsp-mode and [lsp-origami](https://github.com/emacs-lsp/lsp-origami).
- **GoLand** can hide them, through LSP4IJ, in files that are only text to it, such as templ files without a plugin for them.
- **Neovim** can from version 0.11 on. It hides whole lines, so a list has to be on several, as after [`go4wind sort -wrap`](sort.md#long-lists-on-several-lines):

  ```lua
  vim.api.nvim_create_autocmd("LspAttach", {
    callback = function(args)
      if vim.lsp.get_client_by_id(args.data.client_id).name == "go4wind" then
        vim.wo.foldmethod = "expr"
        vim.wo.foldexpr = "v:lua.vim.lsp.foldexpr()"
      end
    end,
  })
  ```

These settings follow the documentation of the editors. We only tried that Emacs gets the lists.

It is off without the option, because some editors no longer offer to hide anything else, such as an element of the page, once a server names lists.

## Colors for the parts of a name

From version 1.2 on, with `go4wind lsp -colors` the parts of `md:hover:bg-brand/50` have colors of their own. A name that doesn't exist has none, so you see it at once.

| Part | Example | Color, as in code |
|---|---|---|
| Variants | `md:hover:` | `keyword` |
| The name | `bg-brand` | `property` |
| A value | `/50`, `[200px_1fr]` | `number` |
| The exclamation mark | `!` | `operator` |
| A class of your own, `group` or `peer` | `card` | `class` |

- **Neovim,** Eglot from version 1.20 on, and GoLand with LSP4IJ show them without a setting.
- **Emacs** with lsp-mode needs `(setq lsp-semantic-tokens-enable t)`.
- **Zed** needs `"semantic_tokens": "combined"`.
- **Sublime Text** needs `"semantic_highlighting": true` in the settings of LSP, and one of the color schemes that it comes with.

To choose a color yourself in Neovim, for templ files: `vim.api.nvim_set_hl(0, "@lsp.type.keyword.templ", { fg = "#a78bfa" })`. Neovim 0.9 needs such a line for `keyword`, `number` and `operator`, which have no color there.

We tried this in Neovim 0.9 and in Emacs with lsp-mode. The rest follows the documentation of the editors.

## Settings

`go4wind lsp`, from version 1.2 on, has the settings of Tailwind's extension under the same names, all in the section `tailwindCSS`. None of them is needed for templ, for Go templates or for Go code.

| Setting | Meaning |
|---|---|
| `suggestions`, `hovers`, `colorDecorators`, `validate`, `codeActions`, `codeLens` | `false` turns one off: suggestions, the CSS under the mouse, colors, problems, repairs, and the line above an `@source inline(…)` that says how many classes it stands for. |
| `lint` | How to show each kind of problem: `{ "cssConflict": "error", "suggestCanonicalClasses": "ignore" }`. The others are `warning`, `info` and `hint`. The editor shows the name of the kind next to a problem. |
| `rootFontSize`, `showPixelEquivalents` | How many pixels `1rem` has (`16`), and if sizes are shown in pixels (`true`). |
| `classAttributes`, `classFunctions` | More attributes and functions that take class names. |
| `experimental.classRegex` | Regular expressions that find class names in other places. |
| `experimental.configFile` | [Which stylesheet a file goes with](#which-stylesheet-a-file-goes-with). |
| `includeLanguages` | A language of your editor that is like another: `{ "mine": "html" }`. |
| `files.exclude` | Where not to look for stylesheets and configs: `["**/old/**"]`. |

The options `-ignore`, `-forbid`, `-strict`, `-css` and `-plugins` are the same as [for `go4wind check`](check.md): `go4wind lsp -ignore "js-*"`.

The actions `source.sortClasses.go4wind`, which sorts all lists of a file, and `source.fixAll.go4wind`, which makes the repairs that are safe, are for an editor that can run one at each save. With `go4wind lsp -wrap 100`, sorting also breaks [long lists into lines](sort.md#long-lists-on-several-lines).

## Tailwind's own language server

Tailwind's server has suggestions, colors and the CSS of a class too, and works for a project that `go4wind` builds. Use it in Visual Studio Code, or with a `go4wind` older than version 1.2. In other editors `go4wind lsp` goes further:

- **It finds class names that don't exist,** and the rest of what [`go4wind check`](check.md) finds. Of all that Tailwind's only reports two classes for the same thing, classes that have a shorter name, and mistakes in a stylesheet.
- **It knows the classes in your own stylesheets,** such as `.btn-main`. Tailwind's only has those in `@layer`, and with Tailwind 4 none.
- **It reads templ, Go templates and Go code without a setting,** also strings in Go code that are plainly lists of classes.
- **It has the [plugins that are part of `go4wind`](config.md#plugins),** and reads a `tailwind.config.json`.
- **It is light.** In a small project it answers after 0.01 seconds, has suggestions after 0.003, and takes 90 MB of memory. Tailwind's, version 0.16.0, answers after 3.5 seconds, has suggestions after 0.2, and takes 700 MB.

What both show of a class is the same. The tests compare it for 5,900 classes with what Tailwind's server answers.

### In Visual Studio Code

Its extension is [Tailwind CSS IntelliSense](https://marketplace.visualstudio.com/items?itemName=bradlc.vscode-tailwindcss). It needs no Node and no npm packages in your project, but these lines in `.vscode/settings.json`:

```json
{
	"tailwindCSS.includeLanguages": { "templ": "html", "gotmpl": "html", "go": "javascript" },
	"tailwindCSS.classFunctions": ["(\\w+\\.)?Class"],
	"files.associations": { "*.gohtml": "html" }
}
```

`templ` is for templ files, and `gotmpl` for templates whose names end in `.tmpl` or `.gotmpl`. `go` and `classFunctions` are for Go code with [gomponents](https://www.gomponents.com), such as `Class("px-4 flex")`.

With Tailwind 3 it also needs a `tailwind.config.js`, `.cjs`, `.mjs` or `.ts`. `go4wind` builds without one, and with a `tailwind.config.json`, but then the editor shows nothing.

For what it doesn't find, such as names that don't exist, [run `go4wind check` in the editor](check.md#in-an-editor).

### In other editors

There it needs Node: `npm install -g @tailwindcss/language-server`.

- **GoLand** comes with the server, and [wants](https://www.jetbrains.com/help/go/tailwind-css.html) Node and the npm package `tailwindcss` in the project, only for the editor. The settings are under Languages & Frameworks > Style Sheets > Tailwind CSS: add `"templ": "html"` to `includeLanguages`. For Go code with gomponents, its [starter kit](https://github.com/maragudk/gomponents-starter-kit#readme) has the lines.
- **Neovim:** `nvim-lspconfig` has the line for templ already. Its newest version starts the server only next to a `tailwind.config.js` or npm's `tailwindcss`, so a Go project with Tailwind 4 needs these lines:

  ```lua
  vim.lsp.config("tailwindcss", {
    root_dir = function(buffer, start)
      start(vim.fs.root(buffer, ".git"))
    end,
  })
  ```

  For Go code with gomponents, put these in too:

  ```lua
    filetypes = { "go", "templ", "html", "css" },
    settings = { tailwindCSS = { includeLanguages = { go = "javascript" }, classFunctions = { "(\\w+\\.)?Class" } } },
  ```

- **Zed:** its [page on Go](https://zed.dev/docs/languages/go) has the settings for templ.
- **Helix** starts only templ's own server for templ files. `tailwindcss-ls` and the line for templ have to be added in `languages.toml`.

### Its plugins

The server has Tailwind's own plugins, such as `@tailwindcss/typography`. Any other must be in your project for it, even if [`go4wind` has it in Go](config.md#plugins):

- **With Tailwind 4** the classes of a missing plugin are unknown in the editor. For daisyUI, put the file [`daisyui.mjs`](https://daisyui.com/docs/install/standalone/) next to the stylesheet and write `@plugin "./daisyui.mjs";` and `@source not "./daisyui.mjs";`. Then the editor and `go4wind` both know them, without Node. The second line keeps `go4wind` from taking every class name in the file for one that you use. The same goes for the stylesheets [`tw-animate-css`](https://github.com/Wombosvideo/tw-animate-css) and `shadcn/tailwind.css`: import a copy, such as `@import "./tw-animate.css";`.
- **With Tailwind 3** a missing plugin makes the server leave out your whole config, with your own colours, and it doesn't say so. Install the plugins that the config names, only for the editor.
