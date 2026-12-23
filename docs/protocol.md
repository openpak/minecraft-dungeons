# Protocol: minecraft-dungeons

Read from the Switch executable (Minecraft Dungeons `01006C100EC08000`,
display version 1.0.0.6.0, v0 launch build 2020-04-20, SDK 7.7.0.0); recon below.
Everything below is static recon only: no capture of
the client talking to these endpoints exists yet, so frame shapes, API paths
and auth details are UNKNOWN until the game's traffic is traced. Keep this
file in step with `cmd/dungeonsd`.

## Stack

- Engine: Unreal Engine 4, Mojang custom branch (`D:/depot/Jungle/Wolf/Engine/`,
  pak v8, ~4.22-era). Custom `OnlineSubsystemDungeons` + `DungeonsLobby`;
  stock UNetDriver symbols stripped.
- Auth: XAL (`XalFindUserByLocalId`) + XSAPI (`sdk.xal.kinoko2_2020-04-08`,
  API 2020.04.0.0).
- Multiplayer activity/invites: `XblMultiplayerActivity*` plus MPSD
  (`sessiondirectory.xboxlive.com`).
- Session plane (the actual multiplayer backend): Mojang services —
  `api.minecraftservices.com` (REST), WebSocket signaling at
  `wss://signaling.minecraftservices.com:5443/ws` (RFC 6455), and the TURN
  relay at `stun:turn.minecraftservices.com:3478`.
- Peer transport: WebRTC ICE (`webrtc::Ice`, `STUN_KEEPALIVE`, relay
  credential helpers).
- TLS: libcurl 7.55.1 + OpenSSL 1.1.1e-dev over `nn::ssl`/`nsd`/`nifm`.
  No certificate-pinning code confirmed.

## What it is not

- No NEX/NPLN (zero PRUDP/Pia banner hits across all three binaries), so no
  NEX server profile applies. No Photon, no EOS, no Demonware.
- PlayFab is 3 remnant strings (`playfabapi.com`, `playfab_key`), no linked
  SDK — config leftovers, not a backend.
- Local play is same-screen co-op only. `ldn:u` is declared in the NPDM but
  no `nn::ldn`/`nn::pia` symbols exist in any binary: declared-but-unused.

## Endpoints

| Host | What | Served by |
| --- | --- | --- |
| `api.minecraftservices.com`, `api-staging.minecraftservices.com` | Native Minecraft Dungeons 1 LiveOps backend (`internal/dungeons1`): `/dungeons/login/`, `/entitlements/nintendo`, `/dungeons/config/{game,seasons,tower,tower/mobgroups}`, `/dungeons/seasons/ping`, `/dungeons/progress`, `/dungeons/challenges`, `/dungeons/rewards`, `/dungeons/rewards/claim`, `/trials/*`, `/accessibility/dungeons`, `/terms/minecraft-dungeons`; optional fixture file override (`<method>_<path>.json`) | `dungeonsd` `:23520` |
| `signaling.minecraftservices.com:5443/ws` | Dual-mode WebRTC signaling websocket (`internal/signal`): RFC 7395 XMPP-over-WebSocket (`libstrophe` subprotocol `xmpp` — `<open>`, SASL `PLAIN`/`ANONYMOUS`, `<bind>`, `<session>`, `jabber:iq:genrelaytoken` → `<genrelaytokenresponse username="..." password="..."/>` coturn TURN REST credentials, `<message>` peer ICE/SDP routing) plus generic JSON relay fallback; ICE passwords, SASL auth payloads, and TURN passwords are redacted from logs | `dungeonsd` `:23521` |
| `c839e.playfabapi.com` | PlayFab TitleId `C839E` (`LoginWithXbox`, entity tokens, and `/File/*` Entity Files cloud hero storage for `FOnlineUserCloudPlayfab`) | [`playfab`](https://github.com/openpak/playfab) via `nx-baas` |
| `turn.minecraftservices.com:3478` | STUN/TURN relay the ICE peers use | shared coturn (see [mojang-session](mojang-session.md)) |
| `*.xboxlive.com`, `login.live.com` | Xbox identity, friends, presence, sessions, invites, RTA | [`xbl`](https://github.com/openpak/xbl) |

`:23522` carries `/health` and `/seen` (endpoints hit so far). Ports 23520-23529.

## Unknown — needs a runtime trace

- The signaling frame schema (socket id placement, message types, auth).
- The TURN credential frame, if the server sends one on connect.
- Which `api.minecraftservices.com` paths the client calls, and what answers
  unblock the online menu.
- The XToken shape the client demands (see `xbl`).

Next work: runtime DNS/TLS trace from the online menu (Harbor + mitmproxy),
then UE4 pak config extraction (`DefaultEngine.ini` online-subsystem section)
and disassembly around `DungeonsLobby`/signaling connect.

## What the game uses

Minecraft Dungeons has no game-specific online service to replace. Since the Cross-Platform update
(1.6.0.0, November 2020) its online layer is entirely Microsoft's: a Microsoft account, an Xbox
network gamertag, an in-game Friends tab keyed on that gamertag, and invite-only sessions between
those friends. There is no matchmaking and gameplay is peer-hosted. Nintendo Switch Online is
required on Switch only as the console's permission to use the network; the Switch friend list is
not used to find a session. The work is therefore an Xbox-Live-shaped identity and session adapter
([`xbl`](https://github.com/openpak/xbl)), shared with Minecraft Bedrock on Switch; this repo
becomes a real service only if a capture ([evidence-needed.md](evidence-needed.md), E1) shows a
game service beyond Microsoft identity and Xbox. No port block is claimed in the
[port plan](https://docs.openpak.org/contributors/ports/) beyond 23520-23529. Reasoning:
[design.md](design.md).

## Static recon (2026-10-26)

Switch v0 dump: Minecraft Dungeons `01006C100EC08000`, display version 1.0.0.6.0, build
2020-04-20, SDK 7.7.0.0. `main` is a 55 MB NSO; NPDM name `Dungeons`. Observed in binary strings
(`main` + `subsdk0` + `sdk`):

- UE4 Mojang branch, pak v8; custom `OnlineSubsystemDungeons` + `DungeonsLobby`.
- XAL + XSAPI `kinoko2_2020-04-08`; `XblMultiplayerActivity*` + MPSD fragment.
- `api.minecraftservices.com`, `signaling.minecraftservices.com` + `:5443/ws`,
  `stun:turn.minecraftservices.com:3478`, WebRTC ICE + `STUN_KEEPALIVE`.
- Xbox hosts: `auth`/`rta`/`notify`/`stats`/`vortex-events` `.xboxlive.com`.
- Zero NEX/PRUDP/Pia, Photon, EOS or Demonware hits; 3 PlayFab remnant strings, no SDK.
  `ldn:u` is declared in the NPDM with no `nn::ldn` symbols (unused).

## Recovered values (2026-10-27, static)

- Xbox TitleId `0x67ACC3CD` = 1739551181 (built by movz/movk at `0x2f967e0`/`0x2f967e4` into the
  Xbox init struct consumed by `XblInitialize` at `0x2f96be4`; cross-checked at `0x2f89c48` in the
  Friends path). Sandbox `RETAIL`.
- SCID `00000000-0000-0000-0000-000067acc3cd` (rodata VA `0x5727685`; consumed by `XblInitialize`
  args at `0x2f96be4`, `XblMultiplayerSetActivityAsync` at `0x2f7c008`, `[FindLobbies]` at
  `0x2f781c4`). Confirm the exact wire value on an XSTS capture.
- PlayFab verified absent (no SDK linked; pak hits are allowlist and stale uplugin text only, no
  TitleId).

---

## Minecraft Dungeons II (`0100A7C01B792000`, `v1.2.2.0`, codename `Spicewood`)

Verified statically from Switch base (`v1.1.1.0`) + update `v1.2.2.0` (`v262144`, SDK `22.2.0.0`,
`SwitchOneProgramId=0x0100a7c01b792000`, `SwitchTwoProgramId=0x04000d9025b16000`):

- **Engine**: Unreal Engine 5 (`Chaos`, `Oodle`, custom `OnlineSubsystemSpicewood`, `USpicewoodNetDriver`
  falling back to `IpNetDriver`). `bEnableNEXLibrary=false`.
- **Identity & Auth**:
  - Nintendo Switch Online BAAS (`nx-baas`) -> NSA ID token.
  - PlayFab TitleId **`83156`** (`https://83156.playfabapi.com/`, staging `511EE`):
    `/Client/LoginWithNintendoServiceAccount`, `/Client/LoginWithXbox`, `/Client/LinkXboxAccount`,
    `/MultiplayerServer/ListQosServersForTitle`.
  - Xbox Live (`openpak/xbl`, XAL remote-connect device-code flow): MSA Client ID
    **`00000000497C1B94`**, Xbox Title ID **`0x6B9DE498`** (`1805509784`), SCID
    **`00000000-0000-0000-0000-00006b9de498`**, XSTS relying party `rp://api.minecraftservices.com/`.
- **VEX / Spicewood HTTP & WebSocket Backend** (`https://vex.minecraftservices.com`, served by
  `dungeonsd` `:23520` via `internal/spicewood`):
  - Headers: `Authorization: Bearer <jwt>`, `X-Client-Version`, `X-Client-Build-Number`,
    `X-Client-Protocol-Version: 12`.
  - Auth & legal: `POST /login/playfab` (`userName`, `access_token`, `expires_in`, `user_hash`,
    `entitlements`), `GET/POST /spicewood/entitlement/nintendo` (`SPICEWOOD_DLC_1`, `SPICEWOOD_DLC_2`),
    `GET /accessibility/dungeons`, `GET /terms/minecraft-dungeons`, `POST /api/v2/logs`.
  - Online Data Tables (BOM): `GET /spicewood/config/bom/schedule`, `GET /spicewood/config/bomid/{id}`.
  - Cosmetics & Rewards: `GET /spicewood/profiles/inventory` (`defaultInventory` + OpenPak Rewards-backed
    `premiumInventory` containing gameplay tags for all 21 unlockable v1.2.2.0 Capes, Pets, and Skins),
    `POST /spicewood/codes/claim` (`{"redeemCode":"..."}` -> `{"claimMessage":"...","entitlements":[...]}`).
  - Cloud Heroes & Save Blobs: `GET /spicewood/characters`, `POST /spicewood/characters/online`,
    `POST /spicewood/characters/offline`, `GET/DELETE /spicewood/characters/id/{id}`,
    `PUT /spicewood/characters/loadout`, `PUT /spicewood/profiles/characters/primary`,
    `POST /spicewood/characters/clone`, `POST /spicewood/characters/list/unknown`,
    `DELETE /spicewood/characters/all/hard`, plus signed SAS blob `PUT/GET /spicewood/blobs/{id}`
    preserving `x-ms-meta-*` headers.
  - Parties, Invites & Matchmaking: `POST /spicewood/parties/`, `GET /spicewood/parties/{id}`,
    `POST /spicewood/parties/join/code`, `POST /spicewood/parties/{id}/join`,
    `PUT /spicewood/parties/{id}/type`, `PUT /spicewood/parties/{id}/partymembers`,
    `DELETE /spicewood/parties/{id}/partymembers/{member}`, `POST .../kick`, `PUT .../owner`,
    `POST/DELETE /spicewood/parties/{id}/guests`, `POST /spicewood/parties/{id}/gamesession`,
    `POST /spicewood/invite/{id}/reject`, `POST/DELETE /spicewood/matchmaking/`.
  - Push WebSocket: `POST/GET /websocket/client/negotiate` -> `WSS /websocket/client` speaking
    Azure Web PubSub Reliable JSON (`json.reliable.webpubsub.azure.v1`: `system/connected`,
    sequenced `message` events for `Party:*`, `Matchmaking:*`, `GameServer:ServerRequested`,
    `Party:ServerReady`, plus `ping`/`pong` and `sequenceAck`).
  - Dedicated Game Server S2S Control Plane & Hybrid UE 5.6 UDP Broker:
    - Verified from Switch `v1.2.2.0` (`main.text` / `DefaultEngine.ini` / `BaseEngine.ini`): `USpicewoodNetDriver` overrides only `InitBase` (tail-call to `UIpNetDriver::InitBase`), `InitListen` (reads PlayFab GSDK `GamePort` if present, then calls stock `UIpNetDriver::InitListen`), and a telemetry hook; `InitConnect` and `LowLevelSend` are stock `UIpNetDriver`. Both `OodleNetworkHandlerComponent` and DTLS/AES encryption are disabled on `GamePort` (`[PacketHandlerComponents]` empty, zero `.udic` dictionaries). `net.MinHandshakeVersion=3`, `net.CurrentHandshakeVersion=4`, `EngineNetworkVersion=42`, `GameNetworkVersion=0`.
    - Client `NMT_Login` travel URL options (`0x54b4000..0x54b42d4`, validated by `ADungeonsGameMode::PreLogin` at `0x5498d80`): `?PrimaryUserId=`, `?PartyUserId=`, `?ActiveCharacter=`, `?Platform=`, `?NumGameplayTagNodes=`, `?ODTCheck=`, `?FeatureCheck=`, plus stock `?SplitscreenCount=`.
    - `dungeonsd` exposes the S2S control plane (`/spicewood/multiplayerapi/gamesessions/server/init`, `/spicewood/multiplayerapi/gamesessions/partymembers/*`, `/spicewood/gameserver/characters/id/{id}`, `/spicewood/server/event`, `/websocket/server/negotiate`, `/spicewood/dev/parties/{id}/attach`), optional static `DUNGEONS2_GAME_SERVER_ADDR`, and — when `DUNGEONS2_GAME_SERVER_PUBLIC_IP` is configured — a built-in hybrid UDP broker (`internal/ue5`, `internal/spicewood/gameserver`, default UDP `GamePort` pool `22980-22989`) supporting both **Clean-Room Headless UE 5.6** sessions and **Listen-Server UDP Relays** (`POST/DELETE /spicewood/parties/{id}/host-relay`, host binds with `OPKHOST\0<token>`, unmodded guest Switches connect to `GamePort` transparently with per-guest source-port isolation and passive UE 5.6 packet observation). When neither the broker nor an external server is configured, `/gamesession` returns HTTP 503 `COULD_NOT_START_GAME_SERVER` cleanly.
    - Verified Switch `v1.2.2.0` UE 5.6 UDP wire format (`USpicewoodNetDriver` / `UIpNetDriver`):
      - **StatelessConnect v4:** 6-bit prefix (`SessionID:2`, `ClientID:3`, `bHandshake:1`), `MinVersion=3`, `CurVersion=4`, `NetworkVersion=2485857336` (`0x942B2C38`), `EngineNetworkFeatures=0`, 20-byte HMAC cookie, 8–16 bytes random padding + termination bit. `HandshakeAck` requires `Timestamp=-1.0` (`< 0.0`), `SecretID=1`, `SentPacketCount=0`, `bRestartHandshake=false`.
      - **Gameplay packet framing:** double trailing termination bits (inner `UNetConnection` + outer `PacketHandler`), 6-bit prefix (`bHandshake=0`), `FNetPacketNotify` 32-bit packed header (`Seq:14 | AckedSeq:14 | (HistWords-1):4`) + 32-bit history words, 1-bit `bHasJitterClockTime` + 10-bit `JitterClockTime` (`0..999` ms or `1023` unset), 1-bit `bHasServerFrameTime`.
      - **Bunch header & ControlChannel:** initial reliable sequences seeded from `Cookie[0..3] & 0x3FF` (`UNetConnection::InitSequence`); hardcoded `FName` indices `Control=255`, `Actor=102`, `Voice=256`; `BunchDataBits` encoded via `SerializeInt(MaxPacket * 8)` (`MaxPacket=1024` → 13 bits); `ControlChannel` carries `NMT_Hello` → `NMT_Challenge` → `NMT_Login` → `NMT_Welcome` (`/Game/Spicewood/Maps/Overworld/Overworld`) → `NMT_Netspeed` → `NMT_Join`.
