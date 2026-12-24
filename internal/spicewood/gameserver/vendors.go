package gameserver

import (
	"math"
)

const (
	upgradeEmeraldCost     float32 = 25
	upgradeSpringStoneCost float32 = 1
	enchantEmeraldFallback float32 = 20
	purchaseEmeraldCost    float32 = 40
)

// findItemByUIDLocked locates an inventory item by SessionUID under s.mu.
func findItemByUIDLocked(peer *cleanPeer, uid uint64) (slotIdx, itemIdx int) {
	for si := range peer.inventory {
		for ii := range peer.inventory[si].Items {
			if peer.inventory[si].Items[ii].ItemData.SessionUID == uid {
				return si, ii
			}
		}
	}
	return -1, -1
}

// handleItemUpgrade resolves GA_ItemUpgrade (Blacksmith): spends 25 Emeralds +
// 1 SpringStone to boost an item's ItemPower (+5) and progression Level (+1).
func (s *session) handleItemUpgrade(peer *cleanPeer, sessionUID uint64) {
	s.mu.Lock()
	if peer.heroEmeralds < upgradeEmeraldCost || peer.heroSpringStones < upgradeSpringStoneCost {
		s.mu.Unlock()
		return
	}
	si, ii := findItemByUIDLocked(peer, sessionUID)
	if si < 0 && len(peer.inventory) > 0 && len(peer.inventory[0].Items) > 0 {
		// Fall back to currently equipped melee weapon if event lacked SessionUID.
		si, ii = 0, 0
	}
	if si < 0 {
		s.mu.Unlock()
		return
	}
	it := &peer.inventory[si].Items[ii].ItemData
	peer.heroEmeralds -= upgradeEmeraldCost
	peer.heroSpringStones -= upgradeSpringStoneCost
	it.ItemPower += 5
	if it.Level < 3 {
		it.Level++
	}
	peer.invRepKey++
	itemTag := it.TypeTag
	newPower := it.ItemPower
	newLvl := it.Level
	s.mu.Unlock()

	s.broker.log.Info("spicewood GA_ItemUpgrade applied",
		"party", s.partyID, "item", itemTag, "power", newPower, "level", newLvl)
	s.sendInventorySync(peer)
	s.syncHeroCurrency(peer)
	s.syncHeroItemPower(peer)
	s.saveHeroStateAsync(peer)
}

// handleItemEnchant resolves GA_ItemEnchant / GA_ItemEnchantUpgrade
// (Enchantsmith): spends 1 EnchantmentPoint (or 20 Emeralds fallback) to boost
// ItemPower (+6) and progression Level (+1).
func (s *session) handleItemEnchant(peer *cleanPeer, sessionUID uint64) {
	s.mu.Lock()
	usedEP := false
	if peer.heroEnchantPoints >= 1 {
		peer.heroEnchantPoints--
		usedEP = true
	} else if peer.heroEmeralds >= enchantEmeraldFallback {
		peer.heroEmeralds -= enchantEmeraldFallback
	} else {
		s.mu.Unlock()
		return
	}
	si, ii := findItemByUIDLocked(peer, sessionUID)
	if si < 0 && len(peer.inventory) > 0 && len(peer.inventory[0].Items) > 0 {
		si, ii = 0, 0
	}
	if si < 0 {
		s.mu.Unlock()
		return
	}
	it := &peer.inventory[si].Items[ii].ItemData
	it.ItemPower += 6
	if it.Level < 3 {
		it.Level++
	}
	peer.invRepKey++
	itemTag := it.TypeTag
	newPower := it.ItemPower
	s.mu.Unlock()

	s.broker.log.Info("spicewood GA_ItemEnchant applied",
		"party", s.partyID, "item", itemTag, "power", newPower, "usedEnchantPoint", usedEP)
	s.sendInventorySync(peer)
	if usedEP {
		s.syncHeroXP(peer)
	} else {
		s.syncHeroCurrency(peer)
	}
	s.syncHeroItemPower(peer)
	s.saveHeroStateAsync(peer)
}

// handleItemPurchase resolves GA_ItemPurchase (Village Merchant): spends
// 40 Emeralds to roll a Rare/Unique gear item directly into the Hero's bag.
func (s *session) handleItemPurchase(peer *cleanPeer) {
	s.mu.Lock()
	if peer.heroEmeralds < purchaseEmeraldCost {
		s.mu.Unlock()
		return
	}
	peer.heroEmeralds = float32(math.Max(0, float64(peer.heroEmeralds-purchaseEmeraldCost)))
	bought := grantRolledLootLocked(peer, true)
	emLeft := peer.heroEmeralds
	s.mu.Unlock()

	s.broker.log.Info("spicewood GA_ItemPurchase applied",
		"party", s.partyID, "item", bought, "emeraldsLeft", emLeft)
	s.sendInventorySync(peer)
	s.syncHeroCurrency(peer)
	s.saveHeroStateAsync(peer)
}
