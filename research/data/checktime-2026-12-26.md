# How long go4wind check takes, and where the time goes

Measured on 26 December 2026 on a machine with four cores, on 1,020 stylesheets of 949 public Go projects (Q118). "Main" is the commit of pull request 226, and "now" is pull request 229.

## It is short for most, and long for a few

| Time of a processor, main | Tailwind 3 | Tailwind 4 |
| --- | --- | --- |
| Stylesheets | 558 | 462 |
| The middle one | 0.10 s | 0.33 s |
| Over one second | 17 | 65 |

The longest check waits 10 seconds, for a project of 82 MB with 4,100 Go files. A build of its stylesheet takes 2.

## My own rules made it slower

Since version 1.1.0 the check looks for more. On a sample of the stylesheets, each three times and in turns:

| Against 1.1.0 | main | now |
| --- | --- | --- |
| Tailwind 3, the middle one of 24 | 83% | 79% |
| Tailwind 4, the middle one of 19 | 124% | 99% |
| The seven slowest, time to wait in all | 47 s in place of 30 | 36 s |

I had not measured that when I added the rules one by one, because each of them only took a few percent.

## Where the time went

I put 51 stylesheets that take longest through one profile. A third of the time was spent in regular expressions, and a third of that in a single one, which finds names such as `class`, `className` and `btnClasses` with their values. Go's package `regexp` is safe with any input, but it needs a while for each byte, and this expression can start almost anywhere.

- **A filter in front of all expressions didn't help.** Every match of `<html\s[^>]*data-theme\s*=` has the text `data-theme`, so a file without it needs no expression. I wrote that for all 384 expressions of the module, and it saved 3% in the 16 slowest projects. The time goes into files that do have the text. I threw it away.
- **Loops did.** The one for names looks for `lass` and `cls` and gives the expression only the few characters around it. It takes a 50th of the time. Those for strings, comments, selectors and tags have no expression any more, and the one for tags takes a 25th.
- **They find the same.** The loops and the expressions agree on 27,000 to 34,000 files of these projects and on 2.8 million random texts, and a smaller random test is in the repository. The check reports exactly the same for all 1,020 stylesheets.

## What is left

- **A second build.** Three rules have to know the CSS for all pages, and so does the one for names that are put together at run time. 39 of 255 stylesheets need that, and for them it is a fifth to two fifths of the time. To start it early, beside the rest, would help these and waste the time of the others: of the checks over half a second, 24 of 44 need it.
- **The files of the project are read several times,** once for each thing that the check wants to know about them. No single one of these takes more than a few percent.
