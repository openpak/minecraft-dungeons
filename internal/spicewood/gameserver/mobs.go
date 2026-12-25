package gameserver

import (
	"time"

	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

// Static odd NetGUIDs for Switch v1.2.2.0 Enemy & Boss Blueprint packages and
// CDOs verified from DT_MobType1Definition.json, DT_MobType2Definition.json,
// and DT_MobType3Definition.json.
const (
	guidPkgMobZombie    uint64 = 141
	guidCDOMobZombie    uint64 = 143
	guidPkgMobSkeleton  uint64 = 145
	guidCDOMobSkeleton  uint64 = 147
	guidPkgMobCreeper   uint64 = 149
	guidCDOMobCreeper   uint64 = 151
	guidPkgMobSpider    uint64 = 153
	guidCDOMobSpider    uint64 = 155
	guidPkgMobSlime     uint64 = 157
	guidCDOMobSlime     uint64 = 159
	guidPkgMobVanguard  uint64 = 161
	guidCDOMobVanguard  uint64 = 163
	guidPkgMobGeomancer uint64 = 165
	guidCDOMobGeomancer uint64 = 167

	// Phase 5 additional retail Elites & Bosses (DT_MobType1/2/3Definition.json).
	guidPkgMobVindicator    uint64 = 331
	guidCDOMobVindicator    uint64 = 333
	guidPkgMobPillager      uint64 = 335
	guidCDOMobPillager      uint64 = 337
	guidPkgMobWitch         uint64 = 339
	guidCDOMobWitch         uint64 = 341
	guidPkgMobEnderman      uint64 = 343
	guidCDOMobEnderman      uint64 = 345
	guidPkgMobRedstoneBoss  uint64 = 347
	guidCDOMobRedstoneBoss  uint64 = 349
	guidPkgMobMossBoss      uint64 = 351
	guidCDOMobMossBoss      uint64 = 353
	guidPkgMobSupremeEvoker uint64 = 355
	guidCDOMobSupremeEvoker uint64 = 357
	guidPkgMobSoulConstruct uint64 = 359
	guidCDOMobSoulConstruct uint64 = 361

	tagLifeDead = "SW.State.Life.Dead"
)

func init() {
	mobExports := []ue5.NetGUIDExport{
		{GUID: guidPkgMobZombie, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Zombie/BP_Zombie"},
		{GUID: guidCDOMobZombie, OuterGUID: guidPkgMobZombie, Path: "Default__BP_Zombie_C"},
		{GUID: guidPkgMobSkeleton, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Skeleton/BP_Skeleton"},
		{GUID: guidCDOMobSkeleton, OuterGUID: guidPkgMobSkeleton, Path: "Default__BP_Skeleton_C"},
		{GUID: guidPkgMobCreeper, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Creeper/BP_Creeper"},
		{GUID: guidCDOMobCreeper, OuterGUID: guidPkgMobCreeper, Path: "Default__BP_Creeper_C"},
		{GUID: guidPkgMobSpider, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Spider/BP_Spider"},
		{GUID: guidCDOMobSpider, OuterGUID: guidPkgMobSpider, Path: "Default__BP_Spider_C"},
		{GUID: guidPkgMobSlime, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Slime/SlimeLarge/BP_SlimeLarge"},
		{GUID: guidCDOMobSlime, OuterGUID: guidPkgMobSlime, Path: "Default__BP_SlimeLarge_C"},
		{GUID: guidPkgMobVanguard, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Skeleton_Vanguard/BP_SkeletonVanguard"},
		{GUID: guidCDOMobVanguard, OuterGUID: guidPkgMobVanguard, Path: "Default__BP_SkeletonVanguard_C"},
		{GUID: guidPkgMobGeomancer, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Illagers/Geomancer/BP_Geomancer"},
		{GUID: guidCDOMobGeomancer, OuterGUID: guidPkgMobGeomancer, Path: "Default__BP_Geomancer_C"},
		{GUID: guidPkgMobVindicator, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Illagers/Vindicator/BP_Vindicator"},
		{GUID: guidCDOMobVindicator, OuterGUID: guidPkgMobVindicator, Path: "Default__BP_Vindicator_C"},
		{GUID: guidPkgMobPillager, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Illagers/Pillager/BP_Pillager"},
		{GUID: guidCDOMobPillager, OuterGUID: guidPkgMobPillager, Path: "Default__BP_Pillager_C"},
		{GUID: guidPkgMobWitch, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Witch/BP_Witch"},
		{GUID: guidCDOMobWitch, OuterGUID: guidPkgMobWitch, Path: "Default__BP_Witch_C"},
		{GUID: guidPkgMobEnderman, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Enderman/BP_Enderman"},
		{GUID: guidCDOMobEnderman, OuterGUID: guidPkgMobEnderman, Path: "Default__BP_Enderman_C"},
		{GUID: guidPkgMobRedstoneBoss, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Bosses/Monstrosities/Redstone/BP_Monstrosity_RedStone"},
		{GUID: guidCDOMobRedstoneBoss, OuterGUID: guidPkgMobRedstoneBoss, Path: "Default__BP_Monstrosity_RedStone_C"},
		{GUID: guidPkgMobMossBoss, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Bosses/Monstrosities/Moss/BP_Monstrosity_Moss"},
		{GUID: guidCDOMobMossBoss, OuterGUID: guidPkgMobMossBoss, Path: "Default__BP_Monstrosity_Moss_C"},
		{GUID: guidPkgMobSupremeEvoker, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Bosses/Illager_SupremeEvoker/BP_Illager_SupremeEvoker"},
		{GUID: guidCDOMobSupremeEvoker, OuterGUID: guidPkgMobSupremeEvoker, Path: "Default__BP_Illager_SupremeEvoker_C"},
		{GUID: guidPkgMobSoulConstruct, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Bosses/Soul_Construct/BP_SoulConstruct"},
		{GUID: guidCDOMobSoulConstruct, OuterGUID: guidPkgMobSoulConstruct, Path: "Default__BP_SoulConstruct_C"},
	}
	for _, e := range mobExports {
		staticNetGUIDDefs[e.GUID] = e
	}
}

type mobArchetype struct {
	Name          string
	TypeTag       string
	PkgGUID       uint64
	CDOGUID       uint64
	MaxHP         float32
	Speed         float64 // cm/s
	Damage        float32
	AttackRange   float64 // cm
	AggroRange    float64 // cm
	AttackCD      time.Duration
	XPReward      float32
	SoulReward    float32
	EmeraldMin    float32
	DropChance    float64
	IsBoss        bool
	IsExplosive   bool   // Creeper fuse & explosion
	ProjPkgGUID   uint64 // non-zero => fires physical 3D projectile on attack
	ProjCDOGUID   uint64
	ProjSpeed     float64
	ProjImpactCue string
}

var (
	mobZombie = mobArchetype{
		Name: "Zombie", TypeTag: "SW.Mob.Zombie",
		PkgGUID: guidPkgMobZombie, CDOGUID: guidCDOMobZombie,
		MaxHP: 60, Speed: 230, Damage: 10, AttackRange: 170, AggroRange: 620,
		AttackCD: 1800 * time.Millisecond, XPReward: 35, SoulReward: 15, EmeraldMin: 12, DropChance: 0.45,
	}
	mobSkeleton = mobArchetype{
		Name: "Skeleton", TypeTag: "SW.Mob.Skeleton",
		PkgGUID: guidPkgMobSkeleton, CDOGUID: guidCDOMobSkeleton,
		MaxHP: 50, Speed: 260, Damage: 12, AttackRange: 480, AggroRange: 720,
		AttackCD: 2100 * time.Millisecond, XPReward: 40, SoulReward: 18, EmeraldMin: 15, DropChance: 0.50,
		ProjPkgGUID: guidPkgProjSkeletonArrow, ProjCDOGUID: guidCDOProjSkeletonArrow, ProjSpeed: 1200,
	}
	mobSpider = mobArchetype{
		Name: "Spider", TypeTag: "SW.Mob.Spider",
		PkgGUID: guidPkgMobSpider, CDOGUID: guidCDOMobSpider,
		MaxHP: 55, Speed: 320, Damage: 11, AttackRange: 260, AggroRange: 660,
		AttackCD: 1700 * time.Millisecond, XPReward: 40, SoulReward: 18, EmeraldMin: 15, DropChance: 0.50,
		ProjPkgGUID: guidPkgProjSpiderWeb, ProjCDOGUID: guidCDOProjSpiderWeb, ProjSpeed: 900, ProjImpactCue: cueStatusWebbed,
	}
	mobCreeper = mobArchetype{
		Name: "Creeper", TypeTag: "SW.Mob.Creeper",
		PkgGUID: guidPkgMobCreeper, CDOGUID: guidCDOMobCreeper,
		MaxHP: 65, Speed: 280, Damage: 28, AttackRange: 195, AggroRange: 650,
		AttackCD: 2400 * time.Millisecond, XPReward: 55, SoulReward: 22, EmeraldMin: 20, DropChance: 0.60,
		IsExplosive: true,
	}
	mobSlime = mobArchetype{
		Name: "Slime", TypeTag: "SW.Mob.Slime",
		PkgGUID: guidPkgMobSlime, CDOGUID: guidCDOMobSlime,
		MaxHP: 80, Speed: 190, Damage: 14, AttackRange: 190, AggroRange: 600,
		AttackCD: 1900 * time.Millisecond, XPReward: 50, SoulReward: 20, EmeraldMin: 18, DropChance: 0.55,
	}
	mobVindicator = mobArchetype{
		Name: "Vindicator", TypeTag: "SW.Mob.Vindicator",
		PkgGUID: guidPkgMobVindicator, CDOGUID: guidCDOMobVindicator,
		MaxHP: 95, Speed: 300, Damage: 16, AttackRange: 190, AggroRange: 700,
		AttackCD: 1500 * time.Millisecond, XPReward: 65, SoulReward: 24, EmeraldMin: 24, DropChance: 0.65,
	}
	mobPillager = mobArchetype{
		Name: "Pillager", TypeTag: "SW.Mob.Pillager",
		PkgGUID: guidPkgMobPillager, CDOGUID: guidCDOMobPillager,
		MaxHP: 80, Speed: 260, Damage: 15, AttackRange: 520, AggroRange: 760,
		AttackCD: 2000 * time.Millisecond, XPReward: 60, SoulReward: 22, EmeraldMin: 22, DropChance: 0.60,
		ProjPkgGUID: guidPkgProjPillagerArrow, ProjCDOGUID: guidCDOProjPillagerArrow, ProjSpeed: 1350,
	}
	mobWitch = mobArchetype{
		Name: "Witch", TypeTag: "SW.Mob.Witch",
		PkgGUID: guidPkgMobWitch, CDOGUID: guidCDOMobWitch,
		MaxHP: 90, Speed: 240, Damage: 16, AttackRange: 480, AggroRange: 740,
		AttackCD: 2200 * time.Millisecond, XPReward: 70, SoulReward: 28, EmeraldMin: 28, DropChance: 0.70,
		ProjPkgGUID: guidPkgProjSoulOrb, ProjCDOGUID: guidCDOProjSoulOrb, ProjSpeed: 950,
	}
	mobEnderman = mobArchetype{
		Name: "Enderman", TypeTag: "SW.Mob.Enderman",
		PkgGUID: guidPkgMobEnderman, CDOGUID: guidCDOMobEnderman,
		MaxHP: 145, Speed: 340, Damage: 22, AttackRange: 210, AggroRange: 800,
		AttackCD: 1600 * time.Millisecond, XPReward: 110, SoulReward: 40, EmeraldMin: 42, DropChance: 0.90, IsBoss: true,
	}
	mobVanguard = mobArchetype{
		Name: "Vanguard", TypeTag: "SW.Mob.Vanguard",
		PkgGUID: guidPkgMobVanguard, CDOGUID: guidCDOMobVanguard,
		MaxHP: 140, Speed: 270, Damage: 20, AttackRange: 210, AggroRange: 780,
		AttackCD: 1700 * time.Millisecond, XPReward: 110, SoulReward: 35, EmeraldMin: 40, DropChance: 1.0, IsBoss: true,
	}
	mobGeomancer = mobArchetype{
		Name: "Geomancer", TypeTag: "SW.Mob.Geomancer",
		PkgGUID: guidPkgMobGeomancer, CDOGUID: guidCDOMobGeomancer,
		MaxHP: 120, Speed: 250, Damage: 18, AttackRange: 500, AggroRange: 800,
		AttackCD: 2200 * time.Millisecond, XPReward: 120, SoulReward: 40, EmeraldMin: 45, DropChance: 1.0, IsBoss: true,
		ProjPkgGUID: guidPkgProjSoulOrb, ProjCDOGUID: guidCDOProjSoulOrb, ProjSpeed: 880, ProjImpactCue: cueGeomancerPillar,
	}
	mobRedstoneMonstrosity = mobArchetype{
		Name: "RedstoneMonstrosity", TypeTag: "SW.Mob.Monstrosity.RedStone",
		PkgGUID: guidPkgMobRedstoneBoss, CDOGUID: guidCDOMobRedstoneBoss,
		MaxHP: 320, Speed: 210, Damage: 28, AttackRange: 260, AggroRange: 880,
		AttackCD: 2100 * time.Millisecond, XPReward: 260, SoulReward: 70, EmeraldMin: 90, DropChance: 1.0, IsBoss: true,
	}
	mobMossMonstrosity = mobArchetype{
		Name: "MossMonstrosity", TypeTag: "SW.Mob.Monstrosity.Moss",
		PkgGUID: guidPkgMobMossBoss, CDOGUID: guidCDOMobMossBoss,
		MaxHP: 280, Speed: 220, Damage: 24, AttackRange: 250, AggroRange: 860,
		AttackCD: 2000 * time.Millisecond, XPReward: 240, SoulReward: 65, EmeraldMin: 80, DropChance: 1.0, IsBoss: true,
	}
	mobSupremeEvoker = mobArchetype{
		Name: "SupremeEvoker", TypeTag: "SW.Mob.SupremeEvoker",
		PkgGUID: guidPkgMobSupremeEvoker, CDOGUID: guidCDOMobSupremeEvoker,
		MaxHP: 300, Speed: 255, Damage: 24, AttackRange: 560, AggroRange: 900,
		AttackCD: 2000 * time.Millisecond, XPReward: 300, SoulReward: 80, EmeraldMin: 100, DropChance: 1.0, IsBoss: true,
		ProjPkgGUID: guidPkgProjSoulOrb, ProjCDOGUID: guidCDOProjSoulOrb, ProjSpeed: 1050, ProjImpactCue: cueGeomancerPillar,
	}
	mobSoulConstruct = mobArchetype{
		Name: "SoulConstruct", TypeTag: "SW.Mob.SoulConstruct",
		PkgGUID: guidPkgMobSoulConstruct, CDOGUID: guidCDOMobSoulConstruct,
		MaxHP: 260, Speed: 230, Damage: 22, AttackRange: 500, AggroRange: 860,
		AttackCD: 2100 * time.Millisecond, XPReward: 250, SoulReward: 75, EmeraldMin: 85, DropChance: 1.0, IsBoss: true,
		ProjPkgGUID: guidPkgProjSoulOrb, ProjCDOGUID: guidCDOProjSoulOrb, ProjSpeed: 980, ProjImpactCue: cueSoulStompRipple,
	}
)

type mobEntity struct {
	ID             uint64
	Arch           mobArchetype
	ActorGUID      uint64 // even dynamic NetGUID >= 4000
	HealthAttrGUID uint64 // even dynamic NetGUID
	ASCGUID        uint64 // odd static NetGUID >= 4001
	AreaTag        string
	HomePos        ue5.Vec3
	Pos            ue5.Vec3
	Rot            ue5.Rotator
	Vel            ue5.Vec3
	HP             float32
	MaxHP          float32
	Alive          bool
	Despawned      bool
	Enraged        bool // Boss Phase 2 (<50% HP) triggered
	DeadAt         time.Time
	RespawnAt      time.Time
	LastAttackAt   time.Time
	LastMoveSend   time.Time
}

func (s *session) addMobLocked(arch mobArchetype, areaTag string, pos ue5.Vec3) *mobEntity {
	s.nextMobID++
	idx := s.nextMobID
	baseEven := uint64(4000 + idx*8)
	m := &mobEntity{
		ID:             idx,
		Arch:           arch,
		ActorGUID:      baseEven,
		HealthAttrGUID: baseEven + 2,
		ASCGUID:        uint64(4001 + idx*2),
		AreaTag:        areaTag,
		HomePos:        pos,
		Pos:            pos,
		HP:             arch.MaxHP,
		MaxHP:          arch.MaxHP,
		Alive:          true,
	}
	s.mobs = append(s.mobs, m)
	return m
}

// initWorldMobsLocked populates the initial Overworld Camp skirmish wave along
// the southern training clearing well outside aggro range (> 1200 cm) of the
// campfire spawn and Camp NPC plaza at Z=6350 so idle players are not attacked
// while browsing menus or vendors, while keeping training mobs a short walk away.
func (s *session) initWorldMobsLocked() {
	if len(s.mobs) > 0 {
		return
	}
	cx, cy, cz := defaultOverworldSpawn.X, defaultOverworldSpawn.Y, 6350.0
	s.addMobLocked(mobZombie, "SW.Area.Camp", ue5.Vec3{X: cx - 1080, Y: cy + 720, Z: cz})
	s.addMobLocked(mobZombie, "SW.Area.Camp", ue5.Vec3{X: cx - 1220, Y: cy + 860, Z: cz})
	s.addMobLocked(mobSkeleton, "SW.Area.Camp", ue5.Vec3{X: cx - 1140, Y: cy + 980, Z: cz})
	s.addMobLocked(mobSpider, "SW.Area.Camp", ue5.Vec3{X: cx - 980, Y: cy + 900, Z: cz})
}

// replicateMobToPeer spawns mob as a RoleSimulatedProxy AMobCharacter on peer
// with its ADungeonsBaseCharacter OnActorChannelOpen tail, AbilitySystem
// (SW.State.Life.Alive), and ATR_Health so floating enemy health bars render.
func (s *session) replicateMobToPeer(peer *cleanPeer, mob *mobEntity) {
	s.mu.Lock()
	if !peer.worldSpawned || mob.Despawned {
		s.mu.Unlock()
		return
	}
	if _, already := peer.actorChByGUID[mob.ActorGUID]; already {
		s.mu.Unlock()
		return
	}
	if _, ok := peer.actorChByGUID[guidGameState]; !ok {
		s.mu.Unlock()
		return
	}
	exports := peer.collectExportsLocked(mob.Arch.PkgGUID, mob.Arch.CDOGUID, guidClassATRHealth)
	mobCh := peer.allocActorChannelLocked(mob.ActorGUID)
	mobSeq := peer.nextChSeqLocked(mobCh)
	pos := mob.Pos
	hp, maxHP := mob.HP, mob.MaxHP
	alive := mob.Alive
	actorGUID := mob.ActorGUID
	ascGUID := mob.ASCGUID
	healthAttrGUID := mob.HealthAttrGUID
	arch := mob.Arch
	s.mu.Unlock()

	rw := ue5.NewRepWriter()
	rw.WriteBool(ue5.RepActorReplicateMovement, true)
	rw.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	rw.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	rw.WriteUint8(ue5.RepCharacterReplicatedMovementMode, ue5.MoveModeWalking)
	repData, repBits := rw.Finish()
	tail, tailBits := ue5.BuildDungeonsCharacterChannelOpenTail(arch.TypeTag)

	s.sendBunch(peer, ue5.BuildActorOpenBunch(mobCh, mobSeq, exports, ue5.NewActorParams{
		ActorGUID:           actorGUID,
		ArchetypeGUID:       arch.CDOGUID,
		LevelGUID:           0,
		HasLocation:         true,
		Location:            pos,
		ChannelOpenTail:     tail,
		ChannelOpenTailBits: tailBits,
	}, repData, repBits))

	// Bind mob AbilitySystem + ATR_Health.
	ascExports := []ue5.NetGUIDExport{{
		GUID:      ascGUID,
		OuterGUID: actorGUID,
		Path:      "AbilitySystem",
	}}
	lifeTag := tagLifeAlive
	if !alive {
		lifeTag = tagLifeDead
	}
	ascRep := ue5.NewRepWriter()
	ascRep.WriteObjectGUID(ue5.RepASCOwnerActor, actorGUID)
	ascRep.WriteObjectGUID(ue5.RepASCAvatarActor, actorGUID)
	ascRep.WriteMinimalReplicationTagCountMap(ue5.RepASCReplicatedLooseTags, []string{lifeTag})
	ascRep.WriteBool(ue5.RepASCHasSpawned, true)
	ascData, ascBits := ascRep.Finish()

	s.mu.Lock()
	ascSeq := peer.nextChSeqLocked(mobCh)
	s.mu.Unlock()
	s.sendBunch(peer, ue5.BuildSubobjectUpdateBunch(mobCh, ascSeq, ascExports, ascGUID, ascData, ascBits))

	hpRep := ue5.NewRepWriter()
	hpRep.WriteGameplayAttributeData(ue5.RepATRHealthBase, hp, hp)
	hpRep.WriteGameplayAttributeData(ue5.RepATRHealthMinBase, 0, 0)
	hpRep.WriteGameplayAttributeData(ue5.RepATRHealthMaxBase, maxHP, maxHP)
	hpData, hpBits := hpRep.Finish()

	spawnedRep := ue5.NewRepWriter()
	spawnedRep.WriteObjectArray(ue5.RepASCSpawnedAttributes, []uint64{healthAttrGUID})
	spData, spBits := spawnedRep.Finish()

	s.mu.Lock()
	hpSeq := peer.nextChSeqLocked(mobCh)
	s.mu.Unlock()
	s.sendBunch(peer, ue5.BuildDynamicSubobjectBunch(mobCh, hpSeq, nil, healthAttrGUID, guidClassATRHealth, hpData, hpBits, ascGUID, spData, spBits))
}

func (s *session) broadcastMobHealth(mob *mobEntity) {
	s.mu.Lock()
	hp, maxHP := mob.HP, mob.MaxHP
	actorGUID := mob.ActorGUID
	healthAttrGUID := mob.HealthAttrGUID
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
	hpRep := ue5.NewRepWriter()
	hpRep.WriteGameplayAttributeData(ue5.RepATRHealthBase, hp, hp)
	hpRep.WriteGameplayAttributeData(ue5.RepATRHealthMaxBase, maxHP, maxHP)
	hpData, hpBits := hpRep.Finish()
	for _, t := range targets {
		s.sendBunch(t.p, ue5.BuildDynamicSubobjectBunch(t.ch, t.seq, nil, healthAttrGUID, guidClassATRHealth, hpData, hpBits, 0, nil, 0))
	}
}

func (s *session) broadcastMobDeath(mob *mobEntity) {
	s.broadcastMobHealth(mob)
	s.mu.Lock()
	actorGUID := mob.ActorGUID
	ascGUID := mob.ASCGUID
	pos := mob.Pos
	isExplosive := mob.Arch.IsExplosive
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
	ascRep := ue5.NewRepWriter()
	ascRep.WriteMinimalReplicationTagCountMap(ue5.RepASCReplicatedLooseTags, []string{tagLifeDead})
	ascData, ascBits := ascRep.Finish()
	for _, t := range targets {
		s.sendBunch(t.p, ue5.BuildSubobjectUpdateBunch(t.ch, t.seq, nil, ascGUID, ascData, ascBits))
	}
	deathCue := cueDeathGeneric
	if isExplosive {
		deathCue = cueExplosionCreeper
	}
	s.broadcastGameplayCue(actorGUID, ascGUID, deathCue, ue5.GameplayCueParams{
		HasLocation:    true,
		Location:       pos,
		InstigatorGUID: actorGUID,
	})
}

func (s *session) broadcastMobMovement(mob *mobEntity) {
	s.mu.Lock()
	actorGUID := mob.ActorGUID
	pos, vel, rot := mob.Pos, mob.Vel, mob.Rot
	type target struct {
		p  *cleanPeer
		ch uint32
	}
	var targets []target
	for _, p := range s.peers {
		if !p.worldSpawned {
			continue
		}
		if ch, ok := p.actorChByGUID[actorGUID]; ok {
			targets = append(targets, target{p: p, ch: ch})
		}
	}
	s.mu.Unlock()
	if len(targets) == 0 {
		return
	}
	rw := ue5.NewRepWriter()
	rw.WriteRepMovement(ue5.RepActorReplicatedMovement, ue5.RepMovement{
		Location:       pos,
		LinearVelocity: vel,
		Rotation:       rot,
	})
	rw.WriteUint8(ue5.RepCharacterReplicatedMovementMode, ue5.MoveModeWalking)
	repData, repBits := rw.Finish()
	for _, t := range targets {
		s.sendBunch(t.p, ue5.BuildActorUnreliableUpdateBunch(t.ch, repData, repBits))
	}
}

func (s *session) despawnMobOnPeers(mob *mobEntity) {
	s.mu.Lock()
	actorGUID := mob.ActorGUID
	mob.Despawned = true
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
