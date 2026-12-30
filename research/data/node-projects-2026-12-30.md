# Projects that are built with Node, with go4wind from npm

Measured on 29 and 30 December 2026 for Q133, with the branch `node-package`, Tailwind 4.3.5 and 3.4.19, Node 22 and 24, on Linux with 4 processors.

**22 of 22 small apps, one for each common tool, get the same CSS when only their `package.json` changes, and 21 of them build faster. So do 11 of 12 programs that people use next to Tailwind, 47 of 47 ways to call the command of version 3, and 5,735 recorded builds with their configs run in Node. 895 of 908 packages on npm find all that they load of Tailwind. No real Node project was built yet: their packages and their code weren't ours to run without asking.**

## What packages on npm take from Tailwind

[`reference/npm/survey.mjs`](../../reference/npm/survey.mjs) asked npm for packages that name Tailwind and read the newest version of each, without installing or running any: 1,678 besides Tailwind's own. 955 load a file of Tailwind. These are the most common ones:

| Loaded | Packages |
|---|---:|
| `tailwindcss/plugin` | 537 |
| `tailwindcss` | 309 |
| `tailwindcss/defaultTheme` | 53 |
| `@tailwindcss/vite` | 51 |
| `tailwindcss/colors` | 42 |
| `tailwindcss/resolveConfig` | 37 |
| `@tailwindcss/node` | 34 |
| `tailwindcss/lib/util/flattenColorPalette` | 33 |
| `@tailwindcss/postcss` | 25 |

47 look for files that the newest Tailwind of either version doesn't have. Of the other 908, 895 find all of theirs in go4wind's packages. The 13 others load more of the inside of version 3. The only one that many people use is `twin.macro`, with 87,000 downloads a week; the next has 3,700.

## Small apps

[`reference/npm/apps.mjs`](../../reference/npm/apps.mjs) builds each app with Tailwind's packages and with go4wind's, and compares all CSS that comes out, that in pages too. All are the same to the byte, with npm, and most were tried with pnpm, Yarn 1, Yarn 4 without `node_modules` and Bun too.

The times are the middle one of five whole builds, and the last columns are what is installed.

| App | Tailwind | go4wind | Packages | Size in MB |
|---|---:|---:|---:|---:|
| React in Vite 8.4 | 473 ms | 390 ms | 41, 23 | 63.7, 69.1 |
| Vue in Vite 8.4 | 527 ms | 438 ms | 56, 39 | 72.4, 77.9 |
| Vite 7.3 with PostCSS, Tailwind 3 | 679 ms | 496 ms | 88, 26 | 31.9, 39.9 |
| Astro 7.5 | 1,176 ms | 1,071 ms | 216, 200 | 180.4, 186.0 |
| SvelteKit 2.70 | 2,161 ms | 1,878 ms | 63, 50 | 61.9, 67.7 |
| Next.js 16.5 | 1,102 ms | 1,082 ms | 52, 30 | 375.6, 370.1 |
| Next.js 16.5, Tailwind 3 | 1,087 ms | 1,084 ms | 101, 38 | 363.0, 370.9 |
| Next.js 16.5 with React Email and `compile` on the server | 4,072 ms | 3,507 ms | 150, 132 | 429.7, 424.6 |
| Next.js 16.5 with `resolveConfig` on the server, Tailwind 3 | 3,297 ms | 3,323 ms | 102, 104 | 368.6, 381.8 |
| Nuxt 4.7 | 5,422 ms | 5,268 ms | 465, 455 | 194.5, 202.0 |
| Nuxt UI 4.13 | 9,734 ms | 9,699 ms | 616, 605 | 292.0, 299.4 |
| React Router 7.18 | 1,308 ms | 1,195 ms | 120, 107 | 115.4, 121.2 |
| VitePress 1.6 | 3,782 ms | 3,162 ms | 149, 132 | 115.7, 121.2 |
| webpack 5.114 | 914 ms | 868 ms | 107, 92 | 58.0, 54.0 |
| webpack 5.114 with PostCSS, Tailwind 3 | 1,165 ms | 979 ms | 169, 111 | 49.2, 57.3 |
| Rsbuild 2.3 | 407 ms | 298 ms | 33, 10 | 81.8, 76.4 |
| Parcel 2.16 | 1,070 ms | 939 ms | 144, 128 | 115.9, 121.3 |
| postcss-cli 12 | 339 ms | 225 ms | 59, 37 | 25.8, 20.5 |
| the command | 236 ms | 62 ms | 34, 4 | 25.6, 19.1 |
| the command, Tailwind 3 | 673 ms | 64 ms | 71, 7 | 11.4, 19.3 |
| the command with other plugins, Tailwind 3 | 559 ms | 535 ms | 86, 31 | 12.7, 21.0 |
| nested rules and plugins that are programs, Tailwind 3 | 905 ms | 876 ms | 98, 36 | 32.8, 40.6 |

- **It gains most where Tailwind is most of the work,** and next to nothing in Next.js and Nuxt, where it is a small part. Differences of 2% and less can be chance.
- **The one that is slower** calls `resolveConfig` in pages. In each process the first call takes 118 ms and not 32, because it starts the program. In a second round it was 4% slower, not 1%.
- **More on the disk in most of them:** the program has 18 MB, and Tailwind 3 and its packages have 11.

## Programs next to Tailwind

[`reference/npm/programs.mjs`](../../reference/npm/programs.mjs) runs them on the same files with both, and compares what they print or answer. All of these are the same: Tailwind's plugin for Prettier 0.8.1 and `eslint-plugin-better-tailwindcss` 4.12.0 with versions 3 and 4, `eslint-plugin-tailwindcss` 4.4.0, `eslint-plugin-tailwind-canonical-classes` 1.6.1, `oxlint-tailwindcss` 1.18.0, the server 0.16.0 behind Tailwind's extension for editors with versions 3 and 4 (2.2 million characters of answers), `react-email` 6.11.23, and NativeWind 4.2.7 for iOS, Android and the web. `twin.macro` doesn't work.

## The functions

[`reference/npm/calls.mjs`](../../reference/npm/calls.mjs) asks for every class, variant and value of the theme, and for much that is wrong. 118,772 of 118,778 answers are the same. In the other six go4wind has the better answer of [`go4wind canonicalize`](../../docs/canonicalize.md).

[`reference/npm/commands.mjs`](../../reference/npm/commands.mjs) calls the command of version 3 in 47 ways, 13 of them for `init`, and all files are the same. [`reference/npm/types.mjs`](../../reference/npm/types.mjs) checks a program that uses all types in six settings of TypeScript: there is no error that Tailwind's packages don't have, and four fewer in one.

How much these are used, by a search in all public code on GitHub on 30 December: about 52,000 `package.json` files have `tailwindcss -i` in them, 2,800 of these with `--postcss`, and about 30,000 files have `npx tailwindcss init`.

## Configs and plugins in Node

The builds that were recorded with Tailwind for the tests in Go ran again, with every config and plugin in Node, also those that go4wind reads by itself ([`reference/npm/link.mjs`](../../reference/npm/link.mjs)). 5,735 give the recorded CSS or the recorded error. 95 don't:

- **59 change the theme or the config while a plugin runs,** or ask whether two objects are the same one. All were made up to try exactly this. In Node a plugin has a copy.
- **17 import single colors by name,** which only works in go4wind.
- **19 are odd:** 16 have a preset that is a function with a theme as its property, two have files that import each other, and one exports a name twice.

## Not measured

- **Real projects,** and Tailwind's own tests of whole builds. Both need packages that their own files list, and run their code.
- **Windows and Macs.** The packages for them are built, and [a job on GitHub](../../.github/workflows/node-builds.yml) installs and tries them on Windows once the branch is there.
