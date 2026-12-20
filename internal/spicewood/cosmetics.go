package spicewood

import (
	"context"
	"sort"
	"strings"
	"time"

	emit "github.com/openpak/rewards-emit"
)

// GameID is the OpenPak Rewards game identifier for Minecraft Dungeons II.
const GameID = "minecraft-dungeons-2"

// DefaultInventory holds the 24 skins that are always available in v1.2.2.0
// (bAlwaysAvailable: true in DT_SkinDefinition.json).
var DefaultInventory = []string{
	"SW.Skin.Valorie",
	"SW.Skin.Tank",
	"SW.Skin.Healer",
	"SW.Skin.Ranger",
	"SW.Skin.Esperanza",
	"SW.Skin.Greta",
	"SW.Skin.Darian",
	"SW.Skin.Eshe",
	"SW.Skin.Violet",
	"SW.Skin.Nuru",
	"SW.Skin.Qamar",
	"SW.Skin.Javier",
	"SW.Skin.Brown",
	"SW.Skin.Gray",
	"SW.Skin.Green",
	"SW.Skin.Mint",
	"SW.Skin.Pink",
	"SW.Skin.Plum",
	"SW.Skin.Purple",
	"SW.Skin.Silver",
	"SW.Skin.Yellow",
	"SW.Skin.ClassicHal",
	"SW.Skin.ClassicAdriene",
	"SW.Skin.ClassicHex",
	"SW.Skin.ClassicValorie",
}

// UnlockableCosmetics maps every deliverable non-default Minecraft Dungeons II
// v1.2.2.0 cosmetic GameplayTag to its display name (extracted from
// DT_ItemDefinitionCape.json, DT_R3ItemDefinitionCape.json,
// DT_ItemDefinitionPet.json, DT_R3ItemDefinitionPet.json,
// DT_SkinDefinition.json, and DT_R3SkinDefinition.json).
var UnlockableCosmetics = map[string]string{
	// Capes (9)
	"SW.Item.Cosmetic.Cape.Soul":             "Soul Cape",
	"SW.Item.Cosmetic.Cape.Twisted":          "Twisted Cape",
	"SW.Item.Cosmetic.Cape.Special":          "Special Cape",
	"SW.Item.Cosmetic.Cape.CorruptedCreeper": "Corrupted Creeper Cape",
	"SW.Item.Cosmetic.Cape.Hero":             "Hero Cape",
	"SW.Item.Cosmetic.Cape.Mojang":           "Mojang Cape",
	"SW.Item.Cosmetic.Cape.SliceSlayer":      "Slice Slayer Cape",
	"SW.Item.Cosmetic.Cape.Nacreous":         "Nacreous Cape",
	"SW.Item.Cosmetic.Cape.SnowGolem":        "Snow Golem Cape",
	// Pets (4)
	"SW.Item.Cosmetic.Pet.Blub":           "Blub Pet",
	"SW.Item.Cosmetic.Pet.TwistedChicken": "Twisted Chicken Pet",
	"SW.Item.Cosmetic.Pet.SlimeSupreme":   "Cheesy Cube Pet",
	"SW.Item.Cosmetic.Pet.BabyNuzzle":     "Baby Nuzzle Pet",
	// Unlockable Hero Skins (8)
	"SW.Skin.ValorieDeluxe": "Fancy Valorie Skin",
	"SW.Skin.TankDeluxe":    "Fancy Kellen Skin",
	"SW.Skin.HealerDeluxe":  "Fancy Flores Skin",
	"SW.Skin.RangerDeluxe":  "Fancy Ren Skin",
	"SW.Skin.StevePreorder": "Adventure Steve Skin",
	"SW.Skin.AlexPreorder":  "Adventure Alex Skin",
	"SW.Skin.PizzaChef":     "Pizza Cook Skin",
	"SW.Skin.Pearl":         "Pearl Skin",
}

// PromoOffer defines an in-game /spicewood/codes/claim reward code.
type PromoOffer struct {
	Message      string
	Entitlements []string
}

// DefaultPromoCodes are community promo codes players can claim in-game via
// POST /spicewood/codes/claim. Additional codes can be configured via env.
var DefaultPromoCodes = map[string]PromoOffer{
	"OPENPAK-HERO": {
		Message:      "Unlocked the Hero Cape!",
		Entitlements: []string{"SW.Item.Cosmetic.Cape.Hero"},
	},
	"OPENPAK-SNOW": {
		Message:      "Unlocked the Snow Golem Cape!",
		Entitlements: []string{"SW.Item.Cosmetic.Cape.SnowGolem"},
	},
	"OPENPAK-PIZZA": {
		Message:      "Unlocked the Pizza Cook Skin and Slice Slayer Cape!",
		Entitlements: []string{"SW.Skin.PizzaChef", "SW.Item.Cosmetic.Cape.SliceSlayer"},
	},
	"OPENPAK-CHICKEN": {
		Message:      "Unlocked the Twisted Chicken Pet!",
		Entitlements: []string{"SW.Item.Cosmetic.Pet.TwistedChicken"},
	},
}

// InventoryFetcher queries OpenPak Rewards for owned minecraft-dungeons-2 cosmetics.
type InventoryFetcher interface {
	OwnedGameRefs(ctx context.Context, subject string) ([]string, error)
}

// WalletInventory adapts github.com/openpak/rewards-emit Wallet to InventoryFetcher.
type WalletInventory struct {
	Wallet *emit.Wallet
}

func (w *WalletInventory) OwnedGameRefs(ctx context.Context, subject string) ([]string, error) {
	if w == nil || w.Wallet == nil || w.Wallet.URL == "" || w.Wallet.Key == "" || subject == "" {
		return nil, nil
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	snap, err := w.Wallet.InventoryFor(cctx, subject, "")
	if err != nil || snap.Account == "" || snap.Frozen {
		return nil, err
	}
	seen := map[string]bool{}
	var refs []string
	for _, item := range snap.Owned {
		ref := strings.TrimSpace(item.GameRef)
		if ref != "" && !seen[ref] {
			seen[ref] = true
			refs = append(refs, ref)
		}
	}
	sort.Strings(refs)
	return refs, nil
}

// resolvePremiumInventory merges OpenPak Rewards game_cosmetic entitlements and
// in-game claimed promo code entitlements into the deduplicated sorted slice
// expected by GET /spicewood/profiles/inventory.
func (h *Handler) resolvePremiumInventory(ctx context.Context, id *Identity) []string {
	seen := map[string]bool{}
	var out []string
	add := func(tags []string) {
		for _, t := range tags {
			t = strings.TrimSpace(t)
			if t != "" && !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	if h.Inventory != nil {
		subject := id.BaasUserID
		if subject == "" {
			subject = id.AccountID
		}
		if refs, err := h.Inventory.OwnedGameRefs(ctx, subject); err == nil {
			add(refs)
		}
	}
	if h.Store != nil {
		if claimed, err := h.Store.ListClaimedEntitlements(ctx, id.AccountID); err == nil {
			add(claimed)
		}
	}
	if out == nil {
		return []string{}
	}
	sort.Strings(out)
	return out
}
