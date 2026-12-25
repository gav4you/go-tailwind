---
id: 27
question: Where do Go developers find a tool like this, and what do those places ask for?
status: closed
reach: 5
impact: 3
effort: 2
from: Q21: nobody outside uses go4wind yet
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: In the guides that they copy their setup from. templ's documentation tells everybody to install Tailwind with npm, and the component libraries' guides to download it by hand. One line of Go could stand there, and nothing but a release is missing for that. Asking them is up to the project's owner. Some places take only what a person has written, and most want to know what an AI did. Until then four packages should get an example on pkg.go.dev.
reopen: The release is out, or one of these places has said yes or no.
---

## Measured

[data/places-2026-12-24.md](../data/places-2026-12-24.md) (S168):

- 124 of 1,303 public projects can be traced to templUI or shadcn-templ (86), templ's documentation (31) or go-blueprint (10). 317 run Tailwind with `npx`.
- The tests of go4wind cover 90.7% of its code. awesome-go asks for 80%.
- Nearly every public name in its packages has a comment. `go4windhttp`, `go4winddev`, `go4windmerge` and `go4windjs` have no example.

## Reported

- templ's page about live reload uses npm for Tailwind, and `go run` with a version for air (S169). shadcn-templ has its own tools in `go.mod` and Tailwind not (S161).
- awesome-go asks for five months of history (S170), so not before 21 May 2027. Homebrew asks for 225 stars if the owner asks (S172). mise needs nothing (S174), and Nixpkgs a person who answers for the package (S173).
- awesome-tailwindcss closes everything that an AI has written or helped with (S171). Homebrew and Nixpkgs want to be told, and that a person answers.
- 26% of Go developers are frustrated by finding modules that they can trust (S175). Their news came from the Go blog, r/golang, Twitter and Hacker News, when a survey last asked (S176).

## Opinion

1. **First templ's documentation, then shadcn-templ and templ-components.** Whoever starts with templ and Tailwind reads these pages. The offer is small and easy to check: `go run github.com/gav4you/go4wind/cmd/go4wind@v1.0.0 -i input.css -o assets/styles.css -watch` in place of `npm install` and `npx`, in the same form as air on that page.
2. **The words have to be the owner's.** Several of these places say so, and it is the honest thing to do. This page can tell what is true about go4wind, and no more.
3. **Then the lists,** in the order of their rules: mise and Nixpkgs at once, awesome-go in May 2027, Homebrew when there are stars.
4. **Build now: an example for each of the four packages.** pkg.go.dev shows them next to the function, and that is where somebody decides whether to try it.
