# Sort class names

[All pages](../README.md#documentation)

`go4wind sort` puts class names in the order that Tailwind recommends, as Tailwind's plugin for Prettier does it. It needs no Node, reads templ and Go code too, and works for Tailwind 3 and 4. It comes with version 1.2:

    $ go4wind sort
    views/home.templ:12:20: my-card flex p-4 hover:bg-gray-100
    views/home.templ:31:15: text-sm text-gray-500 sm:text-base
    go4wind: 2 lists of class names in 14 files to sort; -write does it

`go4wind sort -write` changes the files. If you use templ, `templ generate` has to run again then.

- **Names that are not Tailwind's come first,** in the order that they had.
- **The others have the order of the stylesheet.** So a class comes after those that it overrides, as in `p-4 px-2 hover:p-8`.
- **A name that is there twice goes,** and so do spaces that nobody needs. A list that is written on several lines stays on them, unless you want [other lines](#long-lists-on-several-lines).

It goes by your own stylesheet or config, so your colors, utilities and plugins have their place too.

## Where it looks

It looks at class names in the same files and places as [`go4wind check`](check.md), and at each `@apply` in your stylesheets. You don't have to name the functions that get classes. A text in code counts as a list if it has a name that can only be Tailwind's, such as `px-4`, and doesn't read like a sentence.

An expression in a list stays where it is, and what is before and after it is sorted by itself: `"p-4 flex " + more` becomes `"flex p-4 " + more`, and `p-4 flex {{if .Wide}}w-full px-8{{end}}` becomes `flex p-4 {{if .Wide}}w-full px-8{{end}}`.

To look at other files, name them after the options. That can be a test which compares the HTML of a page: tests are left out otherwise.

## Your pages look the same afterwards

For a browser it doesn't matter in which order the names in `class` are. Where it does matter to somebody else, the list stays as it is, and the command says why:

    views/button.templ:9:29: px-2 p-4 stays as it is, because "px-2" and "p-4" are for the same, and the last one can win here

- **A component, or a function that merges classes,** such as `twmerge.Merge`, gets two names for the same. It can go by the last one.
- **A selector goes by the start or the end of the list,** as `[class^="icon-"]` does.
- **An `@apply` with Tailwind 3** has two classes for the same, such as `px-4 px-2`. There the last one wins. With Tailwind 4 the order makes no difference.
- **The list has something else in it than class names,** such as `[[if .Wide]]` when your Go templates have these delimiters, or `@if($wide)` from Laravel. A class could come under another condition there. The same goes for a value with a space in it, as in `w-[calc(1rem + 2px)]`, which `go4wind check` reports as a mistake.

That is rare: of 96,000 lists in public Go projects which were in another order, 41 have to stay.

If a file changes while the command runs, or can't be written, all of them stay as they were.

## Long lists on several lines

With `-wrap 100`, from version 1.2 on, a list also goes over several lines if its line has more than 100 characters. Names with the same variants are together:

```html
<button class="
  flex items-center gap-2 rounded-md px-4 py-2 text-sm font-medium
  hover:bg-gray-100
  dark:text-white
  dark:hover:bg-gray-800
">
```

- **You never break a line yourself.** Write a new name anywhere, and `go4wind sort -write -wrap 100` puts it in its place. A list that fits on one line again gets there.
- **It is for `class="…"`, `className="…"` and `@apply`,** in HTML, templ, Go templates, JSX, Vue, Svelte and Astro. In other places, such as `class={ "flex p-4", more }` in templ, a list is a text in code. That can't go over lines, so it is only sorted.
- **In templ the attribute gets a line of its own,** as `templ fmt` has it.
- **A tab counts as 4 characters.**
- **Your pages have the lines too.** A browser takes them for spaces. A test that compares the HTML of a page sees them.

Prettier has other lines for HTML, Vue and stylesheets, so let only one of the two have a file. It leaves the lines in JSX, unless it has Tailwind's plugin. The newest `templ fmt` gives such a list to Prettier if there is one on your computer, so run `go4wind sort` after it.

For the files of a front end, [ESLint can do the same](https://github.com/schoero/eslint-plugin-better-tailwindcss/blob/main/docs/rules/enforce-consistent-line-wrapping.md) with the plugin `better-tailwindcss` and the options `{ "printWidth": 100, "tabWidth": 4, "preferSingleLine": true }` for its rule `enforce-consistent-line-wrapping`.

## Options

| Option | Meaning |
|---|---|
| `-w`, `-write` | Change the files. |
| `-wrap` | How many characters a line can have before [a list goes over several lines](#long-lists-on-several-lines). |
| `-stdin-filepath` | Read a file with this name from standard input, and print it with its class names in order, see [In an editor](#in-an-editor). |
| `-names` | Sort class names in place of files. Each argument is a list, or each line of standard input. |
| `-stream` | With `-names`: write the result of each line at once, for a program that asks again and again. |
| `-format` | `text` (default), `json`, or `jsonl` for one line of JSON for each list. |
| `-i`, `-input`, `-css` | The stylesheet that loads Tailwind 4. Default: the one in the project that has `@import "tailwindcss"`. |
| `-c`, `-content`, `-cwd`, `-frontend`, `-plugins`, `-tailwind` | The same [as for a build](command.md). |

This is `-names`:

    $ go4wind sort -names "hover:p-4 my-card p-2"
    my-card p-2 hover:p-4

The command ends with status 1 if there is something to sort and `-write` isn't there. So it can be a step in a workflow, or a hook of git.

## In an editor

[`go4wind lsp`](editors.md), from version 1.2 on, has actions that sort the list at the cursor and all lists of the file.

An editor that can run a program over a file at each save can sort its class names then. For Neovim with [conform.nvim](https://github.com/stevearc/conform.nvim):

```lua
require("conform").setup({
  formatters = {
    go4wind = {
      command = "go4wind",
      args = { "sort", "-stdin-filepath", "$FILENAME" },
      cwd = require("conform.util").root_file({ "go.mod" }),
    },
  },
  formatters_by_ft = { templ = { "templ", "go4wind" }, html = { "go4wind" } },
  format_on_save = {},
})
```

For Visual Studio Code with the extension [Run on Save](https://marketplace.visualstudio.com/items?itemName=emeraldwalk.RunOnSave), in `.vscode/settings.json`:

```json
{
	"emeraldwalk.runonsave": {
		"commands": [{ "match": "\\.(templ|html)$", "cmd": "go4wind sort -cwd ${workspaceFolder} -write ${file}" }]
	}
}
```

## In Go

From version 1.2 on:

```go
s, err := go4wind.NewSorter(go4wind.Options{Input: "input.css"})
if err != nil {
	return err
}
fmt.Println(s.List("hover:p-4 my-card p-2")) // my-card p-2 hover:p-4
```

`go4wind.Sort` is for files. With `go4wind.SortOptions{Wrap: 100}` it breaks [long lists](#long-lists-on-several-lines) into lines too. In a test it keeps the class names of a project in order:

```go
func TestSortedClasses(t *testing.T) {
	res, err := go4wind.Sort(go4wind.Options{Dir: ".", Input: "input.css"}, go4wind.SortOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range res.Changes {
		t.Error(c)
	}
}
```

## Next to Prettier

A project can have both: Prettier with Tailwind's plugin for a front end, and `go4wind sort` for the templates and Go code that Prettier can't read. The order is the same. Of 3,240 random files of HTML, Vue, Angular, Handlebars, JSX, TSX, CSS, SCSS and Less, 3,235 are the same after both. The other five have a text in code that `go4wind` leaves alone because it could be a sentence, such as `"foo transition"`.

It differs from the plugin on purpose in these points:

- **Lines stay,** or become [those that you want](#long-lists-on-several-lines). The plugin puts all class names of a list on one line.
- **A list with `{{…}}` is sorted** around it. The plugin leaves it alone.
- **Functions and attributes need no setting.** The plugin wants their names in `tailwindFunctions` and `tailwindAttributes`.
- **Lists whose order matters stay,** [as above](#your-pages-look-the-same-afterwards).
- **A list without a name of Tailwind's stays as it is,** with its spaces.
