package gameserver

import (
	"math"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

// Static odd NetGUIDs for /Script/SpicewoodGAS UATR_* UClass objects.
const (
	guidClassATRHealth       uint64 = 107
	guidClassATRSoul         uint64 = 109
	guidClassATRXP           uint64 = 111
	guidClassATRCurrency     uint64 = 113
	guidClassATRRangedAttack uint64 = 115
	guidClassATRMeleeAttack  uint64 = 117
	guidClassATRItemPower    uint64 = 119
	guidClassATRJump         uint64 = 121
	guidClassATRDamage       uint64 = 123
	guidClassATRArtifact     uint64 = 125
	guidClassATRMerchantInfo uint64 = 127
	guidClassATRResistance   uint64 = 129
	guidClassATRLoot         uint64 = 131
	guidClassATRThreatLevel  uint64 = 133
	guidClassATRThrowable    uint64 = 135
)

func init() {
	attrClasses := map[uint64]string{
		guidClassATRHealth:       "ATR_Health",
		guidClassATRSoul:         "ATR_Soul",
		guidClassATRXP:           "ATR_XP",
		guidClassATRCurrency:     "ATR_Currency",
		guidClassATRRangedAttack: "ATR_RangedAttack",
		guidClassATRMeleeAttack:  "ATR_MeleeAttack",
		guidClassATRItemPower:    "ATR_ItemPower",
		guidClassATRJump:         "ATR_Jump",
		guidClassATRDamage:       "ATR_Damage",
		guidClassATRArtifact:     "ATR_Artifact",
		guidClassATRMerchantInfo: "ATR_MerchantInfo",
		guidClassATRResistance:   "ATR_Resistance",
		guidClassATRLoot:         "ATR_Loot",
		guidClassATRThreatLevel:  "ATR_ThreatLevel",
		guidClassATRThrowable:    "ATR_Throwable",
	}
	for g, name := range attrClasses {
		staticNetGUIDDefs[g] = ue5.NetGUIDExport{
			GUID:      g,
			OuterGUID: guidPkgSpicewoodGAS,
			Path:      name,
		}
	}
}

// heroAttributeGUIDs holds per-peer dynamic even NetGUIDs for every replicated
// UATR_* AttributeSet subobject owned by BP_AlexCharacter_C.
type heroAttributeGUIDs struct {
	health       uint64
	soul         uint64
	xp           uint64
	currency     uint64
	ranged       uint64
	movement     uint64
	melee        uint64
	itemPower    uint64
	jump         uint64
	damage       uint64
	artifact     uint64
	merchantInfo uint64
	resistance   uint64
	loot         uint64
	threatLevel  uint64
	throwable    uint64
}

func allocHeroAttributeGUIDs(baseEven uint64) heroAttributeGUIDs {
	return heroAttributeGUIDs{
		health:       baseEven + 8,
		soul:         baseEven + 10,
		xp:           baseEven + 12,
		currency:     baseEven + 14,
		ranged:       baseEven + 16,
		movement:     baseEven + 18,
		melee:        baseEven + 20,
		itemPower:    baseEven + 22,
		jump:         baseEven + 24,
		damage:       baseEven + 26,
		artifact:     baseEven + 28,
		merchantInfo: baseEven + 30,
		resistance:   baseEven + 32,
		loot:         baseEven + 34,
		threatLevel:  baseEven + 36,
		throwable:    baseEven + 38,
	}
}

func (g heroAttributeGUIDs) allGUIDs() []uint64 {
	return []uint64{
		g.health, g.soul, g.xp, g.currency, g.ranged,
		g.movement, g.melee, g.itemPower, g.jump, g.damage,
		g.artifact, g.merchantInfo, g.resistance, g.loot,
		g.threatLevel, g.throwable,
	}
}

func allHeroAttrClassGUIDs() []uint64 {
	return []uint64{
		guidClassATRHealth, guidClassATRSoul, guidClassATRXP,
		guidClassATRCurrency, guidClassATRRangedAttack, guidClassATRMovement,
		guidClassATRMeleeAttack, guidClassATRItemPower, guidClassATRJump,
		guidClassATRDamage, guidClassATRArtifact, guidClassATRMerchantInfo,
		guidClassATRResistance, guidClassATRLoot, guidClassATRThreatLevel,
		guidClassATRThrowable,
	}
}

func xpForNextLevel(level int32) float32 {
	if level < 1 {
		level = 1
	}
	return float32(100 * level)
}

func buildATRHealthRep(hp, maxHP float32, potionCur, potionMax int32) ([]byte, int) {
	rw := ue5.NewRepWriter()
	rw.WriteGameplayAttributeData(ue5.RepATRHealthBase, hp, hp)
	rw.WriteGameplayAttributeData(ue5.RepATRHealthMinBase, 0, 0)
	rw.WriteGameplayAttributeData(ue5.RepATRHealthMaxBase, maxHP, maxHP)
	rw.WriteGameplayAttributeData(ue5.RepATRReceiveHealingMultBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRApplyHealingMultBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRHealthPotionBaseCooldownBase, 20, 20)
	rw.WriteGameplayAttributeData(ue5.RepATRHealthPotionCooldownMultBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRHealthPotionHealingMultBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRHealthPotionChargesBase, float32(potionCur), float32(potionCur))
	rw.WriteGameplayAttributeData(ue5.RepATRHealthPotionChargesMaxBase, float32(potionMax), float32(potionMax))
	rw.WriteInt32(ue5.RepATRHealthPotionChargesCurrent, potionCur)
	rw.WriteInt32(ue5.RepATRHealthPotionChargesMaxCurrent, potionMax)
	return rw.Finish()
}

func buildATRSoulRep(souls, maxSouls float32) ([]byte, int) {
	rw := ue5.NewRepWriter()
	rw.WriteGameplayAttributeData(ue5.RepATRSoulsBase, souls, souls)
	rw.WriteGameplayAttributeData(ue5.RepATRSoulsMaxBase, maxSouls, maxSouls)
	rw.WriteGameplayAttributeData(ue5.RepATRSoulsMinBase, 0, 0)
	rw.WriteGameplayAttributeData(ue5.RepATRSoulsPassiveRegenBase, 2, 2)
	rw.WriteGameplayAttributeData(ue5.RepATRSoulGatheringBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRSoulChargeMagnitudeBase, 1, 1)
	return rw.Finish()
}

func buildATRXPRep(xp float32, level int32, enchantPts float32) ([]byte, int) {
	nextXP := xpForNextLevel(level)
	rw := ue5.NewRepWriter()
	rw.WriteGameplayAttributeData(ue5.RepATRXPBase, xp, xp)
	rw.WriteGameplayAttributeData(ue5.RepATRXPForNextLevelBase, nextXP, nextXP)
	rw.WriteGameplayAttributeData(ue5.RepATRLevelBase, float32(level), float32(level))
	rw.WriteGameplayAttributeData(ue5.RepATRLevelMaxBase, 100, 100)
	rw.WriteGameplayAttributeData(ue5.RepATREnchantmentPointsBase, enchantPts, enchantPts)
	rw.WriteGameplayAttributeData(ue5.RepATREnchantmentPointsCapBase, 99, 99)
	rw.WriteGameplayAttributeData(ue5.RepATREnchantmentPointsMaxBase, 99, 99)
	rw.WriteGameplayAttributeData(ue5.RepATREnchantmentPointsMinBase, 0, 0)
	rw.WriteGameplayAttributeData(ue5.RepATRXPYieldMultBase, 1, 1)
	return rw.Finish()
}

func buildATRCurrencyRep(emeralds, springStones float32) ([]byte, int) {
	rw := ue5.NewRepWriter()
	rw.WriteGameplayAttributeData(ue5.RepATREmeraldsBase, emeralds, emeralds)
	rw.WriteGameplayAttributeData(ue5.RepATREmeraldsMaxBase, 999999, 999999)
	rw.WriteGameplayAttributeData(ue5.RepATREmeraldsMinBase, 0, 0)
	rw.WriteGameplayAttributeData(ue5.RepATRMaxAdditionalEmeraldsBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRSpringStoneBase, springStones, springStones)
	rw.WriteGameplayAttributeData(ue5.RepATRSpringStoneMaxBase, 999, 999)
	rw.WriteGameplayAttributeData(ue5.RepATRSpringStoneMinBase, 0, 0)
	return rw.Finish()
}

func buildATRRangedRep(ammo, maxAmmo float32) ([]byte, int) {
	pct := float32(0)
	if maxAmmo > 0 {
		pct = ammo / maxAmmo
	}
	rw := ue5.NewRepWriter()
	rw.WriteGameplayAttributeData(ue5.RepATRRangedAttackSpeedBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRRangedVelocityMultBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRRangedAmmoCountBase, ammo, ammo)
	rw.WriteGameplayAttributeData(ue5.RepATRRangedAmmoCountMaxBase, maxAmmo, maxAmmo)
	rw.WriteGameplayAttributeData(ue5.RepATRRangedAmmoCountMinBase, 0, 0)
	rw.WriteGameplayAttributeData(ue5.RepATRRangedRechargeTimeBase, 2.0, 2.0)
	rw.WriteGameplayAttributeData(ue5.RepATRRangedRechargeDelayBase, 1.0, 1.0)
	rw.WriteGameplayAttributeData(ue5.RepATRRangedRechargeMultBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRRangedLowAmmoCountBase, 10, 10)
	rw.WriteGameplayAttributeData(ue5.RepATRRangedCurrentAmmoPctBase, pct, pct)
	return rw.Finish()
}

func buildATRMovementRep() ([]byte, int) {
	rw := ue5.NewRepWriter()
	rw.WriteGameplayAttributeData(ue5.RepATRMovementSpeedBase, 700, 700)
	rw.WriteGameplayAttributeData(ue5.RepATRMovementSpeedMultBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRMovementFrictionBase, 8, 8)
	rw.WriteGameplayAttributeData(ue5.RepATRMovementFrictionMultBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRMovementRotationBase, 720, 720)
	rw.WriteGameplayAttributeData(ue5.RepATRMovementRotationMultBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRMovementGravityBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRGravityScaleBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRAirControlBase, 0.5, 0.5)
	rw.WriteGameplayAttributeData(ue5.RepATRRollCooldownBase, 2.5, 2.5)
	rw.WriteGameplayAttributeData(ue5.RepATRRollChargesBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRRollChargesMaxBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRMassBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRInteractionRangeBase, 250, 250)
	return rw.Finish()
}

func buildATRMeleeRep() ([]byte, int) {
	rw := ue5.NewRepWriter()
	rw.WriteGameplayAttributeData(ue5.RepATRMeleeAttackSpeedBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRMeleeAttackRangeBase, 100, 100)
	rw.WriteGameplayAttributeData(ue5.RepATRMeleeVerticalRangeBase, 75, 75)
	return rw.Finish()
}

func computeEquippedPower(slots []ue5.InventorySlotEntry) (melee, ranged, armor, art0, art1, art2 float32) {
	melee, ranged, armor, art0, art1, art2 = 1, 1, 1, 1, 1, 1
	for _, sl := range slots {
		if len(sl.Items) == 0 {
			continue
		}
		pw := sl.Items[0].ItemData.ItemPower
		if pw <= 0 {
			pw = 1
		}
		switch sl.SlotTag {
		case "SW.ItemSlot.Equipment.MeleeWeapon":
			melee = pw
		case "SW.ItemSlot.Equipment.RangedWeapon":
			ranged = pw
		case "SW.ItemSlot.Equipment.Armor.Chest":
			armor = pw
		case "SW.ItemSlot.Equipment.Artifact.Slot1":
			art0 = pw
		case "SW.ItemSlot.Equipment.Artifact.Slot2":
			art1 = pw
		case "SW.ItemSlot.Equipment.Artifact.Slot3":
			art2 = pw
		}
	}
	return
}

func buildATRItemPowerRep(slots []ue5.InventorySlotEntry) ([]byte, int) {
	melee, ranged, armor, art0, art1, art2 := computeEquippedPower(slots)
	rw := ue5.NewRepWriter()
	rw.WriteGameplayAttributeData(ue5.RepATRItemPowerArmorBase, armor, armor)
	rw.WriteGameplayAttributeData(ue5.RepATRItemPowerArtifact0Base, art0, art0)
	rw.WriteGameplayAttributeData(ue5.RepATRItemPowerArtifact1Base, art1, art1)
	rw.WriteGameplayAttributeData(ue5.RepATRItemPowerArtifact2Base, art2, art2)
	rw.WriteGameplayAttributeData(ue5.RepATRItemPowerMeleeWeaponBase, melee, melee)
	rw.WriteGameplayAttributeData(ue5.RepATRItemPowerRangedWeaponBase, ranged, ranged)
	return rw.Finish()
}

func buildATRJumpRep() ([]byte, int) {
	rw := ue5.NewRepWriter()
	rw.WriteGameplayAttributeData(ue5.RepATRJumpCoyoteTimeBase, 0.155, 0.155)
	rw.WriteGameplayAttributeData(ue5.RepATRJumpVerticalMultBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRJumpHorizontalMultBase, 1, 1)
	return rw.Finish()
}

func buildATRDamageRep() ([]byte, int) {
	rw := ue5.NewRepWriter()
	rw.WriteGameplayAttributeData(ue5.RepATRBaseDamageMultBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRMeleeDamageMultBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRRangedDamageMultBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRArtifactDamageMultBase, 1, 1)
	rw.WriteGameplayAttributeData(ue5.RepATRCriticalHitMultBase, 1.5, 1.5)
	return rw.Finish()
}

func buildATRArtifactRep() ([]byte, int) {
	rw := ue5.NewRepWriter()
	rw.WriteGameplayAttributeData(ue5.RepATRArtifactCooldownMultBase, 1, 1)
	return rw.Finish()
}

func buildEmptyRep() ([]byte, int) {
	rw := ue5.NewRepWriter()
	return rw.Finish()
}

// sendInitialHeroAttributes exports all UATR_* class NetGUIDs in standalone
// non-partial bunches, creates all 16 dynamic UATR_* subobjects on the Hero's
// ActorChannel, and binds them into USWAbilitySystemComponent::SpawnedAttributes
// (RepASCSpawnedAttributes=15) so the HUD and GAS abilities reflect live
// server-authoritative Health, Souls, XP/Level, Emeralds/SpringStones, Arrows,
// Movement, Melee, ItemPower, Jump, Damage, and Artifact state.
func (s *session) sendInitialHeroAttributes(peer *cleanPeer) {
	s.mu.Lock()
	heroCh, ok := peer.actorChByGUID[peer.heroGUID]
	if !ok {
		s.mu.Unlock()
		return
	}
	exports := peer.collectExportsLocked(allHeroAttrClassGUIDs()...)
	g := peer.heroAttrGUIDs
	ascGUID := peer.heroASCGUID
	hp, maxHP := peer.heroHealth, peer.heroMaxHealth
	potCur, potMax := peer.heroPotionCharges, peer.heroPotionMax
	souls, maxSouls := peer.heroSouls, peer.heroMaxSouls
	xp, lvl, ep := peer.heroXP, peer.heroLevel, peer.heroEnchantPoints
	emeralds, spring := peer.heroEmeralds, peer.heroSpringStones
	ammo, maxAmmo := peer.heroArrows, peer.heroMaxArrows
	inv := cloneInventorySlots(peer.inventory)
	s.mu.Unlock()

	if len(exports) > 0 {
		s.sendNetGUIDExports(peer, heroCh, exports)
	}

	hData, hBits := buildATRHealthRep(hp, maxHP, potCur, potMax)
	sData, sBits := buildATRSoulRep(souls, maxSouls)
	// Seed Level=0 and Ammo=0 in the initial pre-HUD spawn bunch so the
	// post-transition syncHeroXP/syncHeroArrows calls always produce a changed
	// value delta and trigger UE 5.6 OnRep_Level / OnRep_RangedAttackAmmoCount
	// after SWUI HUD listeners finish binding.
	xData, xBits := buildATRXPRep(0, 0, ep)
	cData, cBits := buildATRCurrencyRep(emeralds, spring)
	rData, rBits := buildATRRangedRep(0, maxAmmo)
	_ = xp
	_ = lvl
	_ = ammo
	mData, mBits := buildATRMovementRep()
	mlData, mlBits := buildATRMeleeRep()
	ipData, ipBits := buildATRItemPowerRep(inv)
	jData, jBits := buildATRJumpRep()
	dData, dBits := buildATRDamageRep()
	aData, aBits := buildATRArtifactRep()
	eData, eBits := buildEmptyRep()

	allSubs := []ue5.DynamicSubobjectRep{
		{GUID: g.health, ClassGUID: guidClassATRHealth, Data: hData, Bits: hBits},
		{GUID: g.soul, ClassGUID: guidClassATRSoul, Data: sData, Bits: sBits},
		{GUID: g.xp, ClassGUID: guidClassATRXP, Data: xData, Bits: xBits},
		{GUID: g.currency, ClassGUID: guidClassATRCurrency, Data: cData, Bits: cBits},
		{GUID: g.ranged, ClassGUID: guidClassATRRangedAttack, Data: rData, Bits: rBits},
		{GUID: g.movement, ClassGUID: guidClassATRMovement, Data: mData, Bits: mBits},
		{GUID: g.melee, ClassGUID: guidClassATRMeleeAttack, Data: mlData, Bits: mlBits},
		{GUID: g.itemPower, ClassGUID: guidClassATRItemPower, Data: ipData, Bits: ipBits},
		{GUID: g.jump, ClassGUID: guidClassATRJump, Data: jData, Bits: jBits},
		{GUID: g.damage, ClassGUID: guidClassATRDamage, Data: dData, Bits: dBits},
		{GUID: g.artifact, ClassGUID: guidClassATRArtifact, Data: aData, Bits: aBits},
		{GUID: g.merchantInfo, ClassGUID: guidClassATRMerchantInfo, Data: eData, Bits: eBits},
		{GUID: g.resistance, ClassGUID: guidClassATRResistance, Data: eData, Bits: eBits},
		{GUID: g.loot, ClassGUID: guidClassATRLoot, Data: eData, Bits: eBits},
		{GUID: g.threatLevel, ClassGUID: guidClassATRThreatLevel, Data: eData, Bits: eBits},
		{GUID: g.throwable, ClassGUID: guidClassATRThrowable, Data: eData, Bits: eBits},
	}

	// Send in small batches so each bunch stays comfortably below maxBunchPayloadBits,
	// attaching AbilitySystem.SpawnedAttributes to the final batch.
	const batchSize = 4
	for i := 0; i < len(allSubs); i += batchSize {
		end := i + batchSize
		if end > len(allSubs) {
			end = len(allSubs)
		}
		var followGUID uint64
		var followData []byte
		var followBits int
		if end == len(allSubs) {
			ascRep := ue5.NewRepWriter()
			ascRep.WriteObjectArray(ue5.RepASCSpawnedAttributes, g.allGUIDs())
			followGUID = ascGUID
			followData, followBits = ascRep.Finish()
		}
		s.mu.Lock()
		seq := peer.nextChSeqLocked(heroCh)
		s.mu.Unlock()
		s.sendBunch(peer, ue5.BuildDynamicSubobjectsBunch(heroCh, seq, nil, allSubs[i:end], followGUID, followData, followBits))
	}
}

func (s *session) syncHeroHealth(peer *cleanPeer) {
	s.mu.Lock()
	ch, ok := peer.actorChByGUID[peer.heroGUID]
	if !ok || peer.heroAttrGUIDs.health == 0 {
		s.mu.Unlock()
		return
	}
	guid := peer.heroAttrGUIDs.health
	hp, maxHP := peer.heroHealth, peer.heroMaxHealth
	potCur, potMax := peer.heroPotionCharges, peer.heroPotionMax
	seq := peer.nextChSeqLocked(ch)
	s.mu.Unlock()
	data, bits := buildATRHealthRep(hp, maxHP, potCur, potMax)
	s.sendBunch(peer, ue5.BuildDynamicSubobjectBunch(ch, seq, nil, guid, guidClassATRHealth, data, bits, 0, nil, 0))
}

func (s *session) syncHeroSouls(peer *cleanPeer) {
	s.mu.Lock()
	ch, ok := peer.actorChByGUID[peer.heroGUID]
	if !ok || peer.heroAttrGUIDs.soul == 0 {
		s.mu.Unlock()
		return
	}
	guid := peer.heroAttrGUIDs.soul
	souls, maxSouls := peer.heroSouls, peer.heroMaxSouls
	seq := peer.nextChSeqLocked(ch)
	s.mu.Unlock()
	data, bits := buildATRSoulRep(souls, maxSouls)
	s.sendBunch(peer, ue5.BuildDynamicSubobjectBunch(ch, seq, nil, guid, guidClassATRSoul, data, bits, 0, nil, 0))
}

func (s *session) syncHeroXP(peer *cleanPeer) {
	s.mu.Lock()
	ch, ok := peer.actorChByGUID[peer.heroGUID]
	if !ok || peer.heroAttrGUIDs.xp == 0 {
		s.mu.Unlock()
		return
	}
	guid := peer.heroAttrGUIDs.xp
	xp, lvl, ep := peer.heroXP, peer.heroLevel, peer.heroEnchantPoints
	seq := peer.nextChSeqLocked(ch)
	s.mu.Unlock()
	data, bits := buildATRXPRep(xp, lvl, ep)
	s.sendBunch(peer, ue5.BuildDynamicSubobjectBunch(ch, seq, nil, guid, guidClassATRXP, data, bits, 0, nil, 0))
}

func (s *session) syncHeroCurrency(peer *cleanPeer) {
	s.mu.Lock()
	ch, ok := peer.actorChByGUID[peer.heroGUID]
	if !ok || peer.heroAttrGUIDs.currency == 0 {
		s.mu.Unlock()
		return
	}
	guid := peer.heroAttrGUIDs.currency
	em, sp := peer.heroEmeralds, peer.heroSpringStones
	seq := peer.nextChSeqLocked(ch)
	s.mu.Unlock()
	data, bits := buildATRCurrencyRep(em, sp)
	s.sendBunch(peer, ue5.BuildDynamicSubobjectBunch(ch, seq, nil, guid, guidClassATRCurrency, data, bits, 0, nil, 0))
}

func (s *session) syncHeroArrows(peer *cleanPeer) {
	s.mu.Lock()
	ch, ok := peer.actorChByGUID[peer.heroGUID]
	if !ok || peer.heroAttrGUIDs.ranged == 0 {
		s.mu.Unlock()
		return
	}
	guid := peer.heroAttrGUIDs.ranged
	ammo, maxAmmo := peer.heroArrows, peer.heroMaxArrows
	seq := peer.nextChSeqLocked(ch)
	s.mu.Unlock()
	data, bits := buildATRRangedRep(ammo, maxAmmo)
	s.sendBunch(peer, ue5.BuildDynamicSubobjectBunch(ch, seq, nil, guid, guidClassATRRangedAttack, data, bits, 0, nil, 0))
}

func (s *session) syncHeroItemPower(peer *cleanPeer) {
	s.mu.Lock()
	ch, ok := peer.actorChByGUID[peer.heroGUID]
	if !ok || peer.heroAttrGUIDs.itemPower == 0 {
		s.mu.Unlock()
		return
	}
	guid := peer.heroAttrGUIDs.itemPower
	inv := cloneInventorySlots(peer.inventory)
	seq := peer.nextChSeqLocked(ch)
	s.mu.Unlock()
	data, bits := buildATRItemPowerRep(inv)
	s.sendBunch(peer, ue5.BuildDynamicSubobjectBunch(ch, seq, nil, guid, guidClassATRItemPower, data, bits, 0, nil, 0))
}

// grantHeroXPLocked adds XP and handles level-ups (+25 MaxHP, +1 EnchantmentPoint,
// full heal) under s.mu. Returns true if the Hero leveled up.
func grantHeroXPLocked(peer *cleanPeer, amount float32) bool {
	if amount <= 0 {
		return false
	}
	peer.heroXP += amount
	leveledUp := false
	for peer.heroLevel < 100 {
		need := xpForNextLevel(peer.heroLevel)
		if peer.heroXP < need {
			break
		}
		peer.heroXP -= need
		peer.heroLevel++
		peer.heroEnchantPoints++
		peer.heroMaxHealth = defaultHeroMaxHP + float32(peer.heroLevel-1)*25
		peer.heroHealth = peer.heroMaxHealth
		leveledUp = true
	}
	return leveledUp
}

// tickHeroRegenLocked advances passive soul regen, arrow recharge, and health
// potion cooldowns for peer under s.mu.
func tickHeroRegenLocked(peer *cleanPeer, now time.Time) (hpChanged, soulChanged, arrowChanged bool) {
	if peer.heroDowned {
		return false, false, false
	}
	if peer.heroPotionCharges < peer.heroPotionMax && !peer.heroPotionReadyAt.IsZero() && !now.Before(peer.heroPotionReadyAt) {
		peer.heroPotionCharges++
		if peer.heroPotionCharges < peer.heroPotionMax {
			peer.heroPotionReadyAt = now.Add(20 * time.Second)
		} else {
			peer.heroPotionReadyAt = time.Time{}
		}
		hpChanged = true
	}
	if peer.heroSouls < peer.heroMaxSouls {
		peer.heroSouls = float32(math.Min(float64(peer.heroMaxSouls), float64(peer.heroSouls+2)))
		soulChanged = true
	}
	if peer.heroArrows < peer.heroMaxArrows {
		peer.heroArrows = float32(math.Min(float64(peer.heroMaxArrows), float64(peer.heroArrows+2)))
		arrowChanged = true
	}
	return hpChanged, soulChanged, arrowChanged
}

// handleHealthPotionAbility consumes a potion charge, heals 60% of MaxHP, and
// starts the 20-second potion cooldown.
func (s *session) handleHealthPotionAbility(peer *cleanPeer) {
	now := time.Now()
	s.mu.Lock()
	if peer.heroDowned || peer.heroPotionCharges <= 0 {
		s.mu.Unlock()
		return
	}
	peer.heroPotionCharges--
	if peer.heroPotionReadyAt.IsZero() {
		peer.heroPotionReadyAt = now.Add(20 * time.Second)
	}
	heal := peer.heroMaxHealth * 0.60
	peer.heroHealth = float32(math.Min(float64(peer.heroMaxHealth), float64(peer.heroHealth+heal)))
	hp, maxHP, charges := peer.heroHealth, peer.heroMaxHealth, peer.heroPotionCharges
	pos := peer.spawnPos
	s.mu.Unlock()

	s.broker.log.Info("spicewood GA_HealthPotion applied",
		"party", s.partyID, "hp", hp, "maxHP", maxHP, "chargesLeft", charges)
	s.sendHeroGameplayCue(peer, cuePotionHealth, pos, heal)
	s.syncHeroHealth(peer)
}

// handleArtifactAbility activates the equipped artifact in slot 1/2/3,
// consuming souls and applying its gameplay effect (e.g. Totem of Regeneration
// party heal or Rallying Horn AoE burst).
func (s *session) handleArtifactAbility(peer *cleanPeer, handle int32) {
	const soulCost float32 = 15
	slotTag := "SW.ItemSlot.Equipment.Artifact.Slot1"
	switch handle {
	case abilityHandleArtifact2:
		slotTag = "SW.ItemSlot.Equipment.Artifact.Slot2"
	case abilityHandleArtifact3:
		slotTag = "SW.ItemSlot.Equipment.Artifact.Slot3"
	}

	s.mu.Lock()
	if peer.heroDowned {
		s.mu.Unlock()
		return
	}
	artTag := ""
	for _, sl := range peer.inventory {
		if sl.SlotTag == slotTag && len(sl.Items) > 0 {
			artTag = sl.Items[0].ItemData.TypeTag
			break
		}
	}
	if peer.heroSouls < soulCost {
		s.mu.Unlock()
		return
	}
	peer.heroSouls -= soulCost
	soulsLeft := peer.heroSouls
	casterPos := peer.spawnPos
	var healedPeers []*cleanPeer
	if artTag == "SW.Item.Artifact.TotemOfRegeneration" {
		for _, p := range s.peers {
			if !p.worldSpawned || p.heroDowned {
				continue
			}
			dx := p.spawnPos.X - casterPos.X
			dy := p.spawnPos.Y - casterPos.Y
			if dx*dx+dy*dy <= 800*800 {
				p.heroHealth = float32(math.Min(float64(p.heroMaxHealth), float64(p.heroHealth+40)))
				healedPeers = append(healedPeers, p)
			}
		}
	}
	s.mu.Unlock()

	s.broker.log.Info("spicewood GA_Artifact applied",
		"party", s.partyID, "slot", slotTag, "artifact", artTag, "soulsLeft", soulsLeft)
	s.sendHeroGameplayCue(peer, cueForArtifact(artTag), casterPos, soulCost)
	s.syncHeroSouls(peer)
	for _, hp := range healedPeers {
		s.syncHeroHealth(hp)
	}
	if artTag != "SW.Item.Artifact.TotemOfRegeneration" {
		s.applyArtifactCombat(peer, artTag, casterPos)
	}
	s.saveHeroStateAsync(peer)
}

// handleRangedAttackAbility consumes one arrow and evaluates ranged hit detection.
func (s *session) handleRangedAttackAbility(peer *cleanPeer) {
	s.mu.Lock()
	if peer.heroArrows <= 0 {
		s.mu.Unlock()
		return
	}
	peer.heroArrows--
	arrows := peer.heroArrows
	s.mu.Unlock()
	s.broker.log.Debug("spicewood GA_PlayerRangedAttack applied",
		"party", s.partyID, "arrowsLeft", arrows)
	s.syncHeroArrows(peer)
	s.handlePlayerRangedCombat(peer)
}
