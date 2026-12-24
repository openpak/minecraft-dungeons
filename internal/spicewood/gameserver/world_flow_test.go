package gameserver

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/openpak/minecraft-dungeons/internal/spicewood"
)

func TestQuestsAreasVendorsAndAccountPersistenceFallback(t *testing.T) {
	s, p1, _ := newTestPvESession(t)
	p1.heroEmeralds = 150
	p1.heroSpringStones = 10
	p1.heroEnchantPoints = 2

	// 1. Blacksmith Upgrade (+5 ItemPower, -25 Emeralds, -1 SpringStone).
	startPow := p1.inventory[0].Items[0].ItemData.ItemPower
	uid := p1.inventory[0].Items[0].ItemData.SessionUID
	s.handleItemUpgrade(p1, uid)
	if p1.inventory[0].Items[0].ItemData.ItemPower != startPow+5 || p1.heroEmeralds != 125 || p1.heroSpringStones != 9 {
		t.Fatalf("upgrade mismatch: pow=%v em=%v sp=%v", p1.inventory[0].Items[0].ItemData.ItemPower, p1.heroEmeralds, p1.heroSpringStones)
	}

	// 2. Enchantsmith Enchant (+6 ItemPower, -1 EnchantmentPoint).
	s.handleItemEnchant(p1, uid)
	if p1.inventory[0].Items[0].ItemData.ItemPower != startPow+11 || p1.heroEnchantPoints != 1 {
		t.Fatalf("enchant mismatch: pow=%v ep=%v", p1.inventory[0].Items[0].ItemData.ItemPower, p1.heroEnchantPoints)
	}

	// 3. Village Merchant Purchase (-40 Emeralds, +1 rolled Rare/Unique item).
	beforeCount := 0
	for _, sl := range p1.inventory {
		beforeCount += len(sl.Items)
	}
	s.handleItemPurchase(p1)
	afterCount := 0
	for _, sl := range p1.inventory {
		afterCount += len(sl.Items)
	}
	if afterCount != beforeCount+1 || p1.heroEmeralds != 85 {
		t.Fatalf("purchase mismatch: items %d->%d em=%v", beforeCount, afterCount, p1.heroEmeralds)
	}

	// 4. Quest progression: defeating 3 Camp mobs completes CA_CampSkirmish (+100 XP -> Lv.2!).
	for i := 0; i < 3; i++ {
		s.mu.Lock()
		m := s.addMobLocked(mobZombie, "SW.Area.Camp", p1.spawnPos)
		s.mu.Unlock()
		s.onMobKilled(p1, m)
	}
	if !hasCompletedQuestLocked(p1, "CA_CampSkirmish") || p1.heroLevel < 2 {
		t.Fatalf("expected CA_CampSkirmish completed and Lv>=2, got completed=%v lvl=%d", p1.completedQuests, p1.heroLevel)
	}

	// 5. Area teleports: Camp -> Town -> Camp -> Plains -> Forest -> FortHalls.
	s.handleTownTeleport(p1)
	if p1.activeAreaTag != "SW.Area.Town" {
		t.Fatalf("expected SW.Area.Town, got %q", p1.activeAreaTag)
	}
	s.handleTownTeleport(p1)
	if p1.activeAreaTag != "SW.Area.Camp" {
		t.Fatalf("expected return to SW.Area.Camp, got %q", p1.activeAreaTag)
	}
	if !s.teleportPeerToArea(p1, "SW.Area.Desert.A1.FortHalls") {
		t.Fatal("teleport to FortHalls failed")
	}
	if p1.activeAreaTag != "SW.Area.Desert.A1.FortHalls" {
		t.Fatalf("expected FortHalls, got %q", p1.activeAreaTag)
	}

	// 6. Store account-level openpakState fallback across reboot (new character ID).
	ctx := context.Background()
	store, err := spicewood.OpenStore(ctx, "", "")
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	c1, err := store.CreateCharacter(ctx, &spicewood.Character{
		ID: "char-old", AccountID: "acct-1", Type: "ONLINE",
	})
	if err != nil {
		t.Fatalf("create char1: %v", err)
	}
	_, snap := snapshotHeroStateLocked(p1)
	enc, _ := json.Marshal(map[string]any{"openpakState": snap})
	if err := store.SaveCharacterData(ctx, c1.ID, enc); err != nil {
		t.Fatalf("SaveCharacterData: %v", err)
	}
	latest, err := store.LatestCharacterWithOpenpakState(ctx, "acct-1")
	if err != nil || latest.ID != "char-old" || !hasPersistedOpenpakState(latest) {
		t.Fatalf("LatestCharacterWithOpenpakState failed: latest=%+v err=%v", latest, err)
	}
}
