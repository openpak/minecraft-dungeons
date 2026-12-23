# Minecraft Dungeons

OpenPak's Minecraft Dungeons & Minecraft Dungeons II Server.

| | |
| --- | --- |
| Games | [Minecraft Dungeons](https://openpak.org/titles#t-22) (`01006C100EC08000`, verified against Switch `v1.17.0.0` / `v1769472`), Minecraft Dungeons II (`0100A7C01B792000`, verified against Switch `v1.2.2.0` / `v262144`) |
| Networks | Nintendo Switch |
| Licence | AGPL-3.0-only |

## Networks

| Network | Reached through | Also needs |
| --- | --- | --- |
| Nintendo Switch | Traefik / `nx-baas` (`NX_MINECRAFT_DUNGEONS_URL`) | [`xbl`](https://github.com/openpak/xbl), [`playfab`](https://github.com/openpak/playfab) (`C839E` + `83156`), [`rewards`](https://github.com/openpak/rewards) |

## What it serves

| Host | What | Served by |
| --- | --- | --- |
| `vex.minecraftservices.com`, `s2s-vex.minecraftservices.com` | Minecraft Dungeons II (`Spicewood`) VEX API: PlayFab/XBL login (`/login/playfab`), Nintendo entitlements, BOM config, OpenPak Rewards-backed cosmetics inventory (`/spicewood/profiles/inventory`) & promo code redemption (`/spicewood/codes/claim`), cloud heroes & signed SAS save blobs (`/spicewood/characters*`, `/spicewood/blobs/*`), parties/codes/guests/matchmaking (`/spicewood/parties/*`, `/spicewood/matchmaking`), Azure Web PubSub Reliable WebSocket (`json.reliable.webpubsub.azure.v1` at `/websocket/client/negotiate` + `/websocket/client`), and S2S dedicated game server control plane | `dungeonsd` `:23520` |
| `api.minecraftservices.com`, `api-staging.minecraftservices.com`, `launchercontent.mojang.com` | Minecraft Dungeons 1 LiveOps backend: XBL/PlayFab login (`/dungeons/login/`), entitlements (`/entitlements/nintendo`), game/seasons/30-floor Tower & mob-groups config (`/dungeons/config/*`), Adventure Hub progress & weekly challenges (`/dungeons/progress`, `/dungeons/challenges`), OpenPak Rewards-backed cosmetic delivery & claiming (`/dungeons/rewards`, `/dungeons/rewards/claim`), Daily Trials (`/trials/*`), and in-game news (`/dungeonsNewsInGame/*`, `/dungeonsMapPopupInGame/*`), with optional fixture override | `dungeonsd` `:23520` |
| `signaling.minecraftservices.com` | Minecraft Dungeons 1 RFC 7395 XMPP-over-WebSocket (`libstrophe`) and JSON WebRTC signaling relay with coturn TURN REST credentials (`jabber:iq:genrelaytoken`) | `dungeonsd` `:23521` |

## Run

```sh
GOWORK=off go run ./cmd/dungeonsd
```

| Variable | Default | Meaning |
| --- | --- | --- |
| `DUNGEONS_API_ADDR` | `:23520` | HTTP/WebSocket listener (`api.minecraftservices.com` + `vex.minecraftservices.com`) |
| `DUNGEONS_SIGNAL_ADDR` | `:23521` | Minecraft Dungeons 1 WebRTC signaling websocket listener |
| `DUNGEONS_HEALTH_ADDR` | `:23522` | `/health`, `/healthz`, `/seen`, and `DELETE /internal/accounts/{id}/data` |
| `DUNGEONS_DATABASE_URL` | *(empty = in-memory)* | PostgreSQL DSN (schemas `mcd1` for Dungeons 1 LiveOps and `spicewood` for Dungeons II characters & claimed codes) |
| `DUNGEONS_STORAGE_DIR` | *(empty = in-memory)* | Persistent signing keys (`spicewood.key`, optional `entitlements-rsa4096.pem`) + character save blobs (`blobs/`) |
| `DUNGEONS_ENTITLEMENTS_KEY_PEM` / `DUNGEONS_ENTITLEMENTS_KEY_FILE` | `$DUNGEONS_STORAGE_DIR/entitlements-rsa4096.pem` | RSA-4096 private key for RS256-signing Minecraft Dungeons 1 `POST /entitlements/nintendo` responses (paired with `tools/mcd-key-patch`, shipped as `openpak_mcd_key`) |
| `PLAYFAB_INTERNAL_URL` / `PLAYFAB_INTERNAL_KEY[_FILE]` | `http://openpak-playfab:22651` | `openpak/playfab` internal entity token verification (`83156`) |
| `XBL_INTERNAL_URL` / `XBL_INTERNAL_KEY[_FILE]` | `http://openpak-xbl:23513` | `openpak/xbl` internal XSTS verification (`00000000497C1B94` / `1805509784`) |
| `REWARDS_EVENTS_URL` / `REWARDS_EVENTS_KEY[_FILE]` | unset | OpenPak Rewards event emission and `minecraft-dungeons` + `minecraft-dungeons-2` cosmetics inventory |
| `DUNGEONS2_GAME_SERVER_ADDR` / `DUNGEONS2_GAME_SERVER_REGION` | unset / `WestEurope` | Optional static dedicated UE5 Spicewood server `ip:port` (`GamePort` UDP) advertised on `Party:ServerReady` |
| `DUNGEONS2_GAME_SERVER_PUBLIC_IP` / `DUNGEONS2_GAME_SERVER_BIND_IP` | unset / `0.0.0.0` | Enables the built-in hybrid clean-room UE 5.6 UDP game server + listen-server UDP relay (`internal/ue5`, `internal/spicewood/gameserver`) and advertises this IPv4 on `Party:ServerReady` |
| `DUNGEONS2_GAME_SERVER_PORTS` | `23525-23529` | UDP port range (`GamePort`) allocated per active Spicewood session/relay when `DUNGEONS2_GAME_SERVER_PUBLIC_IP` is set |
| `DUNGEONS2_GAME_SERVER_OBSERVE` | unset (`0`) | Set to `1` to passively log decoded UE 5.6 handshake and ControlChannel message metadata across both clean-room and relay sessions |
| `DUNGEONS2_S2S_SECRET` / `_FILE` | unset | Shared secret for S2S dedicated server control plane (`/spicewood/multiplayerapi/gamesessions/*`, `/spicewood/dev/parties/*/attach`) |
| `ACCOUNT_ERASE_KEY[_FILE]` | unset | Bearer key for `DELETE /internal/accounts/{id}/data` on `:23522` |
| `VOICE_TURN_SECRET` | unset | coturn secret for Minecraft Dungeons 1 TURN REST credentials |

## Docs

- [Protocol](docs/protocol.md): endpoints, hosts, the Xbox services split
- [Mojang session](docs/mojang-session.md): signaling + TURN plan
- [Deploy](docs/deploy.md): build, ports, environment, quadlet and Traefik
- [Design](docs/design.md): network stack, feasibility and scope study
- [Evidence needed](docs/evidence-needed.md): captures still required
- [Harbor test plan](docs/harbor-test-plan.md): test runs against the game's traffic

PRDs: openpak/prds (private)

Live compatibility status: [openpak.org/titles#t-22](https://openpak.org/titles#t-22).

## Licence

AGPL-3.0-only. See [LICENSE](LICENSE).
