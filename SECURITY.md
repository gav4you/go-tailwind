# Security

**Please don't describe a security problem in public.** Use the button "Report a vulnerability" [on this page](https://github.com/gav4you/go4wind/security/advisories), so that only the maintainer can read it. If there is no such button, open [an issue](https://github.com/gav4you/go4wind/issues/new) that only asks for a private way to send a report.

**What counts.** `go4wind` promises to build [projects that you don't trust](https://github.com/gav4you/go4wind/blob/main/docs/limits.md#projects-you-dont-trust) without harm. It is a security problem when a config, a plugin, a stylesheet or a page gets `go4wind` to

- run its code, or start another program than `go list`;
- write another file than the stylesheet and its source map;
- use the network, except for what `go list` downloads.

It is one too when a text gets [`go4wind.BuildText`](https://github.com/gav4you/go4wind/blob/main/docs/go.md#for-texts-of-people-you-dont-know) to end your app or to read a file that isn't in `FS`, when a config gets `go4windjs` to write a file, start a program or use the network, and when `go4windhttp` sends anything but the stylesheet.

**What doesn't count** is what `go4wind` [can't protect you from](https://github.com/gav4you/go4wind/blob/main/docs/limits.md#projects-you-dont-trust), such as a stylesheet that imports one of your files. For wrong CSS there is [a form](https://github.com/gav4you/go4wind/issues/new?template=wrong-stylesheet.yml).

Fixes come with a new release. Older ones don't get them.
