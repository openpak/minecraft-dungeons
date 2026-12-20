# Changelog — minecraft-dungeons

Generated from git history on 2026-09-15. `git log` stays the source
of truth; this file is the readable summary.

## Unreleased

- **`internal/spicewood`**: implement the Minecraft Dungeons II (Switch `0100A7C01B792000`, `v1.2.2.0`, codename `Spicewood`) VEX backend on `vex.minecraftservices.com` / `s2s-vex.minecraftservices.com`:
  - PlayFab (`83156`) and Xbox Live (`00000000497C1B94` / `1805509784`) token verification on `POST /login/playfab` with HS256 Bearer JWT issuance.
  - Nintendo DLC entitlements (`/spicewood/entitlement/nintendo`), Online Data Tables BOM schedule (`/spicewood/config/bom/*`), accessibility, terms, and telemetry sink (`/api/v2/logs`).
  - OpenPak Rewards-backed cosmetics inventory (`/spicewood/profiles/inventory`) delivering all 21 unlockable v1.2.2.0 Capes, Pets, and Hero Skins plus in-game promo code redemption (`/spicewood/codes/claim`) and Rewards gameplay metric emission.
  - Cloud Hero management (`/spicewood/characters*`, `/spicewood/profiles/characters/primary`) backed by PostgreSQL (`spicewood` schema) and atomic disk save blobs via signed SAS URLs (`/spicewood/blobs/{id}`, preserving `x-ms-meta-*` headers).
  - Full Party, 6-character Party Code, Friend Join, Couch Co-op Guest, Kick, Owner Promotion, Matchmaking, and Azure Web PubSub Reliable JSON (`json.reliable.webpubsub.azure.v1`) WebSocket push (`/websocket/client/negotiate`, `/websocket/client`).
  - S2S Dedicated Game Server control plane (`/spicewood/multiplayerapi/gamesessions/*`, `/spicewood/gameserver/characters/id/*`, `/spicewood/dev/parties/*/attach`, optional `DUNGEONS2_GAME_SERVER_ADDR`) with clean `COULD_NOT_START_GAME_SERVER` error reporting when no dedicated UE5 server is attached.
- **`cmd/dungeonsd`**: route Spicewood requests on `:23520` alongside Minecraft Dungeons 1 fixtures, add `/healthz`, and implement `DELETE /internal/accounts/{id}/data` account erasure on `:23522`.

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

