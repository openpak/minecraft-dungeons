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

type lootChestKind uint8

const (
	lootKindWoodenChest lootChestKind = iota
	lootKindFancyChest
	lootKindEndChest
	lootKindEmeraldPot
	lootKindSpringStonePot
)

type lootChestEntity struct {
	ID        uint64
	ActorGUID uint64 // even dynamic NetGUID >= 8000
	ASCGUID   uint64 // odd static NetGUID >= 8001 for ALootActor.ASC
	Kind      lootChestKind
	TypeTag   string
	PkgGUID   uint64
	CDOGUID   uint64
	Fancy     bool
	IsPot     bool
	AreaTag   string
	Pos       ue5.Vec3
	Opened    bool
	RespawnAt time.Time
}

func (s *session) addChestLocked(fancy bool, areaTag string, pos ue5.Vec3) *lootChestEntity {
	kind := lootKindWoodenChest
	if fancy {
		kind = lootKindFancyChest
	}
	return s.addLootPropLocked(kind, areaTag, pos)
}

func (s *session) addLootPropLocked(kind lootChestKind, areaTag string, pos ue5.Vec3) *lootChestEntity {
	s.nextChestID++
	idx := s.nextChestID
	c := &lootChestEntity{
		ID:        idx,
		ActorGUID: uint64(8000 + idx*4),
		ASCGUID:   uint64(8001 + idx*4),
		Kind:      kind,
		AreaTag:   areaTag,
		Pos:       pos,
	}
	switch kind {
	case lootKindWoodenChest:
		c.TypeTag = "SW.LootActor.WoodenChest"
		c.PkgGUID, c.CDOGUID = guidPkgWoodenChest, guidCDOWoodenChest
	case lootKindFancyChest:
		c.TypeTag = "SW.LootActor.FancyChest"
		c.PkgGUID, c.CDOGUID = guidPkgFancyChest, guidCDOFancyChest
		c.Fancy = true
	case lootKindEndChest:
		c.TypeTag = "SW.LootActor.FancyChest.Procedural"
		c.PkgGUID, c.CDOGUID = guidPkgEndChest, guidCDOEndChest
		c.Fancy = true
	case lootKindEmeraldPot:
		c.TypeTag = "SW.LootActor.Pot.Small.Emerald"
		c.PkgGUID, c.CDOGUID = guidPkgEmeraldPot, guidCDOEmeraldPot
		c.IsPot = true
	case lootKindSpringStonePot:
		c.TypeTag = "SW.LootActor.Pot.Small.SpringStone"
		c.PkgGUID, c.CDOGUID = guidPkgSpringStonePot, guidCDOSpringStonePot
		c.IsPot = true
	}
	s.chests = append(s.chests, c)
	return c
}

// initWorldChestsLocked places interactive Wooden/Fancy chests and smashable
// Emerald & SpringStone Pots inside the Overworld Camp clearing.
func (s *session) initWorldChestsLocked() {
	if len(s.chests) > 0 {
		return
	}
	cx, cy, cz := defaultOverworldSpawn.X, defaultOverworldSpawn.Y, 6312.0
	s.addLootPropLocked(lootKindWoodenChest, "SW.Area.Camp", ue5.Vec3{X: cx - 220, Y: cy - 120, Z: cz})
	s.addLootPropLocked(lootKindFancyChest, "SW.Area.Camp", ue5.Vec3{X: cx - 360, Y: cy + 160, Z: cz})
	s.addLootPropLocked(lootKindEmeraldPot, "SW.Area.Camp", ue5.Vec3{X: cx - 250, Y: cy + 250, Z: cz})
	s.addLootPropLocked(lootKindSpringStonePot, "SW.Area.Camp", ue5.Vec3{X: cx - 180, Y: cy - 260, Z: cz})
}

// replicateChestToPeer spawns chest/pot as an ASWASCActor / ASWASCChestActor on
// peer with its ASWASCActor::OnActorChannelOpen tail (0x458fc38: FName TypeTag
// + uint64(0) + int32(0)) and binds its AbilitySystemComponent subobject
// (0x90efd38). Neither ASWASCActor nor ASWASCChestActor defines ALootActor's
// RepLootActorUnlocked (handle 18), so only base AActor Role/RemoteRole are
// sent on Open=1 and opened/smashed props despawn cleanly via CloseBunch.
func (s *session) replicateChestToPeer(peer *cleanPeer, chest *lootChestEntity) {
	s.mu.Lock()
	if !peer.worldSpawned || chest.Opened {
		s.mu.Unlock()
		return
	}
	if _, already := peer.actorChByGUID[chest.ActorGUID]; already {
		s.mu.Unlock()
		return
	}
	if _, ok := peer.actorChByGUID[guidGameState]; !ok {
		s.mu.Unlock()
		return
	}
	exports := peer.collectExportsLocked(chest.PkgGUID, chest.CDOGUID)
	ch := peer.allocActorChannelLocked(chest.ActorGUID)
	seq := peer.nextChSeqLocked(ch)
	ascSeq := peer.nextChSeqLocked(ch)
	pos := chest.Pos
	typeTag := chest.TypeTag
	actorGUID := chest.ActorGUID
	ascGUID := chest.ASCGUID
	cdoGUID := chest.CDOGUID
	s.mu.Unlock()

	tailData, tailBits := ue5.BuildDungeonsCharacterChannelOpenTail(typeTag)
	rw := ue5.NewRepWriter()
	rw.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	rw.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	repData, repBits := rw.Finish()

	s.sendBunch(peer, ue5.BuildActorOpenBunch(ch, seq, exports, ue5.NewActorParams{
		ActorGUID:           actorGUID,
		ArchetypeGUID:       cdoGUID,
		LevelGUID:           0,
		HasLocation:         true,
		Location:            pos,
		ChannelOpenTail:     tailData,
		ChannelOpenTailBits: tailBits,
	}, repData, repBits))

	// Bind ASWASCActor's AbilitySystemComponent subobject (0x90efd38).
	ascExports := []ue5.NetGUIDExport{{
		GUID:      ascGUID,
		OuterGUID: actorGUID,
		Path:      "AbilitySystemComponent",
	}}
	ascRep := ue5.NewRepWriter()
	ascRep.WriteObjectGUID(ue5.RepASCOwnerActor, actorGUID)
	ascRep.WriteObjectGUID(ue5.RepASCAvatarActor, actorGUID)
	ascRep.WriteBool(ue5.RepASCHasSpawned, true)
	ascData, ascBits := ascRep.Finish()
	s.sendBunch(peer, ue5.BuildSubobjectUpdateBunch(ch, ascSeq, ascExports, ascGUID, ascData, ascBits))
}

func (s *session) broadcastChestState(chest *lootChestEntity) {
	s.mu.Lock()
	actorGUID := chest.ActorGUID
	opened := chest.Opened
	areaTag := chest.AreaTag
	if opened {
		type target struct {
			p   *cleanPeer
			ch  uint32
			seq uint32
		}
		var targets []target
		for _, p := range s.peers {
			if ch, ok := p.actorChByGUID[actorGUID]; ok {
				seq := p.nextChSeqLocked(ch)
				delete(p.actorChByGUID, actorGUID)
				delete(p.actorGUIDByCh, ch)
				targets = append(targets, target{p: p, ch: ch, seq: seq})
			}
		}
		s.mu.Unlock()
		for _, t := range targets {
			s.sendBunch(t.p, ue5.BuildActorCloseBunch(t.ch, t.seq))
		}
		return
	}
	peers := make([]*cleanPeer, 0, len(s.peers))
	for _, p := range s.peers {
		if p.worldSpawned && (p.activeAreaTag == "" || areaTag == "" || p.activeAreaTag == areaTag) {
			peers = append(peers, p)
		}
	}
	s.mu.Unlock()

	for _, p := range peers {
		s.replicateChestToPeer(p, chest)
	}
}

// openLootProp awards loot/currency, broadcasts OnRep_ActivatedLoot, fires the
// matching retail GameplayCue, and bursts physical 3D ground drops around the
// chest or broken pot.
func (s *session) openLootProp(peer *cleanPeer, openedChest *lootChestEntity) {
	var droppedItem string
	var leveledUp bool
	var emeralds, springs float32

	s.mu.Lock()
	if openedChest.Opened {
		s.mu.Unlock()
		return
	}
	openedChest.Opened = true
	openedChest.RespawnAt = time.Now().Add(chestRespawnDelay)
	isPot := openedChest.IsPot
	kind := openedChest.Kind
	pos := openedChest.Pos
	area := openedChest.AreaTag
	switch kind {
	case lootKindEmeraldPot:
		emeralds = 18
		peer.heroEmeralds = float32(math.Min(999999, float64(peer.heroEmeralds+emeralds)))
	case lootKindSpringStonePot:
		springs = 2
		peer.heroSpringStones = float32(math.Min(999, float64(peer.heroSpringStones+springs)))
	default:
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

	s.broker.log.Info("spicewood loot chest opened",
		"party", s.partyID, "chest", openedChest.TypeTag, "isPot", isPot, "item", droppedItem,
		"emeralds", emeralds, "springStones", springs, "leveledUp", leveledUp)

	s.broadcastChestState(openedChest)

	// Fire retail GameplayCue & spawn bonus physical 3D currency drops on the ground!
	switch kind {
	case lootKindEmeraldPot:
		s.sendHeroGameplayCue(peer, cuePotBreakEmerald, pos, emeralds)
		s.spawnGroundDrop(dropKindEmerald, area, pos, 8)
	case lootKindSpringStonePot:
		s.sendHeroGameplayCue(peer, cuePotBreakSpringstone, pos, springs)
		s.spawnGroundDrop(dropKindSpringStone, area, pos, 1)
	default:
		s.sendHeroGameplayCue(peer, cueEmeraldPickup, pos, emeralds)
		s.spawnGroundDrop(dropKindEmerald, area, pos, 10)
		if openedChest.Fancy {
			s.spawnGroundDrop(dropKindSpringStone, area, pos, 1)
		}
	}

	if droppedItem != "" {
		s.sendInventorySync(peer)
	}
	s.syncHeroCurrency(peer)
	if !isPot {
		s.syncHeroXP(peer)
		if leveledUp {
			s.syncHeroHealth(peer)
		}
		s.onQuestChestOpened(peer, openedChest)
	}
	s.saveHeroStateAsync(peer)
}

// handleInteractAbility resolves GA_Interact (handle=9): opens the nearest
// unopened ALootActor chest within 380 cm, or interacts with a nearby Merchant
// or Quest Giver NPC if standing next to one.
func (s *session) handleInteractAbility(peer *cleanPeer) {
	const interactRadius = 380.0
	var openedChest *lootChestEntity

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
	s.mu.Unlock()

	if openedChest != nil {
		s.openLootProp(peer, openedChest)
		return
	}
	s.handleNPCInteract(peer)
}
