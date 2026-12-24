package gameserver

import (
	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

// Static odd NetGUIDs for retail Friendly / Town Merchant NPC Blueprints
// verified from DT_NPCDefinition.json and DT_MerchantLocationsDefinition.json.
const (
	guidPkgNPCBlacksmith   uint64 = 251
	guidCDONPCBlacksmith   uint64 = 253
	guidPkgNPCEnchantsmith uint64 = 255
	guidCDONPCEnchantsmith uint64 = 257
	guidPkgNPCMerchant     uint64 = 259
	guidCDONPCMerchant     uint64 = 261
	guidPkgNPCQuestGiver   uint64 = 263
	guidCDONPCQuestGiver   uint64 = 265
)

func init() {
	npcExports := []ue5.NetGUIDExport{
		{GUID: guidPkgNPCBlacksmith, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Friendlies/Villager_Old/Variants/Blacksmith/BP_Villager_Old_Blacksmith"},
		{GUID: guidCDONPCBlacksmith, OuterGUID: guidPkgNPCBlacksmith, Path: "Default__BP_Villager_Old_Blacksmith_C"},
		{GUID: guidPkgNPCEnchantsmith, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Friendlies/Villager/_Town/Enchantsmith/BP_Villager_Enchantsmith"},
		{GUID: guidCDONPCEnchantsmith, OuterGUID: guidPkgNPCEnchantsmith, Path: "Default__BP_Villager_Enchantsmith_C"},
		{GUID: guidPkgNPCMerchant, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Friendlies/Villager/_Town/Merchant/BP_Villager_Merchant"},
		{GUID: guidCDONPCMerchant, OuterGUID: guidPkgNPCMerchant, Path: "Default__BP_Villager_Merchant_C"},
		{GUID: guidPkgNPCQuestGiver, OuterGUID: 0, Path: "/Game/Spicewood/Quests/CoreQuests/CA01/BP_CA01_TownQuestGiver"},
		{GUID: guidCDONPCQuestGiver, OuterGUID: guidPkgNPCQuestGiver, Path: "Default__BP_CA01_TownQuestGiver_C"},
	}
	for _, e := range npcExports {
		staticNetGUIDDefs[e.GUID] = e
	}
}

type npcRole uint8

const (
	npcRoleQuestGiver npcRole = iota
	npcRoleBlacksmith
	npcRoleEnchantsmith
	npcRoleMerchant
)

type npcEntity struct {
	ID        uint64
	ActorGUID uint64 // even dynamic NetGUID >= 10000
	ASCGUID   uint64 // odd static NetGUID >= 10001
	Name      string
	TypeTag   string // DT_NPCDefinition TypeTag sent in ADungeonsBaseCharacter::OnActorChannelOpen
	PkgGUID   uint64
	CDOGUID   uint64
	Role      npcRole
	AreaTag   string
	Pos       ue5.Vec3
	Yaw       float64
}

func (s *session) addNPCLocked(name, typeTag string, pkgGUID, cdoGUID uint64, role npcRole, areaTag string, pos ue5.Vec3, yaw float64) *npcEntity {
	s.nextNPCID++
	idx := s.nextNPCID
	n := &npcEntity{
		ID:        idx,
		ActorGUID: uint64(10000 + idx*4),
		ASCGUID:   uint64(10001 + idx*4),
		Name:      name,
		TypeTag:   typeTag,
		PkgGUID:   pkgGUID,
		CDOGUID:   cdoGUID,
		Role:      role,
		AreaTag:   areaTag,
		Pos:       pos,
		Yaw:       yaw,
	}
	s.npcs = append(s.npcs, n)
	return n
}

// initWorldNPCsLocked populates Camp and Village Town with real retail
// Blacksmith, Enchantsmith, Village Merchant, and Quest Giver NPCs at verified
// DT_MerchantLocationsDefinition.json and Camp clearing coordinates.
func (s *session) initWorldNPCsLocked() {
	if len(s.npcs) > 0 {
		return
	}
	// Camp clearing friendly NPCs (right along the northern edge of the campfire
	// clearing so players can upgrade, enchant, shop, or track quests immediately).
	cx, cy, cz := defaultOverworldSpawn.X, defaultOverworldSpawn.Y, 6350.0
	s.addNPCLocked("CampQuestGiver", "SW.NPC.CA01.QuestGiver", guidPkgNPCQuestGiver, guidCDONPCQuestGiver,
		npcRoleQuestGiver, "SW.Area.Camp", ue5.Vec3{X: cx + 260, Y: cy - 160, Z: cz}, 160)
	s.addNPCLocked("CampBlacksmith", "SW.NPC.OldBlacksmith.Town", guidPkgNPCBlacksmith, guidCDONPCBlacksmith,
		npcRoleBlacksmith, "SW.Area.Camp", ue5.Vec3{X: cx + 280, Y: cy + 160, Z: cz}, 200)
	s.addNPCLocked("CampEnchantsmith", "SW.NPC.Enchantsmith.Town", guidPkgNPCEnchantsmith, guidCDONPCEnchantsmith,
		npcRoleEnchantsmith, "SW.Area.Camp", ue5.Vec3{X: cx + 100, Y: cy + 290, Z: cz}, 240)
	s.addNPCLocked("CampMerchant", "SW.NPC.VillageMerchant", guidPkgNPCMerchant, guidCDONPCMerchant,
		npcRoleMerchant, "SW.Area.Camp", ue5.Vec3{X: cx + 120, Y: cy - 290, Z: cz}, 120)

	// Village Town Merchants at exact retail DT_MerchantLocationsDefinition.json coordinates.
	s.addNPCLocked("TownMerchant", "SW.NPC.VillageMerchant", guidPkgNPCMerchant, guidCDONPCMerchant,
		npcRoleMerchant, "SW.Area.Town", ue5.Vec3{X: 14800, Y: -7460, Z: 4168}, 180)
	s.addNPCLocked("TownEnchantsmith", "SW.NPC.Enchantsmith.Town", guidPkgNPCEnchantsmith, guidCDONPCEnchantsmith,
		npcRoleEnchantsmith, "SW.Area.Town", ue5.Vec3{X: 12377, Y: -7221, Z: 4208}, 90)
	s.addNPCLocked("TownBlacksmith", "SW.NPC.OldBlacksmith.Town", guidPkgNPCBlacksmith, guidCDONPCBlacksmith,
		npcRoleBlacksmith, "SW.Area.Town", ue5.Vec3{X: 16452, Y: -10211, Z: 4163}, 270)
	s.addNPCLocked("TownQuestGiver", "SW.NPC.CA01.QuestGiver", guidPkgNPCQuestGiver, guidCDONPCQuestGiver,
		npcRoleQuestGiver, "SW.Area.Town", ue5.Vec3{X: 13850, Y: -8900, Z: 4288}, 180)
}

// replicateNPCToPeer spawns a friendly/merchant NPC as a RoleSimulatedProxy
// ADungeonsBaseCharacter with its DT_NPCDefinition TypeTag channel-open tail
// and live AbilitySystem so the Switch client renders the NPC and binds its
// native InteractionRedirection (SW.AbilityCallsign.Vendor / Quest dialog).
func (s *session) replicateNPCToPeer(peer *cleanPeer, npc *npcEntity) {
	s.mu.Lock()
	if !peer.worldSpawned {
		s.mu.Unlock()
		return
	}
	if _, already := peer.actorChByGUID[npc.ActorGUID]; already {
		s.mu.Unlock()
		return
	}
	gsCh, ok := peer.actorChByGUID[guidGameState]
	if !ok {
		s.mu.Unlock()
		return
	}
	exports := peer.collectExportsLocked(npc.PkgGUID, npc.CDOGUID)
	ch := peer.allocActorChannelLocked(npc.ActorGUID)
	openSeq := peer.nextChSeqLocked(ch)
	ascSeq := peer.nextChSeqLocked(ch)
	pos := npc.Pos
	yaw := npc.Yaw
	actorGUID := npc.ActorGUID
	ascGUID := npc.ASCGUID
	cdoGUID := npc.CDOGUID
	typeTag := npc.TypeTag
	s.mu.Unlock()

	if len(exports) > 0 {
		s.sendNetGUIDExports(peer, gsCh, exports)
	}

	rw := ue5.NewRepWriter()
	rw.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	rw.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	rw.WriteUint8(ue5.RepCharacterReplicatedMovementMode, ue5.MoveModeWalking)
	repData, repBits := rw.Finish()
	tail, tailBits := ue5.BuildDungeonsCharacterChannelOpenTail(typeTag)
	_ = yaw

	s.sendBunch(peer, ue5.BuildActorOpenBunch(ch, openSeq, nil, ue5.NewActorParams{
		ActorGUID:           actorGUID,
		ArchetypeGUID:       cdoGUID,
		LevelGUID:           0,
		HasLocation:         true,
		Location:            pos,
		ChannelOpenTail:     tail,
		ChannelOpenTailBits: tailBits,
	}, repData, repBits))

	ascExports := []ue5.NetGUIDExport{{
		GUID:      ascGUID,
		OuterGUID: actorGUID,
		Path:      "AbilitySystem",
	}}
	ascRep := ue5.NewRepWriter()
	ascRep.WriteObjectGUID(ue5.RepASCOwnerActor, actorGUID)
	ascRep.WriteObjectGUID(ue5.RepASCAvatarActor, actorGUID)
	ascRep.WriteMinimalReplicationTagCountMap(ue5.RepASCReplicatedLooseTags, []string{tagLifeAlive})
	ascRep.WriteBool(ue5.RepASCHasSpawned, true)
	ascData, ascBits := ascRep.Finish()
	s.sendBunch(peer, ue5.BuildSubobjectUpdateBunch(ch, ascSeq, ascExports, ascGUID, ascData, ascBits))
}

// handleNPCInteract checks if peer is standing next to a friendly Merchant or
// Quest Giver NPC and runs its authoritative interaction if GA_Interact fires.
func (s *session) handleNPCInteract(peer *cleanPeer) bool {
	const npcRadius = 320.0
	s.mu.Lock()
	pos := peer.spawnPos
	area := peer.activeAreaTag
	var nearest *npcEntity
	bestDist := npcRadius
	for _, n := range s.npcs {
		if area != "" && n.AreaTag != "" && area != n.AreaTag {
			continue
		}
		if d := dist2D(pos, n.Pos); d <= bestDist {
			bestDist = d
			nearest = n
		}
	}
	s.mu.Unlock()
	if nearest == nil {
		return false
	}
	s.broker.log.Info("spicewood NPC interacted",
		"party", s.partyID, "npc", nearest.Name, "type", nearest.TypeTag)
	switch nearest.Role {
	case npcRoleBlacksmith:
		s.handleItemUpgrade(peer, 0)
	case npcRoleEnchantsmith:
		s.handleItemEnchant(peer, 0)
	case npcRoleMerchant:
		s.handleItemPurchase(peer)
	case npcRoleQuestGiver:
		s.handleTrackOrActivateQuest(peer, nil)
	}
	return true
}
