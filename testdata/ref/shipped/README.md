# The main stylesheet Postiz v2.26.4 ships

This is the reference for decision 8's shipped-CSS check. The Postiz Go port's PM (Handoff 15) copied it unchanged from the pinned Postiz image on 2026-12-21.

- **Image:** `ghcr.io/gitroomhq/postiz-app@sha256:cf0d1bb5be39dc5bbebbae9ba054045df4d78ac74504d7fd49812c144859d230`. It's the `BUILD_IMAGE` in the Go port's `frontend/UPSTREAM`.
- **Upstream:** `v2.26.4`, commit `2174aebd2a17663f7617c6e84d481e81a67130d0`.
- **From:** `/app/apps/frontend/.next/static/chunks/`. The file is dated 2026-12-11 03:27 in the image. No test read the folder's other five stylesheets, so they are not kept here.

| File | Bytes | SHA-256, first 16 | Loaded by | Note |
|---|---|---|---|---|
| `0hyfa9l_9i0cn.css` | 471,559 | `eb745c0bcb53cc08` | 29 app pages, every page manifest | The only file with Tailwind's `--tw-` variables (796), so it's the Tailwind + global.scss sheet |

"Loaded by" counts the `*_client-reference-manifest.js` files under `.next/server/app` that name the file.

## Comparing
- Next 16's production build minified this file. Normalize both sides before comparing rule by rule with `go4wind -pipeline postcss`.
- The main sheet holds 79 `-webkit-` strings, although Postiz runs no autoprefixer. Check where they come from: the sources (preflight, global.scss, the bundled CSS) or Next's own minifier.

## Licences
The file is Postiz's build output (AGPL-3.0), with Tailwind (MIT), Blueprint (Apache-2.0) and Uppy (MIT) CSS; `THIRD-PARTY.md` has the details.
