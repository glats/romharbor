# Accurate search, archive.org search source and search UX
Make ROMHarbor search find the games users type, for every platform, and make the search state visible.
Baseline: `deb18a2` on branch `feat/search-accuracy`; permanent worktree `/home/glats/Project/romharbor-worktrees/search-accuracy`. Delivery: verified local work-unit commits only; no push, tag, release, NixOS pin or activation authorized. Runner: `TMPDIR=/tmp/opencode GOTOOLCHAIN=local nix shell nixpkgs#go_1_25 -c sh -c '<cmd>'`.

## Specs

- S1: "quiero mejorar las fuentes para ser mas acertivo la busqueda de archivos para todas las plataformas. dentro del plan se debe considerar un explore de fuentes. tambien sondear una mejora en el diseño. por ejemplo poner loaders cuando busqueda porque no se ve nada en la pantalla. no se que otra mejora. propone igual tu." Trigger case: "Jackie Chan Stuntmaster" is not found although `https://archive.org/details/psx_jchan` is a single-game PS1 item.
- S2: Matching normalizes punctuation, word order, accents, `&`, roman numerals and extensions, and results are ranked by relevance.
- S3: A new source, `archive.org-search`, finds single-game archive.org items through the advancedsearch API and is on by default; downloads of search hits resolve through a new `RomGameFetcher` port.
- S4: The global search runs platforms in parallel and includes the search-only sources (lolroms, archive.org-search); the same game from several sources shows as one card with its mirrors.
- S5: The UI shows a loader immediately on search and navigation (same page navigation, no progressive results), failure notices with "Try again", real result totals, "See all N" links per platform and visible download and poll errors.
- S6: An explore of candidate sources is recorded as a report; no new third-party source is integrated in this slice.

## Tasks

- T1 [S6] pending — sources explore report.
- T2 [S2] pending — domain matching, ranking, mirrors.
- T3 [S3] pending — `archive.org-search` source, `RomGameFetcher` port, wiring.
- T4 [S4] pending — parallel global search with search sources and totals.
- T5 [S4] pending — lolroms Cloudflare challenge is named.
- T6 [S5] pending — web failure notice, totals, See all, mirrors.
- T7 [S5] pending — loader and download errors.

## Log

- L1: Original request in S1. User choices: loader `instant`; sources `adopt-archive-report-rest`; extras all five (see-more, failure-notice, download-errors, result-count, cross-source-dedup); delivery `local-commits`. Approved plan: `local://search-accuracy-plan.md`.
