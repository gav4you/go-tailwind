# Packages for npm

What is in here ends up in packages for npm, with which Node projects use go4wind. [docs/node.md](../docs/node.md) says how to use them, [NOTES.md](../NOTES.md#packages-for-npm) how they work and how they are checked, and [RELEASING.md](../RELEASING.md#the-packages-for-npm) how they are published.

| Folder | Package |
|---|---|
| `go4wind` | `go4wind`, together with the plugins from `../go4wind` |
| `tailwindcss-4`, `tailwindcss-3` | `@go4wind/tailwindcss`, in the versions of Tailwind that they stand in for |
| `node`, `oxide`, `cli` | `@go4wind/node`, `@go4wind/oxide`, `@go4wind/cli` |
| the files next to them | in both packages for `tailwindcss` |

`go run ./tools/npm -version 1.2.0 -systems host -o /tmp/npm`, in the folder above, makes the packages. The others, and many files, come from there: whatever Go knows already, such as Tailwind's colors, is written by Go.

No file in here may do a part of Tailwind's work. Each only hands over to Go.
