package gameserver

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/openpak/minecraft-dungeons/internal/spicewood"
)

func TestHeroStatePersistenceRoundTrip(t *testing.T) {
	ctx := context.Background()
	store, err := spicewood.OpenStore(ctx, "", "")
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	ch, err := store.CreateCharacter(ctx, &spicewood.Character{
		ID:            "char-persist-1",
		AccountID:     "acct-1",
		CharacterData: json.RawMessage(`{"clientTag":"keep-me"}`),
	})
	if err != nil {
		t.Fatalf("CreateCharacter: %v", err)
	}

	broker := NewBroker(Config{
		CharacterLookup: func(cctx context.Context, charID string) (*spicewood.Character, error) {
			return store.GetCharacter(cctx, "", charID)
		},
		CharacterDataSave: func(cctx context.Context, charID string, data []byte) error {
			return store.SaveCharacterData(cctx, charID, json.RawMessage(data))
		},
	})
	sess := &session{broker: broker, partyID: "p-persist"}

	// First load returns starter gear (Sword equipped, Axe in bag).
	st1 := loadHeroStateFromChar(ch, 1, 0)
	if st1.Level != 1 || len(st1.Inventory) != 8 {
		t.Fatalf("unexpected initial state: level=%d slots=%d", st1.Level, len(st1.Inventory))
	}

	// Simulate equipping Axe (SessionUID 1005) and earning emeralds/XP.
	peer := &cleanPeer{
		activeCharacter: ch.ID,
		heroLevel:       3,
		heroXP:          240,
		heroEmeralds:    175,
		heroSouls:       45,
		heroSpringStones: 12,
		nextItemUID:     st1.NextItemUID,
		activeAreaTag:   "SW.Area.Plains.A1",
		activeQuestID:   "PLa1_01",
		completedQuests: []string{"CA01"},
		inventory:       cloneInventorySlots(st1.Inventory),
	}
	action, itemTag, slotTag, changed := toggleEquipItemLocked(peer, 1005, "")
	if !changed || action != "equip" || itemTag != "SW.Item.Axe" || slotTag != "SW.ItemSlot.Equipment.MeleeWeapon" {
		t.Fatalf("toggleEquipItemLocked(1005): action=%q item=%q slot=%q changed=%v", action, itemTag, slotTag, changed)
	}
	_, snap := snapshotHeroStateLocked(peer)
	sess.persistHeroState(ch.ID, snap)

	// Reload from store and verify both server state and preserved client key.
	reloaded, err := store.GetCharacter(ctx, "", ch.ID)
	if err != nil {
		t.Fatalf("GetCharacter after save: %v", err)
	}
	var rawRoot map[string]json.RawMessage
	if err := json.Unmarshal(reloaded.CharacterData, &rawRoot); err != nil {
		t.Fatalf("unmarshal characterData: %v", err)
	}
	if string(rawRoot["clientTag"]) != `"keep-me"` {
		t.Fatalf("clientTag lost during save: %s", string(reloaded.CharacterData))
	}

	st2 := loadHeroStateFromChar(reloaded, 2, 1)
	if st2.Level != 3 || st2.XP != 240 || st2.Emeralds != 175 || st2.Souls != 45 || st2.SpringStones != 12 ||
		st2.AreaTag != "SW.Area.Plains.A1" || st2.ActiveQuestID != "PLa1_01" || len(st2.CompletedQuests) != 1 {
		t.Fatalf("reloaded hero progression mismatch: %+v", st2)
	}
	equippedMelee := ""
	for _, sl := range st2.Inventory {
		if sl.SlotTag == "SW.ItemSlot.Equipment.MeleeWeapon" && len(sl.Items) == 1 {
			equippedMelee = sl.Items[0].ItemData.TypeTag
			if sl.Items[0].ItemData.OwningPlayerID != 2 {
				t.Fatalf("expected updated OwningPlayerID=2, got %d", sl.Items[0].ItemData.OwningPlayerID)
			}
		}
	}
	if equippedMelee != "SW.Item.Axe" {
		t.Fatalf("expected persisted equipped SW.Item.Axe, got %q", equippedMelee)
	}
}
