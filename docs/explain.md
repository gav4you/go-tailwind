# Look up class names

[All pages](../README.md#documentation)

From version 1.2 on, three commands answer questions about the class names in a project, with Tailwind 3 or 4:

    go4wind explain px-4 md:hover:bg-brand   # what do these classes do here?
    go4wind find "padding: 18px"             # which class does this?
    go4wind theme                            # what does the theme have?

They go by the project's own theme, plugins and stylesheets. They only read, and need neither Node nor a build before. If `go4wind` is [in your `go.mod`](../README.md#install), write `go tool go4wind`.

The examples are from a project with this stylesheet:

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

## What a class does

    $ go4wind explain btn md:p-gutter text-primary px-4 px-6
    btn { border-radius: 0.5rem /* 8px */; background-color: #3f3cbb; padding-block: 0.5rem /* 8px */; color: #fff; }
      It is a class of the project, with rules in input.css
    md:p-gutter { @media (width >= 48rem /* 768px */) { padding: 18px; } }
    text-primary: there is no such class: the theme has no color "primary"
    px-4 { padding-inline: 1rem /* 16px */; }
    px-6 { padding-inline: 1.5rem /* 24px */; }

    On the same element:
    - "px-4" has no effect next to "px-6", which comes later in Tailwind's CSS

You see the values of your theme, and next to them what they are in pixels. If a class doesn't exist, it says which one could be meant. A long rule gets a line for each declaration.

With Tailwind 4 it also says when there is a shorter name for the same:

    $ go4wind explain "p-[16px]"
    p-[16px] { padding: 16px; }
      "p-[16px]" can be written as "p-4"

With `-` it reads from standard input. That can be class names, a page, or a part of one such as `<a class="btn px-4">`. Then it takes each element by itself to see which classes don't go together:

    go4wind explain - < page.html

If you only want to know what is wrong in a file, and in which line, use [`go4wind check page.html`](check.md).

**Without a project:** `-tailwind 3` and `-tailwind 4` show what a class does in Tailwind as it is. So you can compare the two, before you move a project from one to the other:

    $ go4wind explain -tailwind 3 shadow-sm
    shadow-sm { --tw-shadow: 0 1px 2px 0 rgb(0 0 0 / 0.05); }
    $ go4wind explain -tailwind 4 shadow-sm
    shadow-sm { --tw-shadow: 0 1px 3px 0 rgb(0 0 0 / 0.1), 0 1px 2px -1px rgb(0 0 0 / 0.1); }

## Which class does something

`go4wind find` turns CSS into the names that your project has for it, such as the CSS that a design program shows:

    $ go4wind find "padding: 18px; border-radius: 12px; color: #3f3cbb"
    rounded-xl p-gutter text-brand

    p-gutter { padding: 18px; }
    rounded-xl { border-radius: 0.75rem /* 12px */; }
    text-brand { color: #3f3cbb; }

If no class does the same, it says which ones are nearest to it. With `-` it reads the CSS from standard input. That can be whole rules, with selectors and `@media`:

    go4wind find - < card.css

It also looks for words, in the names of classes and variants and in their CSS. If there are many, `-limit` says how many to show with their CSS, and the others follow by name. That is 20 without it.

    $ go4wind find scroll snap type
    snap-both { scroll-snap-type: both var(--tw-scroll-snap-strictness); }
    snap-none { scroll-snap-type: none; }
    snap-x { scroll-snap-type: x var(--tw-scroll-snap-strictness); }
    snap-y { scroll-snap-type: y var(--tw-scroll-snap-strictness); }

A variable of the theme, such as `--color-brand`, finds the classes that use it.

## What the theme has

    $ go4wind theme
    The project has Tailwind CSS 4.3.5 with input.css.

    colors, as in bg-brand, text-brand and border-brand:
      brand: #3f3cbb
      card: #ffffff

    spacing, as in p-gutter, gap-gutter and w-gutter:
      gutter: 18px

    classes that Tailwind knows nothing of, for which there are no variants:
      btn

This is what the project has besides Tailwind's own, and it says what of that is missing. With a part, you get all of it, also Tailwind's own:

    $ go4wind theme breakpoints
    The project has Tailwind CSS 4.3.5 with input.css.

    Tailwind's own breakpoints, as in sm:flex and max-sm:flex:
      sm: 40rem /* 640px */
      md: 48rem /* 768px */
      lg: 64rem /* 1024px */
      xl: 80rem /* 1280px */
      2xl: 96rem /* 1536px */

The parts are `colors`, `fonts`, `text`, `spacing`, `breakpoints`, `containers`, `radius`, `shadows`, `animations`, `variants`, `classes` and `other`.

With `-o theme.go` or `-o theme.json` it writes the values into a file, [for mails, images and charts](themes.md#the-theme-in-a-program). With `-tokens tokens.json` it makes a theme of [what a design program has saved](themes.md#colors-from-a-design-program), and with `-shades brand=#3f3cbb` [the shades of a color](themes.md#shades-of-a-color). With `-switch` it writes the script for [a button for light and dark](themes.md#a-switch-for-the-theme).

## Which project it is about

The commands look for the stylesheet that loads Tailwind, or for the config of Tailwind 3, in the current folder. If there is none, they look in the project that the folder is a part of. If there are several, the answer says which one it is for, and names the others.

| Option | Meaning |
|---|---|
| `-file` | A page. The answer is then about the project that it belongs to. |
| `-i`, `-input` | The stylesheet, if the command should not look for it itself. |
| `-c`, `-config` | The config for Tailwind 3. |
| `-tailwind` | `3` or `4`: ask about Tailwind as it is, without a project. |
| `-limit` | For `find` with words: how many classes to show with their CSS. |
| `-o`, `-output` | For `theme`: a file for the values, [`theme.go` or `theme.json`](themes.md#the-theme-in-a-program). |
| `-json` | For `theme`: print the values as they are in `theme.json`. |
| `-tokens` | For `theme`: print a theme of [what a design program has saved](themes.md#colors-from-a-design-program), such as `Light.tokens.json` and `Dark.tokens.json`, or write it into the file of `-o`, `tokens.css` for Tailwind 4 and `tokens.json` for Tailwind 3. |
| `-shades` | For `theme`: print [the shades of a color](themes.md#shades-of-a-color), or write them into the file of `-o`, `brand.css` for Tailwind 4 and `brand.json` for Tailwind 3. |
| `-switch` | For `theme`: print the script for [a button for light and dark](themes.md#a-switch-for-the-theme), or write it into the file of `-o`. |
| `-css`, `-plugins` | As [for `go4wind check`](check.md). |
| `-cwd` | The folder to work in, if it is not the current one. The paths in the other options start there. |

If a config needs [`go4windjs`](config.md#configs-that-run-code), run `go4windjs explain`.

The commands end with status 0 when there is an answer, also if it is that a class doesn't exist. For a step in a workflow, take [`go4wind check`](check.md). The text is for people, and can change with each version.

## For AI assistants

From version 1.2 on, [`go4wind mcp`](assistants.md#a-server-that-it-can-ask) gives the same answers to an assistant. One that can run commands gets them without that server, so there is nothing to set up.
