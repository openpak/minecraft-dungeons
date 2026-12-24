package gameserver

import (
	"testing"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

func TestHeroAttributeBuildersAndLevelUp(t *testing.T) {
	// Verify every UATR_* RepLayout builder succeeds without panicking (ascending handles).
	hData, hBits := buildATRHealthRep(80, 100, 1, 1)
	if len(hData) == 0 || hBits == 0 {
		t.Fatal("buildATRHealthRep returned empty payload")
	}
	if d, b := buildATRSoulRep(30, 100); len(d) == 0 || b == 0 {
		t.Fatal("buildATRSoulRep returned empty payload")
	}
	if d, b := buildATRXPRep(50, 1, 0); len(d) == 0 || b == 0 {
		t.Fatal("buildATRXPRep returned empty payload")
	}
	if d, b := buildATRCurrencyRep(50, 5); len(d) == 0 || b == 0 {
		t.Fatal("buildATRCurrencyRep returned empty payload")
	}
	if d, b := buildATRRangedRep(60, 60); len(d) == 0 || b == 0 {
		t.Fatal("buildATRRangedRep returned empty payload")
	}
	if d, b := buildATRMovementRep(); len(d) == 0 || b == 0 {
		t.Fatal("buildATRMovementRep returned empty payload")
	}
	if d, b := buildATRMeleeRep(); len(d) == 0 || b == 0 {
		t.Fatal("buildATRMeleeRep returned empty payload")
	}
	inv := defaultHeroEquipment(1, 0)
	if d, b := buildATRItemPowerRep(inv); len(d) == 0 || b == 0 {
		t.Fatal("buildATRItemPowerRep returned empty payload")
	}
	if d, b := buildATRJumpRep(); len(d) == 0 || b == 0 {
		t.Fatal("buildATRJumpRep returned empty payload")
	}
	if d, b := buildATRDamageRep(); len(d) == 0 || b == 0 {
		t.Fatal("buildATRDamageRep returned empty payload")
	}
	if d, b := buildATRArtifactRep(); len(d) == 0 || b == 0 {
		t.Fatal("buildATRArtifactRep returned empty payload")
	}

	// Verify XP level-up curve: Lv.1 -> Lv.2 at 100 XP, Lv.2 -> Lv.3 at 200 XP.
	peer := &cleanPeer{
		heroLevel:     1,
		heroXP:        0,
		heroHealth:    40,
		heroMaxHealth: 100,
	}
	if leveled := grantHeroXPLocked(peer, 320); !leveled {
		t.Fatal("expected level up on 320 XP")
	}
	if peer.heroLevel != 3 || peer.heroXP != 20 || peer.heroEnchantPoints != 2 {
		t.Fatalf("unexpected level-up state: level=%d xp=%v ep=%v", peer.heroLevel, peer.heroXP, peer.heroEnchantPoints)
	}
	if peer.heroMaxHealth != 150 || peer.heroHealth != 150 {
		t.Fatalf("expected MaxHP=150 full heal on Lv.3, got hp=%v/%v", peer.heroHealth, peer.heroMaxHealth)
	}
}

func TestHeroRegenAndSalvageEmeralds(t *testing.T) {
	now := time.Now()
	peer := &cleanPeer{
		heroPotionCharges: 0,
		heroPotionMax:     1,
		heroPotionReadyAt: now.Add(-time.Second),
		heroSouls:         20,
		heroMaxSouls:      100,
		heroArrows:        10,
		heroMaxArrows:     60,
		heroEmeralds:      50,
		inventory:         defaultHeroEquipment(1, 0),
	}
	hpChg, soulChg, arrowChg := tickHeroRegenLocked(peer, now)
	if !hpChg || !soulChg || !arrowChg {
		t.Fatalf("expected hp/soul/arrow regen, got hp=%v soul=%v arrow=%v", hpChg, soulChg, arrowChg)
	}
	if peer.heroPotionCharges != 1 || peer.heroSouls != 22 || peer.heroArrows != 12 {
		t.Fatalf("unexpected regen values: pot=%d souls=%v arrows=%v", peer.heroPotionCharges, peer.heroSouls, peer.heroArrows)
	}

	// Salvage unequipped bag Axe (SessionUID=1005) and verify Emeralds awarded.
	removed, earned := salvageItemsLocked(peer, []uint64{1005})
	if removed != 1 || earned <= 0 || peer.heroEmeralds != 50+earned {
		t.Fatalf("expected 1 salvaged item awarding emeralds, got removed=%d earned=%v total=%v", removed, earned, peer.heroEmeralds)
	}
	// Verify all 16 attribute GUIDs are distinct even numbers and disjoint across slots.
	g0 := allocHeroAttributeGUIDs(4)
	g1 := allocHeroAttributeGUIDs(4 + 64)
	seen := map[uint64]bool{}
	for _, g := range append(g0.allGUIDs(), g1.allGUIDs()...) {
		if g == 0 || g%2 != 0 {
			t.Fatalf("expected even non-zero dynamic GUID, got %d", g)
		}
		if seen[g] {
			t.Fatalf("duplicate dynamic attribute GUID %d", g)
		}
		seen[g] = true
	}
	// Verify BuildDynamicSubobjectsBunch encodes cleanly.
	b := ue5.BuildDynamicSubobjectsBunch(7, 10, nil, []ue5.DynamicSubobjectRep{
		{GUID: g0.health, ClassGUID: guidClassATRHealth, Data: []byte{0}, Bits: 8},
	}, 1001, []byte{0}, 8)
	if b.DataBits == 0 {
		t.Fatal("expected non-empty BuildDynamicSubobjectsBunch")
	}
}
