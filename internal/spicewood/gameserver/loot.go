package gameserver

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

// Static odd NetGUIDs for ALootActor chest Blueprint packages and CDOs verified
// from DT_LootActorDefinition.json.
const (
	guidPkgWoodenChest uint64 = 171
	guidCDOWoodenChest uint64 = 173
	guidPkgFancyChest  uint64 = 175
	guidCDOFancyChest  uint64 = 177

	chestRespawnDelay = 45 * time.Second
)

func init() {
	chestExports := []ue5.NetGUIDExport{
		{GUID: guidPkgWoodenChest, OuterGUID: 0, Path: "/Game/Spicewood/Actors/Loot/BP_WoodenChest"},
		{GUID: guidCDOWoodenChest, OuterGUID: guidPkgWoodenChest, Path: "Default__BP_WoodenChest_C"},
		{GUID: guidPkgFancyChest, OuterGUID: 0, Path: "/Game/Spicewood/Actors/Loot/BP_FancyChest"},
		{GUID: guidCDOFancyChest, OuterGUID: guidPkgFancyChest, Path: "Default__BP_FancyChest_C"},
	}
	for _, e := range chestExports {
		staticNetGUIDDefs[e.GUID] = e
	}
}

type lootPoolItem struct {
	TypeTag     string
	BagSlot     string
	AllowedType string
}

// verifiedLootPool uses verified DT_ItemDefinition*.json TypeTags and
// DT_InventoryDefinition bag slots from Switch v1.2.2.0.
var verifiedLootPool = []lootPoolItem{
	{TypeTag: "SW.Item.WarHammer", BagSlot: "SW.ItemSlot.Inventory.MeleeWeapon", AllowedType: "SW.Item.Property.MeleeWeapon"},
	{TypeTag: "SW.Item.Pike", BagSlot: "SW.ItemSlot.Inventory.MeleeWeapon", AllowedType: "SW.Item.Property.MeleeWeapon"},
	{TypeTag: "SW.Item.Daggers", BagSlot: "SW.ItemSlot.Inventory.MeleeWeapon", AllowedType: "SW.Item.Property.MeleeWeapon"},
	{TypeTag: "SW.Item.Gauntlet", BagSlot: "SW.ItemSlot.Inventory.MeleeWeapon", AllowedType: "SW.Item.Property.MeleeWeapon"},
	{TypeTag: "SW.Item.ShortSpear", BagSlot: "SW.ItemSlot.Inventory.MeleeWeapon", AllowedType: "SW.Item.Property.MeleeWeapon"},
	{TypeTag: "SW.Item.Pickaxe", BagSlot: "SW.ItemSlot.Inventory.MeleeWeapon", AllowedType: "SW.Item.Property.MeleeWeapon"},
	{TypeTag: "SW.Item.Shortbow", BagSlot: "SW.ItemSlot.Inventory.RangedWeapon", AllowedType: "SW.Item.Property.RangedWeapon"},
	{TypeTag: "SW.Item.Longbow", BagSlot: "SW.ItemSlot.Inventory.RangedWeapon", AllowedType: "SW.Item.Property.RangedWeapon"},
	{TypeTag: "SW.Item.Powerbow", BagSlot: "SW.ItemSlot.Inventory.RangedWeapon", AllowedType: "SW.Item.Property.RangedWeapon"},
	{TypeTag: "SW.Item.ScatterCrossbow", BagSlot: "SW.ItemSlot.Inventory.RangedWeapon", AllowedType: "SW.Item.Property.RangedWeapon"},
	{TypeTag: "SW.Item.HeavyCrossbow", BagSlot: "SW.ItemSlot.Inventory.RangedWeapon", AllowedType: "SW.Item.Property.RangedWeapon"},
	{TypeTag: "SW.Item.ScampHelmet", BagSlot: "SW.ItemSlot.Inventory.Armor.Helmet", AllowedType: "SW.Item.Property.Armor.Helmet"},
	{TypeTag: "SW.Item.ScampLeggings", BagSlot: "SW.ItemSlot.Inventory.Armor.Leggings", AllowedType: "SW.Item.Property.Armor.Leggings"},
	{TypeTag: "SW.Item.ScampBoots", BagSlot: "SW.ItemSlot.Inventory.Armor.Boots", AllowedType: "SW.Item.Property.Armor.Boots"},
	{TypeTag: "SW.Item.VoyagerHelmet", BagSlot: "SW.ItemSlot.Inventory.Armor.Helmet", AllowedType: "SW.Item.Property.Armor.Helmet"},
	{TypeTag: "SW.Item.VoyagerLeggings", BagSlot: "SW.ItemSlot.Inventory.Armor.Leggings", AllowedType: "SW.Item.Property.Armor.Leggings"},
	{TypeTag: "SW.Item.VoyagerBoots", BagSlot: "SW.ItemSlot.Inventory.Armor.Boots", AllowedType: "SW.Item.Property.Armor.Boots"},
	{TypeTag: "SW.Item.Artifact.SoulHarvester", BagSlot: "SW.ItemSlot.Inventory.Artifact", AllowedType: "SW.Item.Property.Artifact"},
	{TypeTag: "SW.Item.Artifact.CorruptedBeacon", BagSlot: "SW.ItemSlot.Inventory.Artifact", AllowedType: "SW.Item.Property.Artifact"},
	{TypeTag: "SW.Item.Artifact.DeathcapMushroom", BagSlot: "SW.ItemSlot.Inventory.Artifact", AllowedType: "SW.Item.Property.Artifact"},
	{TypeTag: "SW.Item.Artifact.TotemOfShielding", BagSlot: "SW.ItemSlot.Inventory.Artifact", AllowedType: "SW.Item.Property.Artifact"},
	{TypeTag: "SW.Item.Talisman.HealthBoost", BagSlot: "SW.ItemSlot.Inventory.Talisman", AllowedType: "SW.Item.Property.Talisman"},
	{TypeTag: "SW.Item.Talisman.Brawling", BagSlot: "SW.ItemSlot.Inventory.Talisman", AllowedType: "SW.Item.Property.Talisman"},
	{TypeTag: "SW.Item.Talisman.RangedBuff", BagSlot: "SW.ItemSlot.Inventory.Talisman", AllowedType: "SW.Item.Property.Talisman"},
}

// grantRolledLootLocked rolls a level-scaled Spicewood gear item and appends it
// to peer's matching inventory bag slot under s.mu.
func grantRolledLootLocked(peer *cleanPeer, guaranteedRare bool) string {
	pick := verifiedLootPool[rand.IntN(len(verifiedLootPool))]
	rarity := "SW.Rarity.Common"
	powerBonus := float32(0)
	roll := rand.Float64()
	if guaranteedRare || roll < 0.35 {
		rarity = "SW.Rarity.Rare"
		powerBonus = 4
	}
	if (guaranteedRare && roll < 0.35) || roll < 0.10 {
		rarity = "SW.Rarity.Unique"
		powerBonus = 8
	}
	peer.nextItemUID++
	if peer.nextItemUID < 2000 {
		peer.nextItemUID = 2000
	}
	power := float32(12) + float32(peer.heroLevel-1)*3 + powerBonus + float32(rand.IntN(4))
	entry := ue5.InventoryEntry{
		ItemData: ue5.ItemData{
			TypeTag:         pick.TypeTag,
			SessionUID:      peer.nextItemUID,
			OwningPlayerID:  peer.playerID,
			RarityTag:       rarity,
			ItemPower:       power,
			Level:           1,
			PickupTimestamp: uint64(time.Now().Unix()),
		},
		StackCount: 1,
	}
	idx := -1
	for i := range peer.inventory {
		if peer.inventory[i].SlotTag == pick.BagSlot {
			idx = i
			break
		}
	}
	if idx < 0 {
		peer.inventory = append(peer.inventory, ue5.InventorySlotEntry{
			SlotTag:      pick.BagSlot,
			AllowedTypes: []string{pick.AllowedType},
			Items:        []ue5.InventoryEntry{entry},
		})
	} else {
		peer.inventory[idx].Items = append(peer.inventory[idx].Items, entry)
	}
	peer.invRepKey++
	return pick.TypeTag
}

type lootChestEntity struct {
	ID        uint64
	ActorGUID uint64 // even dynamic NetGUID >= 8000
	TypeTag   string
	PkgGUID   uint64
	CDOGUID   uint64
	Fancy     bool
	AreaTag   string
	Pos       ue5.Vec3
	Opened    bool
	RespawnAt time.Time
}

func (s *session) addChestLocked(fancy bool, areaTag string, pos ue5.Vec3) *lootChestEntity {
	s.nextChestID++
	idx := s.nextChestID
	c := &lootChestEntity{
		ID:        idx,
		ActorGUID: uint64(8000 + idx*2),
		TypeTag:   "SW.LootActor.WoodenChest",
		PkgGUID:   guidPkgWoodenChest,
		CDOGUID:   guidCDOWoodenChest,
		Fancy:     fancy,
		AreaTag:   areaTag,
		Pos:       pos,
	}
	if fancy {
		c.TypeTag = "SW.LootActor.FancyChest"
		c.PkgGUID = guidPkgFancyChest
		c.CDOGUID = guidCDOFancyChest
	}
	s.chests = append(s.chests, c)
	return c
}

// initWorldChestsLocked places interactive Wooden and Fancy loot chests right
// inside Overworld Camp for immediate looting & progression.
func (s *session) initWorldChestsLocked() {
	if len(s.chests) > 0 {
		return
	}
	cx, cy, cz := defaultOverworldSpawn.X, defaultOverworldSpawn.Y, 6312.0
	s.addChestLocked(false, "SW.Area.Camp", ue5.Vec3{X: cx + 240, Y: cy - 200, Z: cz})
	s.addChestLocked(true, "SW.Area.Camp", ue5.Vec3{X: cx - 280, Y: cy - 220, Z: cz})
}

// replicateChestToPeer spawns chest as an ALootActor on peer using verified
// ADungeonsActor::OnActorChannelOpen (0x458fc38) + RepLootActorUnlocked=18.
func (s *session) replicateChestToPeer(peer *cleanPeer, chest *lootChestEntity) {
	s.mu.Lock()
	if !peer.worldSpawned {
		s.mu.Unlock()
		return
	}
	if _, already := peer.actorChByGUID[chest.ActorGUID]; already {
		s.mu.Unlock()
		return
	}
	gsCh, ok := peer.actorChByGUID[guidGameState]
	if !ok {
		s.mu.Unlock()
		return
	}
	exports := peer.collectExportsLocked(chest.PkgGUID, chest.CDOGUID)
	ch := peer.allocActorChannelLocked(chest.ActorGUID)
	seq := peer.nextChSeqLocked(ch)
	pos := chest.Pos
	opened := chest.Opened
	actorGUID := chest.ActorGUID
	cdoGUID := chest.CDOGUID
	typeTag := chest.TypeTag
	s.mu.Unlock()

	if len(exports) > 0 {
		s.sendNetGUIDExports(peer, gsCh, exports)
	}

	rw := ue5.NewRepWriter()
	rw.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	rw.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	rw.WriteBool(ue5.RepLootActorUnlocked, opened)
	repData, repBits := rw.Finish()
	tail, tailBits := ue5.BuildDungeonsCharacterChannelOpenTail(typeTag)

	s.sendBunch(peer, ue5.BuildActorOpenBunch(ch, seq, nil, ue5.NewActorParams{
		ActorGUID:           actorGUID,
		ArchetypeGUID:       cdoGUID,
		LevelGUID:           0,
		HasLocation:         true,
		Location:            pos,
		ChannelOpenTail:     tail,
		ChannelOpenTailBits: tailBits,
	}, repData, repBits))
}

func (s *session) broadcastChestState(chest *lootChestEntity) {
	s.mu.Lock()
	actorGUID := chest.ActorGUID
	opened := chest.Opened
	type target struct {
		p   *cleanPeer
		ch  uint32
		seq uint32
	}
	var targets []target
	for _, p := range s.peers {
		if !p.worldSpawned {
			continue
		}
		if ch, ok := p.actorChByGUID[actorGUID]; ok {
			targets = append(targets, target{p: p, ch: ch, seq: p.nextChSeqLocked(ch)})
		}
	}
	s.mu.Unlock()

	if len(targets) == 0 {
		return
	}
	rw := ue5.NewRepWriter()
	rw.WriteBool(ue5.RepLootActorUnlocked, opened)
	repData, repBits := rw.Finish()
	for _, t := range targets {
		s.sendBunch(t.p, ue5.BuildActorUpdateBunch(t.ch, t.seq, nil, repData, repBits))
	}
}

// handleInteractAbility resolves GA_Interact (handle=9): opens the nearest
// unopened ALootActor chest within 380 cm, grants scaled gear + currencies + XP,
// replicates bLootUnlocked=true (OnRep_ActivatedLoot), and persists state.
func (s *session) handleInteractAbility(peer *cleanPeer) {
	const interactRadius = 380.0
	var openedChest *lootChestEntity
	var droppedItem string
	var leveledUp bool
	var emeralds, springs float32

	s.mu.Lock()
	if peer.heroDowned {
		s.mu.Unlock()
		return
	}
	pos := peer.spawnPos
	area := peer.activeAreaTag
	bestDist := interactRadius
	for _, c := range s.chests {
		if c.Opened {
			continue
		}
		if area != "" && c.AreaTag != "" && area != c.AreaTag {
			continue
		}
		if d := dist2D(pos, c.Pos); d <= bestDist {
			bestDist = d
			openedChest = c
		}
	}
	if openedChest != nil {
		openedChest.Opened = true
		openedChest.RespawnAt = time.Now().Add(chestRespawnDelay)
		emeralds = 30
		springs = 2
		xp := float32(35)
		if openedChest.Fancy {
			emeralds = 60
			springs = 5
			xp = 65
		}
		peer.heroEmeralds = float32(math.Min(999999, float64(peer.heroEmeralds+emeralds)))
		peer.heroSpringStones = float32(math.Min(999, float64(peer.heroSpringStones+springs)))
		leveledUp = grantHeroXPLocked(peer, xp)
		droppedItem = grantRolledLootLocked(peer, openedChest.Fancy)
	}
	s.mu.Unlock()

	if openedChest == nil {
		return
	}
	s.broker.log.Info("spicewood loot chest opened",
		"party", s.partyID, "chest", openedChest.TypeTag, "item", droppedItem,
		"emeralds", emeralds, "springStones", springs, "leveledUp", leveledUp)
	s.broadcastChestState(openedChest)
	s.sendInventorySync(peer)
	s.syncHeroCurrency(peer)
	s.syncHeroXP(peer)
	if leveledUp {
		s.syncHeroHealth(peer)
	}
	s.saveHeroStateAsync(peer)
}
