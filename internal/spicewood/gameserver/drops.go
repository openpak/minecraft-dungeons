package gameserver

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

// Static odd NetGUIDs for physical 3D ground currency drops and destructible
// pots verified from DT_CurrencyDefinition.json and DT_LootActorDefinition.json.
const (
	guidPkgDropEmerald     uint64 = 271
	guidCDODropEmerald     uint64 = 273
	guidPkgDropSoul        uint64 = 275
	guidCDODropSoul        uint64 = 277
	guidPkgDropSpringStone uint64 = 279
	guidCDODropSpringStone uint64 = 281
	guidPkgEmeraldPot      uint64 = 283
	guidCDOEmeraldPot      uint64 = 285
	guidPkgSpringStonePot  uint64 = 287
	guidCDOSpringStonePot  uint64 = 289
	guidPkgEndChest        uint64 = 291
	guidCDOEndChest        uint64 = 293

	groundDropPickupRadius = 240.0
	groundDropLifetime     = 45 * time.Second
)

func init() {
	dropExports := []ue5.NetGUIDExport{
		{GUID: guidPkgDropEmerald, OuterGUID: 0, Path: "/Game/Spicewood/Art/Interactables/Emeralds/BP_Emerald"},
		{GUID: guidCDODropEmerald, OuterGUID: guidPkgDropEmerald, Path: "Default__BP_Emerald_C"},
		{GUID: guidPkgDropSoul, OuterGUID: 0, Path: "/Game/Spicewood/Art/Interactables/Emeralds/BP_Soul"},
		{GUID: guidCDODropSoul, OuterGUID: guidPkgDropSoul, Path: "Default__BP_Soul_C"},
		{GUID: guidPkgDropSpringStone, OuterGUID: 0, Path: "/Game/Spicewood/Art/Interactables/SpringStones/BP_SpringStone"},
		{GUID: guidCDODropSpringStone, OuterGUID: guidPkgDropSpringStone, Path: "Default__BP_SpringStone_C"},
		{GUID: guidPkgEmeraldPot, OuterGUID: 0, Path: "/Game/Spicewood/Actors/Loot/BP_EmeraldPotSmall"},
		{GUID: guidCDOEmeraldPot, OuterGUID: guidPkgEmeraldPot, Path: "Default__BP_EmeraldPotSmall_C"},
		{GUID: guidPkgSpringStonePot, OuterGUID: 0, Path: "/Game/Spicewood/Actors/Loot/BP_SpringStonePotSmall"},
		{GUID: guidCDOSpringStonePot, OuterGUID: guidPkgSpringStonePot, Path: "Default__BP_SpringStonePotSmall_C"},
		{GUID: guidPkgEndChest, OuterGUID: 0, Path: "/Game/Spicewood/Actors/Loot/BP_EndChest"},
		{GUID: guidCDOEndChest, OuterGUID: guidPkgEndChest, Path: "Default__BP_EndChest_C"},
	}
	for _, e := range dropExports {
		staticNetGUIDDefs[e.GUID] = e
	}
}

type dropKind uint8

const (
	dropKindEmerald dropKind = iota
	dropKindSoul
	dropKindSpringStone
)

type groundDropEntity struct {
	ID        uint64
	ActorGUID uint64 // even dynamic NetGUID >= 12000
	Kind      dropKind
	TypeTag   string // DT_CurrencyDefinition TypeTag for AItemActor::OnActorChannelOpen (0x458fc38)
	PkgGUID   uint64
	CDOGUID   uint64
	AreaTag   string
	Pos       ue5.Vec3
	Amount    float32
	ExpiresAt time.Time
	Collected bool
}

// spawnGroundDrop spawns a physical 3D BP_Emerald_C / BP_Soul_C / BP_SpringStone_C
// actor scattered around origin on all peers in the area.
func (s *session) spawnGroundDrop(kind dropKind, areaTag string, origin ue5.Vec3, amount float32) *groundDropEntity {
	angle := rand.Float64() * 2 * math.Pi
	dist := 75.0 + rand.Float64()*95.0
	pos := ue5.Vec3{
		X: origin.X + math.Cos(angle)*dist,
		Y: origin.Y + math.Sin(angle)*dist,
		Z: origin.Z,
	}
	pkgGUID, cdoGUID, typeTag := guidPkgDropEmerald, guidCDODropEmerald, "SW.Item.Currency.Emerald"
	switch kind {
	case dropKindSoul:
		pkgGUID, cdoGUID, typeTag = guidPkgDropSoul, guidCDODropSoul, "SW.Item.Currency.Soul"
	case dropKindSpringStone:
		pkgGUID, cdoGUID, typeTag = guidPkgDropSpringStone, guidCDODropSpringStone, "SW.Item.Currency.SpringStone"
	}

	s.mu.Lock()
	s.nextDropID++
	idx := s.nextDropID
	d := &groundDropEntity{
		ID:        idx,
		ActorGUID: uint64(12000 + idx*2),
		Kind:      kind,
		TypeTag:   typeTag,
		PkgGUID:   pkgGUID,
		CDOGUID:   cdoGUID,
		AreaTag:   areaTag,
		Pos:       pos,
		Amount:    amount,
		ExpiresAt: time.Now().Add(groundDropLifetime),
	}
	s.drops = append(s.drops, d)
	peers := make([]*cleanPeer, 0, len(s.peers))
	for _, p := range s.peers {
		if p.worldSpawned && (p.activeAreaTag == "" || areaTag == "" || p.activeAreaTag == areaTag) {
			peers = append(peers, p)
		}
	}
	s.mu.Unlock()

	for _, p := range peers {
		s.replicateDropToPeer(p, d)
	}
	return d
}

func (s *session) replicateDropToPeer(peer *cleanPeer, d *groundDropEntity) {
	s.mu.Lock()
	if !peer.worldSpawned || d.Collected {
		s.mu.Unlock()
		return
	}
	if _, already := peer.actorChByGUID[d.ActorGUID]; already {
		s.mu.Unlock()
		return
	}
	gsCh, ok := peer.actorChByGUID[guidGameState]
	if !ok {
		s.mu.Unlock()
		return
	}
	exports := peer.collectExportsLocked(d.PkgGUID, d.CDOGUID)
	ch := peer.allocActorChannelLocked(d.ActorGUID)
	seq := peer.nextChSeqLocked(ch)
	pos := d.Pos
	actorGUID := d.ActorGUID
	cdoGUID := d.CDOGUID
	typeTag := d.TypeTag
	s.mu.Unlock()

	if len(exports) > 0 {
		s.sendNetGUIDExports(peer, gsCh, exports)
	}

	// BP_Emerald_C / BP_Soul_C / BP_SpringStone_C inherit AItemActor, whose
	// OnActorChannelOpen (Switch v1.2.2.0 0x458fc38) reads the same 3-field
	// (FName TypeTag, uint64, TArray Count=0) tail as ADungeonsBaseCharacter.
	tail, tailBits := ue5.BuildDungeonsCharacterChannelOpenTail(typeTag)

	rw := ue5.NewRepWriter()
	rw.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	rw.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	repData, repBits := rw.Finish()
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

func (s *session) despawnDropOnPeers(d *groundDropEntity) {
	s.mu.Lock()
	actorGUID := d.ActorGUID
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
}

// stepGroundDrops checks proximity pickup and expiry of physical 3D currency
// and soul drops on the ground during the 10 Hz PvE tick.
func (s *session) stepGroundDrops(now time.Time) {
	type pickupEvent struct {
		drop *groundDropEntity
		peer *cleanPeer
		cue  string
	}
	var picked []pickupEvent
	var expired []*groundDropEntity

	s.mu.Lock()
	remaining := s.drops[:0]
	for _, d := range s.drops {
		if d.Collected {
			continue
		}
		if !now.Before(d.ExpiresAt) {
			d.Collected = true
			expired = append(expired, d)
			continue
		}
		var collector *cleanPeer
		bestDist := groundDropPickupRadius
		for _, p := range s.peers {
			if !p.worldSpawned || p.heroDowned {
				continue
			}
			if p.activeAreaTag != "" && d.AreaTag != "" && p.activeAreaTag != d.AreaTag {
				continue
			}
			if dist := dist2D(p.spawnPos, d.Pos); dist <= bestDist {
				bestDist = dist
				collector = p
			}
		}
		if collector != nil {
			d.Collected = true
			cue := cueEmeraldPickup
			switch d.Kind {
			case dropKindEmerald:
				collector.heroEmeralds = float32(math.Min(999999, float64(collector.heroEmeralds+d.Amount)))
				cue = cueEmeraldPickup
			case dropKindSpringStone:
				collector.heroSpringStones = float32(math.Min(999, float64(collector.heroSpringStones+d.Amount)))
				cue = cueSpringstonePickup
			case dropKindSoul:
				collector.heroSouls = float32(math.Min(float64(collector.heroMaxSouls), float64(collector.heroSouls+d.Amount)))
				cue = cueSoulPickup
			}
			picked = append(picked, pickupEvent{drop: d, peer: collector, cue: cue})
			continue
		}
		remaining = append(remaining, d)
	}
	s.drops = remaining
	s.mu.Unlock()

	for _, d := range expired {
		s.despawnDropOnPeers(d)
	}
	for _, ev := range picked {
		s.despawnDropOnPeers(ev.drop)
		s.sendHeroGameplayCue(ev.peer, ev.cue, ev.drop.Pos, ev.drop.Amount)
		switch ev.drop.Kind {
		case dropKindEmerald, dropKindSpringStone:
			s.syncHeroCurrency(ev.peer)
			s.saveHeroStateAsync(ev.peer)
		case dropKindSoul:
			s.syncHeroSouls(ev.peer)
		}
	}
}
