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
// hero downed/respawn timers, and respawning chests in this session.
func (s *session) runPvESimulation() {
	ticker := time.NewTicker(pveTickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case now := <-ticker.C:
			s.stepPvE(now)
		}
	}
}

func dist2D(a, b ue5.Vec3) float64 {
	dx := a.X - b.X
	dy := a.Y - b.Y
	return math.Hypot(dx, dy)
}

func (s *session) stepPvE(now time.Time) {
	dt := pveTickInterval.Seconds()

	var movedMobs []*mobEntity
	var despawnMobs []*mobEntity
	var respawnMobs []*mobEntity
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
			step := math.Min(mob.Arch.Speed*dt, bestDist-mob.Arch.AttackRange*0.8)
			if step > 0 {
				nx, ny := dx/bestDist, dy/bestDist
				mob.Pos.X += nx * step
				mob.Pos.Y += ny * step
				mob.Pos.Z = target.spawnPos.Z
				mob.Vel = ue5.Vec3{X: nx * mob.Arch.Speed, Y: ny * mob.Arch.Speed}
				if now.Sub(mob.LastMoveSend) >= 100*time.Millisecond {
					mob.LastMoveSend = now
					movedMobs = append(movedMobs, mob)
				}
			}
		} else {
			mob.Vel = ue5.Vec3{}
			if now.Sub(mob.LastAttackAt) >= mob.Arch.AttackCD {
				mob.LastAttackAt = now
				// Mitigate slightly by equipped armor ItemPower.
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

	// Respawn opened loot chests after cooldown.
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
}

func (s *session) onHeroDowned(peer *cleanPeer) {
	s.syncHeroHealth(peer)
	s.mu.Lock()
	ch, ok := peer.actorChByGUID[peer.heroGUID]
	ascGUID := peer.heroASCGUID
	uid := peer.primaryUserID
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

// handlePlayerMeleeAttack resolves GA_PlayerMeleeAttack (handle=1) and
// GA_HeavyJumpAttack (handle=10) against nearby alive mobs.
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

// handlePlayerRangedCombat resolves GA_PlayerRangedAttack (handle=3) along a
// generous forward corridor (or nearest target within 1600 cm).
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
	if best != nil {
		best.HP -= dmg
		if best.HP <= 0 {
			best.HP = 0
			best.Alive = false
			best.DeadAt = time.Now()
			best.RespawnAt = time.Now().Add(mobRespawnDelay)
			killed = true
		}
	}
	s.mu.Unlock()

	if best == nil {
		return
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

// onMobKilled replicates death, distributes XP/Souls/Emeralds to all nearby
// party members (true co-op shared progression!), rolls loot drops into the
// killer's inventory, and persists state to PostgreSQL.
func (s *session) onMobKilled(killer *cleanPeer, mob *mobEntity) {
	s.broadcastMobDeath(mob)

	var rewarded []*cleanPeer
	var leveledPeers []*cleanPeer
	droppedItem := ""

	s.mu.Lock()
	for _, p := range s.peers {
		if !p.worldSpawned {
			continue
		}
		if p != killer && dist2D(p.spawnPos, mob.Pos) > 2500 {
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
		droppedItem = grantRolledLootLocked(killer, mob.Arch.IsBoss)
	}
	s.mu.Unlock()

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
