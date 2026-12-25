package gameserver

import (
	"time"

	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

// areaDefinition describes a verified Overworld or Dungeon biome extracted from
// DT_WorldTeleportPoints_Area.json and DT_MinecartStations.json (Switch v1.2.2.0).
type areaDefinition struct {
	Tag        string
	Name       string
	SpawnPos   ue5.Vec3
	FloorZ     float64
	VoidZ      float64
	MobSpecs   []areaMobSpawn
	ChestSpecs []areaChestSpawn
}

type areaMobSpawn struct {
	Arch mobArchetype
	DX   float64
	DY   float64
}

type areaChestSpawn struct {
	Kind lootChestKind
	DX   float64
	DY   float64
}

// worldAreas maps AreaTag -> verified retail coordinates, biome mob/boss waves,
// and loot chests/pots across the entire Switch v1.2.2.0 Overworld.
var worldAreas = map[string]areaDefinition{
	"SW.Area.Camp": {
		Tag:      "SW.Area.Camp",
		Name:     "Camp",
		SpawnPos: defaultOverworldSpawn,
		FloorZ:   6312,
		VoidZ:    5800,
	},
	"SW.Area.Town": {
		Tag:      "SW.Area.Town",
		Name:     "Village Town",
		SpawnPos: ue5.Vec3{X: 13850, Y: -9350, Z: 4320}, // Townportal_player1 (+70 cm Z)
		FloorZ:   4250,
		VoidZ:    3700,
		ChestSpecs: []areaChestSpawn{
			{Kind: lootKindFancyChest, DX: 220, DY: 180},
			{Kind: lootKindWoodenChest, DX: -190, DY: -170},
			{Kind: lootKindEmeraldPot, DX: -210, DY: 140},
			{Kind: lootKindSpringStonePot, DX: 210, DY: -160},
		},
	},
	"SW.Area.Plains.A1": {
		Tag:      "SW.Area.Plains.A1",
		Name:     "Plains Barn",
		SpawnPos: ue5.Vec3{X: 29000, Y: 36881, Z: 4390}, // SW.MinecartStation.PlainsA1.Barn
		FloorZ:   4300,
		VoidZ:    3800,
		MobSpecs: []areaMobSpawn{
			{Arch: mobZombie, DX: 480, DY: 140},
			{Arch: mobVindicator, DX: 580, DY: -160},
			{Arch: mobPillager, DX: -520, DY: 220},
			{Arch: mobZombie, DX: 320, DY: 460},
		},
		ChestSpecs: []areaChestSpawn{
			{Kind: lootKindWoodenChest, DX: 220, DY: -150},
			{Kind: lootKindEmeraldPot, DX: -240, DY: -180},
		},
	},
	"SW.Area.Plains.A2": {
		Tag:      "SW.Area.Plains.A2",
		Name:     "Plains Oasis",
		SpawnPos: ue5.Vec3{X: -30273, Y: 80000, Z: 1260}, // TpPointToPlainsA2Entrance
		FloorZ:   1171,
		VoidZ:    700,
		MobSpecs: []areaMobSpawn{
			{Arch: mobZombie, DX: 520, DY: 140},
			{Arch: mobCreeper, DX: 640, DY: -180},
			{Arch: mobPillager, DX: -540, DY: 260},
			{Arch: mobSlime, DX: 300, DY: 560},
			{Arch: mobRedstoneMonstrosity, DX: 820, DY: 340},
		},
		ChestSpecs: []areaChestSpawn{
			{Kind: lootKindWoodenChest, DX: 240, DY: -160},
			{Kind: lootKindFancyChest, DX: -340, DY: -220},
			{Kind: lootKindSpringStonePot, DX: 190, DY: 240},
		},
	},
	"SW.Area.Forest.A1": {
		Tag:      "SW.Area.Forest.A1",
		Name:     "Whispering Forest",
		SpawnPos: ue5.Vec3{X: 16250, Y: 43750, Z: 1980},
		FloorZ:   1892,
		VoidZ:    1400,
		MobSpecs: []areaMobSpawn{
			{Arch: mobSpider, DX: 540, DY: 180},
			{Arch: mobWitch, DX: 620, DY: -200},
			{Arch: mobCreeper, DX: -520, DY: 300},
			{Arch: mobGeomancer, DX: -640, DY: -240},
			{Arch: mobMossMonstrosity, DX: 820, DY: 320},
		},
		ChestSpecs: []areaChestSpawn{
			{Kind: lootKindFancyChest, DX: 260, DY: -180},
			{Kind: lootKindEmeraldPot, DX: -240, DY: 160},
		},
	},
	"SW.Area.Desert.A1": {
		Tag:      "SW.Area.Desert.A1",
		Name:     "Desert Sands",
		SpawnPos: ue5.Vec3{X: 19000, Y: 123100, Z: -120},
		FloorZ:   -208,
		VoidZ:    -700,
		MobSpecs: []areaMobSpawn{
			{Arch: mobZombie, DX: 560, DY: 160},
			{Arch: mobSkeleton, DX: -540, DY: 220},
			{Arch: mobVanguard, DX: 740, DY: -220},
			{Arch: mobEnderman, DX: -680, DY: -240},
			{Arch: mobSoulConstruct, DX: 840, DY: 280},
		},
		ChestSpecs: []areaChestSpawn{
			{Kind: lootKindFancyChest, DX: 240, DY: 200},
			{Kind: lootKindSpringStonePot, DX: -220, DY: 180},
		},
	},
	"SW.Area.Desert.A1.FortHalls": {
		Tag:      "SW.Area.Desert.A1.FortHalls",
		Name:     "Fortress Halls",
		SpawnPos: ue5.Vec3{X: -89050, Y: 27100, Z: 2780},
		FloorZ:   2692,
		VoidZ:    2200,
		MobSpecs: []areaMobSpawn{
			{Arch: mobPillager, DX: 480, DY: 140},
			{Arch: mobVindicator, DX: -480, DY: 180},
			{Arch: mobVanguard, DX: 560, DY: -220},
			{Arch: mobGeomancer, DX: -640, DY: -260},
			{Arch: mobSupremeEvoker, DX: 820, DY: 280},
		},
		ChestSpecs: []areaChestSpawn{
			{Kind: lootKindEndChest, DX: 220, DY: -160},
			{Kind: lootKindFancyChest, DX: -260, DY: 200},
		},
	},
	"SW.Area.Meadow.A1": {
		Tag:      "SW.Area.Meadow.A1",
		Name:     "Singer's Haven Meadow",
		SpawnPos: ue5.Vec3{X: -78099, Y: 174481, Z: 6790}, // SW.MinecartStation.MeadowA1.SingersHaven
		FloorZ:   6700,
		VoidZ:    6200,
		MobSpecs: []areaMobSpawn{
			{Arch: mobSlime, DX: 520, DY: 160},
			{Arch: mobVindicator, DX: -500, DY: 200},
			{Arch: mobEnderman, DX: 740, DY: -240},
		},
		ChestSpecs: []areaChestSpawn{
			{Kind: lootKindFancyChest, DX: 240, DY: -180},
			{Kind: lootKindEmeraldPot, DX: -220, DY: -160},
		},
	},
	"SW.Area.Carapace.A1": {
		Tag:      "SW.Area.Carapace.A1",
		Name:     "Carapace Centre",
		SpawnPos: ue5.Vec3{X: -78980, Y: 216400, Z: 7190}, // SW.MinecartStation.CarapaceA1.Centre
		FloorZ:   7100,
		VoidZ:    6600,
		MobSpecs: []areaMobSpawn{
			{Arch: mobWitch, DX: 520, DY: 180},
			{Arch: mobCreeper, DX: -500, DY: 220},
			{Arch: mobSoulConstruct, DX: 780, DY: -240},
		},
		ChestSpecs: []areaChestSpawn{
			{Kind: lootKindEndChest, DX: 240, DY: 180},
			{Kind: lootKindSpringStonePot, DX: -200, DY: 200},
		},
	},
}

// ensureAreaPopulatedLocked lazily spawns an area's mobs and chests/pots the
// first time any party member teleports into it.
func (s *session) ensureAreaPopulatedLocked(areaTag string) ([]*mobEntity, []*lootChestEntity) {
	def, ok := worldAreas[areaTag]
	if !ok {
		return nil, nil
	}
	hasMobs, hasChests := false, false
	for _, m := range s.mobs {
		if m.AreaTag == areaTag {
			hasMobs = true
			break
		}
	}
	for _, c := range s.chests {
		if c.AreaTag == areaTag {
			hasChests = true
			break
		}
	}
	var newMobs []*mobEntity
	var newChests []*lootChestEntity
	if !hasMobs {
		for _, ms := range def.MobSpecs {
			m := s.addMobLocked(ms.Arch, areaTag, ue5.Vec3{
				X: def.SpawnPos.X + ms.DX,
				Y: def.SpawnPos.Y + ms.DY,
				Z: def.FloorZ + 38,
			})
			newMobs = append(newMobs, m)
		}
	}
	if !hasChests {
		for _, cs := range def.ChestSpecs {
			c := s.addLootPropLocked(cs.Kind, areaTag, ue5.Vec3{
				X: def.SpawnPos.X + cs.DX,
				Y: def.SpawnPos.Y + cs.DY,
				Z: def.FloorZ,
			})
			newChests = append(newChests, c)
		}
	}
	return newMobs, newChests
}

// voidThresholdForArea returns the safe void-fall Z threshold for areaTag.
func voidThresholdForArea(areaTag string) float64 {
	if def, ok := worldAreas[areaTag]; ok {
		return def.VoidZ
	}
	return overworldVoidThresholdZ
}

// teleportPeerToArea moves peer cleanly to areaTag's verified spawn point,
// engages the terrain-stream hold window so World Partition cells finish
// loading underneath the StreamingSource, spawns the destination area's mobs,
// NPCs, and chests/pots after terrain settles, and persists activeAreaTag.
func (s *session) teleportPeerToArea(peer *cleanPeer, areaTag string) bool {
	def, ok := worldAreas[areaTag]
	if !ok {
		return false
	}
	now := time.Now()
	s.mu.Lock()
	if peer.activeAreaTag != "" && peer.activeAreaTag != "SW.Area.Town" {
		peer.lastWildAreaTag = peer.activeAreaTag
	}
	peer.activeAreaTag = areaTag
	dest := ue5.Vec3{
		X: def.SpawnPos.X + float64(peer.slotIdx)*120,
		Y: def.SpawnPos.Y,
		Z: def.SpawnPos.Z,
	}
	peer.initialSpawnPos = dest
	peer.spawnPos = dest
	peer.heroVel = ue5.Vec3{}
	peer.heroMoveMode = ue5.MoveModeFlying
	peer.stableWalkMoves = 0
	peer.levelsVisSeen = true
	peer.levelsVisAt = now
	ch := peer.actorChByGUID[peer.heroGUID]
	ts := peer.lastMoveTS
	s.ensureAreaPopulatedLocked(areaTag)
	s.mu.Unlock()

	if ch != 0 {
		s.sendBunch(peer, ue5.BuildClientMoveResponsePackedBunch(ch, ts, false, dest, ue5.Vec3{}, ue5.MoveModeFlying))
	}
	s.broker.log.Info("spicewood hero teleported to area",
		"party", s.partyID, "area", areaTag, "name", def.Name, "x", dest.X, "y", dest.Y, "z", dest.Z)

	// Replicate destination area's mobs, NPCs & chests once terrain finishes streaming.
	time.AfterFunc(terrainStreamHoldWindow+500*time.Millisecond, func() {
		select {
		case <-s.stopCh:
			return
		default:
		}
		s.replicateAreaEntitiesToPeer(peer, areaTag)
	})
	s.saveHeroStateAsync(peer)
	return true
}

func (s *session) replicateAreaEntitiesToPeer(peer *cleanPeer, areaTag string) {
	s.mu.Lock()
	var mobs []*mobEntity
	var chests []*lootChestEntity
	var npcs []*npcEntity
	for _, m := range s.mobs {
		if !m.Despawned && (areaTag == "" || m.AreaTag == areaTag) {
			mobs = append(mobs, m)
		}
	}
	for _, c := range s.chests {
		if areaTag == "" || c.AreaTag == areaTag {
			chests = append(chests, c)
		}
	}
	for _, n := range s.npcs {
		if areaTag == "" || n.AreaTag == areaTag {
			npcs = append(npcs, n)
		}
	}
	s.mu.Unlock()
	for _, m := range mobs {
		s.replicateMobToPeer(peer, m)
		time.Sleep(3 * time.Millisecond)
	}
	for _, c := range chests {
		s.replicateChestToPeer(peer, c)
		time.Sleep(3 * time.Millisecond)
	}
	for _, n := range npcs {
		s.replicateNPCToPeer(peer, n)
		time.Sleep(3 * time.Millisecond)
	}
}

// handleTownTeleport toggles between Town (Village Merchants) and Camp/last wilderness area.
func (s *session) handleTownTeleport(peer *cleanPeer) {
	s.mu.Lock()
	cur := peer.activeAreaTag
	prev := peer.lastWildAreaTag
	s.mu.Unlock()
	if cur == "SW.Area.Town" {
		if prev == "" || prev == "SW.Area.Town" {
			prev = "SW.Area.Camp"
		}
		s.teleportPeerToArea(peer, prev)
		return
	}
	s.teleportPeerToArea(peer, "SW.Area.Town")
}

// handleAreaTeleportAbility teleports peer to a requested area tag (from event
// target tags or Minecart station tags) or advances through the verified
// Overworld adventure circuit.
func (s *session) handleAreaTeleportAbility(peer *cleanPeer, targetTags []string) {
	for _, t := range targetTags {
		if _, ok := worldAreas[t]; ok {
			s.teleportPeerToArea(peer, t)
			return
		}
	}
	order := []string{
		"SW.Area.Camp",
		"SW.Area.Town",
		"SW.Area.Plains.A1",
		"SW.Area.Plains.A2",
		"SW.Area.Forest.A1",
		"SW.Area.Desert.A1",
		"SW.Area.Desert.A1.FortHalls",
		"SW.Area.Meadow.A1",
		"SW.Area.Carapace.A1",
	}
	s.mu.Lock()
	cur := peer.activeAreaTag
	s.mu.Unlock()
	next := order[1]
	for i, tag := range order {
		if tag == cur {
			next = order[(i+1)%len(order)]
			break
		}
	}
	s.teleportPeerToArea(peer, next)
}
