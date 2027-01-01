# Shorten class names

[All pages](../README.md#documentation)

`go4wind canonicalize` writes class names in the shortest and most modern way that means the same. It is for Tailwind 4, and comes with version 1.2:

    $ go4wind canonicalize "mt-2 mb-2 flex-shrink-0 bg-gradient-to-r w-[11rem]"
    my-2 w-44 shrink-0 bg-linear-to-r

It does what `tailwindcss canonicalize` does, with the same options and the same output, and starts three times as fast. It can also [change the files of your project](#in-your-files).

- **Several classes become one:** `w-4 h-4` is `size-4`, and `px-2 py-2` is `p-2`.
- **Values from your theme:** `mt-[0.5rem]` is `mt-2`, and `text-[var(--color-brand)]` is `text-brand`, if your stylesheet has that color.
- **Old names:** `flex-grow` is `grow`, and `break-words` is `wrap-break-word`.
- **Variants:** `data-[disabled]:flex` is `data-disabled:flex`.
- **What is there twice goes,** as `border-1` next to `border`, and `mt-2` next to `m-2`.
- **What Tailwind has no name for:** `rounded-[inherit]` is `rounded-inherit`, if your stylesheet has [go4wind's own classes](extra-classes.md).

Each argument is a list of class names, or each line of standard input. The result has the order that Tailwind recommends, which is the one of the stylesheet. Names that are not Tailwind's stay, and come first.

| Option | Meaning |
|---|---|
| `-css`, `-i`, `-input` | The stylesheet that loads Tailwind, for your own theme, utilities and variants. Default: only Tailwind's own. With `-files` it is the one in the project that has `@import "tailwindcss"`. |
| `-format` | `text` (default), `json`, or `jsonl` for one line of JSON for each list. |
| `-stream` | Write the result of each line at once, for a program that asks again and again. |
| `-rem` | How many pixels a `rem` has on your pages, such as `16`. Then `mt-[16px]` is `mt-4`. It isn't on by itself, because people can set another size in their browser. |
| `-files` | Look at the class names in files, see [below](#in-your-files). |
| `-write` | With `-files`: change the files. |
| `-force` | With `-write`: change files too that git could not bring back. |
| `-cwd` | The folder to work in, if it is not the current one. |

## In your files

With `-files` the command looks at the class names in your templates and code, in the same files and places as [`go4wind check`](check.md). It prints what can be shorter:

    $ go4wind canonicalize -files
    views/home.templ:12:20: w-4 h-4 can be size-4
    views/home.templ:31:15: flex-shrink-0 can be shrink-0
    go4wind: 2 places in 14 files; -write changes them

You can also name the files. The command ends with status 1 if there is something to change, so it can be a step in a workflow. `-write` changes the files, and then `templ generate` has to run again if you use templ.

**Your pages look the same afterwards.** The command leaves a class as it is

- when a stylesheet of yours has a rule for it, or a script looks it up, as in `closest(".flex-grow")`,
- when a selector goes by a part of the name. With `[&_svg:not([class*='size-'])]:size-4` around an icon, `w-6 h-6` on it is not the same as `size-6`,
- when it could look different next to another class of the element, also next to one that is there only sometimes, as in `class={ "mt-[0.5rem]", templ.KV("mt-4", isOpen) }`,
- when the element has classes that are known only at run time, as in `class={ "px-4 py-4", class }`. Then each name can become a shorter one, but no two become one,
- when there is code in the list that the command can't read, as in `flex-grow @if($wide) px-8 @endif` from Laravel.

**No work gets lost.** `-write` changes nothing when git could not bring back each of the files as it is now, because it isn't in git or has changes that you didn't commit or add. Then it names these files. If a file changes while the command runs, or can't be written, all of them stay as they were. It doesn't run git, and doesn't need it to be installed.

## In Go

From version 1.2 on:

```go
z, err := go4wind.NewCanonicalizer(go4wind.Options{Input: "input.css"}, tailwind4.CanonicalizeOptions{Collapse: true, LogicalToPhysical: true})
if err != nil {
	return err
}
fmt.Println(z.List("mt-2 mb-2 flex-shrink-0")) // my-2 shrink-0
```

`go4wind.Canonicalize` is for files. In a test it can hold a team to one way of writing:

```go
func TestShortClasses(t *testing.T) {
	res, err := go4wind.Canonicalize(go4wind.Options{Dir: ".", Input: "input.css"}, go4wind.CanonicalizeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range res.Changes {
		t.Error(c)
	}
}
```

## Where it differs from Tailwind

For 145,554 lists of class names with 372 stylesheets of public Go projects, the result is the same as with Tailwind but for 32. They differ on purpose:

- **The result never depends on what came before.** This is what all 32 are about. With Tailwind `overflow-x-auto overflow-y-auto` stays as it is, but becomes `overflow-auto` after the command has seen `p-1`. And `gap-2 gap-x-[2px] gap-y-[2px]` gives another result in another order. go4wind always finds the shortest list.
- **Three variants that Tailwind turns into something else:** `[&_&]:flex` stays, where Tailwind writes `in-[&]:flex`. `[&:nth-last-of-type(2)]:flex` becomes `nth-last-of-type-2:flex`. And `[&[aria-foo~="true"]]:flex` becomes `aria-[foo~="true"]:flex`, where Tailwind writes `aria-[aria-foo~="true"]:flex`, which finds nothing.

It already has what Tailwind corrected in its command after 4.3.5.
