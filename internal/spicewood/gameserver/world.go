package gameserver

import (
	"time"

	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

// Fixed odd NetGUIDs for Switch v1.2.2.0 Spicewood Overworld static objects
// (packages, classes, and CDOs). Static NetGUIDs MUST be odd and >= 3 (1 is
// UE5's FNetworkGUID::GetDefault() sentinel).
const (
	guidPkgSpicewoodGAS         uint64 = 3
	guidCDOSpicewoodGASGameStat uint64 = 5
	guidPkgGameModeBP           uint64 = 7
	guidClassGameModeBP         uint64 = 9
	guidPkgSWPlayerState        uint64 = 11
	guidCDOBasePlayerState      uint64 = 13
	guidPkgPCBP                 uint64 = 15
	guidCDOPCBP                 uint64 = 17
	guidPkgHeroBP               uint64 = 19
	guidCDOHeroBP               uint64 = 21

	// Dynamic even NetGUID for the shared session GameState.
	guidGameState uint64 = 2

	// Max payload bits per packet before splitting into partial bunches
	// (512 bytes keeps total UDP packet well below MaxPacket=1024).
	maxBunchPayloadBits = 4096

	// Periodic GameState world-time update interval (also serves as keepalive).
	worldTickInterval = 2 * time.Second
)

var staticNetGUIDDefs = map[uint64]ue5.NetGUIDExport{
	guidPkgSpicewoodGAS:         {GUID: guidPkgSpicewoodGAS, OuterGUID: 0, Path: "/Script/SpicewoodGAS"},
	guidCDOSpicewoodGASGameStat: {GUID: guidCDOSpicewoodGASGameStat, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__SpicewoodGASGameState"},
	guidPkgGameModeBP:           {GUID: guidPkgGameModeBP, OuterGUID: 0, Path: "/Game/GameModes/Ingame/BP_DungeonsGameMode_NoGameFlow"},
	guidClassGameModeBP:         {GUID: guidClassGameModeBP, OuterGUID: guidPkgGameModeBP, Path: "BP_DungeonsGameMode_NoGameFlow_C"},
	guidPkgSWPlayerState:        {GUID: guidPkgSWPlayerState, OuterGUID: 0, Path: "/Script/SWPlayerState"},
	guidCDOBasePlayerState:      {GUID: guidCDOBasePlayerState, OuterGUID: guidPkgSWPlayerState, Path: "Default__BasePlayerState"},
	guidPkgPCBP:                 {GUID: guidPkgPCBP, OuterGUID: 0, Path: "/Game/GameModes/Ingame/BP_GameplayPlayerController"},
	guidCDOPCBP:                 {GUID: guidCDOPCBP, OuterGUID: guidPkgPCBP, Path: "Default__BP_GameplayPlayerController_C"},
	guidPkgHeroBP:               {GUID: guidPkgHeroBP, OuterGUID: 0, Path: "/Game/Actors/Characters/Player/BP_PlayerCharacter"},
	guidCDOHeroBP:               {GUID: guidCDOHeroBP, OuterGUID: guidPkgHeroBP, Path: "Default__BP_PlayerCharacter_C"},
}

// collectExportsLocked returns any static NetGUID exports from want (preserving
// parent-before-child order) that have not yet been exported to peer.
func (p *cleanPeer) collectExportsLocked(want ...uint64) []ue5.NetGUIDExport {
	var out []ue5.NetGUIDExport
	for _, g := range want {
		if p.exportedGUIDs[g] {
			continue
		}
		if def, ok := staticNetGUIDDefs[g]; ok {
			p.exportedGUIDs[g] = true
			out = append(out, def)
		}
	}
	return out
}

func (p *cleanPeer) allocActorChannelLocked(actorGUID uint64) uint32 {
	if ch, ok := p.actorChByGUID[actorGUID]; ok {
		return ch
	}
	ch := p.nextActorCh
	p.nextActorCh++
	p.actorChByGUID[actorGUID] = ch
	p.actorGUIDByCh[ch] = actorGUID
	return ch
}

func (p *cleanPeer) nextChSeqLocked(chIndex uint32) uint32 {
	seq, ok := p.chOutSeq[chIndex]
	if !ok {
		seq = p.initOutChSeq
	}
	p.chOutSeq[chIndex] = (seq + 1) % ue5.MaxChSequence
	return seq
}

// sendBunch sends b (automatically splitting into partial bunches if needed)
// to peer with consecutive packet and channel sequence numbers.
func (s *session) sendBunch(peer *cleanPeer, b *ue5.Bunch) {
	parts := ue5.SplitBunch(b, maxBunchPayloadBits)
	// If SplitBunch generated extra partial chunks, advance peer.chOutSeq by len(parts)-1.
	if len(parts) > 1 {
		s.mu.Lock()
		peer.chOutSeq[b.ChIndex] = (b.ChSequence + uint32(len(parts))) % ue5.MaxChSequence
		s.mu.Unlock()
	}
	for _, part := range parts {
		s.mu.Lock()
		peer.outSeq = (peer.outSeq + 1) & ue5.PacketSeqMask
		seq := peer.outSeq
		acked := peer.inSeq
		hist := peer.inHistory
		if hist == 0 {
			hist = 1
		}
		sessID := peer.sessionID
		clientID := peer.clientID
		s.mu.Unlock()

		raw := ue5.MarshalGamePacket(ue5.PacketHeader{
			SessionID: sessID,
			ClientID:  clientID,
			Seq:       seq,
			AckedSeq:  acked,
			History:   hist,
			HistWords: 1,
		}, part)
		_, _ = s.conn.WriteToUDPAddrPort(raw, peer.addr)
		s.observe("s2c", peer.addr.String(), raw, false, nil, nil, nil, 1)
	}
}

// resolveDisplayName looks up the player's party display name if available.
func (s *session) resolveDisplayName(primaryUserID, partyUserID string) string {
	if s.broker.cfg.PartyLookup != nil {
		if party := s.broker.cfg.PartyLookup(s.partyID); party != nil {
			for _, m := range party.PartyMembers {
				if (primaryUserID != "" && (m.ProfileID == primaryUserID || m.UserID == primaryUserID || m.ID == primaryUserID)) ||
					(partyUserID != "" && (m.ID == partyUserID || m.ProfileID == partyUserID)) {
					if m.ProfileNames.PublisherName != "" {
						return m.ProfileNames.PublisherName
					}
					if m.ProfileNames.PlatformName != "" {
						return m.ProfileNames.PlatformName
					}
					if m.ProfileNames.MSAName != "" {
						return m.ProfileNames.MSAName
					}
				}
			}
		}
	}
	return "Hero"
}

// spawnPlayerInWorld replicates the Overworld SpicewoodGASGameState, the
// joining player's BasePlayerState, BP_GameplayPlayerController_C, and
// BP_PlayerCharacter_C, binds Pawn possession, and cross-replicates any other
// already-joined party members.
func (s *session) spawnPlayerInWorld(peer *cleanPeer) {
	s.mu.Lock()
	if peer.worldSpawned {
		s.mu.Unlock()
		return
	}
	peer.worldSpawned = true
	slot := s.nextSlot
	s.nextSlot++
	peer.slotIdx = slot
	peer.playerID = int32(slot + 1)
	peer.playerStateGUID = uint64(4 + slot*6)
	peer.controllerGUID = uint64(6 + slot*6)
	peer.heroGUID = uint64(8 + slot*6)
	peer.spawnPos = ue5.Vec3{X: float64(slot) * 150, Y: 0, Z: 200}
	if peer.displayName == "" {
		peer.displayName = s.resolveDisplayName(peer.primaryUserID, peer.partyUserID)
	}
	elapsed := time.Since(s.startedAt).Seconds()

	// Snapshot existing joined peers for multiplayer cross-replication.
	var others []*cleanPeer
	for _, o := range s.peers {
		if o != peer && o.worldSpawned {
			others = append(others, o)
		}
	}

	// 1. Open SpicewoodGASGameState (shared actor NetGUID 2).
	gsCh := peer.allocActorChannelLocked(guidGameState)
	gsSeq := peer.nextChSeqLocked(gsCh)
	gsExports := peer.collectExportsLocked(
		guidPkgSpicewoodGAS, guidCDOSpicewoodGASGameStat,
		guidPkgGameModeBP, guidClassGameModeBP,
	)

	// 2. Open own BasePlayerState.
	psCh := peer.allocActorChannelLocked(peer.playerStateGUID)
	psSeq := peer.nextChSeqLocked(psCh)
	psExports := peer.collectExportsLocked(guidPkgSWPlayerState, guidCDOBasePlayerState)

	// 3. Open own BP_GameplayPlayerController_C (with NetPlayerIndex=0 tail).
	pcCh := peer.allocActorChannelLocked(peer.controllerGUID)
	pcSeq := peer.nextChSeqLocked(pcCh)
	pcExports := peer.collectExportsLocked(guidPkgPCBP, guidCDOPCBP)

	// 4. Open own BP_PlayerCharacter_C (Hero) owned by PC.
	heroCh := peer.allocActorChannelLocked(peer.heroGUID)
	heroSeq := peer.nextChSeqLocked(heroCh)
	heroExports := peer.collectExportsLocked(guidPkgHeroBP, guidCDOHeroBP)

	// 5. Follow-up update on PC setting Pawn = heroGUID to trigger OnRep_Pawn.
	pcPossessSeq := peer.nextChSeqLocked(pcCh)

	psGUID := peer.playerStateGUID
	pcGUID := peer.controllerGUID
	heroGUID := peer.heroGUID
	playerID := peer.playerID
	uid := peer.primaryUserID
	name := peer.displayName
	pos := peer.spawnPos
	s.mu.Unlock()

	// Build & send 1: SpicewoodGASGameState
	gsRep := ue5.NewRepWriter()
	gsRep.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	gsRep.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	gsRep.WriteObjectGUID(ue5.RepGameStateGameModeClass, guidClassGameModeBP)
	gsRep.WriteBool(ue5.RepGameStateReplicatedHasBegun, true)
	gsRep.WriteFloat32(ue5.RepGameStateWorldTimeSeconds, float32(elapsed))
	gsRep.WriteFloat64(ue5.RepGameStateWorldTimeSecondsDbl, elapsed)
	gsData, gsBits := gsRep.Finish()
	s.sendBunch(peer, ue5.BuildActorOpenBunch(gsCh, gsSeq, gsExports, ue5.NewActorParams{
		ActorGUID:     guidGameState,
		ArchetypeGUID: guidCDOSpicewoodGASGameStat,
		LevelGUID:     0,
	}, gsData, gsBits))

	// Build & send 2: BasePlayerState
	psRep := ue5.NewRepWriter()
	psRep.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	psRep.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	psRep.WriteInt32(ue5.RepPlayerStatePlayerID, playerID)
	if uid != "" {
		psRep.WriteUniqueNetIDRepl(ue5.RepPlayerStateUniqueID, "SPICEWOOD", uid)
	}
	psRep.WriteFString(ue5.RepPlayerStatePlayerNamePrivate, name)
	psData, psBits := psRep.Finish()
	s.sendBunch(peer, ue5.BuildActorOpenBunch(psCh, psSeq, psExports, ue5.NewActorParams{
		ActorGUID:     psGUID,
		ArchetypeGUID: guidCDOBasePlayerState,
		LevelGUID:     0,
	}, psData, psBits))

	// Build & send 3: BP_GameplayPlayerController_C
	pcRep := ue5.NewRepWriter()
	pcRep.WriteRole(ue5.RepActorRemoteRole, ue5.RoleAutonomousProxy)
	pcRep.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	pcRep.WriteObjectGUID(ue5.RepControllerPlayerState, psGUID)
	pcData, pcBits := pcRep.Finish()
	s.sendBunch(peer, ue5.BuildActorOpenBunch(pcCh, pcSeq, pcExports, ue5.NewActorParams{
		ActorGUID:       pcGUID,
		ArchetypeGUID:   guidCDOPCBP,
		LevelGUID:       0,
		ChannelOpenTail: []byte{0, 0, 0, 0, 0}, // APlayerController::OnActorChannelOpen (0x30396d0): uint8 NetPlayerIndex=0 + uint32 (EngineNetVer 42 >= 41)
	}, pcData, pcBits))

	// Build & send 4: BP_PlayerCharacter_C (Hero)
	heroRep := ue5.NewRepWriter()
	heroRep.WriteBool(ue5.RepActorReplicateMovement, true)
	heroRep.WriteRole(ue5.RepActorRemoteRole, ue5.RoleAutonomousProxy)
	heroRep.WriteObjectGUID(ue5.RepActorOwner, pcGUID)
	heroRep.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	heroRep.WriteObjectGUID(ue5.RepPawnPlayerState, psGUID)
	heroRep.WriteObjectGUID(ue5.RepPawnController, pcGUID)
	heroData, heroBits := heroRep.Finish()
	s.sendBunch(peer, ue5.BuildActorOpenBunch(heroCh, heroSeq, heroExports, ue5.NewActorParams{
		ActorGUID:     heroGUID,
		ArchetypeGUID: guidCDOHeroBP,
		LevelGUID:     0,
		HasLocation:   true,
		Location:      pos,
	}, heroData, heroBits))

	// Build & send 5: Possess Hero on BP_GameplayPlayerController_C
	possessRep := ue5.NewRepWriter()
	possessRep.WriteObjectGUID(ue5.RepControllerPawn, heroGUID)
	possessData, possessBits := possessRep.Finish()
	s.sendBunch(peer, ue5.BuildActorUpdateBunch(pcCh, pcPossessSeq, nil, possessData, possessBits))

	s.broker.log.Info("spicewood overworld actors spawned",
		"party", s.partyID, "user", uid, "name", name, "playerId", playerID,
		"gsCh", gsCh, "psCh", psCh, "pcCh", pcCh, "heroCh", heroCh)

	// Cross-replicate simulated proxies between existing party members and this peer.
	for _, other := range others {
		s.replicateRemotePlayer(peer, other)
		s.replicateRemotePlayer(other, peer)
	}
}

// replicateRemotePlayer spawns src's BasePlayerState and BP_PlayerCharacter_C
// as RoleSimulatedProxy actors on dst.
func (s *session) replicateRemotePlayer(dst, src *cleanPeer) {
	s.mu.Lock()
	psGUID := src.playerStateGUID
	heroGUID := src.heroGUID
	playerID := src.playerID
	uid := src.primaryUserID
	name := src.displayName
	pos := src.spawnPos

	psCh := dst.allocActorChannelLocked(psGUID)
	psSeq := dst.nextChSeqLocked(psCh)
	psExports := dst.collectExportsLocked(guidPkgSWPlayerState, guidCDOBasePlayerState)

	heroCh := dst.allocActorChannelLocked(heroGUID)
	heroSeq := dst.nextChSeqLocked(heroCh)
	heroExports := dst.collectExportsLocked(guidPkgHeroBP, guidCDOHeroBP)
	s.mu.Unlock()

	psRep := ue5.NewRepWriter()
	psRep.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	psRep.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	psRep.WriteInt32(ue5.RepPlayerStatePlayerID, playerID)
	if uid != "" {
		psRep.WriteUniqueNetIDRepl(ue5.RepPlayerStateUniqueID, "SPICEWOOD", uid)
	}
	psRep.WriteFString(ue5.RepPlayerStatePlayerNamePrivate, name)
	psData, psBits := psRep.Finish()
	s.sendBunch(dst, ue5.BuildActorOpenBunch(psCh, psSeq, psExports, ue5.NewActorParams{
		ActorGUID:     psGUID,
		ArchetypeGUID: guidCDOBasePlayerState,
		LevelGUID:     0,
	}, psData, psBits))

	heroRep := ue5.NewRepWriter()
	heroRep.WriteBool(ue5.RepActorReplicateMovement, true)
	heroRep.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	heroRep.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	heroRep.WriteObjectGUID(ue5.RepPawnPlayerState, psGUID)
	heroData, heroBits := heroRep.Finish()
	s.sendBunch(dst, ue5.BuildActorOpenBunch(heroCh, heroSeq, heroExports, ue5.NewActorParams{
		ActorGUID:     heroGUID,
		ArchetypeGUID: guidCDOHeroBP,
		LevelGUID:     0,
		HasLocation:   true,
		Location:      pos,
	}, heroData, heroBits))
}

// runWorldTicker sends periodic GameState world-time updates to joined peers
// so UE 5.6 clients stay synchronized and never hit ConnectionTimeout.
func (s *session) runWorldTicker() {
	ticker := time.NewTicker(worldTickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case now := <-ticker.C:
			elapsed := now.Sub(s.startedAt).Seconds()
			s.mu.Lock()
			var targets []*cleanPeer
			for addr, p := range s.peers {
				if now.Sub(p.lastSeen) > 90*time.Second {
					delete(s.peers, addr)
					continue
				}
				if p.worldSpawned {
					targets = append(targets, p)
				}
			}
			s.mu.Unlock()

			if len(targets) == 0 {
				continue
			}
			rw := ue5.NewRepWriter()
			rw.WriteFloat32(ue5.RepGameStateWorldTimeSeconds, float32(elapsed))
			rw.WriteFloat64(ue5.RepGameStateWorldTimeSecondsDbl, elapsed)
			repData, repBits := rw.Finish()

			for _, p := range targets {
				s.mu.Lock()
				gsCh, ok := p.actorChByGUID[guidGameState]
				if !ok {
					s.mu.Unlock()
					continue
				}
				gsSeq := p.nextChSeqLocked(gsCh)
				s.mu.Unlock()
				s.sendBunch(p, ue5.BuildActorUpdateBunch(gsCh, gsSeq, nil, repData, repBits))
			}
		}
	}
}

// handleActorBunch processes incoming client->server ActorChannel bunches
// (e.g. ServerNotifyLoadedWorld, ServerAcknowledgePossession, ServerMovePacked).
func (s *session) handleActorBunch(peer *cleanPeer, b *ue5.Bunch) {
	s.mu.Lock()
	actorGUID := peer.actorGUIDByCh[b.ChIndex]
	uid := peer.primaryUserID
	s.mu.Unlock()

	blocks, err := ue5.ParseActorContentBlocks(b.Data, b.DataBits, b.HasPackageMapExports)
	if s.broker.cfg.Observer != nil {
		s.broker.log.Info("ue5 actor bunch c2s",
			"party", s.partyID, "user", uid,
			"ch", b.ChIndex, "actorGUID", actorGUID,
			"chSeq", b.ChSequence, "reliable", b.Reliable,
			"open", b.Open, "close", b.Close, "exports", b.HasPackageMapExports,
			"bits", b.DataBits, "blocks", len(blocks), "parseErr", err,
			"hex", hexPreview(b.Data))
		for i, blk := range blocks {
			s.broker.log.Info("ue5 actor content block c2s",
				"party", s.partyID, "ch", b.ChIndex, "actorGUID", actorGUID,
				"idx", i, "hasRep", blk.HasRepLayout, "isActor", blk.IsActor,
				"subGUID", blk.SubobjectGUID, "bits", blk.PayloadBits,
				"hex", hexPreview(blk.Payload), "ascii", asciiPreview(blk.Payload, 180))
		}
	} else {
		s.broker.log.Debug("ue5 actor bunch c2s",
			"party", s.partyID, "user", uid,
			"ch", b.ChIndex, "actorGUID", actorGUID,
			"chSeq", b.ChSequence, "bits", b.DataBits, "blocks", len(blocks))
	}
	s.sendAck(peer)
}

func asciiPreview(b []byte, max int) string {
	if len(b) > max {
		b = b[:max]
	}
	out := make([]byte, len(b))
	for i, c := range b {
		if c >= 32 && c < 127 {
			out[i] = c
		} else {
			out[i] = '.'
		}
	}
	return string(out)
}
