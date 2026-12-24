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
      - **Gameplay packet framing & reliable delivery (`internal/spicewood/gameserver/reliable.go`):** double trailing termination bits (inner `UNetConnection` + outer `PacketHandler`), 6-bit prefix (`bHandshake=0`), `FNetPacketNotify` 32-bit packed header (`Seq:14 | AckedSeq:14 | (HistWords-1):4`) + 32-bit history words, 1-bit `bHasJitterClockTime` (only followed by 10-bit `JitterClockTime` when `1`), 1-bit `bHasServerFrameTime` (only followed by 8-bit `ServerFrameTime` when `1`). Every outgoing reliable bunch (including each split partial chunk) is tracked per peer against incoming `AckedSeq`/`History` bitmasks and retransmitted at 10 Hz on selective NAK (`>= 120 ms`) or timeout (`>= 300 ms`) so UDP packet loss never stalls multi-part FastArray deltas or actor spawns.
      - **Bunch header & ControlChannel:** initial reliable sequences seeded from `Cookie[0..3] & 0x3FF` (`UNetConnection::InitSequence`, applied to all channels `0..MaxChannels-1`); partial bunch bit 9 (`bPartialInitial` when `bPartial=1`); hardcoded `FName` indices `Control=255`, `Actor=102`, `Voice=256`; `BunchDataBits` encoded via `SerializeInt(MaxPacket * 8)` (`MaxPacket=1024` → 13 bits); `ControlChannel` carries `NMT_Hello` → `NMT_Challenge` → `NMT_Login` → `NMT_Welcome` (`/Game/Spicewood/Maps/Overworld/Overworld`) → `NMT_Netspeed` → `NMT_Join`.
      - **ActorChannel, NetGUID exports, FRepLayout & RPCs (`internal/ue5/actor.go`, `internal/spicewood/gameserver/world.go`):**
        - `ReceiveNetGUIDBunch` (`0x2eb4fa0`) + `InternalLoadObject` (`0x2eb1d3c`): `bHasRepLayoutExport=0` (1 bit), `int32 NumGUIDs`, entries of `SerializeIntPacked64(GUID)`, `ExportFlags=0x01` (`bHasPath=1`, `bNoLoad=0`, `bHasNetworkChecksum=0`), recursive `OuterGUID` (`0` for root packages, else `OuterGUID` + `0x00` flags), and `FString Path`. Static objects (packages/classes/CDOs and stably-named default subobjects like `BP_PlayerCharacter_C.AbilitySystem`) use odd GUIDs `>= 3`; dynamic actors use even GUIDs `>= 2`.
        - `SerializeNewActor` (`0x2eb26c0`, `EngineNetVer=42`): `ActorGUID`, `ArchetypeGUID`, `LevelGUID=0` (`PersistentLevel`), transform flags (`bSerializeLocation`/`Rotation`/`Scale`/`Velocity`, each LWC vector using `bUseQuantized=1` → `ReadPackedVector<10>` with 7-bit `Flags=0x40` `Bits=0, bUseDoubles=1` + 3×`float64`, avoiding the `FileVersionUE5 < 1004` `float32` fallback at `0x1651e0`), followed by `OnActorChannelOpen` tail:
          - `APlayerController` (`0x30396d0`): 5 zero bytes (`uint8 NetPlayerIndex=0` + `uint32 0` for `EngineNetVer >= 41`).
          - `ADungeonsBaseCharacter` / `APlayerCharacter` (`0x54abf8c`, vtable slot 146 `+0x490`): `FName` (`0x33d224`, `field_950` — definition row tag `"SW.Player"`), `uint64(0)` (`field_958`), and `int32(0)` (`TArray<UObject*>.Num` in `0x337550`). Without this tail, `OnActorChannelOpen` consumes the Hero's initial `FRepLayout` block and leaves `LocalRole=ROLE_SimulatedProxy` and `bReplicateMovement=false`; when `field_950` is `NAME_None`, `OnActorChannelOpen` skips `sub_45f8cf0` and never applies `DT_PlayerDefinition.json` (`SW.Player`), leaving `BP_CustomInputMappingComponent_C` and player traits/abilities unattached. (`ASpicewoodGASGameState` and `ABasePlayerState` inherit no-op `OnActorChannelOpen`.)
        - Content blocks (`0x2b23f8c`) & `FRepLayout` (`0x30e52d0`, `0x30e6570`): `bHasRepLayout` (1 bit), `bIsActor` (1 bit); server→client subobjects write `SubObjectGUID` followed by `bStablyNamed` (1 bit) — when `bStablyNamed=0` (dynamically created subobjects such as `ATR_Movement`), followed by `bDeleteSubObject=0` (1 bit), `SubObjectClassGUID`, and `bOuterIsActor` (1 bit, plus `OuterGUID` if `0`); client→server subobjects omit `bStablyNamed` and may inline-export unmapped stably-named subobjects via `GUID=1` (`FNetworkGUID::GetDefault()`) + `ExportFlags` + `OuterGUID` + `Path` + optional `uint32` checksum (observed live for `TransitionScreen`); followed by `SerializeIntPacked(payloadBits)` and payload. `FRepLayout` payloads start with `bDoChecksum=0`, repeated `(SerializeIntPacked(RelativeHandle), ValueBits)`, terminated by handle `0`. Dynamic arrays (`REPCMD_DynamicArray` at `0x30e6570`) write `uint16 ArrayNum`, repeated `(SerializeIntPacked(1-based Index), ElementValue)`, and terminator `0`.
        - Verified Switch `v1.2.2.0` 1-based `FRepLayout` handles:
          - `AActor` (`1..15`; `ENetRole` serialized as **3 bits** via `FByteProperty::NetSerializeItem` at `0x42ae48` because `EngineNetVer 42 > 16` uses `64 - clz(ROLE_MAX=4) = 3`; `12=ReplicatedMovement` uses `FRepMovement::NetSerialize` at `0x2bb73d0`: 4-bit flags `bSimulatedPhysicSleep|bRepPhysics|bRepServerFrame|bRepServerPhysicsHandle`, `Location` via `ReadPackedVector<1>`, `Rotation` via `FRotator::SerializeCompressed` at `0x164c88`, `LinearVelocity` via `ReadPackedVector<1>`, and 1-bit `bRepAcceleration` for `EngineNetVer >= 35`), `AGameStateBase` (`16..20`), `AController` (`16..17`), `APlayerState` (`16..26`, `UniqueId` uses `0xF8 "SPICEWOOD" "<uuid>"` via `0x2eaece0`, or `0x03` empty), `APawn` (`16=RemoteViewPitch16`, `17=RemoteViewPitch`, `18=PlayerState`, `19=Controller`), `ACharacter` (`20..27=ReplicatedBasedMovement` without custom NetSerializer, `34=ReplicatedMovementMode` 8-bit `FByteProperty`).
          - `UActorComponent` (`1=bIsActive`, `2=bReplicates`), `UGameplayTasksComponent` (`3=SimulatedTasks`), `UAbilitySystemComponent` (`6=OwnerActor`, `7=AvatarActor`, `8=ActivatableAbilities` `FGameplayAbilitySpecContainer` CustomDelta, `14=MinimalReplicationTags`, `15=SpawnedAttributes` `TArray<UAttributeSet*>`, `16=ReplicatedLooseTags`, `17=ReplicatedPredictionKeyMap`), `USWAbilitySystemComponent` (`21=HasSpawned` at `0x12c1`, `22=SWReplicatedTags`, `23=SWAbilitySpecs.Items`, `24=SWAbilitySpecs.Owner`). `FMinimalReplicationTagCountMap::NetSerialize` (`0x3b94f80`) writes a 10-bit tag count (`DefaultGame.ini` `MinimalReplicationTagCountBits=10`) followed by `FGameplayTag::NetSerialize_Packed` (`0x25b3404`: `bFast=0`, `bDyn=0`, `FName` with `bHardcoded=0`, `FString`, `int32(0)`). `FGameplayTagContainer::NetSerialize` (`0x25b3130`, `DefaultGameplayTags.ini` `NumBitsForContainerSize=6`) writes 1-bit `bEmpty`, else 6-bit count + packed tags.
          - `APlayerCharacter` (`49=LookAtActor`, `50=WorldState`, `51=StateUI`, `52=mLoadedType` 2-bit enum `0=NotLoaded, 1=LoadedIntroReady, 2=LoadedHot` via `0x42ae48`, after `bIsCrouched=32`, `bProxyIsJumpForceApplied=33`, `ReplicatedMovementMode=34`, and `ACharacter::RepRootMotion` 12-handle expansion `37..48`).
          - `UInventoryManagerComponent` (`/Script/InventorySystem.InventoryManagerComponent`, dynamic ServerComponent subobject from `DT_PlayerDefinition.json`, `MaxNetFieldIndex=11`): `FieldNetIndex=2` CustomDelta `ReplicatedItems` (`FSlotEntryContainerReplicated`, `FFastArraySerializer` of `FSlotEntry` -> `FInventoryEntry::NetSerialize` `0x5209524` -> `FItemData::NetSerialize` `0x4530684` + `FItemProgression::NetSerialize` `0x45abb60`).
          - `USWAbilitySystemComponent` `FClassNetCache` (`MaxNetFieldIndex=60`): `7=ActivatableAbilities` CustomDelta (`FGameplayAbilitySpecContainer::NetDeltaSerialize` `0x3aad218` + `ReadDeltaHeader` `0x33919b0`), `18=ClientActivateAbilitySucceed(Handle, FPredictionKey 0x3b972b0)`, `46=ServerSetReplicatedTargetData`, `49=ServerTryActivateAbility`, `50=ServerTryActivateAbilityWithEventData` (carries `FGameplayEventData` `0x8e41890` + `FGameplayAbilityTargetDataHandle::NetSerialize` `0x3b3ed80` + `FSWGameplayEventData::NetSerialize` `0x4553170` with `uint64 SessionUID` for `UGA_ItemEquip` `0x52219d8`).
          - `/Script/SpicewoodGAS.ATR_Movement` (inherits `USWAttributeSet` → `UAttributeSet` with 0 parent `CPF_Net` props; `0x92202f0..0x9220378`): 18 `FGameplayAttributeData` fields (`BaseValue`, `CurrentValue` float32 pairs, handles `1..36`): `1..2=MovementSpeed` (default `700.0`), `3..4=MovementSpeedMultiplier` (`1.0`), `5..6=MovementFriction` (`1.0`), `7..8=MovementFrictionMultiplier` (`1.0`), `9..10=MovementRotation` (`1.0`), `11..12=MovementRotationMultiplier` (`1.0`), `13..14=MovementGravity` (`1.2`), `15..16=GravityScale` (`1.0`), `17..18=AirControl` (`0.2`). Required because `UDungeonsCharacterMovementComponent` (`0x54fc5fc`, `0x54fc72c`) derives `MaxWalkSpeed`, `GroundFriction`, `RotationRate`, and `GravityScale` from `ATR_Movement` on `AbilitySystem`.
        - Verified Switch `v1.2.2.0` `FClassNetCache` RPC field indices (`bHasRepLayout=0`):
          - `BP_GameplayPlayerController_C` (`MaxNetFieldIndex <= 128`, 7 bits): `41=ClientRestart(APawn*)`, `52=ClientSetViewTarget`, `68=ServerAcknowledgePossession(APawn*)`, `76=ServerNotifyLoadedWorld`, `80=ServerSetSpectatorLocation`, `82=ServerShortTimeout`, `86=ServerUpdateCamera`, `87=ServerUpdateLevelVisibility`, `88=ServerUpdateMultipleLevelsVisibility`, `107=ServerSetNetConnectionSpeed(int32)`.
          - `BP_PlayerCharacter_C` (`MaxNetFieldIndex <= 64`, 6 bits): `25=ClientAckGoodMove(float)`, `32=ClientMoveResponsePacked(FCharacterMoveResponsePackedBits)`, `41=ServerMovePacked(FCharacterServerMovePackedBits)`, `52=Server_PlayerInMenu()`, `53=Server_PlayerOutDialogue()`, `54=Server_PlayerOutMenu()`, `55=SetReadyToPlayInternal()`.
        - `ServerMovePacked` (`0x26c3504` → `0x29e3b88` → `0x29e3dbc`): 1-bit param present, `SerializeIntPacked(NumBits)`, then `NewMoveData` (`float32 TimeStamp`, `FVector_NetQuantize10 Acceleration` via `0x27108e0`, `FVector_NetQuantize100 Location` via `0x2710ab0`, `FRotator::SerializeCompressedShort` via `0x1651a4`, optional `uint8 CompressedMoveFlags`, optional `MovementBase` NetGUID, optional `MovementBaseBoneName` FName, optional `uint8 MovementMode` defaulting to `1=MOVE_Walking`).
        - `ClientMoveResponsePacked` (`FieldNetIndex=32`, `0x2968e44` → `0x29e6004` → `FCharacterMoveResponseDataContainer::Serialize` `0x29e6534`): 1-bit param present, `SerializeIntPacked(NumBits)`, inner bitstream starting with `bGoodMove` (1 bit) + `float32 TimeStamp`; when `bGoodMove=0`, followed by `bHasBase`, `bHasRotation`, `bRootMotionMontageCorrection`, `bRootMotionSourceCorrection` (4 bits), `NewLocation` and `NewVelocity` (each 3×`float64` via `FVector::NetSerialize` `0x16e638` at `EngineNetVer=42`), `bHasAngularVelocity`, `bHasBaseObject`, `bHasBaseBoneName`, optional non-default `MovementMode` (`1` + `uint8`, else `0` for `MOVE_Walking`), `bHasBaseRelativePosition`, and `bServerHasBaseComponent`.
        - After `NMT_Join`, the Clean-Room server opens `ActorChannel`s (`ChIndex >= 4`, skipping UE 5.6 static channels `0=Control`, `1=Voice`, `2=DataStream`) for `Default__SpicewoodGASGameState` (`GameModeClass=BP_DungeonsGameMode_NoGameFlow_C`), `Default__BasePlayerState`, `Default__BP_GameplayPlayerController_C`, and `Default__BP_AlexCharacter_C` (`/Game/Actors/Characters/Player/Alex/BP_AlexCharacter`, the concrete subclass of `BP_PlayerCharacter_C` referenced by `ADungeonsGameMode` `0x549bd18` and `DT_PlayerDefinition.json`, with `field_950=FName("SW.Player")` in `OnActorChannelOpen` and `mLoadedType=LoadedHot` handle `52`) spawned on Overworld Camp terrain (`SW.TeleportPoint.Camp.Start` raised `+100 cm`: `(-267120, -12790, 6392)`, `ReplicatedMovementMode=MOVE_Walking`, omitting `ReplicatedMovement` on the owning `AutonomousProxy` Hero per UE 5.6 `COND_SimulatedOrPhysics` so `Owner`/`Role`/`PlayerState`/`Controller` always replicate cleanly), replicates `Controller.Pawn`, sends `ClientRestart(heroGUID)`, initializes `BP_AlexCharacter_C.AbilitySystem` (`OwnerActor`/`AvatarActor`, `HasSpawned=true` handle `21`, and initial `SW.State.Life.Alive`), replicates all 16 player `UATR_*` dynamic `UAttributeSet` subobjects (`ATR_Health`, `ATR_Soul`, `ATR_XP`, `ATR_Currency`, `ATR_RangedAttack`, `ATR_Movement`, `ATR_MeleeAttack`, `ATR_ItemPower`, `ATR_Jump`, `ATR_Damage`, `ATR_Artifact`, `ATR_MerchantInfo`, `ATR_Resistance`, `ATR_Loot`, `ATR_ThreatLevel`, `ATR_Throwable`) bound into `AbilitySystem.SpawnedAttributes` (`RepASCSpawnedAttributes=15`, per-peer even NetGUID stride `64` starting at `4 + slot*64`) so Health, Souls, XP/Level/EnchantmentPoints, Emeralds/SpringStones, Arrows, Movement, and ItemPower are live and server-authoritative, replicates core `ActivatableAbilities` (`FieldNetIndex=7`, `MaxIndex+1=61`) together with `USWAbilitySystemComponent::SWAbilitySpecs` (`RepASCSWAbilitySpecsItems=23` as a flat 5-handle-per-element `FRepLayout::ReceiveProperties_r` `0x30e7830` dynamic array mapping each spec handle to its `/Game/Spicewood/SWTypeSystemPackage` `SW_Player_Ability<N>` `UAbilityDefinitionExtended` object from `DT_PlayerDefinition.json` plus `RepASCSWAbilitySpecsOwner=24`, so client-side `UGA_ItemEquip::SendEvent` `0x5222f00`, `UGA_Artifact`, `UGA_HealthPotion`, and `UGA_Roll` resolve their `SpecificKeyValues` and audio tags) and spawns `UInventoryManagerComponent` (`FieldNetIndex=2`, `MaxIndex+1=12`, handling client RPCs `8=Server_MarkCategoryAsViewed`, `9=Server_TryDisenchantItem`, `10=Server_TrySalvageItems`) with its initial `ReplicatedItems` CustomDelta block inside `BP_AlexCharacter_C`'s initial `Open=1` ActorChannel bunch (loaded from persisted `spicewood.characters.character_data["openpakState"]` or starter gear for new heroes, and replicated onto remote co-op `RoleSimulatedProxy` Heroes so party members see live 3D weapon/armor swaps; pre-exporting `BP_AlexCharacter_C` and `UInventoryManagerComponent` NetGUIDs on the already-open `PlayerState` channel so the Hero open bunch has `HasPackageMapExports=0` and splits/reassembles cleanly; because `HasActorBegunPlay()` is still false when `ReadContentBlockHeader` calls `OnSubobjectCreatedFromReplication` → `RegisterComponent()`, `UInventoryManagerComponent::BeginPlay` (`0x524b338` → `0x52487d0` → `0x525bca0`) is deferred until `Hero->PostNetInit()` AFTER `ReplicatedItems` populates equipped gear—`SW.ItemSlot.Equipment.MeleeWeapon`, `RangedWeapon`, `Armor.Chest`, `Artifact.Slot1` (`Slot0` is the Potion slot)—and bag items with IEEE 754 `float32` `ItemPower` at `FItemData+0x5c/+0x60`, preventing `BeginPlay` from pre-inserting empty `ReplicationID=-1` equipment slots ahead of replicated slots in `FindSlot` (`0x524a9e0`) and letting `UEquipmentDisplayComponent` (`0x522f4b0`) attach 3D weapon/armor meshes on initial `BeginPlay`; re-synced alongside `ActivatableAbilities`, `SWAbilitySpecs`, and core `UATR_*` attributes after `CompletedInitialTransitions` once `SWUI` `UIF_Store` listeners are bound) using standalone non-partial NetGUID export bunches before split payloads (per `UChannel::ReceivedNextBunch` `0x2b17270`, which skips `AppendDataFromChecked` on `PartialInitial` bunches with `bHasPackageMapExports=1`) and UE 5.6 CustomDelta `FFastArraySerializer` framing (`FRepLayout::ReceiveCustomDeltaProperty` `0x30eaca4` leading 1-bit `bSupportsFastArrayDeltaStructSerialization=0` so both `FGameplayAbilitySpecContainer::NetDeltaSerialize` `0x3aad218` and `FSlotEntryContainerReplicated::NetDeltaSerialize` `0x5209d80` stay on Path B despite `FFastArraySerializer` ctor `0x109c424` setting `DeltaFlags=2`, reading `ReadDeltaHeader` `0x33919b0`/`0x4542e80` + `ElementID` + `INetSerializeCB::NetSerializeStruct` `0x2b32e10` → `0x30e55a0` + `0x30ee5b0` flat sequential fields; `FRepLayout::ReceiveProperties` `0x30e7428` also enforces strictly ascending 1-based handles, guarded by `ue5.RepWriter`), handles `AbilitySystem` `ServerTryActivateAbility` (`49`/`50`) -> `ClientActivateAbilitySucceed` (`18`) (plus `ClientEndAbility` `21` with `FGameplayAbilityActivationInfo` for instant server-completed abilities `GA_ItemEquip`/`GA_ItemSeen`/`GA_ItemFavourite` so repeated equips/unequips re-trigger immediately) — including authoritative `GA_ItemEquip` (`0x52219d8` -> `sub_52225d4`) equip/unequip via `FGameplayEventData` (1 top-level `bHasData` bit + 10 flat sequential fields via `FRepLayout::SerializeProperties_r` `0x30e55a0`, ending in `FGameplayAbilityTargetDataHandle::NetSerialize` `0x3b3ed20`: `uint8 UniqueId` + `uint8 DataNum` + `uint8 StructIndex` via `0x3b37130` + `FSWGameplayEventData::NetSerialize` `0x4553170` `uint64 SessionUID`), `GA_HealthPotion` (60% HP heal + 20s cooldown), `GA_Artifact` (soul cost + Totem of Regeneration party heal / Rallying Horn burst), `GA_PlayerRangedAttack` (arrow consumption), and `Server_TrySalvageItems` (`fieldIdx=10`, awarding Emeralds) with live `ReplicatedItems`/`UATR_*` re-sync, co-op broadcast, and PostgreSQL persistence under `character_data["openpakState"]` — waits for `ServerAcknowledgePossession` (with a 75s safety fallback), then toggles `SW.State.TransitionScreenRequested` and `SW.State.Movement.Immovable` `1 → 0` on `AbilitySystem.ReplicatedLooseTags` while keeping `SW.State.Life.Alive` active (`SW.State.TransitionScreenRequested` 1→0 drives `UTransitionScreenComponent` → `WorldTransitionEnd` → `SWUIViewport::RemoveLoadingScreen`; `SW.State.Movement.Immovable` 1→0 drives `APlayerCharacter::UpdateInputStateFromTagChange` at `0x54bfd94` → `SW.StateTree.Event.EnableAllInput` on `PC->InputStateMachine`; `SW.State.Life.Alive` satisfies `APlayerCharacter::IsAllowedToPerformAction` at `0x54c368c`), holds the Hero at Camp spawn via `ClientMoveResponsePacked` (`MOVE_Flying`) for 5.5s after `ServerUpdateMultipleLevelsVisibility` so World Partition collision cells finish streaming underneath the StreamingSource before releasing to `MOVE_Walking` (with void-fall recovery below `Z=5800`), decodes `ServerMovePacked` to ack via `ClientAckGoodMove` and broadcast unreliable `ReplicatedMovement` + `ReplicatedMovementMode` to party members (`RoleSimulatedProxy`), and ticks `ReplicatedWorldTimeSecondsDouble` plus passive soul/arrow/potion regeneration every 2s.
        - A 10 Hz authoritative PvE simulation (`mobs.go`, `combat.go`, `loot.go`, `drops.go`, `projectiles.go`, `cues.go`, `npcs.go`, `quest_runner.go`, `areas.go`, `vendors.go`, `quests.go`) pre-exports all world Blueprint packages + CDOs on `gsCh` at `t=0` (dynamically chunked `<= 3200` bits per export bunch so `HasPackageMapExports=1` bunches are never split across `PartialInitial` fragments per `UChannel::ReceivedNextBunch` `0x2b17270`) so UE 5.6 `FNetGUIDCache::GetObjectFromNetGUID` (`0x2eb4100` → `StartAsyncLoadingPackage` `0x2ebb6b0`) finishes `.ucas` async loading during the loading screen, then spawns on streamed terrain (`ensureWorldEntitiesSpawned`):
          - `BP_QuestRunner_C` (`/Game/Spicewood/Quests/BP_QuestRunner`, inherits `/Script/Dungeons.QuestRunner` `0x54609c0`, dynamic NetGUID `3000`, `MaxNetFieldIndex=15`) replicating all 44 `DT_QuestLibraries.json` quests (`0..43`) in `ReplicatedQuests` (`FieldNetIndex=10`, `FQuestReplicationItem::NetSerialize` `0x54742cc`: 8-bit `QuestIdIndex`, 3-bit `EQuestState`, 2×1-bit flags, 4-bit count), all 926 post-order goal/task nodes (`0..925`, `sub_48a4420` + `sub_48a3040` + `sub_48a2210` appending children before parent into `QuestDataCache::TaskIds` `+0x918`) in `ReplicatedTasks` (`FieldNetIndex=11`, `FTaskReplicationItem::NetSerialize` `0x5481620`: 11-bit global `TaskIdIndex`, 7-bit `CompletedTaskCount`, 2-bit `EQuestTaskState`, 2×1-bit flags, 5-bit count) so `AQuestRunner::BeginPlay` (`0x5553774`) and `CheckTasksReplicated` (`0x55545d0`) fire `OnAllReplicated` (`0x5557660`, setting `bAllReplicated` `+0x9c8 = 1`), and `PlayerFocusedQuests` (`Handle 18`, `TArray<FFocusedQuestData>` `0x94ecfc8..0x94ed050`: `WeakObjectPtr<APlayerState>` GUID + `FString` `QuestId`) sent strictly **after** `ReplicatedQuests` and `ReplicatedTasks` (never in `Open=1`, because `OnRep_PlayerFocusedQuests` `0x5557830` sets `bHasAppliedInitialFocus` `+0x940 = 1` even when `FocusQuest` `0x555ad00` aborts early on `bAllReplicated == 0`) so the Switch HUD quest tracker displays real `DT_QuestLibraries.json` quests (`CA00`, `CA02`, `CA01`, `PLa2_S15_A`, `FOa1_S10_A`, `DEa1_S12_A`).
          - Reliable `GameplayCue` multicast VFX/SFX via `USWAbilitySystemComponent::Multicast_ExecuteReliableGameplayCue` (`FieldNetIndex=59`, `0x90e4628`) + `FGameplayCueParameters::NetSerialize` (`0x3b94670`: 12-bit `RepBits`, `AggregatedSourceTags`, `AggregatedTargetTags`, `RawMagnitude`, `FVector_NetQuantize10` `Location`, `Instigator`) driving death bursts (`GameplayCue.SW.Death.Generic`), Creeper explosions (`GameplayCue.SW.Explosion.Creeper`), potion/artifact/ripple VFX, pot breaks, and pickup chimes.
          - Friendly Camp & Town NPCs from `DT_NPCDefinition.json` & `DT_MerchantLocationsDefinition.json` (`BP_Villager_Old_Blacksmith_C`, `BP_Villager_Enchantsmith_C`, `BP_Villager_Merchant_C`, `BP_CA01_TownQuestGiver_C`), interactive `SWASCChestActor` / `SWASCActor` chests & smashable pots (`BP_WoodenChest_C`, `BP_FancyChest_C`, `BP_EndChest_C`, `BP_EmeraldPotSmall_C`, `BP_SpringStonePotSmall_C`, no `OnActorChannelOpen` tail, bound `ASC` subobject, and `RepLootActorUnlocked=18`), physical 3D ground drops (`BP_Emerald_C`, `BP_Soul_C`, `BP_SpringStone_C`, inheriting `/Script/SWCoreGameplay.GearActor` `0x9080340` whose `OnActorChannelOpen` slot 146 is no-op `0x1090`, with proximity pickup), and physical 3D flying projectiles (`BP_BowArrow_C`, `BP_CrossbowDefault_Arrow_C`, `BP_Skeleton_Arrow_C`, `BP_SpiderWebProj_C`, `BP_Pillager_Arrow_C`, `BP_SoulOrbProjectile_C`, inheriting `/Script/Dungeons.Arrow` `0x949c710` whose `OnActorChannelOpen` slot 146 is no-op `0x1090`, with initial `HasLocation`/`HasVelocity` and 10 Hz movement updates).
          - `AMobCharacter` enemies & multi-phase Bosses (`BP_Zombie_C`, `BP_Skeleton_C`, `BP_Creeper_C`, `BP_Spider_C`, `BP_SlimeLarge_C`, `BP_Vindicator_C`, `BP_Pillager_C`, `BP_Witch_C`, `BP_Enderman_C`, `BP_SkeletonVanguard_C`, `BP_Geomancer_C`, `BP_Monstrosity_RedStone_C`, `BP_Monstrosity_Moss_C`, `BP_Illager_SupremeEvoker_C`, `BP_SoulConstruct_C`) across 9 verified Overworld biomes (`SW.Area.Camp`, `Town`, `Plains.A1`, `Plains.A2`, `Forest.A1`, `Desert.A1`, `Desert.A1.FortHalls`, `Meadow.A1`, `Carapace.A1`), resolving melee/heavy/ranged/artifact combat, Creeper explosions, Boss Phase 2 enrage + minion summons, co-op `GA_ReviveDownedAlly`, shared co-op XP/Souls/Emeralds, Town Blacksmith/Enchantsmith/Merchant flows, account-level `openpakState` PostgreSQL persistence across reboots, and seamless `RequestGameSession` party recovery after restarts.
