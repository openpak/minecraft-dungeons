# Changelog — minecraft-dungeons

Generated from git history on 2026-09-15. `git log` stays the source
of truth; this file is the readable summary.

## v0.1.2 — 2026-12-15

- **`internal/signal`**: reject duplicate WebSocket connections claiming an already-live socket ID with HTTP 409 Conflict instead of overwriting and hijacking the active socket, and enforce ownership checks on disconnect cleanup.
- **`internal/signal`**: cap per-socket frame alias registrations (`MaxAliasesPerSocket = 4`) and prevent overwriting aliases or primary IDs owned by other live sockets.
- **Tests**: added unit and `-race` tests covering duplicate live socket rejection, disconnect ownership checks, and alias cap/non-overwrite enforcement.

## v0.1.1 — 2026-11-04

- docs: README + protocol + deploy only; PRDs move to openpak/prds

## v0.1.0 — 2026-11-02

- Release workflow publishing to ghcr.io; replaces the hand-built production image.

- Add a release workflow publishing the image to ghcr.io on v*.*.* tags.


- docs: ground `docs/protocol.md` and `docs/evidence.md` in the 2026-10-26
  static recon of the Switch v0 build (`01006C100EC08000`); new
  `docs/mojang-session.md` with the signaling + TURN plan.

## History — no releases tagged yet

- chore: drop the empty module; go test ./... exits 1 with no packages [41606ab]
- docs: Minecraft Dungeons needs an Xbox Live adapter, not a per-title server [7717b03]
- seed: empty minecraft-dungeons, AGPL-3.0-only, clean-room gate [261d53e]

