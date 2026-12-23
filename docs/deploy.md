# Deploy: minecraft-dungeons

## Build

The Dockerfile builds `cmd/dungeonsd` statically (`CGO_ENABLED=0`, `-trimpath`) and
copies it into `gcr.io/distroless/static`, running as `nonroot:nonroot`. It exposes
23520, 23521 and 23522, and its healthcheck is `/dungeonsd healthcheck`, which
queries `DUNGEONS_HEALTH_ADDR` on 127.0.0.1.

Build from the repository root, and run the tests with a standalone workspace:

```sh
GOWORK=off go test -race ./...
go build -o dungeonsd ./cmd/dungeonsd
```

## Ports and environment

| Variable | Default | Meaning |
| --- | --- | --- |
| `DUNGEONS_API_ADDR` | `:23520` | API + Spicewood VEX HTTP/WebSocket listener |
| `DUNGEONS_SIGNAL_ADDR` | `:23521` | Minecraft Dungeons 1 WebRTC signaling websocket listener |
| `DUNGEONS_HEALTH_ADDR` | `:23522` | `/health`, `/healthz`, `/seen`, and `DELETE /internal/accounts/{id}/data` |
| `DUNGEONS_DATABASE_URL` | *(empty = in-memory)* | PostgreSQL DSN (schemas `mcd1` for Dungeons 1 LiveOps and `spicewood` for Dungeons II characters & claimed codes) |
| `DUNGEONS_STORAGE_DIR` | *(empty = in-memory)* | Persistent signing key (`spicewood.key`) + character save blobs (`blobs/`) |
| `PLAYFAB_INTERNAL_URL` | `http://openpak-playfab:22651` | `openpak/playfab` internal entity token verification (`83156`) |
| `PLAYFAB_INTERNAL_KEY` / `_FILE` | falls back to `NX_INTERNAL_KEY` | `X-Internal-Key` for `openpak/playfab` |
| `XBL_INTERNAL_URL` | `http://openpak-xbl:23513` | `openpak/xbl` internal XSTS verification |
| `XBL_INTERNAL_KEY` / `_FILE` | falls back to `WEBSITE_INTERNAL_KEY` | `X-Internal-Key` for `openpak/xbl` |
| `REWARDS_EVENTS_URL` / `REWARDS_EVENTS_KEY[_FILE]` | unset | OpenPak Rewards events & `minecraft-dungeons` / `minecraft-dungeons-2` cosmetics inventory |
| `DUNGEONS2_GAME_SERVER_ADDR` / `DUNGEONS2_GAME_SERVER_REGION` | unset / `WestEurope` | Optional static dedicated UE5 Spicewood server `ip:port` (`GamePort` UDP) |
| `DUNGEONS2_GAME_SERVER_PUBLIC_IP` / `DUNGEONS2_GAME_SERVER_BIND_IP` | unset / `0.0.0.0` | Enables the built-in hybrid clean-room UE 5.6 UDP server + listen-server UDP relay (`GamePort` UDP advertised on `Party:ServerReady`) |
| `DUNGEONS2_GAME_SERVER_PORTS` | `22980-22989` | Inclusive UDP port pool (`GamePort`) for clean-room UE 5.6 sessions and listen-server relays (publish `22980-22989/udp` in the quadlet when enabled) |
| `DUNGEONS2_GAME_SERVER_OBSERVE` | unset (`0`) | Set to `1` to log decoded UE 5.6 handshake / `ControlChannel` metadata passively |
| `DUNGEONS2_S2S_SECRET` / `_FILE` | unset | S2S secret for dedicated server control plane |
| `DUNGEONS2_PUBLIC_HOST` | request `Host` | Optional public hostname override for SAS/WebSocket URLs |
| `ACCOUNT_ERASE_KEY` / `_FILE` | unset | Bearer key for `DELETE /internal/accounts/{id}/data` on `:23522` |
| `DUNGEONS_FIXTURES` | `/app/fixtures` | Minecraft Dungeons 1 response fixtures (`<method>_<path>.json`), re-read per request |
| `DUNGEONS_DEFAULT_STATUS` | unset (404) | Status when no Minecraft Dungeons 1 fixture matches; 0 means 404 |
| `DUNGEONS_SIGNAL_HELLO` | unset | Optional template sent on Minecraft Dungeons 1 signaling connect |
| `DUNGEONS_TURN_URLS` | `stun:turn.minecraftservices.com:3478,turn:turn.minecraftservices.com:3478` | TURN URLs in the credential frame |
| `DUNGEONS_TURN_TTL` | `12h` | Lifetime of the TURN REST credential |
| `DUNGEONS_TURN_SECRET` | falls back to `VOICE_TURN_SECRET` | coturn shared secret; without it the server logs a warning and coturn will not accept the credentials |

## Quadlet and Traefik

`deploy/openpak-minecraft-dungeons.container` is an example quadlet. It runs `ghcr.io/openpak/minecraft-dungeons:latest`
on `openpak.network`, mounts fixtures read-only and `/app/data` read-write for Spicewood signing keys and save blobs,
reads `%h/openpak/deploy/.env`, sets the three listener ports above, and uses `dungeonsd healthcheck` for health.

Traefik terminates TLS for `api.minecraftservices.com`, `vex.minecraftservices.com`, `vex-staging.minecraftservices.com`,
and `s2s-vex.minecraftservices.com` (console entrypoint, forwarded to `:23520`, or via `nx-baas` `NX_MINECRAFT_DUNGEONS_URL`),
and for `signaling.minecraftservices.com` on a 5443 entrypoint (forwarded to `:23521`, websocket). The service itself speaks
plain HTTP inside the pod network.

## Account erasure

`DELETE /internal/accounts/{account_id}/data` with `Authorization: Bearer <ACCOUNT_ERASE_KEY>` on `:23522` (container network
only, never routed publicly) removes all `mcd1.progress`, `mcd1.claimed_rewards`, `mcd1.completed_trials`,
`spicewood.characters`, `spicewood.claimed_codes`, disk save blobs, active party memberships, and live WebSocket
connections for the account. Reply: `{"service":"minecraft-dungeons","rows":N}`.
