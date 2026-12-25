# Real front ends, built with Tailwind's plugin and with go4wind's

Measured on 24 and 25 December 2026, for Q85. Four of five new Go projects with Tailwind have a front end in JavaScript ([Q80](growth-2026-12-24.md)), and there a bundler such as Vite makes the stylesheet. `go4wind -vite-plugin`, `-postcss-plugin` and `-webpack-loader` write a file that takes the place of Tailwind's package in such a build. Does the build give the same CSS then?

**Yes. 319 of 321 front ends write the same CSS files to the byte,** 1,181 files with 39.6 MB. One of the other two showed a mistake in `go4wind`, which is corrected. The other is different on purpose.

## How

- All front ends of public Go projects that this research has found so far, if `package.json` has Tailwind and a config names it for Vite or PostCSS: 398 in 365 projects.
- Each was installed with pnpm or Bun, with the versions of its lock file if it has one. Only Tailwind itself was set to 3.4.19 or 4.3.5, the versions that `go4wind` has. No package ran a script of its own, and the builds had no network.
- Then each was built twice from the same files: with Tailwind's own plugin, and with the file that `go4wind` writes in the place of that package. In 146 the build with `go4wind` came first. All CSS files that a build writes were compared.
- After that each was built once more in the way that `go4wind init` says: the line of its config changed, and Tailwind's packages taken away.

## Results

| | Front ends |
| --- | ---: |
| Tried | 398 |
| Build with Tailwind's own plugin | 321 |
| Build with `go4wind`'s | 321 |
| All CSS files are the same | 319 |

| Built with | Front ends | Whole builds with npm's plugin | with `go4wind`'s | Median of the two |
| --- | ---: | ---: | ---: | ---: |
| Vite | 222 | 1,751 s | 1,650 s | 0.90 |
| Next.js | 41 | 1,468 s | 1,439 s | 0.99 |
| SvelteKit | 16 | 241 s | 218 s | 0.97 |
| Astro | 8 | 92 s | 79 s | 0.84 |
| webpack | 7 | 261 s | 252 s | 0.97 |
| Parcel | 7 | 16 s | 14 s | 0.77 |
| PostCSS's own command | 5 | 5 s | 3 s | 0.79 |
| Others | 15 | | | |

- **Tailwind 4 and 3:** 148 use `@tailwindcss/vite`, 41 `@tailwindcss/postcss`, 4 both, and 128 `tailwindcss` 3 with PostCSS.
- **307 need only `go4wind`.** 14 need the add-on `go4windjs` for a plugin or a config.
- **Whole builds take 4.6% less time,** 4,014 s and not 4,206 s, and 250 of 321 are faster. The median saves 0.23 s. That is little, because Tailwind is only a small part of most builds. One build of each kind says little about a single front end.

**The two others:**

- In one, the comment with Tailwind's licence had other spaces when the first comment of the stylesheet has no text. That was a mistake in `go4wind`, and it is corrected ([pull request 167](https://github.com/gav4you/go-tailwind/pull/167)).
- In the other, a compiled program lies in the folder. Tailwind's package takes the words in it for class names. `go4wind` leaves programs out on purpose, so its stylesheet is smaller.

**In the way that `go4wind init` says:** for 307 of the 319 it names the file to write and the lines to change, and 301 of these write the same CSS files. In five, something else in the project loads Tailwind's package too, so the build stops without it or writes other files. The sixth is the one with the compiled program. The other 12 of 319 run Tailwind's command, `react-scripts` or Nuxt's module, or load the plugin in a file that `init` doesn't know.

## The 77 that don't build

They don't build with Tailwind's own plugin either, in a copy of the repository and without a network:

| Why | Front ends |
| --- | ---: |
| A file or package that they import is missing | 13 |
| `package.json` lacks a package or program | 10 |
| No command builds Tailwind with a bundler | 8 |
| The build writes no CSS | 8 |
| The packages can't be installed | 6 |
| They need the network | 6 |
| Lint errors | 6 |
| Files that a generator makes are missing | 5 |
| Type errors | 5 |
| Files that Wails makes are missing | 3 |
| Others | 7 |

## What this doesn't show

- The development server: only builds were compared. What a page gets while its files are edited is tested with a few projects of our own.
- Front ends with an older version of Tailwind get a newer one here. A project that stays on 4.0 or 3.3 gets some CSS from `go4wind` that is as in the newest version, as it does when it updates Tailwind.
- The list of projects isn't here, because it would only point at projects whose builds don't work.
