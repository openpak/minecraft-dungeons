package gameserver

import (
	"math"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

// Static odd NetGUIDs for physical 3D flying Projectile Blueprints verified
// from DT_ProjectileDefinition.json (Switch v1.2.2.0).
const (
	guidPkgProjPlayerBow      uint64 = 301
	guidCDOProjPlayerBow      uint64 = 303
	guidPkgProjPlayerCrossbow uint64 = 305
	guidCDOProjPlayerCrossbow uint64 = 307
	guidPkgProjSkeletonArrow  uint64 = 309
	guidCDOProjSkeletonArrow  uint64 = 311
	guidPkgProjSpiderWeb      uint64 = 313
	guidCDOProjSpiderWeb      uint64 = 315
	guidPkgProjPillagerArrow  uint64 = 317
	guidCDOProjPillagerArrow  uint64 = 319
	guidPkgProjSoulOrb        uint64 = 321
	guidCDOProjSoulOrb        uint64 = 323
)

func init() {
	projExports := []ue5.NetGUIDExport{
		{GUID: guidPkgProjPlayerBow, OuterGUID: 0, Path: "/Game/Spicewood/Actors/Equipment/RangedWeapons/Projectiles/BP_BowArrow"},
		{GUID: guidCDOProjPlayerBow, OuterGUID: guidPkgProjPlayerBow, Path: "Default__BP_BowArrow_C"},
		{GUID: guidPkgProjPlayerCrossbow, OuterGUID: 0, Path: "/Game/Spicewood/Actors/Equipment/RangedWeapons/Projectiles/BP_CrossbowDefault_Arrow"},
		{GUID: guidCDOProjPlayerCrossbow, OuterGUID: guidPkgProjPlayerCrossbow, Path: "Default__BP_CrossbowDefault_Arrow_C"},
		{GUID: guidPkgProjSkeletonArrow, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Skeleton/BP_Skeleton_Arrow"},
		{GUID: guidCDOProjSkeletonArrow, OuterGUID: guidPkgProjSkeletonArrow, Path: "Default__BP_Skeleton_Arrow_C"},
		{GUID: guidPkgProjSpiderWeb, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Spider/BP_SpiderWebProj"},
		{GUID: guidCDOProjSpiderWeb, OuterGUID: guidPkgProjSpiderWeb, Path: "Default__BP_SpiderWebProj_C"},
		{GUID: guidPkgProjPillagerArrow, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Illagers/Pillager/BP_Pillager_Arrow"},
		{GUID: guidCDOProjPillagerArrow, OuterGUID: guidPkgProjPillagerArrow, Path: "Default__BP_Pillager_Arrow_C"},
		{GUID: guidPkgProjSoulOrb, OuterGUID: 0, Path: "/Game/Spicewood/Art/Characters/Enemies/Soulstated/BP_SoulOrbProjectile"},
		{GUID: guidCDOProjSoulOrb, OuterGUID: guidPkgProjSoulOrb, Path: "Default__BP_SoulOrbProjectile_C"},
	}
	for _, e := range projExports {
		staticNetGUIDDefs[e.GUID] = e
	}
}

type projectileEntity struct {
	ID         uint64
	ActorGUID  uint64 // even dynamic NetGUID >= 16000
	TypeTag    string // DT_ProjectileDefinition TypeTag for ABaseProjectile::OnActorChannelOpen (0x4c1dfd4 -> 0x458fc38)
	PkgGUID    uint64
	CDOGUID    uint64
	AreaTag    string
	FromPlayer bool
	OwnerPeer  *cleanPeer
	Pos        ue5.Vec3
	Vel        ue5.Vec3
	Rot        ue5.Rotator
	Damage     float32
	ImpactCue  string
	ExpiresAt  time.Time
	Done       bool
}

func projectileTypeTagForCDO(cdoGUID uint64) string {
	switch cdoGUID {
	case guidCDOProjPlayerBow:
		return "SW.Projectile.Type.PlayerBow"
	case guidCDOProjPlayerCrossbow:
		return "SW.Projectile.Type.PlayerCrossbow"
	case guidCDOProjSkeletonArrow:
		return "SW.Projectile.Type.SkeletonBow"
	case guidCDOProjSpiderWeb:
		return "SW.Projectile.Type.SpiderWeb"
	case guidCDOProjPillagerArrow:
		return "SW.Projectile.Type.PillagerBow"
	case guidCDOProjSoulOrb:
		return "SW.Projectile.Type.SoulOrb"
	default:
		return "SW.Projectile.Type.PlayerBow"
	}
}

// spawnProjectile launches a physical 3D flying projectile actor and replicates
// it across all peers in the area.
func (s *session) spawnProjectile(pkgGUID, cdoGUID uint64, areaTag string, fromPlayer bool, owner *cleanPeer, start, target ue5.Vec3, speed float64, damage float32, impactCue string) *projectileEntity {
	dx := target.X - start.X
	dy := target.Y - start.Y
	dz := target.Z - start.Z
	d := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if d < 1 {
		dx, dy, dz, d = 1, 0, 0, 1
	}
	vx, vy, vz := (dx/d)*speed, (dy/d)*speed, (dz/d)*speed
	yaw := math.Atan2(dy, dx) * 180 / math.Pi

	s.mu.Lock()
	s.nextProjID++
	idx := s.nextProjID
	pr := &projectileEntity{
		ID:         idx,
		ActorGUID:  uint64(16000 + idx*2),
		TypeTag:    projectileTypeTagForCDO(cdoGUID),
		PkgGUID:    pkgGUID,
		CDOGUID:    cdoGUID,
		AreaTag:    areaTag,
		FromPlayer: fromPlayer,
		OwnerPeer:  owner,
		Pos:        ue5.Vec3{X: start.X, Y: start.Y, Z: start.Z + 70},
		Vel:        ue5.Vec3{X: vx, Y: vy, Z: vz},
		Rot:        ue5.Rotator{Yaw: yaw},
		Damage:     damage,
		ImpactCue:  impactCue,
		ExpiresAt:  time.Now().Add(1500 * time.Millisecond),
	}
	s.projectiles = append(s.projectiles, pr)
	peers := make([]*cleanPeer, 0, len(s.peers))
	for _, p := range s.peers {
		if p.worldSpawned && (p.activeAreaTag == "" || areaTag == "" || p.activeAreaTag == areaTag) {
			peers = append(peers, p)
		}
	}
	s.mu.Unlock()

	for _, p := range peers {
		s.replicateProjectileToPeer(p, pr)
	}
	return pr
}

func (s *session) replicateProjectileToPeer(peer *cleanPeer, pr *projectileEntity) {
	s.mu.Lock()
	if !peer.worldSpawned || pr.Done {
		s.mu.Unlock()
		return
	}
	if _, already := peer.actorChByGUID[pr.ActorGUID]; already {
		s.mu.Unlock()
		return
	}
	gsCh, ok := peer.actorChByGUID[guidGameState]
	if !ok {
		s.mu.Unlock()
		return
	}
	exports := peer.collectExportsLocked(pr.PkgGUID, pr.CDOGUID)
	ch := peer.allocActorChannelLocked(pr.ActorGUID)
	seq := peer.nextChSeqLocked(ch)
	pos, vel, rot := pr.Pos, pr.Vel, pr.Rot
	actorGUID, cdoGUID, typeTag := pr.ActorGUID, pr.CDOGUID, pr.TypeTag
	s.mu.Unlock()

	if len(exports) > 0 {
		s.sendNetGUIDExports(peer, gsCh, exports)
	}

	// ABaseProjectile inherits AItemActor::OnActorChannelOpen (0x4c1dfd4 -> 0x458fc38),
	// reading (FName TypeTag, uint64, TArray Count=0) before RepLayout properties.
	tail, tailBits := ue5.BuildDungeonsCharacterChannelOpenTail(typeTag)

	rw := ue5.NewRepWriter()
	rw.WriteBool(ue5.RepActorReplicateMovement, true)
	rw.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	rw.WriteRepMovement(ue5.RepActorReplicatedMovement, ue5.RepMovement{
		Location:       pos,
		LinearVelocity: vel,
		Rotation:       rot,
	})
	rw.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	repData, repBits := rw.Finish()
	s.sendBunch(peer, ue5.BuildActorOpenBunch(ch, seq, nil, ue5.NewActorParams{
		ActorGUID:           actorGUID,
		ArchetypeGUID:       cdoGUID,
		LevelGUID:           0,
		HasLocation:         true,
		Location:            pos,
		HasVelocity:         true,
		Velocity:            vel,
		ChannelOpenTail:     tail,
		ChannelOpenTailBits: tailBits,
	}, repData, repBits))
}

func (s *session) broadcastProjectileMovement(pr *projectileEntity) {
	s.mu.Lock()
	actorGUID := pr.ActorGUID
	pos, vel, rot := pr.Pos, pr.Vel, pr.Rot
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
	repData, repBits := rw.Finish()
	for _, t := range targets {
		s.sendBunch(t.p, ue5.BuildActorUnreliableUpdateBunch(t.ch, repData, repBits))
	}
}

func (s *session) despawnProjectileOnPeers(pr *projectileEntity) {
	s.mu.Lock()
	actorGUID := pr.ActorGUID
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

// stepProjectiles advances flying 3D arrows, spider webs, and boss soul orbs
// at 10 Hz, resolves enemy-projectile impacts on Heroes, and cleans up expired
// projectiles via BuildActorCloseBunch.
func (s *session) stepProjectiles(now time.Time) {
	dt := pveTickInterval.Seconds()
	var moved []*projectileEntity
	var despawn []*projectileEntity
	type heroHit struct {
		peer   *cleanPeer
		downed bool
		cue    string
		pos    ue5.Vec3
		dmg    float32
	}
	var heroHits []heroHit

	s.mu.Lock()
	remaining := s.projectiles[:0]
	for _, pr := range s.projectiles {
		if pr.Done || !now.Before(pr.ExpiresAt) {
			pr.Done = true
			despawn = append(despawn, pr)
			continue
		}
		pr.Pos.X += pr.Vel.X * dt
		pr.Pos.Y += pr.Vel.Y * dt
		pr.Pos.Z += pr.Vel.Z * dt

		if !pr.FromPlayer && pr.Damage > 0 {
			hit := false
			for _, p := range s.peers {
				if !p.worldSpawned || p.heroDowned {
					continue
				}
				if p.activeAreaTag != "" && pr.AreaTag != "" && p.activeAreaTag != pr.AreaTag {
					continue
				}
				if dist2D(pr.Pos, p.spawnPos) <= 130 {
					_, _, armorPow, _, _, _ := computeEquippedPower(p.inventory)
					mit := 1.0 - math.Min(0.45, float64(armorPow)*0.01)
					dmg := float32(math.Max(2, float64(pr.Damage)*mit))
					p.heroHealth -= dmg
					downed := false
					if p.heroHealth <= 0 {
						p.heroHealth = 0
						p.heroDowned = true
						p.heroDownedAt = now
						downed = true
					}
					heroHits = append(heroHits, heroHit{peer: p, downed: downed, cue: pr.ImpactCue, pos: p.spawnPos, dmg: dmg})
					hit = true
					break
				}
			}
			if hit {
				pr.Done = true
				despawn = append(despawn, pr)
				continue
			}
		}
		moved = append(moved, pr)
		remaining = append(remaining, pr)
	}
	s.projectiles = remaining
	s.mu.Unlock()

	for _, pr := range moved {
		s.broadcastProjectileMovement(pr)
	}
	for _, pr := range despawn {
		s.despawnProjectileOnPeers(pr)
	}
	for _, h := range heroHits {
		if h.cue != "" {
			s.sendHeroGameplayCue(h.peer, h.cue, h.pos, h.dmg)
		}
		if h.downed {
			s.onHeroDowned(h.peer)
		} else {
			s.syncHeroHealth(h.peer)
		}
	}
}
