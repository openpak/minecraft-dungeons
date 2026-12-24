package gameserver

import (
	"context"
	"encoding/json"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/spicewood"
	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

// persistedHeroState is stored inside spicewood.characters.character_data under
// the "openpakState" JSON key so hero inventory, currencies, XP/level, and
// quest progress persist seamlessly across sessions while preserving any
// client-managed keys in character_data.
type persistedHeroState struct {
	Version           int                      `json:"version"`
	UpdatedAt         string                   `json:"updatedAt,omitempty"`
	Level             int32                    `json:"level"`
	XP                float32                  `json:"xp"`
	EnchantmentPoints float32                  `json:"enchantmentPoints"`
	Emeralds          float32                  `json:"emeralds"`
	Souls           float32                  `json:"souls"`
	SpringStones    float32                  `json:"springStones"`
	NextItemUID     uint64                   `json:"nextItemUID"`
	AreaTag         string                   `json:"areaTag,omitempty"`
	ActiveQuestID   string                   `json:"activeQuestId,omitempty"`
	CompletedQuests []string                 `json:"completedQuests,omitempty"`
	Inventory       []ue5.InventorySlotEntry `json:"inventory,omitempty"`
}

const (
	heroStateVersion   = 1
	defaultHeroMaxHP   = float32(100)
	defaultHeroMaxSoul = float32(100)
	defaultHeroMaxAmmo = float32(60)
)

// hasPersistedOpenpakState reports whether ch carries a valid openpakState payload.
func hasPersistedOpenpakState(ch *spicewood.Character) bool {
	if ch == nil || len(ch.CharacterData) == 0 {
		return false
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(ch.CharacterData, &root); err != nil {
		return false
	}
	return len(root["openpakState"]) > 0
}

// loadHeroStateFromChar decodes a character's persisted hero state from ch
// (fetched once during NMT_Login), falling back to starter gear and defaults
// for brand-new characters.
func loadHeroStateFromChar(ch *spicewood.Character, playerID int32, slotIdx int) persistedHeroState {
	def := persistedHeroState{
		Version:      heroStateVersion,
		Level:        1,
		XP:           0,
		Emeralds:     50,
		Souls:        30,
		SpringStones: 5,
		NextItemUID:  uint64(1000 + slotIdx*100 + 20),
		AreaTag:      "SW.Area.Camp",
		Inventory:    defaultHeroEquipment(playerID, slotIdx),
	}
	if ch == nil || len(ch.CharacterData) == 0 {
		return def
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(ch.CharacterData, &root); err != nil {
		return def
	}
	rawState, ok := root["openpakState"]
	if !ok || len(rawState) == 0 {
		return def
	}
	var st persistedHeroState
	if err := json.Unmarshal(rawState, &st); err != nil || len(st.Inventory) == 0 {
		return def
	}
	if st.Level < 1 {
		st.Level = 1
	}
	if st.AreaTag == "" {
		st.AreaTag = "SW.Area.Camp"
	}
	// Ensure OwningPlayerID reflects the current session playerID and compute
	// nextItemUID strictly above every existing item's SessionUID.
	maxUID := uint64(1000 + slotIdx*100 + 19)
	for si := range st.Inventory {
		for ii := range st.Inventory[si].Items {
			st.Inventory[si].Items[ii].ItemData.OwningPlayerID = playerID
			if u := st.Inventory[si].Items[ii].ItemData.SessionUID; u > maxUID {
				maxUID = u
			}
		}
	}
	if st.NextItemUID <= maxUID {
		st.NextItemUID = maxUID + 1
	}
	return st
}

// snapshotHeroStateLocked builds a persistedHeroState from peer under s.mu.
func snapshotHeroStateLocked(peer *cleanPeer) (charID string, st persistedHeroState) {
	return peer.activeCharacter, persistedHeroState{
		Version:           heroStateVersion,
		UpdatedAt:         time.Now().UTC().Format(time.RFC3339Nano),
		Level:             peer.heroLevel,
		XP:                peer.heroXP,
		EnchantmentPoints: peer.heroEnchantPoints,
		Emeralds:          peer.heroEmeralds,
		Souls:           peer.heroSouls,
		SpringStones:    peer.heroSpringStones,
		NextItemUID:     peer.nextItemUID,
		AreaTag:         peer.activeAreaTag,
		ActiveQuestID:   peer.activeQuestID,
		CompletedQuests: append([]string(nil), peer.completedQuests...),
		Inventory:       cloneInventorySlots(peer.inventory),
	}
}

// persistHeroState writes peer's current progression & inventory state into
// spicewood.characters.character_data["openpakState"]. Safe to call from a
// goroutine or synchronously in tests.
func (s *session) persistHeroState(charID string, st persistedHeroState) {
	if charID == "" || s.broker.cfg.CharacterDataSave == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	root := map[string]json.RawMessage{}
	if s.broker.cfg.CharacterLookup != nil {
		if ch, err := s.broker.cfg.CharacterLookup(ctx, charID); err == nil && ch != nil && len(ch.CharacterData) > 0 {
			_ = json.Unmarshal(ch.CharacterData, &root)
			if root == nil {
				root = map[string]json.RawMessage{}
			}
		}
	}
	enc, err := json.Marshal(st)
	if err != nil {
		return
	}
	root["openpakState"] = enc
	merged, err := json.Marshal(root)
	if err != nil {
		return
	}
	if err := s.broker.cfg.CharacterDataSave(ctx, charID, merged); err != nil {
		s.broker.log.Warn("spicewood hero state persist failed",
			"party", s.partyID, "character", charID, "err", err)
	}
}

func (s *session) saveHeroStateAsync(peer *cleanPeer) {
	s.mu.Lock()
	charID, st := snapshotHeroStateLocked(peer)
	s.mu.Unlock()
	if charID == "" || s.broker.cfg.CharacterDataSave == nil {
		return
	}
	go s.persistHeroState(charID, st)
}
