# Releasing v0.1.0

Nothing is tagged or published yet. The release notes are in [CHANGELOG.md](CHANGELOG.md).

## Why v0.1.0

It is the first release, and in Go a v0 version makes no promise that the API stays the same. That fits while the [known limits](README.md#known-limits) are being closed. The Tailwind version (3.4.17) is in the release notes, not in the version number.

## Settle first

A Go release can't be taken back. Once someone has fetched a version, the [Go module proxy](https://proxy.golang.org) can keep serving it after the tag, or the whole repository, is deleted. A release also contains the test data. So settle these before tagging:

1. **Choose a licence for the project's own code.** There is no top-level `LICENSE`, so nobody else has permission to use, copy or change the code, and pkg.go.dev hides the documentation of packages without a licence it recognises. MIT would fit: the code outside `lightningcss/` is ported from MIT projects, with browser data under CC BY 4.0. `lightningcss/` has to stay under MPL-2.0.

2. **Delete five stylesheets in `testdata/ref/shipped/` that no test reads.** One of them, `00zrv3_3v4l6f.css`, is the minified `blueprint.polotno.css` from npm `polotno` 3.0.0-beta.25, byte for byte. That package's licence allows only non-commercial use and local development without a paid licence. The other four are listed in [THIRD-PARTY.md](THIRD-PARTY.md).

3. **Decide what happens to the other files made from Postiz (AGPL-3.0).** THIRD-PARTY.md lists them. The AGPL allows sharing them, but the licence texts they need are missing. Either:
   - keep them: add the texts of AGPL-3.0 (Postiz), Apache-2.0 (Blueprint) and MIT (Uppy) to `licenses/`, and add a `go.mod` file to `testdata/`. That keeps all test data out of the released module, which shrinks from 4.6 MB to 0.5 MB; or
   - remove them, with the tests that read them. The remaining tests cover 85.8% of the code instead of 87.0%, but nothing checks Postiz's own stylesheet any more.

   Deleted files stay in the repository's history either way.

4. **Decide on the name.** Tailwind Labs' [brand page](https://tailwindcss.com/brand) asks other products not to lead with the Tailwind name, and suggests "X for Tailwind CSS" instead. The name is part of the import path, so changing it after a release breaks every import.

5. **Decide whether the working notes belong in a release:** `HANDOFF.md`, `MANAGER.md`, `PM-DECISIONS.md` and `NOTES.md`.

The licence of `polonto.css` is no longer an open question: it is Blueprint 5.10.5, under Apache-2.0. THIRD-PARTY.md has the comparison.

## Then release

1. In `CHANGELOG.md`, replace "(proposed, not released)" with the date, and in `README.md`, update the "Licence" section.
2. Merge to `main` and wait for the `test` workflow to pass there.
3. Tag that commit: `git tag -a v0.1.0 -m v0.1.0`, then `git push origin v0.1.0`.
4. On GitHub, create a release from the tag, with the v0.1.0 section of `CHANGELOG.md` as its text.
5. Check it from another folder: `go install github.com/gav4you/go-tailwind/cmd/gotw@v0.1.0`.
