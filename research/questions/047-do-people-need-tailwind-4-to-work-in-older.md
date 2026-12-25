---
id: 47
question: Do people need Tailwind 4 to work in older browsers, and could go4wind build for them?
status: closed
reach: 4
impact: 4
effort: 2
from: Q43: the step to Tailwind 4 changes nothing in a new browser, but nobody looked at older ones
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Some do, and it hits them hard. Before Chrome 111 Tailwind 4 loses every color of its theme, and at least five Go projects mended that by hand. Our minifier can write the missing fallbacks already, and only an option to ask for them is missing. Before Chrome 99 nothing is left, and Tailwind 3 is the answer. Built in PR 114.
reopen: Tailwind writes these fallbacks itself, or Chrome 109 falls below 0.1% of page views.
---

## Measured

[data/older-browsers-2026-12-24.md](../data/older-browsers-2026-12-24.md) (S208), with 4,000 elements of real projects in five old versions of Chromium:

- In Chromium 109, 13.5% of the elements look wrong with Tailwind 4, nearly all because a color is missing. With Tailwind 3 it is 0.3%, which is as exact as the comparison gets.
- In Chromium 92 nothing is left, because it doesn't know cascade layers.
- With fallbacks for colors, 0.8% look different in Chromium 109, and nothing changes in a new browser.
- Lightning CSS writes these fallbacks when it is told to support older browsers. Our port does it too, the same as the original for 428 of 430 real stylesheets and 5,113 of 5,120 test inputs. They add 516 bytes to the zipped stylesheet in the median.
- 1.7% of page views come from browsers that lose the colors, and 0.5% from those that lose everything (S209).
- Of 405 Go projects with Tailwind 4, none has fallbacks for its theme, and three write down which browsers they need.

## Reported

- Tailwind's answer is to stay on version 3 (S210). In the largest discussion that advice has 8 votes for and 37 against it (S211). A request for fallbacks was closed on the same day (S212). Later work for Safari 15 left out the colors of the theme (S213).
- Go projects that ran into it: Pocket ID was black text on a dark background on LG televisions (S214). A page for signs had no styles on Samsung's players (S215). A sidebar never went away on phones (S216). Two more wrote fallbacks by hand, for Huawei's browser (S217) and for web views inside wallet apps (S218).
- Pulse looked for reports from users with older browsers and found none (S219).
- esbuild, which many Go projects have already, doesn't help. It leaves colors in variables alone (S220).

## Opinion

**Build**, small and only on request: an option that names the oldest browsers, for instance `chrome 99, safari 15.4`, and passes them to the minifier. Without it the output has to stay the same as Tailwind's. Tailwind's own command has no such option, and none of the other engines in Go that we tried has one. The port needs only one more thing for it, `-webkit-min-device-pixel-ratio` for Safari before 16.

**Drop** building without cascade layers. It changes which rule wins, for half a percent of page views that Tailwind 3 serves well. The README should say so in one sentence: which browsers Tailwind 4 needs, and that go4wind builds version 3 for older ones.
