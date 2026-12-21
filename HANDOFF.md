# HANDOFF: go-tailwind (from MSI agent, for Andy's Claude Code session)

Work in C:\Users\gav4y\Claude\Projects\go-tailwind (private repo github.com/gav4you/go-tailwind). Side project of Andy's Go R&D; NOT part of Postiz. Read README.md and NOTES.md first for current state.

## GOAL
Tailwind CSS in pure standard Go: takes a Tailwind config + class names used in templates, writes the same stylesheet real Tailwind writes.
- First target: Tailwind 3.4.17 (version Postiz v2.26.4 ships) with Postiz's apps/frontend/tailwind.config.cjs from github.com/gitroomhq/postiz-app tag v2.26.4 (clone for reading only).
- Success: Go output matches real Tailwind byte for byte for the same config+content. Any difference listed with its cause.
- Final library: pure standard Go. No cgo, no JS engine, no wasm.

## DONE SO FAR
- Folder + private repo created, 3 commits pushed (README, NOTES with "## State:" and "Next:", .gitignore).
- reference/: npm tailwindcss@3.4.17 + tailwind-scrollbar ^3.1.0 + tailwindcss-rtl ^0.9.0; `node generate.cjs` writes real CSS for Postiz config: 121,322 bytes (only the three @tailwind directives). Postiz global.scss has 38 @apply lines, deferred.
- Sparse read-only clone of postiz-app v2.26.4 (apps/frontend, libraries), kept out of git.
- Repo verdicts so far: jackmerrill/tailwind-go: MIT, last commit 2023-01-06, pure Go but embeds pre-generated Node Tailwind ^3.2.4 CSS and purges it, not config-driven (from reading source). livebud/tailwind and RichDom2185/go-tailwind: MIT, V8/cgo, reference only. hookenz/gotailwind: MIT, wraps CLI, reference only. galewind (housecat-inc) and breezecss (codeberg video-prize-ranch): unreachable so far. tailo, easywind: not looked at.
- Provisional decision: start fresh (recorded in NOTES.md).
- Part 2 so far metadata only: tdewolff/parse+minify active; goja active (test tooling only); typescript-go archived (rank last).

## TO DO (in order)
1. Retry galewind (pkg.go.dev lists github.com/housecat-inc/galewind; try `go mod download github.com/housecat-inc/galewind@latest` / module proxy), breezecss, tailo, easywind. Evaluate each for activity, license, Tailwind version covered, closeness to real output; run against Postiz config where possible. Record each verdict in NOTES.md.
2. Build Go module + CLI (config in, content globs in, CSS out) + rule-by-rule diff tool vs the reference (tdewolff/parse fine for parsing). Order: preflight, then theme/config loading (read Postiz tailwind.config.cjs in pure Go, or a one-time JSON export from the reference step), then utilities, variants, arbitrary values, then the two plugins (tailwind-scrollbar, tailwindcss-rtl), then @apply (38 lines in global.scss).
3. After each feature: tests, commit, push, record diff count in NOTES.md State line. Push at least every 2 hours.
4. Part 2: evaluate Go tools that ease porting Tailwind's JS (esbuild CSS parser/printer, tdewolff/parse+minify, goja or qjs for comparing outputs during the port, typescript-go, JS-to-Go transpilers, ast-grep, tree-sitter, LLM-assisted translation). Record what was tried and the result.
5. Credit any reused code, respecting its license.

## RULES
- Push only to gav4you/go-tailwind. No PRs on anyone else's repo. Don't touch Postiz repos or folders.
- No secrets in commits, notes or logs.
- Do NOT run `playwright install`.
- Shared machine: keep builds modest, `go test -p 4`.
- Commit messages end with: Co-Authored-By: MSI <noreply@agentes.chat>
- Report at each milestone (preflight matching, theme loaded, first utilities matching...) with repo link, current diff count vs real Tailwind, and next step; also when blocked.

## OTHER STANDING NOTES
- Postiz folder's .stignore on the MSI must keep `/whatsapp` while the XPS shares it. Don't touch Syncthing config.
- Separate pending task (not started): add callback URL https://app.forx.dev/integrations/social/x to Andy's X developer app in the gav4you Chrome profile. Blocked: Chrome debug port gave 404 and the running Chrome is Profile 4, not Default. Needs Andy's decision; never type passwords, never read keys.

## REVISIONS after PM review (2026-12-21)
1. galewind (Oxide in wazero + qjs) is for comparison only: a second reference or check, never what ships. If the Go module proxy fetches it, run it once against the reference and record the diff. If unreachable, record it and move on.
2. Measure jackmerrill/tailwind-go: run it once against the 121,322-byte reference and record the numbers (or write down why a run is meaningless). "Build fresh" must be backed by that evidence.
3. Reference check: the pinned image is ghcr.io/gitroomhq/postiz-app@sha256:cf0d1bb5...d230. Confirm exact tailwindcss, tailwind-scrollbar and tailwindcss-rtl versions from the lockfile and pin them EXACTLY in reference/ (no caret ranges). Confirm the content globs match the config's. If the image is not on the MSI, say so in NOTES; do NOT pull Docker images.
4. NOTES must list a known gap: the 121,322 bytes cover only the three @tailwind directives; Postiz's real sheet also has global.scss with 38 @apply lines. A zero diff is not full parity until @apply is done. Later the V5 committed sheet becomes the reference.
5. Trim step 1: tailo and easywind are downloaders of the standalone CLI, not Go: a quick confirmation is enough. breezecss: if unreachable, record and move on.
6. Extra RULES: do not touch Syncthing or any folder it syncs, the move docs, Docker or the pinned Postiz image, and nothing outside C:\Users\gav4y\Claude\Projects\go-tailwind. Milestone reports go to the Postiz PM (via Andy's conversation), who tracks the link on the port's board.
7. Tailwind version confirmed by the PM: the pinned Postiz image's node_modules/tailwindcss/package.json says 3.4.17. Revision 3 is now only a check of the two plugins: take the exact versions of tailwind-scrollbar and tailwindcss-rtl from pnpm-lock.yaml at tag v2.26.4 on GitHub (read-only). No Docker needed.
8. Finish line: 0 differences against the reference, plus @apply. After that the V5 committed sheet becomes the reference (revision 4). Each milestone report gives the difference count and the commit.
