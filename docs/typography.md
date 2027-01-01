# Long texts

[All pages](../README.md#documentation)

An article, or what comes out of Markdown, has headings, lists and tables without classes. In Tailwind one class around the text gives them a look: `prose`, of the plugin [@tailwindcss/typography](https://github.com/tailwindlabs/tailwindcss-typography). `go4wind` has this plugin [built in](config.md#plugins), for Tailwind 3 and 4.

From version 1.2 on, there is also a stylesheet with the same look that is made for Tailwind 4:

```css
@import "tailwindcss";
@import "go4wind/typography.css";
```

```html
<article class="prose lg:prose-xl dark:prose-invert">
  <h1>Bread</h1>
  <p>Flour, water, salt and time.</p>
</article>
```

It has all [classes](#classes-and-variants) of the plugin, and is part of `go4wind`, so there is nothing to install. Without this line everything stays as it is.

## What is better than with the plugin

- **A class on an element in the text always counts.** With the plugin `<p class="my-3">` does nothing, because the margins of the text win, and next to `md:prose-lg` even `mt-3` does nothing. You need `my-3!` there.
- **Code in a line has a variant of its own.** `prose-code:bg-gray-100` is for all code. `prose-inline-code:bg-gray-100` leaves code blocks alone.
- **The text has the colors of your theme.** If you change `--color-gray-700` or `--color-blue-600`, the text and the links of `prose-blue` have the new ones. The plugin always takes Tailwind's own.
- **You can [change it](#change-the-look)** in CSS, a little or all of it.

## Classes and variants

`prose-{sm,lg}` stands for `prose-sm` and `prose-lg`.

| Class | What it is for |
|---|---|
| `prose` | A text. Its lines have room for some 65 letters, and `max-w-none` next to it takes that away |
| `prose-{sm,base,lg,xl,2xl}` | The size, next to `prose`, also as in `md:prose-lg` |
| `prose-{gray,slate,zinc,neutral,stone}` | Another gray |
| `prose-{red,orange,amber,yellow,lime,green,emerald,teal,cyan,sky,blue,indigo,violet,purple,fuchsia,pink,rose}` | Another color for the links |
| `prose-invert` | A light text on a dark background, mostly as `dark:prose-invert` |
| `lead` | On the first paragraph, to make it larger |
| `not-prose` | On an element that should have none of these styles, with all that is in it |

A variant on the text is for the elements in it, as in `<article class="prose prose-headings:font-serif prose-img:rounded-xl">`. A class on such an element wins against it.

| Variant | What it is for |
|---|---|
| `prose-headings` | All headings, and `<th>` in tables |
| `prose-{h1,h2,h3,h4,h5,h6,p,a,strong,em,kbd,blockquote,hr}` | One kind of element |
| `prose-{code,inline-code,pre}` | All code, code in a line, and code blocks |
| `prose-{ol,ul,li,dl,dt,dd}` | Lists |
| `prose-{table,thead,tr,th,td}` | Tables |
| `prose-{img,picture,video,figure,figcaption}` | Pictures |
| `prose-lead` | What has the class `lead` |

## Change the look

What you add in a `@utility prose` of your own comes after the styles that are there. It is for all texts, in every size:

```css
@utility prose {
  --tw-prose-links: var(--color-blue-600);
  --tw-prose-invert-links: var(--color-blue-400);
}
```

These are the colors of the links, and the second one is for `prose-invert`. Always write both, because one alone counts in the dark too. The others are `--tw-prose-{body,headings,lead,bold,counters,bullets,hr,quotes,quote-borders,captions,kbd,kbd-shadows,code,pre-code,pre-bg,th-borders,td-borders}`, and with `invert-` as above.

With `@variant` you change one kind of element. This gives code in a line a background in place of the backticks:

```css
@utility prose {
  @variant prose-inline-code {
    background-color: var(--color-gray-100);
    border-radius: 0.25rem;
    padding: 0.125rem 0.25rem;

    &::before, &::after {
      content: none;
    }
  }
}
```

- **For one size** write `@utility prose-lg { … }`.
- **For some of your texts** take another name, such as `@utility prose-brand { … }`, and write `class="prose prose-brand"`.
- **For more than a few things** put a copy of [the file](../tailwind4/css/go4wind/typography.css) next to your stylesheet, import it as `@import "./typography.css";`, and edit it. It has a line for each kind of element, in Tailwind's own CSS. What you don't need can go.

## If you have the plugin now

Write the import in place of `@plugin "@tailwindcss/typography";`. There is a warning if both are there.

- **Look at the texts that have classes in them.** A class that did nothing so far does something now. That is also so for a class on the text that is for what is in it, such as `space-y-4`.
- **Stay with the plugin** if you have Tailwind 3, if you use its options `className` or `target`, or if a config changes its styles in `theme.typography`. The stylesheet knows nothing of these.

## Good to know

- **Editors:** Tailwind's [extension for editors](editors.md#tailwinds-own-language-server) doesn't find the file, and offers Tailwind's own classes as before. With a copy, as above, it has these too. npm's Tailwind builds with a copy as well.
- **The plugin for PostCSS in Vite:** write `@reference` in place of this `@import`, because Vite looks for the file before the plugin does.
- **With a prefix** it is `tw:prose` and `tw:prose-a:underline`, but still `lead` and `not-prose`.
- **A `prose` in a `not-prose`** has no effect on the elements in it, as with the plugin.
- **Its size:** a stylesheet with only `prose` has 14.7 KB after `-minify`, and 16.8 with the plugin. Compressed, both have 3.
