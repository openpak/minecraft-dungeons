# Changelog — minecraft-dungeons

Generated from git history on 2026-09-15. `git log` stays the source
of truth; this file is the readable summary.

## Unreleased

- **`internal/ue5`, `internal/spicewood/gameserver`, `cmd/dungeonsd`**: implement the hybrid open-source Minecraft Dungeons II (`Spicewood`, UE 5.6) UDP game server and listen-server relay (`openpak/prds#757`):
  - Clean-room UE 5.6 UDP protocol stack (`internal/ue5`): `BitWriter`/`BitReader` (`SerializeInt`, `SerializeIntPacked`, ASCII/UTF-16LE `FString`), `StatelessConnectHandlerComponent` v3/v4 cookie handshake and Cookie-derived 14-bit initial sequence numbers, `FNetPacketNotify` packet headers, `FInBunch`/`FOutBunch` framing + partial-bunch reassembly, `ControlChannel` (`NMT_Hello`, `NMT_Challenge`, `NMT_Login`, `NMT_Welcome`, `NMT_Netspeed`, `NMT_Join`, `NMT_Failure`), and Spicewood 7-parameter login URL parsing.
  - Hybrid UDP session broker (`internal/spicewood/gameserver`) supporting both **Clean-Room Headless UE 5.6** sessions (party/character `PreLogin` validation + `NMT_Welcome` into Overworld) and **Listen-Server UDP Relays** (`POST/DELETE /spicewood/parties/{id}/host-relay`, NAT-traversing `OPKHOST\0<token>` host bind, per-guest source-port isolation for unmodded guest Switches, and optional passive UE 5.6 packet/bunch observation).
  - Wired into `dungeonsd` via `DUNGEONS2_GAME_SERVER_PUBLIC_IP` / `DUNGEONS2_GAME_SERVER_PORTS` (`23525-23529`) with `/seen` stats reporting.
- **`internal/spicewood`**: serialize character `availableCosmetics` as `[{"name","slot"}]` objects matching Switch `v1.2.2.0` (`0x421e410`), upsert duplicate client character UUIDs in `CreateCharacter`, handle `/account/{nintendo,playstation,steam}/{link,unlink}`, return `ProfileID` in `/login/playfab` `userName` (matching `FOnlineIdentitySpicewood` local `UniqueNetId` at `0x52def70`) and `"ns": "spicewood"` in JWTs (`0x419db50`), serialize Azure Web PubSub push envelopes using `{topic, event, body, requestId}` (`0x41be870`) with `{updatePartyMemberIds, party}` bodies (`0x41c0b90`) and `@c` member discriminators (`0x41955f4`), automatically create/rejoin and push `Party:PartyCreated` on `/websocket/client` connect (preventing `UCreatePartyState` 30s timeout `2-BC6TA-0064`), accept `awps_reconnection_token` on WebSocket reconnect, and log WebSocket lifecycle events.
- **`internal/signal`**: allow an authenticated XMPP user (`xmppUser`) to take over its own JID aliases on reconnect before a stale socket times out, while continuing to reject cross-user alias hijacking.
- **`internal/dungeons1`**: implement the native Minecraft Dungeons 1 (Switch `01006C100EC08000`, `v1.17.0.0`) LiveOps backend on `api.minecraftservices.com` / `api-staging.minecraftservices.com` and `launchercontent.mojang.com` (`openpak/prds#638`, `openpak/prds#639`):
  - XBL (`000000004426B87D` / `1739375565`) and PlayFab (`C839E`) token verification on `POST /dungeons/login/` with HS256 Bearer JWT issuance and `game_sessions.minecraft-dungeons` Rewards tracking.
  - Nintendo entitlements (`/entitlements/nintendo`), Adventure Points game config (`/dungeons/config/game`), permanently active Seasons 1–3 ladders (`/dungeons/config/seasons`, `/dungeons/seasons/ping`), weekly rotating Challenges (`/dungeons/challenges`), full 30-floor Tower layouts & embedded 157-group mob-group table (`/dungeons/config/tower`, `/dungeons/config/tower/mobgroups`), Daily Trials (`/trials/open/game/*`, `/trials/game/*`, `/trials/complete/`), in-game news & map popups (`/dungeonsNewsInGame/*`, `/dungeonsMapPopupInGame/*`), accessibility, and terms.
  - OpenPak Rewards cosmetic delivery on `GET /dungeons/rewards` and `POST /dungeons/rewards/claim` (matching Mojang's `succeded` response schema), PostgreSQL `mcd1` persistence (`mcd1.progress`, `mcd1.claimed_rewards`, `mcd1.completed_trials`) with `DELETE /internal/accounts/{id}/data` erasure, and `mcd1_trials_completed`, `mcd1_rewards_claimed`, and `mcd1_adventure_points` Rewards metric emission.
- **`internal/signal`**: add RFC 7395 XMPP-over-WebSocket (`libstrophe`) support alongside JSON mode on `wss://signaling.minecraftservices.com:5443/ws` (`<open>`, SASL `PLAIN`/`ANONYMOUS`, `<bind>`, `<session>`, `jabber:iq:genrelaytoken` coturn TURN REST minting returning `<genrelaytokenresponse username="..." password="..."/>`, `<message>` WebRTC ICE/SDP forwarding by JID, `mcd1_coop_sessions` Rewards metric emission on `CONNECTRESPONSE`, and secret/password log redaction).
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

