# The stylesheets Postiz v2.26.4 ships

These are the references for decision 8's shipped-CSS check. The Postiz Go port's PM (Handoff 15) copied them unchanged from the pinned Postiz image on 2026-12-21.

- **Image:** `ghcr.io/gitroomhq/postiz-app@sha256:cf0d1bb5be39dc5bbebbae9ba054045df4d78ac74504d7fd49812c144859d230`. It's the `BUILD_IMAGE` in the Go port's `frontend/UPSTREAM`.
- **Upstream:** `v2.26.4`, commit `2174aebd2a17663f7617c6e84d481e81a67130d0`.
- **From:** `/app/apps/frontend/.next/static/chunks/*.css`, which holds all six stylesheets of that build. The files are dated 2026-12-11 03:27 in the image.

| File | Bytes | SHA-256, first 16 | Loaded by | Note |
|---|---|---|---|---|
| `0hyfa9l_9i0cn.css` | 471,559 | `eb745c0bcb53cc08` | 29 app pages, every page manifest | The only file with Tailwind's `--tw-` variables (796), so it's the Tailwind + global.scss sheet |
| `00cmi7ps0sp40.css` | 30,819 | `8fb4aa60d7bffae9` | 29 app pages | |
| `3n314qpkhbf-r.css` | 549 | `3f08c631b26aabe5` | 29 app pages | |
| `0lra7a1s45jak.css` | 4,783 | `ec8b3b0ee5b83bbe` | `/auth/login` only | |
| `00zrv3_3v4l6f.css` | 420,842 | `6b94b6b66e657682` | no page manifest, so loaded on demand | |
| `1bhzmendz345r.css` | 24,327 | `748cea2874e90681` | no page manifest, so loaded on demand | |

"Loaded by" counts the `*_client-reference-manifest.js` files under `.next/server/app` that name the file.

## Comparing
- Next 16's production build minified these files. Normalize both sides before comparing rule by rule with `gotw -pipeline postcss`.
- The main sheet holds 79 `-webkit-` strings, although Postiz runs no autoprefixer. Check where they come from: the sources (preflight, global.scss, the bundled CSS) or Next's own minifier.

## Licences
These files are Postiz's build output (AGPL-3.0), with Tailwind (MIT) and bundled third-party CSS; see `THIRD-PARTY.md`. This repository is private.
