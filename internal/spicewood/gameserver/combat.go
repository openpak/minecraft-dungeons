package gameserver

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

const (
	pveTickInterval     = 100 * time.Millisecond
	mobDespawnDelay     = 3 * time.Second
	mobRespawnDelay     = 18 * time.Second
	heroAutoRespawnTime = 6 * time.Second
)

// runPvESimulation runs the authoritative 10 Hz PvE simulation for all mobs,
// projectiles, ground loot drops, hero downed/respawn timers, and respawning
// chests/pots in this session.
func (s *session) runPvESimulation() {
	ticker := time.NewTicker(pveTickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case now := <-ticker.C:
			s.tickReliableRetransmit(now)
			s.stepPvE(now)
		}
	}
}

func dist2D(a, b ue5.Vec3) float64 {
	dx := a.X - b.X
	dy := a.Y - b.Y
	return math.Hypot(dx, dy)
}

type pendingMobShot struct {
	pkgGUID   uint64
	cdoGUID   uint64
	areaTag   string
	start     ue5.Vec3
	target    ue5.Vec3
	speed     float64
	damage    float32
	impactCue string
}

func (s *session) stepPvE(now time.Time) {
	dt := pveTickInterval.Seconds()

	var movedMobs []*mobEntity
	var despawnMobs []*mobEntity
	var respawnMobs []*mobEntity
	var explodedCreepers []*mobEntity
	var mobShots []pendingMobShot
	var damagedPeers []*cleanPeer
	var downedPeers []*cleanPeer
	var revivedPeers []*cleanPeer
	var respawnChests []*lootChestEntity

	s.mu.Lock()
	var activePeers []*cleanPeer
	for _, p := range s.peers {
		if !p.worldSpawned {
			continue
		}
		// Auto-respawn downed heroes after heroAutoRespawnTime.
		if p.heroDowned && now.Sub(p.heroDownedAt) >= heroAutoRespawnTime {
			p.heroDowned = false
			p.heroHealth = p.heroMaxHealth
			p.spawnPos = p.initialSpawnPos
			revivedPeers = append(revivedPeers, p)
			continue
		}
		// Skip combat aggro while peer is still in initial terrain-stream hold.
		if p.levelsVisSeen && now.Sub(p.levelsVisAt) < terrainStreamHoldWindow+2*time.Second {
			continue
		}
		if !p.heroDowned {
			activePeers = append(activePeers, p)
		}
	}

	for _, mob := range s.mobs {
		if !mob.Alive {
			if !mob.Despawned && !mob.DeadAt.IsZero() && now.Sub(mob.DeadAt) >= mobDespawnDelay {
				despawnMobs = append(despawnMobs, mob)
			} else if mob.Despawned && !mob.RespawnAt.IsZero() && !now.Before(mob.RespawnAt) {
				mob.Alive = true
				mob.Despawned = false
				mob.Enraged = false
				mob.HP = mob.MaxHP
				mob.Pos = mob.HomePos
				mob.Vel = ue5.Vec3{}
				mob.DeadAt = time.Time{}
				mob.RespawnAt = time.Time{}
				// Allocate a fresh dynamic ActorGUID so re-opening is clean on UE5 clients.
				s.nextMobID++
				baseEven := uint64(4000 + s.nextMobID*8)
				mob.ActorGUID = baseEven
				mob.HealthAttrGUID = baseEven + 2
				mob.ASCGUID = uint64(4001 + s.nextMobID*2)
				respawnMobs = append(respawnMobs, mob)
			}
			continue
		}

		if len(activePeers) == 0 {
			continue
		}

		// Find nearest alive Hero in the same area.
		var target *cleanPeer
		bestDist := math.MaxFloat64
		for _, p := range activePeers {
			if p.activeAreaTag != "" && mob.AreaTag != "" && p.activeAreaTag != mob.AreaTag {
				continue
			}
			d := dist2D(mob.Pos, p.spawnPos)
			if d < bestDist {
				bestDist = d
				target = p
			}
		}
		if target == nil || bestDist > mob.Arch.AggroRange {
			// Return gently toward home if displaced.
			hd := dist2D(mob.Pos, mob.HomePos)
			if hd > 40 {
				step := math.Min(mob.Arch.Speed*0.5*dt, hd)
				dx := (mob.HomePos.X - mob.Pos.X) / hd
				dy := (mob.HomePos.Y - mob.Pos.Y) / hd
				mob.Pos.X += dx * step
				mob.Pos.Y += dy * step
				mob.Vel = ue5.Vec3{X: dx * mob.Arch.Speed * 0.5, Y: dy * mob.Arch.Speed * 0.5}
				mob.Rot.Yaw = math.Atan2(dy, dx) * 180 / math.Pi
				if now.Sub(mob.LastMoveSend) >= 150*time.Millisecond {
					mob.LastMoveSend = now
					movedMobs = append(movedMobs, mob)
				}
			}
			continue
		}

		// Face target.
		dx := target.spawnPos.X - mob.Pos.X
		dy := target.spawnPos.Y - mob.Pos.Y
		mob.Rot.Yaw = math.Atan2(dy, dx) * 180 / math.Pi

		if bestDist > mob.Arch.AttackRange*0.85 {
			speed := mob.Arch.Speed
			if mob.Enraged {
				speed *= 1.25
			}
			step := math.Min(speed*dt, bestDist-mob.Arch.AttackRange*0.8)
			if step > 0 {
				nx, ny := dx/bestDist, dy/bestDist
				mob.Pos.X += nx * step
				mob.Pos.Y += ny * step
				mob.Pos.Z = target.spawnPos.Z
				mob.Vel = ue5.Vec3{X: nx * speed, Y: ny * speed}
				if now.Sub(mob.LastMoveSend) >= 100*time.Millisecond {
					mob.LastMoveSend = now
					movedMobs = append(movedMobs, mob)
				}
			}
		} else {
			mob.Vel = ue5.Vec3{}
			cd := mob.Arch.AttackCD
			if mob.Enraged {
				cd = time.Duration(float64(cd) * 0.75)
			}
			if now.Sub(mob.LastAttackAt) >= cd {
				mob.LastAttackAt = now
				if mob.Arch.IsExplosive {
					// Creeper explodes in an AoE blast and self-destructs.
					for _, p := range activePeers {
						if p.activeAreaTag != "" && mob.AreaTag != "" && p.activeAreaTag != mob.AreaTag {
							continue
						}
						if dist2D(mob.Pos, p.spawnPos) <= 320 {
							_, _, armorPow, _, _, _ := computeEquippedPower(p.inventory)
							mit := 1.0 - math.Min(0.45, float64(armorPow)*0.01)
							dmg := float32(math.Max(4, float64(mob.Arch.Damage)*mit))
							p.heroHealth -= dmg
							if p.heroHealth <= 0 {
								p.heroHealth = 0
								p.heroDowned = true
								p.heroDownedAt = now
								downedPeers = append(downedPeers, p)
							} else {
								damagedPeers = append(damagedPeers, p)
							}
						}
					}
					mob.HP = 0
					mob.Alive = false
					mob.DeadAt = now
					mob.RespawnAt = now.Add(mobRespawnDelay)
					explodedCreepers = append(explodedCreepers, mob)
				} else if mob.Arch.ProjCDOGUID != 0 {
					// Ranged mobs launch real 3D physical projectiles (arrows, spider webs, soul orbs).
					mobShots = append(mobShots, pendingMobShot{
						pkgGUID:   mob.Arch.ProjPkgGUID,
						cdoGUID:   mob.Arch.ProjCDOGUID,
						areaTag:   mob.AreaTag,
						start:     mob.Pos,
						target:    target.spawnPos,
						speed:     mob.Arch.ProjSpeed,
						damage:    mob.Arch.Damage,
						impactCue: mob.Arch.ProjImpactCue,
					})
				} else {
					// Melee attack mitigated by equipped armor ItemPower.
					_, _, armorPow, _, _, _ := computeEquippedPower(target.inventory)
					mit := 1.0 - math.Min(0.45, float64(armorPow)*0.01)
					dmg := float32(math.Max(2, float64(mob.Arch.Damage)*mit))
					target.heroHealth -= dmg
					if target.heroHealth <= 0 {
						target.heroHealth = 0
						target.heroDowned = true
						target.heroDownedAt = now
						downedPeers = append(downedPeers, target)
					} else {
						damagedPeers = append(damagedPeers, target)
					}
				}
			}
		}
	}

	// Respawn opened loot chests & smashed pots after cooldown.
	for _, c := range s.chests {
		if c.Opened && !c.RespawnAt.IsZero() && !now.Before(c.RespawnAt) {
			c.Opened = false
			c.RespawnAt = time.Time{}
			respawnChests = append(respawnChests, c)
		}
	}

	var allPeers []*cleanPeer
	if len(respawnMobs) > 0 || len(respawnChests) > 0 {
		for _, p := range s.peers {
			if p.worldSpawned {
				allPeers = append(allPeers, p)
			}
		}
	}
	s.mu.Unlock()

	for _, m := range movedMobs {
		s.broadcastMobMovement(m)
	}
	for _, m := range explodedCreepers {
		s.broadcastMobDeath(m)
	}
	for _, sh := range mobShots {
		s.spawnProjectile(sh.pkgGUID, sh.cdoGUID, sh.areaTag, false, nil, sh.start, sh.target, sh.speed, sh.damage, sh.impactCue)
	}
	for _, m := range despawnMobs {
		s.despawnMobOnPeers(m)
	}
	for _, m := range respawnMobs {
		for _, p := range allPeers {
			s.replicateMobToPeer(p, m)
		}
	}
	for _, p := range damagedPeers {
		s.syncHeroHealth(p)
	}
	for _, p := range downedPeers {
		s.onHeroDowned(p)
	}
	for _, p := range revivedPeers {
		s.onHeroRevived(p, true)
	}
	for _, c := range respawnChests {
		s.broadcastChestState(c)
	}

	// Advance physical flying projectiles & proximity-collect ground drops.
	s.stepProjectiles(now)
	s.stepGroundDrops(now)
}

func (s *session) onHeroDowned(peer *cleanPeer) {
	s.syncHeroHealth(peer)
	s.mu.Lock()
	ch, ok := peer.actorChByGUID[peer.heroGUID]
	ascGUID := peer.heroASCGUID
	uid := peer.primaryUserID
	pos := peer.spawnPos
	if !ok {
		s.mu.Unlock()
		return
	}
	seq := peer.nextChSeqLocked(ch)
	s.mu.Unlock()

	rep := ue5.NewRepWriter()
	rep.WriteMinimalReplicationTagCountMap(ue5.RepASCReplicatedLooseTags, []string{tagLifeDead})
	data, bits := rep.Finish()
	s.sendBunch(peer, ue5.BuildSubobjectUpdateBunch(ch, seq, nil, ascGUID, data, bits))
	s.sendHeroGameplayCue(peer, cueDeathGeneric, pos, 0)
	s.broker.log.Info("spicewood hero downed", "party", s.partyID, "user", uid)
}

func (s *session) onHeroRevived(peer *cleanPeer, teleportSafe bool) {
	s.syncHeroHealth(peer)
	s.mu.Lock()
	ch, ok := peer.actorChByGUID[peer.heroGUID]
	ascGUID := peer.heroASCGUID
	uid := peer.primaryUserID
	safePos := peer.initialSpawnPos
	ts := peer.lastMoveTS
	if !ok {
		s.mu.Unlock()
		return
	}
	seq := peer.nextChSeqLocked(ch)
	s.mu.Unlock()

	rep := ue5.NewRepWriter()
	rep.WriteMinimalReplicationTagCountMap(ue5.RepASCReplicatedLooseTags, []string{tagLifeAlive})
	data, bits := rep.Finish()
	s.sendBunch(peer, ue5.BuildSubobjectUpdateBunch(ch, seq, nil, ascGUID, data, bits))
	if teleportSafe {
		s.sendBunch(peer, ue5.BuildClientMoveResponsePackedBunch(ch, ts, false, safePos, ue5.Vec3{}, ue5.MoveModeWalking))
	}
	s.sendHeroGameplayCue(peer, cuePotionHealth, safePos, 1)
	s.broker.log.Info("spicewood hero revived", "party", s.partyID, "user", uid, "teleportSafe", teleportSafe)
}

// handleReviveAlly lets a co-op teammate revive any downed ally within 380 cm.
func (s *session) handleReviveAlly(peer *cleanPeer) {
	var revived []*cleanPeer
	s.mu.Lock()
	if peer.heroDowned {
		s.mu.Unlock()
		return
	}
	pos := peer.spawnPos
	for _, other := range s.peers {
		if other == peer || !other.worldSpawned || !other.heroDowned {
			continue
		}
		if dist2D(pos, other.spawnPos) <= 380 {
			other.heroDowned = false
			other.heroHealth = other.heroMaxHealth * 0.5
			revived = append(revived, other)
		}
	}
	s.mu.Unlock()
	for _, r := range revived {
		s.onHeroRevived(r, false)
	}
}

// checkBossPhase2Locked triggers Boss Phase 2 enrage (<50% HP) once per boss
// life: signals shockwave cue and spawns two escort minions in the arena.
func (s *session) checkBossPhase2Locked(mob *mobEntity) (triggered bool, minions []*mobEntity) {
	if !mob.Arch.IsBoss || mob.Enraged || !mob.Alive || mob.HP > mob.MaxHP*0.5 {
		return false, nil
	}
	mob.Enraged = true
	m1 := s.addMobLocked(mobZombie, mob.AreaTag, ue5.Vec3{X: mob.Pos.X + 180, Y: mob.Pos.Y + 120, Z: mob.Pos.Z})
	m2 := s.addMobLocked(mobSkeleton, mob.AreaTag, ue5.Vec3{X: mob.Pos.X - 180, Y: mob.Pos.Y - 120, Z: mob.Pos.Z})
	return true, []*mobEntity{m1, m2}
}

// handlePlayerMeleeAttack resolves GA_PlayerMeleeAttack (handle=1) and
// GA_HeavyJumpAttack (handle=10) against nearby alive mobs, smashable pots,
// and adjacent unopened chests.
func (s *session) handlePlayerMeleeAttack(peer *cleanPeer, heavy bool) {
	hitRadius := 320.0
	mult := float32(1.0)
	knockback := 95.0
	if heavy {
		hitRadius = 400.0
		mult = 1.6
		knockback = 160.0
	}

	s.mu.Lock()
	if peer.heroDowned {
		s.mu.Unlock()
		return
	}
	meleePow, _, _, _, _, _ := computeEquippedPower(peer.inventory)
	baseDmg := (18 + meleePow*1.5) * mult
	heroPos := peer.spawnPos
	heroArea := peer.activeAreaTag
	var hitMobs []*mobEntity
	var killedMobs []*mobEntity
	var enragedBosses []*mobEntity
	var spawnedMinions []*mobEntity
	var smashProps []*lootChestEntity
	var nearbyChest *lootChestEntity
	critHit := false
	now := time.Now()
	for _, mob := range s.mobs {
		if !mob.Alive {
			continue
		}
		if heroArea != "" && mob.AreaTag != "" && heroArea != mob.AreaTag {
			continue
		}
		d := dist2D(heroPos, mob.Pos)
		if d > hitRadius {
			continue
		}
		dmg := baseDmg
		if rand.Float64() < 0.15 {
			dmg *= 1.5
			critHit = true
		}
		// Apply knockback away from Hero.
		if d > 1 {
			nx := (mob.Pos.X - heroPos.X) / d
			ny := (mob.Pos.Y - heroPos.Y) / d
			mob.Pos.X += nx * knockback
			mob.Pos.Y += ny * knockback
		}
		mob.HP -= dmg
		if mob.HP <= 0 {
			mob.HP = 0
			mob.Alive = false
			mob.DeadAt = now
			mob.RespawnAt = now.Add(mobRespawnDelay)
			killedMobs = append(killedMobs, mob)
		} else {
			if enraged, mins := s.checkBossPhase2Locked(mob); enraged {
				enragedBosses = append(enragedBosses, mob)
				spawnedMinions = append(spawnedMinions, mins...)
			}
			hitMobs = append(hitMobs, mob)
		}
	}
	// Always smash nearby Emerald / SpringStone pots within melee swing range.
	for _, c := range s.chests {
		if c.Opened {
			continue
		}
		if heroArea != "" && c.AreaTag != "" && heroArea != c.AreaTag {
			continue
		}
		d := dist2D(heroPos, c.Pos)
		if c.IsPot && d <= hitRadius {
			smashProps = append(smashProps, c)
		} else if !c.IsPot && d <= 240 && nearbyChest == nil {
			nearbyChest = c
		}
	}
	var areaPeers []*cleanPeer
	if len(spawnedMinions) > 0 {
		for _, p := range s.peers {
			if p.worldSpawned {
				areaPeers = append(areaPeers, p)
			}
		}
	}
	s.mu.Unlock()

	if heavy {
		s.sendHeroGameplayCue(peer, cueBodySlamRipple, heroPos, baseDmg)
	} else if critHit {
		s.sendHeroGameplayCue(peer, cueExplosiveStrike, heroPos, baseDmg)
	}
	for _, m := range hitMobs {
		s.broadcastMobHealth(m)
		s.broadcastMobMovement(m)
	}
	for _, b := range enragedBosses {
		s.broadcastGameplayCue(b.ActorGUID, b.ASCGUID, cueSentinelEnrage, ue5.GameplayCueParams{
			HasLocation: true, Location: b.Pos, InstigatorGUID: b.ActorGUID,
		})
		s.broadcastGameplayCue(b.ActorGUID, b.ASCGUID, cueBodySlamRipple, ue5.GameplayCueParams{
			HasLocation: true, Location: b.Pos, InstigatorGUID: b.ActorGUID,
		})
		s.broker.log.Info("spicewood boss phase 2 enraged",
			"party", s.partyID, "boss", b.Arch.Name, "minions", len(spawnedMinions))
	}
	for _, minMob := range spawnedMinions {
		for _, p := range areaPeers {
			s.replicateMobToPeer(p, minMob)
		}
	}
	for _, m := range killedMobs {
		s.onMobKilled(peer, m)
	}
	for _, pot := range smashProps {
		s.openLootProp(peer, pot)
	}
	// If player pressed B (melee/interact) directly next to an unopened chest with
	// no enemies hit, open the chest seamlessly.
	if len(hitMobs) == 0 && len(killedMobs) == 0 && nearbyChest != nil {
		s.openLootProp(peer, nearbyChest)
	}
}

// handlePlayerRangedCombat resolves GA_PlayerRangedAttack (handle=3) along a
// generous forward corridor (or nearest target within 1600 cm) and launches a
// visible 3D flying arrow/bolt actor toward the target.
func (s *session) handlePlayerRangedCombat(peer *cleanPeer) {
	const maxRange = 1600.0
	const corridorWidth = 220.0

	s.mu.Lock()
	if peer.heroDowned {
		s.mu.Unlock()
		return
	}
	_, rangedPow, _, _, _, _ := computeEquippedPower(peer.inventory)
	dmg := 16 + rangedPow*1.3
	if rand.Float64() < 0.15 {
		dmg *= 1.5
	}
	heroPos := peer.spawnPos
	heroArea := peer.activeAreaTag
	yawRad := peer.heroRot.Yaw * math.Pi / 180.0
	fx, fy := math.Cos(yawRad), math.Sin(yawRad)

	// Pick visual arrow vs crossbow bolt based on equipped ranged weapon.
	projPkg, projCDO := guidPkgProjPlayerBow, guidCDOProjPlayerBow
	for _, sl := range peer.inventory {
		if sl.SlotTag == "SW.ItemSlot.Equipment.RangedWeapon" && len(sl.Items) > 0 {
			if sl.Items[0].ItemData.TypeTag == "SW.Item.Crossbow" || sl.Items[0].ItemData.TypeTag == "SW.Item.ScatterCrossbow" || sl.Items[0].ItemData.TypeTag == "SW.Item.HeavyCrossbow" {
				projPkg, projCDO = guidPkgProjPlayerCrossbow, guidCDOProjPlayerCrossbow
			}
			break
		}
	}

	var best *mobEntity
	bestDist := maxRange
	for _, mob := range s.mobs {
		if !mob.Alive {
			continue
		}
		if heroArea != "" && mob.AreaTag != "" && heroArea != mob.AreaTag {
			continue
		}
		dx := mob.Pos.X - heroPos.X
		dy := mob.Pos.Y - heroPos.Y
		d := math.Hypot(dx, dy)
		if d > bestDist {
			continue
		}
		// Accept either inside forward corridor OR closest mob within 650 cm.
		proj := dx*fx + dy*fy
		perp := math.Abs(dx*(-fy) + dy*fx)
		if (proj > 0 && perp <= corridorWidth) || d <= 650 {
			best = mob
			bestDist = d
		}
	}
	killed := false
	var targetPos ue5.Vec3
	var enraged bool
	var minions []*mobEntity
	var areaPeers []*cleanPeer
	if best != nil {
		targetPos = best.Pos
		best.HP -= dmg
		if best.HP <= 0 {
			best.HP = 0
			best.Alive = false
			best.DeadAt = time.Now()
			best.RespawnAt = time.Now().Add(mobRespawnDelay)
			killed = true
		} else if trig, mins := s.checkBossPhase2Locked(best); trig {
			enraged = true
			minions = mins
			for _, p := range s.peers {
				if p.worldSpawned {
					areaPeers = append(areaPeers, p)
				}
			}
		}
	} else {
		targetPos = ue5.Vec3{X: heroPos.X + fx*900, Y: heroPos.Y + fy*900, Z: heroPos.Z}
	}
	s.mu.Unlock()

	// Launch visible 3D flying arrow/bolt actor toward target.
	s.spawnProjectile(projPkg, projCDO, heroArea, true, peer, heroPos, targetPos, 1800, 0, "")

	if best == nil {
		return
	}
	if enraged {
		s.broadcastGameplayCue(best.ActorGUID, best.ASCGUID, cueSentinelEnrage, ue5.GameplayCueParams{
			HasLocation: true, Location: best.Pos, InstigatorGUID: best.ActorGUID,
		})
		for _, m := range minions {
			for _, p := range areaPeers {
				s.replicateMobToPeer(p, m)
			}
		}
	}
	if killed {
		s.onMobKilled(peer, best)
	} else {
		s.broadcastMobHealth(best)
	}
}

// applyArtifactCombat resolves AoE damage + knockback for combat artifacts such
// as RallyingHorn, SoulHarvester, and CorruptedBeacon.
func (s *session) applyArtifactCombat(peer *cleanPeer, artTag string, center ue5.Vec3) {
	const radius = 580.0
	s.mu.Lock()
	_, _, _, art0, _, _ := computeEquippedPower(peer.inventory)
	dmg := 26 + art0*2.0
	heroArea := peer.activeAreaTag
	var hitMobs []*mobEntity
	var killedMobs []*mobEntity
	now := time.Now()
	for _, mob := range s.mobs {
		if !mob.Alive {
			continue
		}
		if heroArea != "" && mob.AreaTag != "" && heroArea != mob.AreaTag {
			continue
		}
		d := dist2D(center, mob.Pos)
		if d > radius {
			continue
		}
		if d > 1 {
			mob.Pos.X += ((mob.Pos.X - center.X) / d) * 200
			mob.Pos.Y += ((mob.Pos.Y - center.Y) / d) * 200
		}
		mob.HP -= dmg
		if mob.HP <= 0 {
			mob.HP = 0
			mob.Alive = false
			mob.DeadAt = now
			mob.RespawnAt = now.Add(mobRespawnDelay)
			killedMobs = append(killedMobs, mob)
		} else {
			hitMobs = append(hitMobs, mob)
		}
	}
	s.mu.Unlock()

	for _, m := range hitMobs {
		s.broadcastMobHealth(m)
		s.broadcastMobMovement(m)
	}
	for _, m := range killedMobs {
		s.onMobKilled(peer, m)
	}
}

// onMobKilled replicates death, fires death + soul-drop GameplayCues, bursts
// physical 3D emerald/soul/springstone drops on the ground, distributes
// XP/Souls/Emeralds to nearby co-op party members, rolls loot drops into the
// killer's inventory, advances tracked quests, and persists state to PostgreSQL.
func (s *session) onMobKilled(killer *cleanPeer, mob *mobEntity) {
	s.broadcastMobDeath(mob)

	var rewarded []*cleanPeer
	var leveledPeers []*cleanPeer
	droppedItem := ""

	s.mu.Lock()
	mobPos := mob.Pos
	mobArea := mob.AreaTag
	isBoss := mob.Arch.IsBoss
	for _, p := range s.peers {
		if !p.worldSpawned {
			continue
		}
		if p != killer && dist2D(p.spawnPos, mobPos) > 2500 {
			continue
		}
		if grantHeroXPLocked(p, mob.Arch.XPReward) {
			leveledPeers = append(leveledPeers, p)
		}
		p.heroSouls = float32(math.Min(float64(p.heroMaxSouls), float64(p.heroSouls+mob.Arch.SoulReward)))
		p.heroEmeralds = float32(math.Min(999999, float64(p.heroEmeralds+mob.Arch.EmeraldMin)))
		rewarded = append(rewarded, p)
	}
	if killer != nil && rand.Float64() < mob.Arch.DropChance {
		droppedItem = grantRolledLootLocked(killer, isBoss)
	}
	s.mu.Unlock()

	// Burst physical 3D emerald, soul, and (for bosses) springstone drops on the ground!
	s.spawnGroundDrop(dropKindEmerald, mobArea, mobPos, 5)
	s.spawnGroundDrop(dropKindSoul, mobArea, mobPos, 8)
	if isBoss {
		s.spawnGroundDrop(dropKindSpringStone, mobArea, mobPos, 2)
		s.spawnGroundDrop(dropKindEmerald, mobArea, mobPos, 25)
	}
	if killer != nil {
		s.sendHeroGameplayCue(killer, cueSoulDrop, mobPos, mob.Arch.SoulReward)
	}

	s.broker.log.Info("spicewood mob defeated",
		"party", s.partyID, "mob", mob.Arch.Name, "xp", mob.Arch.XPReward,
		"emeralds", mob.Arch.EmeraldMin, "droppedItem", droppedItem, "rewardedPeers", len(rewarded))

	for _, p := range rewarded {
		s.syncHeroXP(p)
		s.syncHeroSouls(p)
		s.syncHeroCurrency(p)
		s.saveHeroStateAsync(p)
	}
	for _, p := range leveledPeers {
		s.syncHeroHealth(p)
	}
	if killer != nil && droppedItem != "" {
		s.sendInventorySync(killer)
	}
	s.onQuestMobKilled(rewarded, mob)
}
