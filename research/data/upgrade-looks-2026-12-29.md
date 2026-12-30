# How real projects look after the step from version 3 to 4

Measured on 2026-12-29 with [`upgrade.sh`](../bench/upgrade.sh), on copies of the 539 public Go projects with Tailwind 3 whose stylesheet builds without a change. `go4wind upgrade` moved each of them, and so did Tailwind's own tool, `@tailwindcss/upgrade` 4.3.5. Then every element in the templates was compared in both versions, in each state such as `hover:` and `md:`, and so were the project's own rules.

## How many go through

| | `go4wind upgrade` | Tailwind's own |
|---|---:|---:|
| Went through | 522 | 380 |
| Stopped | 17 | 159 |

The 17 configs load a plugin from npm that was not installed for this. What stops Tailwind's tool is in [the first measurement](upgrade-2026-12-24.md).

## How they look

330 projects went through both and have elements to compare:

| | `go4wind upgrade` | Tailwind's own |
|---|---:|---:|
| Everything looks as before | 295 | 24 |
| Only other shades, or `hover:` on touch screens | 15 | 177 |
| Something else | 20 | 129 |

- The 15 have `@tailwindcss/typography`. It takes its grays from `tailwindcss/colors`, where they are a little different in version 4, such as `#4a5565` in place of `#4b5563`.
- Of the 20, most have elements with two classes that contradict each other, such as `flex inline-block`. Version 4 has another order, so the other one wins.
- After Tailwind's own tool, 278 of 330 projects have other shades of the palette, and in 242 `hover:` does nothing on touch screens. Next come rings that are not blue any more, another font, and borders that are not gray.

All 453 that have something to compare after `go4wind upgrade`: 400, 18 and 35.

## What this can't see

It compares stylesheets, and no browser. Classes that a program puts together when it runs are not in it, nor what an element inherits.

**So the 295 are too many.** On 30 December the Go Tailwind Project reviewed the tool in Chromium, with pages made from the templates. Of 334 projects that both tools could upgrade, 172 looked exactly as before after `go4wind upgrade`, and 3 after Tailwind's own tool. In 68 more only places on the page changed. `go4wind upgrade` was nearer to the old look in 244, as near in the other 90, and never further away. The comparison of 29 December did not see spaces between elements, rules for elements by their names against classes, inherited line heights and the order of layers.

After the corrections it compares these too, but for what is inherited. On 31 December, 262 of the 330 look as before by this measure, 1 has other shades, and 67 have something else. 76 of all 539 have spaces between elements that change because one of them has a margin of its own or no place on the page. The command names each place.
