---
id: 134
question: Which pages lack the tag viewport, so that a phone shows them small and as wide as a computer, and should go4wind say so?
status: closed
reach: 4
impact: 4
effort: 2
from: Q132: of 6,007 whole pages 394 in 110 of 796 projects are shown small on a phone, as wide as on a computer
opened: 2026-12-30
distinct: Q126 and Q132 are about pages that are too wide although they are meant for phones, this one about pages whose head doesn't have the tag for that
closed: 2026-12-30
because: answered
decision: build
outcome: Those of 45 of 948 public projects, in 71 places, if only pages count that are made for phones too. Their text has 40% of its size there. The check names them with the line to add, an editor can write it, and the page itself says so in the live preview (#287).
reopen: Somebody gets a report for a page that no phone should show in another way, or a page without the line gets none although it has classes for some screens.
---

## Measured

[Pages that a phone shows very small](../data/viewport-2026-12-30.md) (S427):

- **45 of 948 public projects have such a page,** in 71 places. I looked at all of them, and 70 are right. The other one is a page that is only made for a video.
- **The text has 40% of its size.** In a browser that acts as a phone, 148 pages of 42 projects are 980 pixels wide, with text of 6.4 pixels in the median. With the line it is 16, and 120 of the pages fit.
- **All pages without the line** would be about 160 places in 100 projects, and many of these need no message: pages that only send on, that are shown in a frame, or that are made into a PDF.

## Reported

- Tailwind's documentation begins its page about classes for screens with this line (S420). MDN says that phones lay a page out in a virtual window of 980 pixels without it, and that media queries for narrow screens are of no use then (S421).
- On the web 4.8% of the pages that a phone gets lack it (S422). Of the whole pages here it is 6.6%.
- webhint looks for it by default (S423). Lighthouse and Chrome's developer tools do so too, because of slow taps (S424). HTMLHint and html-eslint have a rule that one has to turn on (S425, S426). None of them reads templ.
- No issue about it turned up among those of Tailwind and templ.

## Opinion

**Build it,** which is done. Few projects have the mistake, but for them no class for phones works, and on a computer nothing shows it. The message has all that is needed, one line. It can hardly be wrong, because it asks for a class for some screens first: whoever wrote `md:flex` thought of phones.

Those who run Lighthouse on their pages know it already. Nobody seems to have asked for this in go4wind.
