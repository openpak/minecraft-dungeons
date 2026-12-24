package gameserver

import (
	"net/netip"
	"testing"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

func newTestPvESession(t *testing.T) (*session, *cleanPeer, *cleanPeer) {
	t.Helper()
	b := NewBroker(Config{BindIP: "127.0.0.1"})
	t.Cleanup(b.Close)
	conn, port, err := b.bindUDPLocked()
	if err != nil {
		t.Fatalf("bindUDP: %v", err)
	}
	s := newCleanRoomSession(b, "pve-party", "WestEurope", conn, port)
	t.Cleanup(s.stop)

	mkPeer := func(slot int, pos ue5.Vec3) *cleanPeer {
		addr := netip.MustParseAddrPort("127.0.0.1:4100" + string(rune('0'+slot)))
		baseEven := uint64(4 + slot*64)
		p := &cleanPeer{
			addr:              addr,
			worldSpawned:      true,
			slotIdx:           slot,
			playerID:          int32(slot + 1),
			playerStateGUID:   baseEven,
			controllerGUID:    baseEven + 2,
			heroGUID:          baseEven + 4,
			heroInvGUID:       baseEven + 6,
			heroAttrGUIDs:     allocHeroAttributeGUIDs(baseEven),
			heroASCGUID:       uint64(1001 + slot*2),
			actorChByGUID:     map[uint64]uint32{},
			actorGUIDByCh:     map[uint32]uint64{},
			chOutSeq:          map[uint32]uint32{},
			exportedGUIDs:     map[uint64]bool{},
			nextActorCh:       4,
			heroLevel:         1,
			heroHealth:        100,
			heroMaxHealth:     100,
			heroPotionCharges: 1,
			heroPotionMax:     1,
			heroSouls:         50,
			heroMaxSouls:      100,
			heroEmeralds:      50,
			heroSpringStones:  5,
			heroArrows:        60,
			heroMaxArrows:     60,
			nextItemUID:       uint64(1000 + slot*100 + 20),
			activeAreaTag:     "SW.Area.Camp",
			initialSpawnPos:   pos,
			spawnPos:          pos,
			inventory:         defaultHeroEquipment(int32(slot+1), slot),
		}
		s.peers[addr] = p
		return p
	}
	p1 := mkPeer(0, ue5.Vec3{X: -267120, Y: -12790, Z: 6312})
	p2 := mkPeer(1, ue5.Vec3{X: -267000, Y: -12790, Z: 6312})
	return s, p1, p2
}

func TestPvEMobCombatDeathRewardsAndCoopShare(t *testing.T) {
	s, p1, p2 := newTestPvESession(t)
	s.mu.Lock()
	mob := s.addMobLocked(mobZombie, "SW.Area.Camp", ue5.Vec3{X: p1.spawnPos.X + 120, Y: p1.spawnPos.Y, Z: p1.spawnPos.Z})
	s.mu.Unlock()

	// Melee hits from p1 should damage and defeat the Zombie, sharing XP/Souls/Emeralds with p2.
	for i := 0; i < 6 && mob.Alive; i++ {
		s.handlePlayerMeleeAttack(p1, false)
	}
	if mob.Alive || mob.HP != 0 {
		t.Fatalf("expected Zombie dead after melee attacks, got alive=%v hp=%v", mob.Alive, mob.HP)
	}
	if p1.heroXP < mobZombie.XPReward || p2.heroXP < mobZombie.XPReward {
		t.Fatalf("expected co-op shared XP >= %v, got p1=%v p2=%v", mobZombie.XPReward, p1.heroXP, p2.heroXP)
	}
	if p1.heroEmeralds <= 50 || p2.heroEmeralds <= 50 {
		t.Fatalf("expected co-op shared Emeralds, got p1=%v p2=%v", p1.heroEmeralds, p2.heroEmeralds)
	}

	// Step PvE past despawn and respawn delays.
	s.stepPvE(mob.DeadAt.Add(mobDespawnDelay + time.Second))
	if !mob.Despawned {
		t.Fatal("expected dead mob despawned after mobDespawnDelay")
	}
	s.stepPvE(mob.RespawnAt.Add(time.Second))
	if !mob.Alive || mob.Despawned || mob.HP != mob.MaxHP {
		t.Fatalf("expected mob respawned at full HP, got alive=%v despawned=%v hp=%v", mob.Alive, mob.Despawned, mob.HP)
	}
}

func TestPvEHeroDamageDownedAndCoopRevive(t *testing.T) {
	s, p1, p2 := newTestPvESession(t)
	p1.heroHealth = 5
	p2.spawnPos = ue5.Vec3{X: p1.spawnPos.X - 240, Y: p1.spawnPos.Y, Z: p1.spawnPos.Z}
	s.mu.Lock()
	mob := s.addMobLocked(mobZombie, "SW.Area.Camp", ue5.Vec3{X: p1.spawnPos.X + 80, Y: p1.spawnPos.Y, Z: p1.spawnPos.Z})
	s.mu.Unlock()

	// Mob strike downs p1.
	s.stepPvE(time.Now())
	if !p1.heroDowned || p1.heroHealth != 0 {
		t.Fatalf("expected p1 downed by mob strike, got downed=%v hp=%v", p1.heroDowned, p1.heroHealth)
	}
	_ = mob

	// Co-op ally p2 revives p1 via GA_ReviveDownedAlly.
	s.handleReviveAlly(p2)
	if p1.heroDowned || p1.heroHealth != 50 {
		t.Fatalf("expected p1 revived at 50%% HP, got downed=%v hp=%v", p1.heroDowned, p1.heroHealth)
	}
}

func TestPvELootChestInteractAndArtifactRanged(t *testing.T) {
	s, p1, _ := newTestPvESession(t)
	s.mu.Lock()
	chest := s.addChestLocked(true, "SW.Area.Camp", ue5.Vec3{X: p1.spawnPos.X + 120, Y: p1.spawnPos.Y, Z: p1.spawnPos.Z})
	mob := s.addMobLocked(mobSkeleton, "SW.Area.Camp", ue5.Vec3{X: p1.spawnPos.X + 400, Y: p1.spawnPos.Y, Z: p1.spawnPos.Z})
	s.mu.Unlock()

	countItems := func(inv []ue5.InventorySlotEntry) int {
		n := 0
		for _, sl := range inv {
			n += len(sl.Items)
		}
		return n
	}
	beforeItems := countItems(p1.inventory)

	// Open FancyChest via GA_Interact.
	s.handleInteractAbility(p1)
	if !chest.Opened {
		t.Fatal("expected FancyChest opened after GA_Interact")
	}
	if countItems(p1.inventory) != beforeItems+1 {
		t.Fatalf("expected +1 rolled item from FancyChest, before=%d after=%d", beforeItems, countItems(p1.inventory))
	}
	if p1.heroEmeralds < 110 || p1.heroSpringStones < 10 {
		t.Fatalf("expected FancyChest currency reward, got em=%v sp=%v", p1.heroEmeralds, p1.heroSpringStones)
	}

	// Ranged shot hits Skeleton at 400 cm along Yaw=0.
	p1.heroRot.Yaw = 0
	hpBefore := mob.HP
	s.handleRangedAttackAbility(p1)
	if mob.HP >= hpBefore || p1.heroArrows != 59 {
		t.Fatalf("expected ranged hit & arrow consumed, hp %v->%v arrows=%v", hpBefore, mob.HP, p1.heroArrows)
	}

	// RallyingHorn artifact damages/kills Skeleton within 580 cm, consuming 15 souls
	// (and awarding mobSkeleton.SoulReward if it deals the killing blow).
	hpBefore = mob.HP
	s.handleArtifactAbility(p1, abilityHandleArtifact1)
	if mob.HP >= hpBefore {
		t.Fatalf("expected RallyingHorn AoE damage, hp %v->%v", hpBefore, mob.HP)
	}
	wantSouls := float32(35)
	if !mob.Alive {
		wantSouls += mobSkeleton.SoulReward
	}
	if p1.heroSouls != wantSouls {
		t.Fatalf("expected souls=%v after RallyingHorn (alive=%v), got %v", wantSouls, mob.Alive, p1.heroSouls)
	}
}
