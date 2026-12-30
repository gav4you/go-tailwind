# From Tailwind 3 to Tailwind 4

[All pages](../README.md#documentation)

`go4wind upgrade` moves a project from Tailwind 3 to Tailwind 4, and keeps your pages as they look. It comes with version 1.2, and needs neither Node nor any package:

    $ go4wind upgrade
    --- a/input.css
    +++ b/input.css
    …
    go4wind: 14 files to change; -write changes them

It only shows what it would change. `-write` changes the files.

You don't have to upgrade: `go4wind` [builds both versions](config.md#tailwind-3-or-4), and will go on doing so. Tailwind 4 needs newer browsers: Safari 16.4, Chrome 111 and Firefox 128.

## What it changes

| | |
|---|---|
| **The config** | goes into the stylesheet: your theme, dark mode and screens as `@theme` and `@custom-variant`, `content` as `@source` where Tailwind 4 doesn't find the files by itself, `safelist` as `@source inline()`, and plugins as `@plugin`. Then `tailwind.config.js` is removed. A config that has to run code stays, and the stylesheet loads it with `@config`. |
| **The stylesheet** | `@tailwind` rules become `@import "tailwindcss"`, and your own classes in `@layer utilities` and `@layer components` become `@utility`, so that `hover:` and `@apply` work with them. Your other rules get a layer, because without one they would win against every class. |
| **Class names** | in templates, Go code and scripts: `shadow-sm` is `shadow-xs` now, `rounded` is `rounded-sm` if you have a `--radius` of your own, and `!flex` stays as it is, because it still works. |
| **Classes that are gone** | `bg-black bg-opacity-50` becomes `bg-black/50`, also when only one of the two has a variant such as `hover:`. |
| **Gradients of your own** | with the colors of `from-red-500` and `to-blue-500`, such as `radial-gradient(var(--tw-gradient-stops))` in the config, a class or a rule. In Tailwind 4 they need their place in a variable, or they draw nothing. |
| **Styles in other files** | `<style>` in Vue, Svelte and Astro files with `@apply` gets an `@reference` to your stylesheet, which Tailwind 4 needs there. |
| **daisyUI 4** | becomes daisyUI 5, which is the only one for Tailwind 4: your themes, the options of the plugin, and class names such as `btm-nav`, which is `dock` now. Its components have a new design there, so look at your pages. |
| **Plugins** | that Tailwind 4 can't run, or only in part: what your pages use of them goes into the stylesheet. |
| **Everything around it** | the PostCSS config, the versions in `package.json`, and the commands in a `Makefile`, `Dockerfile`, `Taskfile.yml`, `.air.toml`, scripts and `package.json`. |

Tailwind's own tool also gives new names to classes that work as they are, such as `flex-shrink-0`, `bg-gradient-to-r` and `h-[18rem]`. That is most of what it changes. If you want this too, add `-respell`, or do it later [with a command of its own](canonicalize.md).

## Your pages look as before

Tailwind 4 draws some things in another way. The upgrade keeps what you had, in a few lines of the stylesheet with a comment that says what they are for. You can delete them whenever you like the new way better:

- the shades of the palette, such as `gray-400`, of those that you use, and other values of the theme that changed,
- the gray of a border without a color, and the blue of a ring,
- the gray of the text in an empty field, and the pointer on buttons,
- what browsers draw by themselves: the background of fields, the button of a field for files, and the padding in the cells of a table,
- `hover:` on touch screens,
- the color of checked boxes and of fields with the focus from `@tailwindcss/forms`, which classes would win against,
- the height of lines, where a text has a size of its own and takes over the height from the text around it.

With `-new-look` it leaves these lines out, and you get what Tailwind 4 has.

**It checks itself.** For each element in your templates, the command works out how its classes look in both versions, in each state such as `hover:` and `md:`. What is different, it lists with the place:

    What looks different (2):
      views/home.templ:12:20: display was none from hidden and is flex from flex now
      views/home.templ:40:9: z-60 did nothing in Tailwind 3, and sets z-index: 60 now

    Compared 214 lists of classes in both versions: the others do the same as before.

The first kind is about two classes of an element that contradict each other. Tailwind 4 sorts its rules in another way, so the other one can win: take out the one that you don't want. The second is a class that did nothing until now, often by mistake.

This compares stylesheets, and no browser, so look at your pages before you commit. It doesn't see

- classes that your scripts put together, or that are known only at run time,
- rules such as `.card p { color: green }` in `@layer base`, which could win against a class in Tailwind 3 and never do in Tailwind 4,
- what an element takes over from those around it, and how wide or high it gets on the page.

If the new stylesheet doesn't build, `-write` changes nothing and says why.

## When it is done

1. Read what it says under "To look at". This is what it could not do by itself.
2. Build the stylesheet as before. If Node builds it, run `npm install` first. If you use templ, run `templ generate`.
3. Look at your pages, and at `git diff`.

**No work gets lost.** `-write` changes nothing when git could not bring back each of the files as it is now. Then it names these files. If a file can't be written, all of them stay as they were. So `git checkout .` takes you back.

| Option | Meaning |
|---|---|
| `-write` | Change the files. |
| `-force` | With `-write`: change files too that git could not bring back, and also when the new stylesheet does not build. |
| `-css`, `-i`, `-input` | The stylesheet that loads Tailwind. Default: all in the project that do. |
| `-c`, `-config` | The config. Default: the one that the stylesheet or a command names, or the nearest one above the stylesheet. |
| `-content` | The files with class names, in place of the config's `content`. |
| `-new-look` | Take what Tailwind 4 draws in another way on purpose. |
| `-respell` | Also change class names that work as they are, as Tailwind's own tool does. |
| `-format` | `diff` (default), `list` for only the names of the files, or `json`. |
| `-cwd` | The folder to work in, if it is not the current one. |

The command ends with status 0 when there is nothing to change or the files were written, 1 when it shows changes, and 2 for an error.

If your config runs code that `go4wind` [can't read](config.md#configs-that-run-code), `go4windjs upgrade` does the same with an engine for JavaScript:

    go run github.com/gav4you/go4wind/go4windjs/cmd/go4windjs@latest upgrade

## In Go

From version 1.2 on:

```go
res, err := go4wind.Upgrade(go4wind.Options{Dir: "."}, go4wind.UpgradeOptions{})
if err != nil {
	return err
}
for _, look := range res.Looks {
	fmt.Println(look) // what looks different, and where
}
err = res.Write(false) // false: only if git can bring the files back
```

## Compared with Tailwind's own tool

Both were tried on copies of 539 public Go projects with Tailwind 3, and then a browser compared pages made from their templates before and after:

| | `go4wind upgrade` | `@tailwindcss/upgrade` 4.3.5 |
|---|---:|---:|
| Went through | 522 | 380 |
| **Of 334 that both could upgrade, without daisyUI:** | | |
| Looks exactly as before | 172 | 3 |
| Nearer to the old look than after the other tool | 244 | 0 |

In 68 more only places on the page changed after `go4wind upgrade`, mostly by the spaces between elements. This was measured on 30 December 2026, and what it found is corrected since then: dark pages that turned light, white fields and checked boxes, and small corners. `go4wind` stopped at 17 configs that load a plugin from npm, which was not installed for this test.

What only `go4wind upgrade` does:

- It gets along with daisyUI 4 in the config, which is what stops Tailwind's tool most often.
- It changes `bg-opacity-50`, `text-opacity-75` and the like. Tailwind's tool leaves them, and a backdrop that you could see through is black then.
- It keeps the gray borders in projects that have a prefix, or colors from a plugin, and your own variables such as `--color-accent`, which Tailwind's tool can overwrite with themselves.
- It keeps your own gradients, the background of fields and the width of `columns-3xl`.
- It changes your Makefile, Dockerfile and scripts too, and PostCSS configs with code in them.
- It keeps dark pages dark when `class="dark"` is on `<body>` or on a part of the page.
- It says what looks different afterwards.
- It needs neither Node nor a clean git tree, only files that git could bring back.

What it does not do: change class names that work as they are, unless you add `-respell`, and install packages. If your project has some from npm, it says so. For a project that has Tailwind 4 already there is nothing to upgrade, and [another command](canonicalize.md) writes its class names in the newest form.
