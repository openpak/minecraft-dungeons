package gameserver

import (
	"context"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

// Fixed odd NetGUIDs for Switch v1.2.2.0 Spicewood Overworld static objects
// (packages, classes, and CDOs). Static NetGUIDs MUST be odd and >= 3 (1 is
// UE5's FNetworkGUID::GetDefault() sentinel).
const (
	guidPkgSpicewoodGAS         uint64 = 3
	guidCDOSpicewoodGASGameStat uint64 = 5
	guidPkgGameModeBP           uint64 = 7
	guidClassGameModeBP         uint64 = 9
	guidPkgSWPlayerState        uint64 = 11
	guidCDOBasePlayerState      uint64 = 13
	guidPkgPCBP                 uint64 = 15
	guidCDOPCBP                 uint64 = 17
	guidPkgHeroBP               uint64 = 19
	guidCDOHeroBP               uint64 = 21
	guidClassATRMovement        uint64 = 23
	guidPkgInventorySystem      uint64 = 25
	guidClassInventoryManager   uint64 = 27
	guidPkgDungeons             uint64 = 29
	guidCDOGAMeleeAttack        uint64 = 31
	guidCDOGARangedAim          uint64 = 33
	guidCDOGARangedAttack       uint64 = 35
	guidCDOGARoll               uint64 = 37
	guidCDOGAJump               uint64 = 39
	guidCDOGAInputBufferAction  uint64 = 41
	guidCDOGAHealthPotion       uint64 = 43
	guidCDOGAInteract           uint64 = 45
	guidCDOGAHeavyJumpAttack    uint64 = 47
	guidCDOGAArtifact           uint64 = 49
	guidCDOGAItemEquip          uint64 = 51
	guidCDOGAItemSeen           uint64 = 53
	guidCDOGAItemFavourite      uint64 = 55
	guidCDOGAToggleCompass      uint64 = 57
	guidCDOGAShowGuidance       uint64 = 59
	guidCDOGAReviveDownedAlly   uint64 = 61
	guidCDOGAChatWheelMessage   uint64 = 63

	// UAbilityDefinitionExtended objects created in UCoreGameplaySubsystem's
	// TypeSystemPackage (/Game/Spicewood/SWTypeSystemPackage, verified via
	// sub_45ff120 0x45ff69c + 0x4609470 + 0x4604450) with names
	// "SW_Player_Ability<N>" where <N> is the 0-based index in
	// DT_PlayerDefinition.json DefaultPlayer.Abilities.
	guidPkgSWTypeSystem  uint64 = 65
	guidDefAbility0      uint64 = 67  // GA_HeavyJumpAttack
	guidDefAbility1      uint64 = 69  // GA_Jump
	guidDefAbility2      uint64 = 71  // GA_InputBufferAction (Jump)
	guidDefAbility3      uint64 = 73  // GA_HealthPotion
	guidDefAbility4      uint64 = 75  // GA_ToggleCompass
	guidDefAbility5      uint64 = 77  // GA_ShowGuidance
	guidDefAbility6      uint64 = 79  // GA_ReviveDownedAlly
	guidDefAbility8      uint64 = 81  // GA_ItemEquip
	guidDefAbility10     uint64 = 83  // GA_PlayerMeleeAttack
	guidDefAbility11     uint64 = 85  // GA_PlayerRangedAim
	guidDefAbility12     uint64 = 87  // GA_PlayerRangedAttack
	guidDefAbility13     uint64 = 89  // GA_Interact
	guidDefAbility14     uint64 = 91  // GA_ItemSeen
	guidDefAbility15     uint64 = 93  // GA_Artifact Slot1
	guidDefAbility16     uint64 = 95  // GA_Artifact Slot2
	guidDefAbility17     uint64 = 97  // GA_Artifact Slot3
	guidDefAbility25     uint64 = 99  // GA_Roll ForwardRoll
	guidDefAbility26     uint64 = 101 // GA_Roll DirectionalRoll
	guidDefAbility30     uint64 = 103 // GA_ChatWheelMessage
	guidDefAbility65     uint64 = 105 // GA_ItemFavourite

	// Progression, quest, merchant, and area-teleport GameplayAbility CDOs & definitions.
	guidPkgMinecartStations          uint64 = 181
	guidCDOGASoulPowered             uint64 = 183
	guidCDOGAItemUpgrade             uint64 = 185
	guidCDOGAItemEnchant             uint64 = 187
	guidCDOGAItemEnchantUpgrade      uint64 = 189
	guidCDOGATrackQuest              uint64 = 191
	guidCDOGARefreshMerchant         uint64 = 193
	guidCDOGAItemPurchase            uint64 = 195
	guidCDOGAActivateQuest           uint64 = 197
	guidCDOGATeleportPlayer          uint64 = 199
	guidCDOGATeleportMinecart        uint64 = 201
	guidCDOGATownTeleportCharge      uint64 = 203
	guidCDOGATownTeleport            uint64 = 205
	guidCDOGAVendor                  uint64 = 207
	guidDefAbility9                  uint64 = 209 // GA_SoulPowered
	guidDefAbility27                 uint64 = 211 // GA_ItemUpgrade
	guidDefAbility36                 uint64 = 213 // GA_ItemEnchant
	guidDefAbility37                 uint64 = 215 // GA_ItemEnchantUpgrade
	guidDefAbility40                 uint64 = 217 // GA_TrackQuest
	guidDefAbility41                 uint64 = 219 // GA_RefreshMerchantInventory
	guidDefAbility42                 uint64 = 221 // GA_ItemPurchase
	guidDefAbility52                 uint64 = 223 // GA_ActivateQuest
	guidDefAbility55                 uint64 = 225 // GA_TeleportPlayer
	guidDefAbility56                 uint64 = 227 // GA_TeleportToMinecartStation
	guidDefAbility61                 uint64 = 229 // GA_TownTeleport_Charge
	guidDefAbility62                 uint64 = 231 // GA_TownTeleport
	guidDefAbility64                 uint64 = 233 // GA_Vendor

	// GameplayAbilitySpec handle constants (1-based) granted to each Hero.
	abilityHandleMeleeAttack      int32 = 1
	abilityHandleRangedAim        int32 = 2
	abilityHandleRangedAttack     int32 = 3
	abilityHandleForwardRoll      int32 = 4
	abilityHandleDirectionalRoll  int32 = 5
	abilityHandleJump             int32 = 6
	abilityHandleJumpBuffer       int32 = 7
	abilityHandleHealthPotion     int32 = 8
	abilityHandleInteract         int32 = 9
	abilityHandleHeavyJumpAttack  int32 = 10
	abilityHandleArtifact1        int32 = 11
	abilityHandleArtifact2        int32 = 12
	abilityHandleArtifact3        int32 = 13
	abilityHandleItemEquip        int32 = 14
	abilityHandleItemSeen         int32 = 15
	abilityHandleItemFavourite    int32 = 16
	abilityHandleToggleCompass    int32 = 17
	abilityHandleShowGuidance     int32 = 18
	abilityHandleReviveAlly       int32 = 19
	abilityHandleChatWheel        int32 = 20
	abilityHandleSoulPowered      int32 = 21
	abilityHandleItemUpgrade      int32 = 22
	abilityHandleItemEnchant      int32 = 23
	abilityHandleItemEnchantUpgr  int32 = 24
	abilityHandleTrackQuest       int32 = 25
	abilityHandleRefreshMerchant  int32 = 26
	abilityHandleItemPurchase     int32 = 27
	abilityHandleActivateQuest    int32 = 28
	abilityHandleTeleportPlayer   int32 = 29
	abilityHandleTeleportMinecart int32 = 30
	abilityHandleTownTeleportChg  int32 = 31
	abilityHandleTownTeleport     int32 = 32
	abilityHandleVendor           int32 = 33

	// Dynamic even NetGUID for the shared session GameState.
	guidGameState uint64 = 2

	// Max payload bits per packet before splitting into partial bunches
	// (512 bytes keeps total UDP packet well below MaxPacket=1024).
	maxBunchPayloadBits = 4096

	// Periodic GameState world-time update interval (also serves as keepalive).
	worldTickInterval = 2 * time.Second

	// Minimum interval between ReplicatedMovement broadcasts per moving peer (~20Hz).
	moveBroadcastInterval = 50 * time.Millisecond

	// Native GameplayTags monitored on the locally-controlled Hero's
	// USWAbilitySystemComponent (sub_36649a0 replaces '_' with '.' on registration):
	// - SW.Player: DT_PlayerDefinition row name sent in
	//   ADungeonsBaseCharacter::OnActorChannelOpen (0x54abf8c) field_950 so
	//   sub_45f8cf0 attaches ClientComponents (including
	//   BP_CustomInputMappingComponent_C) and initializes traits/attributes/abilities.
	// - SW.State.TransitionScreenRequested: toggling 1 -> 0 drives
	//   UTransitionScreenComponent (0x551ec3c) -> WorldTransitionEnd ->
	//   SWUIViewport::RemoveLoadingScreen (0x47e5490).
	// - SW.State.Life.Alive (0x4640940 -> g_90d6b50): required by
	//   APlayerCharacter::IsAllowedToPerformAction (0x54c368c -> sub_4597444)
	//   so gameplay movement, rolling, melee, and artifact actions are allowed.
	// - SW.State.Movement.Immovable (g_90d6ba0): toggling 1 -> 0 triggers
	//   APlayerCharacter::UpdateInputStateFromTagChange (0x54bfd94) to emit
	//   SW.StateTree.Event.EnableAllInput (g_90d6938) on PC->InputStateMachine.
	tagPlayerDefinition          = "SW.Player"
	tagTransitionScreenRequested = "SW.State.TransitionScreenRequested"
	tagLifeAlive                 = "SW.State.Life.Alive"
	tagMovementImmovable         = "SW.State.Movement.Immovable"
)

// defaultOverworldSpawn is TeleportPointActor_CampStart (SW.TeleportPoint.Camp.Start,
// AreaTag=SW.Area.Camp, Level=Overworld) extracted from DT_WorldTeleportPoints.json,
// raised +100 cm in Z so the Hero's capsule spawns cleanly above the ground surface
// and settles onto Camp terrain once World Partition cells finish streaming.
var defaultOverworldSpawn = ue5.Vec3{X: -267120, Y: -12790, Z: 6392}

// overworldVoidThresholdZ triggers server-side void-fall recovery back to the
// player's safe Camp spawn if the Hero drops below terrain (e.g., if physics ticks
// before World Partition collision finishes streaming in).
const (
	overworldVoidThresholdZ = 5800.0
	terrainStreamHoldWindow = 5500 * time.Millisecond
)

const defaultOverworldYaw = 130.0

var staticNetGUIDDefs = map[uint64]ue5.NetGUIDExport{
	guidPkgSpicewoodGAS:         {GUID: guidPkgSpicewoodGAS, OuterGUID: 0, Path: "/Script/SpicewoodGAS"},
	guidCDOSpicewoodGASGameStat: {GUID: guidCDOSpicewoodGASGameStat, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__SpicewoodGASGameState"},
	guidPkgGameModeBP:           {GUID: guidPkgGameModeBP, OuterGUID: 0, Path: "/Game/GameModes/Ingame/BP_DungeonsGameMode_NoGameFlow"},
	guidClassGameModeBP:         {GUID: guidClassGameModeBP, OuterGUID: guidPkgGameModeBP, Path: "BP_DungeonsGameMode_NoGameFlow_C"},
	guidPkgSWPlayerState:        {GUID: guidPkgSWPlayerState, OuterGUID: 0, Path: "/Script/SWPlayerState"},
	guidCDOBasePlayerState:      {GUID: guidCDOBasePlayerState, OuterGUID: guidPkgSWPlayerState, Path: "Default__BasePlayerState"},
	guidPkgPCBP:                 {GUID: guidPkgPCBP, OuterGUID: 0, Path: "/Game/GameModes/Ingame/BP_GameplayPlayerController"},
	guidCDOPCBP:                 {GUID: guidCDOPCBP, OuterGUID: guidPkgPCBP, Path: "Default__BP_GameplayPlayerController_C"},
	guidPkgHeroBP:               {GUID: guidPkgHeroBP, OuterGUID: 0, Path: "/Game/Actors/Characters/Player/Alex/BP_AlexCharacter"},
	guidCDOHeroBP:               {GUID: guidCDOHeroBP, OuterGUID: guidPkgHeroBP, Path: "Default__BP_AlexCharacter_C"},
	guidClassATRMovement:        {GUID: guidClassATRMovement, OuterGUID: guidPkgSpicewoodGAS, Path: "ATR_Movement"},
	guidPkgInventorySystem:      {GUID: guidPkgInventorySystem, OuterGUID: 0, Path: "/Script/InventorySystem"},
	guidClassInventoryManager:   {GUID: guidClassInventoryManager, OuterGUID: guidPkgInventorySystem, Path: "InventoryManagerComponent"},
	guidPkgDungeons:             {GUID: guidPkgDungeons, OuterGUID: 0, Path: "/Script/Dungeons"},
	guidCDOGAMeleeAttack:        {GUID: guidCDOGAMeleeAttack, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_PlayerMeleeAttack"},
	guidCDOGARangedAim:          {GUID: guidCDOGARangedAim, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_PlayerRangedAim"},
	guidCDOGARangedAttack:       {GUID: guidCDOGARangedAttack, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_PlayerRangedAttack"},
	guidCDOGARoll:               {GUID: guidCDOGARoll, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_Roll"},
	guidCDOGAJump:               {GUID: guidCDOGAJump, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_Jump"},
	guidCDOGAInputBufferAction:  {GUID: guidCDOGAInputBufferAction, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_InputBufferAction"},
	guidCDOGAHealthPotion:       {GUID: guidCDOGAHealthPotion, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_HealthPotion"},
	guidCDOGAInteract:           {GUID: guidCDOGAInteract, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_Interact"},
	guidCDOGAHeavyJumpAttack:    {GUID: guidCDOGAHeavyJumpAttack, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_HeavyJumpAttack"},
	guidCDOGAArtifact:           {GUID: guidCDOGAArtifact, OuterGUID: guidPkgDungeons, Path: "Default__GA_Artifact"},
	guidCDOGAItemEquip:          {GUID: guidCDOGAItemEquip, OuterGUID: guidPkgInventorySystem, Path: "Default__GA_ItemEquip"},
	guidCDOGAItemSeen:           {GUID: guidCDOGAItemSeen, OuterGUID: guidPkgInventorySystem, Path: "Default__GA_ItemSeen"},
	guidCDOGAItemFavourite:      {GUID: guidCDOGAItemFavourite, OuterGUID: guidPkgInventorySystem, Path: "Default__GA_ItemFavourite"},
	guidCDOGAToggleCompass:      {GUID: guidCDOGAToggleCompass, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_ToggleCompass"},
	guidCDOGAShowGuidance:       {GUID: guidCDOGAShowGuidance, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_ShowGuidance"},
	guidCDOGAReviveDownedAlly:   {GUID: guidCDOGAReviveDownedAlly, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_ReviveDownedAlly"},
	guidCDOGAChatWheelMessage:   {GUID: guidCDOGAChatWheelMessage, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_ChatWheelMessage"},
	guidPkgSWTypeSystem:         {GUID: guidPkgSWTypeSystem, OuterGUID: 0, Path: "/Game/Spicewood/SWTypeSystemPackage"},
	guidDefAbility0:             {GUID: guidDefAbility0, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability0"},
	guidDefAbility1:             {GUID: guidDefAbility1, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability1"},
	guidDefAbility2:             {GUID: guidDefAbility2, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability2"},
	guidDefAbility3:             {GUID: guidDefAbility3, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability3"},
	guidDefAbility4:             {GUID: guidDefAbility4, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability4"},
	guidDefAbility5:             {GUID: guidDefAbility5, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability5"},
	guidDefAbility6:             {GUID: guidDefAbility6, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability6"},
	guidDefAbility8:             {GUID: guidDefAbility8, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability8"},
	guidDefAbility10:            {GUID: guidDefAbility10, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability10"},
	guidDefAbility11:            {GUID: guidDefAbility11, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability11"},
	guidDefAbility12:            {GUID: guidDefAbility12, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability12"},
	guidDefAbility13:            {GUID: guidDefAbility13, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability13"},
	guidDefAbility14:            {GUID: guidDefAbility14, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability14"},
	guidDefAbility15:            {GUID: guidDefAbility15, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability15"},
	guidDefAbility16:            {GUID: guidDefAbility16, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability16"},
	guidDefAbility17:            {GUID: guidDefAbility17, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability17"},
	guidDefAbility25:            {GUID: guidDefAbility25, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability25"},
	guidDefAbility26:            {GUID: guidDefAbility26, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability26"},
	guidDefAbility30:            {GUID: guidDefAbility30, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability30"},
	guidDefAbility65:            {GUID: guidDefAbility65, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability65"},
	guidPkgMinecartStations:     {GUID: guidPkgMinecartStations, OuterGUID: 0, Path: "/Script/MinecartStations"},
	guidCDOGASoulPowered:        {GUID: guidCDOGASoulPowered, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_SoulPowered"},
	guidCDOGAItemUpgrade:        {GUID: guidCDOGAItemUpgrade, OuterGUID: guidPkgInventorySystem, Path: "Default__GA_ItemUpgrade"},
	guidCDOGAItemEnchant:        {GUID: guidCDOGAItemEnchant, OuterGUID: guidPkgInventorySystem, Path: "Default__GA_ItemEnchant"},
	guidCDOGAItemEnchantUpgrade: {GUID: guidCDOGAItemEnchantUpgrade, OuterGUID: guidPkgInventorySystem, Path: "Default__GA_ItemEnchantUpgrade"},
	guidCDOGATrackQuest:         {GUID: guidCDOGATrackQuest, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_TrackQuest"},
	guidCDOGARefreshMerchant:    {GUID: guidCDOGARefreshMerchant, OuterGUID: guidPkgInventorySystem, Path: "Default__GA_RefreshMerchantInventory"},
	guidCDOGAItemPurchase:       {GUID: guidCDOGAItemPurchase, OuterGUID: guidPkgInventorySystem, Path: "Default__GA_ItemPurchase"},
	guidCDOGAActivateQuest:      {GUID: guidCDOGAActivateQuest, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_ActivateQuest"},
	guidCDOGATeleportPlayer:     {GUID: guidCDOGATeleportPlayer, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_TeleportPlayer"},
	guidCDOGATeleportMinecart:   {GUID: guidCDOGATeleportMinecart, OuterGUID: guidPkgMinecartStations, Path: "Default__GA_TeleportToMinecartStation"},
	guidCDOGATownTeleportCharge: {GUID: guidCDOGATownTeleportCharge, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_TownTeleport_Charge"},
	guidCDOGATownTeleport:       {GUID: guidCDOGATownTeleport, OuterGUID: guidPkgSpicewoodGAS, Path: "Default__GA_TownTeleport"},
	guidCDOGAVendor:             {GUID: guidCDOGAVendor, OuterGUID: guidPkgInventorySystem, Path: "Default__GA_Vendor"},
	guidDefAbility9:             {GUID: guidDefAbility9, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability9"},
	guidDefAbility27:            {GUID: guidDefAbility27, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability27"},
	guidDefAbility36:            {GUID: guidDefAbility36, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability36"},
	guidDefAbility37:            {GUID: guidDefAbility37, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability37"},
	guidDefAbility40:            {GUID: guidDefAbility40, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability40"},
	guidDefAbility41:            {GUID: guidDefAbility41, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability41"},
	guidDefAbility42:            {GUID: guidDefAbility42, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability42"},
	guidDefAbility52:            {GUID: guidDefAbility52, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability52"},
	guidDefAbility55:            {GUID: guidDefAbility55, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability55"},
	guidDefAbility56:            {GUID: guidDefAbility56, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability56"},
	guidDefAbility61:            {GUID: guidDefAbility61, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability61"},
	guidDefAbility62:            {GUID: guidDefAbility62, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability62"},
	guidDefAbility64:            {GUID: guidDefAbility64, OuterGUID: guidPkgSWTypeSystem, Path: "SW_Player_Ability64"},
}

// defaultHeroSWAbilitySpecs maps every granted GameplayAbilitySpec handle to
// its UAbilityDefinitionExtended inside /Game/Spicewood/SWTypeSystemPackage so
// client-side abilities such as UGA_ItemEquip::SendEvent (0x5222f00),
// UGA_Artifact, UGA_HealthPotion, and UGA_Roll resolve their SpecificKeyValues
// and audio tags via USWAbilitySystemComponent::SWAbilitySpecs.
func defaultHeroSWAbilitySpecs() []ue5.SWGameplayAbilitySpec {
	return []ue5.SWGameplayAbilitySpec{
		{Handle: abilityHandleMeleeAttack, DefinitionGUID: guidDefAbility10, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleRangedAim, DefinitionGUID: guidDefAbility11, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleRangedAttack, DefinitionGUID: guidDefAbility12, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleForwardRoll, DefinitionGUID: guidDefAbility25, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleDirectionalRoll, DefinitionGUID: guidDefAbility26, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleJump, DefinitionGUID: guidDefAbility1, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleJumpBuffer, DefinitionGUID: guidDefAbility2, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleHealthPotion, DefinitionGUID: guidDefAbility3, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleInteract, DefinitionGUID: guidDefAbility13, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleHeavyJumpAttack, DefinitionGUID: guidDefAbility0, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleArtifact1, DefinitionGUID: guidDefAbility15, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleArtifact2, DefinitionGUID: guidDefAbility16, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleArtifact3, DefinitionGUID: guidDefAbility17, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleItemEquip, DefinitionGUID: guidDefAbility8, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleItemSeen, DefinitionGUID: guidDefAbility14, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleItemFavourite, DefinitionGUID: guidDefAbility65, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleToggleCompass, DefinitionGUID: guidDefAbility4, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleShowGuidance, DefinitionGUID: guidDefAbility5, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleReviveAlly, DefinitionGUID: guidDefAbility6, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleChatWheel, DefinitionGUID: guidDefAbility30, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleSoulPowered, DefinitionGUID: guidDefAbility9, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleItemUpgrade, DefinitionGUID: guidDefAbility27, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleItemEnchant, DefinitionGUID: guidDefAbility36, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleItemEnchantUpgr, DefinitionGUID: guidDefAbility37, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleTrackQuest, DefinitionGUID: guidDefAbility40, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleRefreshMerchant, DefinitionGUID: guidDefAbility41, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleItemPurchase, DefinitionGUID: guidDefAbility42, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleActivateQuest, DefinitionGUID: guidDefAbility52, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleTeleportPlayer, DefinitionGUID: guidDefAbility55, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleTeleportMinecart, DefinitionGUID: guidDefAbility56, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleTownTeleportChg, DefinitionGUID: guidDefAbility61, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleTownTeleport, DefinitionGUID: guidDefAbility62, GrantingType: tagPlayerDefinition},
		{Handle: abilityHandleVendor, DefinitionGUID: guidDefAbility64, GrantingType: tagPlayerDefinition},
	}
}

// defaultHeroAbilities returns the core player GameplayAbilities from
// DT_PlayerDefinition.json (SW.Player) so melee, ranged, roll, jump, potion,
// interact, artifact, compass/guidance, chat wheel, and inventory equip/unequip
// abilities can activate on the owning client.
func defaultHeroAbilities(heroGUID uint64) []ue5.GameplayAbilitySpec {
	return []ue5.GameplayAbilitySpec{
		{Handle: abilityHandleMeleeAttack, AbilityCDOGUID: guidCDOGAMeleeAttack, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleRangedAim, AbilityCDOGUID: guidCDOGARangedAim, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleRangedAttack, AbilityCDOGUID: guidCDOGARangedAttack, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleForwardRoll, AbilityCDOGUID: guidCDOGARoll, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.Input.DodgeForward", "SW.AbilityCallsign.ForwardRoll"}},
		{Handle: abilityHandleDirectionalRoll, AbilityCDOGUID: guidCDOGARoll, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.Input.DodgeDirectional", "SW.AbilityCallsign.DirectionalRoll"}},
		{Handle: abilityHandleJump, AbilityCDOGUID: guidCDOGAJump, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.Input.Jump"}},
		{Handle: abilityHandleJumpBuffer, AbilityCDOGUID: guidCDOGAInputBufferAction, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.Input.Jump", "SW.AbilityCallsign.InputBuffer.Jump"}},
		{Handle: abilityHandleHealthPotion, AbilityCDOGUID: guidCDOGAHealthPotion, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.Input.PotionSlot", "SW.AbilityCallsign.HealthPotion"}},
		{Handle: abilityHandleInteract, AbilityCDOGUID: guidCDOGAInteract, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.AbilityCallsign.Interact"}},
		{Handle: abilityHandleHeavyJumpAttack, AbilityCDOGUID: guidCDOGAHeavyJumpAttack, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.Input.Aerial.Heavy"}},
		{Handle: abilityHandleArtifact1, AbilityCDOGUID: guidCDOGAArtifact, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.Input.Artifact1", "SW.AbilityCallsign.Artifact1"}},
		{Handle: abilityHandleArtifact2, AbilityCDOGUID: guidCDOGAArtifact, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.Input.Artifact2", "SW.AbilityCallsign.Artifact2"}},
		{Handle: abilityHandleArtifact3, AbilityCDOGUID: guidCDOGAArtifact, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.Input.Artifact3", "SW.AbilityCallsign.Artifact3"}},
		{Handle: abilityHandleItemEquip, AbilityCDOGUID: guidCDOGAItemEquip, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleItemSeen, AbilityCDOGUID: guidCDOGAItemSeen, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleItemFavourite, AbilityCDOGUID: guidCDOGAItemFavourite, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleToggleCompass, AbilityCDOGUID: guidCDOGAToggleCompass, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.Input.ActivateCompass"}},
		{Handle: abilityHandleShowGuidance, AbilityCDOGUID: guidCDOGAShowGuidance, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.Input.ActivateGuidance"}},
		{Handle: abilityHandleReviveAlly, AbilityCDOGUID: guidCDOGAReviveDownedAlly, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.Input.Revive"}},
		{Handle: abilityHandleChatWheel, AbilityCDOGUID: guidCDOGAChatWheelMessage, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleSoulPowered, AbilityCDOGUID: guidCDOGASoulPowered, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.Input.SoulPowered"}},
		{Handle: abilityHandleItemUpgrade, AbilityCDOGUID: guidCDOGAItemUpgrade, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleItemEnchant, AbilityCDOGUID: guidCDOGAItemEnchant, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleItemEnchantUpgr, AbilityCDOGUID: guidCDOGAItemEnchantUpgrade, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleTrackQuest, AbilityCDOGUID: guidCDOGATrackQuest, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleRefreshMerchant, AbilityCDOGUID: guidCDOGARefreshMerchant, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleItemPurchase, AbilityCDOGUID: guidCDOGAItemPurchase, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleActivateQuest, AbilityCDOGUID: guidCDOGAActivateQuest, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleTeleportPlayer, AbilityCDOGUID: guidCDOGATeleportPlayer, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleTeleportMinecart, AbilityCDOGUID: guidCDOGATeleportMinecart, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleTownTeleportChg, AbilityCDOGUID: guidCDOGATownTeleportCharge, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleTownTeleport, AbilityCDOGUID: guidCDOGATownTeleport, Level: 1, InputID: -1, SourceObjectGUID: heroGUID},
		{Handle: abilityHandleVendor, AbilityCDOGUID: guidCDOGAVendor, Level: 1, InputID: -1, SourceObjectGUID: heroGUID, DynamicAbilityTags: []string{"SW.AbilityCallsign.Vendor"}},
	}
}

// defaultHeroEquipment returns starter equipped gear and inventory bag items
// for UInventoryManagerComponent::ReplicatedItems using verified
// DT_ItemDefinition* TypeTags, AllowedTypes, SW.Rarity.Common, and
// DT_InventoryDefinition slot tags.
func defaultHeroEquipment(playerID int32, slotIdx int) []ue5.InventorySlotEntry {
	baseUID := uint64(1000 + slotIdx*100)
	mkEquipSlot := func(slotTag, allowedType, itemTag string, uidOff uint64) ue5.InventorySlotEntry {
		return ue5.InventorySlotEntry{
			SlotTag:      slotTag,
			AllowedTypes: []string{allowedType},
			Items: []ue5.InventoryEntry{{
				ItemData: ue5.ItemData{
					TypeTag:        itemTag,
					SessionUID:     baseUID + uidOff,
					OwningPlayerID: playerID,
					RarityTag:      "SW.Rarity.Common",
					ItemPower:      12,
					Level:          1,
				},
				StackCount:   1,
				EquippedSlot: slotTag,
			}},
		}
	}
	mkBagSlot := func(slotTag, allowedType, itemTag string, uidOff uint64) ue5.InventorySlotEntry {
		return ue5.InventorySlotEntry{
			SlotTag:      slotTag,
			AllowedTypes: []string{allowedType},
			Items: []ue5.InventoryEntry{{
				ItemData: ue5.ItemData{
					TypeTag:        itemTag,
					SessionUID:     baseUID + uidOff,
					OwningPlayerID: playerID,
					RarityTag:      "SW.Rarity.Common",
					ItemPower:      12,
					Level:          1,
				},
				StackCount: 1,
			}},
		}
	}
	return []ue5.InventorySlotEntry{
		mkEquipSlot("SW.ItemSlot.Equipment.MeleeWeapon", "SW.Item.Property.MeleeWeapon", "SW.Item.Sword", 1),
		mkEquipSlot("SW.ItemSlot.Equipment.RangedWeapon", "SW.Item.Property.RangedWeapon", "SW.Item.Bow", 2),
		mkEquipSlot("SW.ItemSlot.Equipment.Armor.Chest", "SW.Item.Property.Armor.Chest", "SW.Item.ScampChest", 3),
		mkEquipSlot("SW.ItemSlot.Equipment.Artifact.Slot1", "SW.Item.Property.Artifact", "SW.Item.Artifact.RallyingHorn", 4),
		mkBagSlot("SW.ItemSlot.Inventory.MeleeWeapon", "SW.Item.Property.MeleeWeapon", "SW.Item.Axe", 5),
		mkBagSlot("SW.ItemSlot.Inventory.RangedWeapon", "SW.Item.Property.RangedWeapon", "SW.Item.Crossbow", 6),
		mkBagSlot("SW.ItemSlot.Inventory.Armor.Chest", "SW.Item.Property.Armor.Chest", "SW.Item.VoyagerChestPlate", 7),
		mkBagSlot("SW.ItemSlot.Inventory.Artifact", "SW.Item.Property.Artifact", "SW.Item.Artifact.TotemOfRegeneration", 8),
	}
}

func cloneInventorySlots(slots []ue5.InventorySlotEntry) []ue5.InventorySlotEntry {
	out := make([]ue5.InventorySlotEntry, len(slots))
	for i, s := range slots {
		out[i] = ue5.InventorySlotEntry{
			SlotTag:      s.SlotTag,
			AllowedTypes: append([]string(nil), s.AllowedTypes...),
			Items:        append([]ue5.InventoryEntry(nil), s.Items...),
		}
	}
	return out
}

func equipSlotForBag(bagSlot string) string {
	switch bagSlot {
	case "SW.ItemSlot.Inventory.MeleeWeapon":
		return "SW.ItemSlot.Equipment.MeleeWeapon"
	case "SW.ItemSlot.Inventory.RangedWeapon":
		return "SW.ItemSlot.Equipment.RangedWeapon"
	case "SW.ItemSlot.Inventory.Armor.Chest":
		return "SW.ItemSlot.Equipment.Armor.Chest"
	case "SW.ItemSlot.Inventory.Armor.Helmet":
		return "SW.ItemSlot.Equipment.Armor.Helmet"
	case "SW.ItemSlot.Inventory.Armor.Leggings":
		return "SW.ItemSlot.Equipment.Armor.Leggings"
	case "SW.ItemSlot.Inventory.Armor.Boots":
		return "SW.ItemSlot.Equipment.Armor.Boots"
	case "SW.ItemSlot.Inventory.Artifact":
		return "SW.ItemSlot.Equipment.Artifact.Slot1"
	case "SW.ItemSlot.Inventory.Talisman":
		return "SW.ItemSlot.Equipment.Talisman.Slot1"
	default:
		return ""
	}
}

func bagSlotForEquip(equipSlot string) string {
	switch equipSlot {
	case "SW.ItemSlot.Equipment.MeleeWeapon":
		return "SW.ItemSlot.Inventory.MeleeWeapon"
	case "SW.ItemSlot.Equipment.RangedWeapon":
		return "SW.ItemSlot.Inventory.RangedWeapon"
	case "SW.ItemSlot.Equipment.Armor.Chest":
		return "SW.ItemSlot.Inventory.Armor.Chest"
	case "SW.ItemSlot.Equipment.Armor.Helmet":
		return "SW.ItemSlot.Inventory.Armor.Helmet"
	case "SW.ItemSlot.Equipment.Armor.Leggings":
		return "SW.ItemSlot.Inventory.Armor.Leggings"
	case "SW.ItemSlot.Equipment.Armor.Boots":
		return "SW.ItemSlot.Inventory.Armor.Boots"
	case "SW.ItemSlot.Equipment.Artifact.Slot1", "SW.ItemSlot.Equipment.Artifact.Slot2", "SW.ItemSlot.Equipment.Artifact.Slot3":
		return "SW.ItemSlot.Inventory.Artifact"
	case "SW.ItemSlot.Equipment.Talisman.Slot1", "SW.ItemSlot.Equipment.Talisman.Slot2", "SW.ItemSlot.Equipment.Talisman.Slot3":
		return "SW.ItemSlot.Inventory.Talisman"
	default:
		return ""
	}
}

// toggleEquipItemLocked mirrors UGA_ItemEquip::ActivateAbility (0x52219d8 ->
// sub_52225d4): if sessionUID is currently equipped it is unequipped to its
// bag slot; if it is in a bag slot it is equipped into its matching equipment
// slot (moving any previously equipped item in that slot back to the bag).
func toggleEquipItemLocked(peer *cleanPeer, sessionUID uint64, requestedSlot string) (action, itemTag, targetSlot string, changed bool) {
	if sessionUID == 0 || len(peer.inventory) == 0 {
		return "", "", "", false
	}
	srcSlotIdx, srcItemIdx := -1, -1
	for si := range peer.inventory {
		for ii := range peer.inventory[si].Items {
			if peer.inventory[si].Items[ii].ItemData.SessionUID == sessionUID {
				srcSlotIdx, srcItemIdx = si, ii
				break
			}
		}
		if srcSlotIdx >= 0 {
			break
		}
	}
	if srcSlotIdx < 0 {
		return "", "", "", false
	}
	srcSlot := peer.inventory[srcSlotIdx].SlotTag
	entry := peer.inventory[srcSlotIdx].Items[srcItemIdx]
	itemTag = entry.ItemData.TypeTag

	findOrAddSlot := func(slotTag string, allowed []string) int {
		for i := range peer.inventory {
			if peer.inventory[i].SlotTag == slotTag {
				return i
			}
		}
		peer.inventory = append(peer.inventory, ue5.InventorySlotEntry{
			SlotTag:      slotTag,
			AllowedTypes: append([]string(nil), allowed...),
		})
		return len(peer.inventory) - 1
	}

	// Currently equipped -> unequip (or move to requested different equipment slot).
	if entry.EquippedSlot != "" {
		if requestedSlot != "" && requestedSlot != entry.EquippedSlot && bagSlotForEquip(requestedSlot) != "" {
			dstIdx := findOrAddSlot(requestedSlot, peer.inventory[srcSlotIdx].AllowedTypes)
			peer.inventory[srcSlotIdx].Items = append(peer.inventory[srcSlotIdx].Items[:srcItemIdx], peer.inventory[srcSlotIdx].Items[srcItemIdx+1:]...)
			bagIdx := findOrAddSlot(bagSlotForEquip(requestedSlot), peer.inventory[srcSlotIdx].AllowedTypes)
			for _, prev := range peer.inventory[dstIdx].Items {
				prev.EquippedSlot = ""
				peer.inventory[bagIdx].Items = append(peer.inventory[bagIdx].Items, prev)
			}
			entry.EquippedSlot = requestedSlot
			peer.inventory[dstIdx].Items = []ue5.InventoryEntry{entry}
			peer.invRepKey++
			return "equip", itemTag, requestedSlot, true
		}
		bagTag := bagSlotForEquip(srcSlot)
		if bagTag == "" {
			return "", "", "", false
		}
		bagIdx := findOrAddSlot(bagTag, peer.inventory[srcSlotIdx].AllowedTypes)
		peer.inventory[srcSlotIdx].Items = append(peer.inventory[srcSlotIdx].Items[:srcItemIdx], peer.inventory[srcSlotIdx].Items[srcItemIdx+1:]...)
		entry.EquippedSlot = ""
		peer.inventory[bagIdx].Items = append(peer.inventory[bagIdx].Items, entry)
		peer.invRepKey++
		return "unequip", itemTag, bagTag, true
	}

	// Currently in bag -> equip into matching equipment slot.
	eqTag := requestedSlot
	if eqTag == "" || bagSlotForEquip(eqTag) == "" {
		eqTag = equipSlotForBag(srcSlot)
	}
	if eqTag == "" {
		return "", "", "", false
	}
	eqIdx := findOrAddSlot(eqTag, peer.inventory[srcSlotIdx].AllowedTypes)
	peer.inventory[srcSlotIdx].Items = append(peer.inventory[srcSlotIdx].Items[:srcItemIdx], peer.inventory[srcSlotIdx].Items[srcItemIdx+1:]...)
	for _, prev := range peer.inventory[eqIdx].Items {
		prev.EquippedSlot = ""
		peer.inventory[srcSlotIdx].Items = append(peer.inventory[srcSlotIdx].Items, prev)
	}
	entry.EquippedSlot = eqTag
	peer.inventory[eqIdx].Items = []ue5.InventoryEntry{entry}
	peer.invRepKey++
	return "equip", itemTag, eqTag, true
}

// salvageItemsLocked removes any matching unequipped bag items by SessionUID
// and awards Emeralds proportional to each salvaged item's ItemPower.
func salvageItemsLocked(peer *cleanPeer, uids []uint64) (removed int, emeraldsEarned float32) {
	if len(uids) == 0 || len(peer.inventory) == 0 {
		return 0, 0
	}
	want := make(map[uint64]bool, len(uids))
	for _, u := range uids {
		want[u] = true
	}
	for si := range peer.inventory {
		kept := peer.inventory[si].Items[:0]
		for _, it := range peer.inventory[si].Items {
			if want[it.ItemData.SessionUID] && it.EquippedSlot == "" {
				removed++
				val := float32(15)
				if it.ItemData.ItemPower > 10 {
					val = it.ItemData.ItemPower * 1.5
				}
				emeraldsEarned += val
				continue
			}
			kept = append(kept, it)
		}
		peer.inventory[si].Items = kept
	}
	if removed > 0 {
		peer.invRepKey++
		peer.heroEmeralds += emeraldsEarned
		if peer.heroEmeralds > 999999 {
			peer.heroEmeralds = 999999
		}
	}
	return removed, emeraldsEarned
}

func (s *session) sendNetGUIDExports(peer *cleanPeer, ch uint32, exports []ue5.NetGUIDExport) {
	// Chunk exports dynamically so every NetGUID export bunch stays strictly
	// below maxBunchPayloadBits (4096) and is NEVER split into partial bunches
	// (UChannel::ReceivedNextBunch 0x2b17270 runs ReceiveNetGUIDBunch on the
	// PartialInitial fragment before reassembly, truncating any split export).
	const maxExportBunchBits = 3200
	i := 0
	for i < len(exports) {
		end := i + 1
		for end < len(exports) {
			cand := ue5.BuildNetGUIDExportBunch(ch, 0, exports[i:end+1])
			if cand.DataBits > maxExportBunchBits {
				break
			}
			end++
		}
		s.mu.Lock()
		seq := peer.nextChSeqLocked(ch)
		s.mu.Unlock()
		s.sendBunch(peer, ue5.BuildNetGUIDExportBunch(ch, seq, exports[i:end]))
		i = end
		if i < len(exports) {
			time.Sleep(2 * time.Millisecond)
		}
	}
}

func (s *session) sendInventorySync(peer *cleanPeer) {
	s.mu.Lock()
	ch, ok := peer.actorChByGUID[peer.heroGUID]
	invGUID := peer.heroInvGUID
	if !ok || invGUID == 0 {
		s.mu.Unlock()
		return
	}
	repKey := peer.invRepKey
	if repKey <= 0 {
		repKey = 1
		peer.invRepKey = 1
	}
	slots := cloneInventorySlots(peer.inventory)
	seq := peer.nextChSeqLocked(ch)
	heroGUID := peer.heroGUID
	var remotes []struct {
		dst *cleanPeer
		ch  uint32
		seq uint32
	}
	for _, other := range s.peers {
		if other == peer || !other.worldSpawned {
			continue
		}
		if rch, rok := other.actorChByGUID[heroGUID]; rok {
			remotes = append(remotes, struct {
				dst *cleanPeer
				ch  uint32
				seq uint32
			}{dst: other, ch: rch, seq: other.nextChSeqLocked(rch)})
		}
	}
	s.mu.Unlock()

	invDelta, invDeltaBits := ue5.BuildInventoryReplicatedItemsDeltaPayload(repKey, slots)
	s.sendBunch(peer, ue5.BuildDynamicSubobjectFieldBunch(ch, seq, nil, invGUID, guidClassInventoryManager, ue5.FieldInventoryReplicatedItems, ue5.InventoryMaxNetFieldIndex, invDelta, invDeltaBits))
	for _, r := range remotes {
		s.sendBunch(r.dst, ue5.BuildDynamicSubobjectFieldBunch(r.ch, r.seq, nil, invGUID, guidClassInventoryManager, ue5.FieldInventoryReplicatedItems, ue5.InventoryMaxNetFieldIndex, invDelta, invDeltaBits))
	}
}

// collectExportsLocked returns any static NetGUID exports from want (preserving
// parent-before-child order) that have not yet been exported to peer.
func (p *cleanPeer) collectExportsLocked(want ...uint64) []ue5.NetGUIDExport {
	var out []ue5.NetGUIDExport
	for _, g := range want {
		if p.exportedGUIDs[g] {
			continue
		}
		if def, ok := staticNetGUIDDefs[g]; ok {
			p.exportedGUIDs[g] = true
			out = append(out, def)
		}
	}
	return out
}

func (p *cleanPeer) allocActorChannelLocked(actorGUID uint64) uint32 {
	if ch, ok := p.actorChByGUID[actorGUID]; ok {
		return ch
	}
	ch := p.nextActorCh
	p.nextActorCh++
	p.actorChByGUID[actorGUID] = ch
	p.actorGUIDByCh[ch] = actorGUID
	return ch
}

func (p *cleanPeer) nextChSeqLocked(chIndex uint32) uint32 {
	seq, ok := p.chOutSeq[chIndex]
	if !ok {
		seq = p.initOutChSeq
	}
	p.chOutSeq[chIndex] = (seq + 1) % ue5.MaxChSequence
	return seq
}

// sendBunch sends b (automatically splitting into partial bunches if needed)
// to peer with consecutive packet and channel sequence numbers.
func (s *session) sendBunch(peer *cleanPeer, b *ue5.Bunch) {
	parts := ue5.SplitBunch(b, maxBunchPayloadBits)
	// If SplitBunch generated extra partial chunks, advance peer.chOutSeq by len(parts)-1.
	if len(parts) > 1 {
		s.mu.Lock()
		peer.chOutSeq[b.ChIndex] = (b.ChSequence + uint32(len(parts))) % ue5.MaxChSequence
		s.mu.Unlock()
	}
	for idx, part := range parts {
		if idx > 0 {
			time.Sleep(4 * time.Millisecond)
		}
		now := time.Now()
		s.mu.Lock()
		peer.outSeq = (peer.outSeq + 1) & ue5.PacketSeqMask
		seq := peer.outSeq
		acked := peer.inSeq
		hist := peer.inHistory
		if hist == 0 {
			hist = 1
		}
		sessID := peer.sessionID
		clientID := peer.clientID
		if part.Reliable {
			peer.enqueueReliableLocked(part, seq, now)
		}
		s.mu.Unlock()

		raw := ue5.MarshalGamePacket(ue5.PacketHeader{
			SessionID: sessID,
			ClientID:  clientID,
			Seq:       seq,
			AckedSeq:  acked,
			History:   hist,
			HistWords: 1,
		}, part)
		_, _ = s.conn.WriteToUDPAddrPort(raw, peer.addr)
		s.observe("s2c", peer.addr.String(), raw, false, nil, nil, nil, 1)
	}
}

// resolveDisplayName looks up the player's party display name if available.
func (s *session) resolveDisplayName(primaryUserID, partyUserID string) string {
	if s.broker.cfg.PartyLookup != nil {
		if party := s.broker.cfg.PartyLookup(s.partyID); party != nil {
			for _, m := range party.PartyMembers {
				if (primaryUserID != "" && (m.ProfileID == primaryUserID || m.UserID == primaryUserID || m.ID == primaryUserID)) ||
					(partyUserID != "" && (m.ID == partyUserID || m.ProfileID == partyUserID)) {
					if m.ProfileNames.PublisherName != "" {
						return m.ProfileNames.PublisherName
					}
					if m.ProfileNames.PlatformName != "" {
						return m.ProfileNames.PlatformName
					}
					if m.ProfileNames.MSAName != "" {
						return m.ProfileNames.MSAName
					}
				}
			}
		}
	}
	return "Hero"
}

// spawnPlayerInWorld replicates the Overworld SpicewoodGASGameState, the
// joining player's BasePlayerState, BP_GameplayPlayerController_C, and
// BP_PlayerCharacter_C, binds Pawn possession, and cross-replicates any other
// already-joined party members.
func (s *session) spawnPlayerInWorld(peer *cleanPeer) {
	s.mu.Lock()
	if peer.worldSpawned {
		s.mu.Unlock()
		return
	}
	peer.worldSpawned = true
	slot := s.nextSlot
	s.nextSlot++
	peer.slotIdx = slot
	peer.playerID = int32(slot + 1)
	playerID := peer.playerID
	stateChar := peer.loadedChar
	if !hasPersistedOpenpakState(stateChar) && s.broker.cfg.AccountLatestStateLookup != nil {
		acctID := ""
		if stateChar != nil && stateChar.AccountID != "" {
			acctID = stateChar.AccountID
		} else if peer.primaryUserID != "" {
			acctID = peer.primaryUserID
		}
		if acctID != "" {
			s.mu.Unlock()
			lctx, lcancel := context.WithTimeout(context.Background(), 2*time.Second)
			fallbackChar, _ := s.broker.cfg.AccountLatestStateLookup(lctx, acctID)
			lcancel()
			s.mu.Lock()
			if hasPersistedOpenpakState(fallbackChar) {
				stateChar = fallbackChar
			}
		}
	}
	loadedState := loadHeroStateFromChar(stateChar, playerID, slot)
	baseEven := uint64(4 + slot*64)
	peer.playerStateGUID = baseEven
	peer.controllerGUID = baseEven + 2
	peer.heroGUID = baseEven + 4
	peer.heroInvGUID = baseEven + 6
	peer.heroAttrGUIDs = allocHeroAttributeGUIDs(baseEven)
	// Odd static NetGUID for BP_PlayerCharacter_C's stably-named default subobject
	// "AbilitySystem" (USWAbilitySystemComponent, created in ADungeonsBaseCharacter 0x542a3a0).
	// Offset >= 1001 keeps per-peer subobject GUIDs clear of staticNetGUIDDefs.
	peer.heroASCGUID = uint64(1001 + slot*2)
	peer.heroLevel = loadedState.Level
	peer.heroXP = loadedState.XP
	peer.heroEnchantPoints = loadedState.EnchantmentPoints
	peer.heroMaxHealth = defaultHeroMaxHP + float32(loadedState.Level-1)*25
	peer.heroHealth = peer.heroMaxHealth
	peer.heroPotionMax = 1
	peer.heroPotionCharges = 1
	peer.heroMaxSouls = defaultHeroMaxSoul
	peer.heroSouls = loadedState.Souls
	peer.heroEmeralds = loadedState.Emeralds
	peer.heroSpringStones = loadedState.SpringStones
	peer.heroMaxArrows = defaultHeroMaxAmmo
	peer.heroArrows = defaultHeroMaxAmmo
	peer.nextItemUID = loadedState.NextItemUID
	peer.activeAreaTag = loadedState.AreaTag
	peer.activeQuestID = loadedState.ActiveQuestID
	peer.completedQuests = append([]string(nil), loadedState.CompletedQuests...)
	// Match retail AQuestRunner spawn selection (sub_55579d8): once CA00
	// ("Escape from Squid Coast") is completed, spawn in Brave Haven
	// (SW.Area.Town, inside SW.Region.Overworld) instead of the map-locked
	// Camp tutorial island so the Overworld World Map & minimap unlock.
	if hasCompletedQuestLocked(peer, "CA00") && (peer.activeAreaTag == "" || peer.activeAreaTag == "SW.Area.Camp") {
		peer.activeAreaTag = "SW.Area.Town"
	}
	if peer.activeAreaTag == "" {
		peer.activeAreaTag = "SW.Area.Camp"
	}
	if peer.activeQuestID == "" || hasCompletedQuestLocked(peer, peer.activeQuestID) ||
		(peer.activeQuestID == "CA02" && !hasCompletedQuestLocked(peer, "CA01")) {
		peer.activeQuestID = firstIncompleteQuestIDLocked(peer)
	}
	spawnBase := defaultOverworldSpawn
	if def, ok := worldAreas[peer.activeAreaTag]; ok {
		spawnBase = def.SpawnPos
	}
	peer.initialSpawnPos = ue5.Vec3{
		X: spawnBase.X + float64(slot)*150,
		Y: spawnBase.Y,
		Z: spawnBase.Z,
	}
	peer.spawnPos = peer.initialSpawnPos
	peer.heroRot = ue5.Rotator{Yaw: defaultOverworldYaw}
	peer.heroMoveMode = ue5.MoveModeWalking
	if peer.displayName == "" {
		peer.displayName = s.resolveDisplayName(peer.primaryUserID, peer.partyUserID)
	}
	elapsed := time.Since(s.startedAt).Seconds()

	// Snapshot existing joined peers for multiplayer cross-replication.
	var others []*cleanPeer
	for _, o := range s.peers {
		if o != peer && o.worldSpawned {
			others = append(others, o)
		}
	}

	// 1. Open SpicewoodGASGameState (shared actor NetGUID 2).
	gsCh := peer.allocActorChannelLocked(guidGameState)
	gsSeq := peer.nextChSeqLocked(gsCh)
	gsExports := peer.collectExportsLocked(
		guidPkgSpicewoodGAS, guidCDOSpicewoodGASGameStat,
		guidPkgGameModeBP, guidClassGameModeBP,
	)

	// 2. Open own BasePlayerState.
	psCh := peer.allocActorChannelLocked(peer.playerStateGUID)
	psSeq := peer.nextChSeqLocked(psCh)
	psExports := peer.collectExportsLocked(guidPkgSWPlayerState, guidCDOBasePlayerState)

	// 3. Open own BP_GameplayPlayerController_C (with NetPlayerIndex=0 tail).
	pcCh := peer.allocActorChannelLocked(peer.controllerGUID)
	pcSeq := peer.nextChSeqLocked(pcCh)
	pcExports := peer.collectExportsLocked(guidPkgPCBP, guidCDOPCBP)

	// 4. Open own BP_PlayerCharacter_C (Hero) owned by PC.
	heroCh := peer.allocActorChannelLocked(peer.heroGUID)
	heroSeq := peer.nextChSeqLocked(heroCh)
	heroExports := peer.collectExportsLocked(guidPkgHeroBP, guidCDOHeroBP)

	// Collect static NetGUID exports for follow-up bunches (ChSequence numbers
	// on pcCh and heroCh are allocated immediately before each sendBunch so
	// multi-part SplitBunch calls never collide with subsequent ChSequences).
	// Collect heroInvExports BEFORE heroAbilityExports so guidPkgInventorySystem
	// is included in preHeroExports ahead of Hero open bunch 4 (which references
	// guidClassInventoryManager whose OuterGUID is guidPkgInventorySystem).
	heroInvExports := peer.collectExportsLocked(guidPkgInventorySystem, guidClassInventoryManager)
	heroAbilityExports := peer.collectExportsLocked(
		guidPkgDungeons,
		guidCDOGAMeleeAttack, guidCDOGARangedAim, guidCDOGARangedAttack,
		guidCDOGARoll, guidCDOGAJump, guidCDOGAInputBufferAction,
		guidCDOGAHealthPotion, guidCDOGAInteract, guidCDOGAHeavyJumpAttack,
		guidCDOGAArtifact,
		guidCDOGAItemEquip, guidCDOGAItemSeen, guidCDOGAItemFavourite,
		guidCDOGAToggleCompass, guidCDOGAShowGuidance,
		guidCDOGAReviveDownedAlly, guidCDOGAChatWheelMessage,
		guidPkgMinecartStations,
		guidCDOGASoulPowered, guidCDOGAItemUpgrade, guidCDOGAItemEnchant,
		guidCDOGAItemEnchantUpgrade, guidCDOGATrackQuest, guidCDOGARefreshMerchant,
		guidCDOGAItemPurchase, guidCDOGAActivateQuest, guidCDOGATeleportPlayer,
		guidCDOGATeleportMinecart, guidCDOGATownTeleportCharge, guidCDOGATownTeleport,
		guidCDOGAVendor,
	)
	heroSWAbilityDefExports := peer.collectExportsLocked(
		guidPkgSWTypeSystem,
		guidDefAbility0, guidDefAbility1, guidDefAbility2, guidDefAbility3,
		guidDefAbility4, guidDefAbility5, guidDefAbility6, guidDefAbility8,
		guidDefAbility9, guidDefAbility10, guidDefAbility11, guidDefAbility12,
		guidDefAbility13, guidDefAbility14, guidDefAbility15, guidDefAbility16,
		guidDefAbility17, guidDefAbility25, guidDefAbility26, guidDefAbility27,
		guidDefAbility30, guidDefAbility36, guidDefAbility37, guidDefAbility40,
		guidDefAbility41, guidDefAbility42, guidDefAbility52, guidDefAbility55,
		guidDefAbility56, guidDefAbility61, guidDefAbility62, guidDefAbility64,
		guidDefAbility65,
	)

	peer.inventory = cloneInventorySlots(loadedState.Inventory)
	peer.invRepKey = 1
	initInv := cloneInventorySlots(peer.inventory)

	psGUID := peer.playerStateGUID
	pcGUID := peer.controllerGUID
	heroGUID := peer.heroGUID
	heroASCGUID := peer.heroASCGUID
	heroInvGUID := peer.heroInvGUID
	uid := peer.primaryUserID
	name := peer.displayName
	pos := peer.spawnPos
	s.mu.Unlock()

	allocSeq := func(ch uint32) uint32 {
		s.mu.Lock()
		seq := peer.nextChSeqLocked(ch)
		s.mu.Unlock()
		return seq
	}

	// Build & send 1: SpicewoodGASGameState
	gsRep := ue5.NewRepWriter()
	gsRep.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	gsRep.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	gsRep.WriteObjectGUID(ue5.RepGameStateGameModeClass, guidClassGameModeBP)
	gsRep.WriteBool(ue5.RepGameStateReplicatedHasBegun, true)
	gsRep.WriteFloat32(ue5.RepGameStateWorldTimeSeconds, float32(elapsed))
	gsRep.WriteFloat64(ue5.RepGameStateWorldTimeSecondsDbl, elapsed)
	gsData, gsBits := gsRep.Finish()
	s.sendBunch(peer, ue5.BuildActorOpenBunch(gsCh, gsSeq, gsExports, ue5.NewActorParams{
		ActorGUID:     guidGameState,
		ArchetypeGUID: guidCDOSpicewoodGASGameStat,
		LevelGUID:     0,
	}, gsData, gsBits))

	// Build & send 2: BasePlayerState
	psRep := ue5.NewRepWriter()
	psRep.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	psRep.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	psRep.WriteInt32(ue5.RepPlayerStatePlayerID, playerID)
	if uid != "" {
		psRep.WriteUniqueNetIDRepl(ue5.RepPlayerStateUniqueID, "SPICEWOOD", uid)
	}
	psRep.WriteFString(ue5.RepPlayerStatePlayerNamePrivate, name)
	psData, psBits := psRep.Finish()
	s.sendBunch(peer, ue5.BuildActorOpenBunch(psCh, psSeq, psExports, ue5.NewActorParams{
		ActorGUID:     psGUID,
		ArchetypeGUID: guidCDOBasePlayerState,
		LevelGUID:     0,
	}, psData, psBits))

	// Build & send 3: BP_GameplayPlayerController_C
	pcRep := ue5.NewRepWriter()
	pcRep.WriteRole(ue5.RepActorRemoteRole, ue5.RoleAutonomousProxy)
	pcRep.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	pcRep.WriteObjectGUID(ue5.RepControllerPlayerState, psGUID)
	pcData, pcBits := pcRep.Finish()
	s.sendBunch(peer, ue5.BuildActorOpenBunch(pcCh, pcSeq, pcExports, ue5.NewActorParams{
		ActorGUID:       pcGUID,
		ArchetypeGUID:   guidCDOPCBP,
		LevelGUID:       0,
		ChannelOpenTail: []byte{0, 0, 0, 0, 0}, // APlayerController::OnActorChannelOpen (0x30396d0): uint8 NetPlayerIndex=0 + uint32 (EngineNetVer 42 >= 41)
	}, pcData, pcBits))

	// Build & send 3a: Bind BasePlayerState.Owner = BP_GameplayPlayerController_C
	// (matching UE 5.6 AController::InitPlayerState SpawnInfo.Owner = this) so
	// APlayerState::GetPlayerController() (0x3047b70) resolves the local
	// PlayerController and sub_3e69430 maps the local PlayerState to local
	// ControllerId "0" instead of UniqueId when AQuestRunner::OnRep_PlayerFocusedQuests
	// (0x555cf28) dispatches PlayerTrackedQuestUpdated (0x4894e48) to UIStore.
	psOwnerRep := ue5.NewRepWriter()
	psOwnerRep.WriteObjectGUID(ue5.RepActorOwner, pcGUID)
	psOwnerData, psOwnerBits := psOwnerRep.Finish()
	s.sendBunch(peer, ue5.BuildActorUpdateBunch(psCh, allocSeq(psCh), nil, psOwnerData, psOwnerBits))

	// Build & send 3b: Pre-export BP_AlexCharacter_C and UInventoryManagerComponent
	// static NetGUIDs on the already-open PlayerState channel in standalone
	// non-partial export bunches so Hero open bunch 4 can carry UInventoryManagerComponent
	// + ReplicatedItems CustomDelta with HasPackageMapExports=false (SplitBunch
	// safe per UChannel::ReceivedNextBunch 0x2b17270) BEFORE Hero::PostNetInit()
	// triggers UInventoryManagerComponent::BeginPlay() (0x524b338).
	preHeroExports := make([]ue5.NetGUIDExport, 0, len(heroExports)+len(heroInvExports))
	preHeroExports = append(preHeroExports, heroExports...)
	preHeroExports = append(preHeroExports, heroInvExports...)
	s.sendNetGUIDExports(peer, psCh, preHeroExports)

	// Build & send 4: BP_AlexCharacter_C (Hero, concrete subclass of BP_PlayerCharacter_C
	// referenced by ADungeonsGameMode 0x549bd18 and DT_PlayerDefinition.json)
	// WITH UInventoryManagerComponent + starter ReplicatedItems CustomDelta in
	// the SAME initial Open=1 bunch so HasActorBegunPlay() is still false during
	// RegisterComponent() and ReplicatedItems populates Items[0..6] BEFORE
	// UInventoryManagerComponent::BeginPlay (0x524b338 -> 0x52487d0 -> 0x525bca0)
	// runs (preventing BeginPlay from inserting empty ReplicationID=-1 equipment
	// slots ahead of ours in FindSlot 0x524a9e0 and allowing
	// UEquipmentDisplayComponent 0x522f4b0 to attach 3D weapon/armor meshes on
	// initial BeginPlay).
	// Note: AActor::ReplicatedMovement is COND_SimulatedOrPhysics in UE 5.6
	// and is omitted on the owning AutonomousProxy Hero (NewActorParams already
	// places the Hero at spawnPos); sending it with a mismatched
	// RotationQuantizationLevel would desync RepLayout before Owner/Role/PlayerState.
	heroRep := ue5.NewRepWriter()
	heroRep.WriteBool(ue5.RepActorReplicateMovement, true)
	heroRep.WriteRole(ue5.RepActorRemoteRole, ue5.RoleAutonomousProxy)
	heroRep.WriteObjectGUID(ue5.RepActorOwner, pcGUID)
	heroRep.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	heroRep.WriteObjectGUID(ue5.RepPawnPlayerState, psGUID)
	heroRep.WriteObjectGUID(ue5.RepPawnController, pcGUID)
	heroRep.WriteUint8(ue5.RepCharacterReplicatedMovementMode, ue5.MoveModeWalking)
	heroRep.WriteEnumBits(ue5.RepPlayerLoadedType, ue5.PlayerLoadedHot, 2)
	heroData, heroBits := heroRep.Finish()
	heroTail, heroTailBits := ue5.BuildDungeonsCharacterChannelOpenTail(tagPlayerDefinition)

	invRep := ue5.NewRepWriter()
	invRep.WriteBool(ue5.RepComponentIsActive, true)
	invRep.WriteBool(ue5.RepComponentReplicates, true)
	invRepData, invRepBits := invRep.Finish()
	invDelta, invDeltaBits := ue5.BuildInventoryReplicatedItemsDeltaPayload(1, initInv)

	s.sendBunch(peer, ue5.BuildActorOpenWithDynamicSubobjectDeltaBunch(heroCh, heroSeq, nil, ue5.NewActorParams{
		ActorGUID:           heroGUID,
		ArchetypeGUID:       guidCDOHeroBP,
		LevelGUID:           0,
		HasLocation:         true,
		Location:            pos,
		ChannelOpenTail:     heroTail,
		ChannelOpenTailBits: heroTailBits,
	}, heroData, heroBits, heroInvGUID, guidClassInventoryManager, invRepData, invRepBits, ue5.FieldInventoryReplicatedItems, ue5.InventoryMaxNetFieldIndex, invDelta, invDeltaBits))

	// Build & send 5: Possess Hero on BP_GameplayPlayerController_C
	possessRep := ue5.NewRepWriter()
	possessRep.WriteObjectGUID(ue5.RepControllerPawn, heroGUID)
	possessData, possessBits := possessRep.Finish()
	s.sendBunch(peer, ue5.BuildActorUpdateBunch(pcCh, allocSeq(pcCh), nil, possessData, possessBits))

	// Build & send 6: APlayerController::ClientRestart(heroGUID) RPC
	s.sendBunch(peer, ue5.BuildClientRestartBunch(pcCh, allocSeq(pcCh), heroGUID))

	// Build & send 7: Bind BP_AlexCharacter_C.AbilitySystem subobject OwnerActor &
	// AvatarActor and seed SW.State.Life.Alive so BeginPlay / IsAllowedToPerformAction
	// see the Hero as alive immediately on spawn.
	ascExports := []ue5.NetGUIDExport{{
		GUID:      heroASCGUID,
		OuterGUID: heroGUID,
		Path:      "AbilitySystem",
	}}
	ascInit := ue5.NewRepWriter()
	ascInit.WriteObjectGUID(ue5.RepASCOwnerActor, heroGUID)
	ascInit.WriteObjectGUID(ue5.RepASCAvatarActor, heroGUID)
	ascInit.WriteMinimalReplicationTagCountMap(ue5.RepASCReplicatedLooseTags, []string{tagLifeAlive})
	ascInit.WriteBool(ue5.RepASCHasSpawned, true)
	ascData, ascBits := ascInit.Finish()
	s.sendBunch(peer, ue5.BuildSubobjectUpdateBunch(heroCh, allocSeq(heroCh), ascExports, heroASCGUID, ascData, ascBits))

	// Build & send 7b: Replicate all 16 core UATR_* dynamic AttributeSet
	// subobjects onto BP_AlexCharacter_C and bind them into
	// AbilitySystem.SpawnedAttributes (RepASCSpawnedAttributes=15) so Health,
	// Souls, XP/Level, Emeralds/SpringStones, Arrows, Movement, and ItemPower
	// are live and server-authoritative.
	s.sendInitialHeroAttributes(peer)

	// Build & send 8: Export GameplayAbility CDO NetGUIDs in standalone
	// non-partial export bunches (UChannel::ReceivedNextBunch 0x2b17270 discards
	// payload bits after NetGUID exports on PartialInitial bunches; chunking keeps
	// each export bunch well under maxBunchPayloadBits=4096), then replicate core
	// GameplayAbilities via ActivatableAbilities CustomDelta (FieldNetIndex=7 on
	// USWAbilitySystemComponent).
	s.sendNetGUIDExports(peer, heroCh, heroAbilityExports)
	abDelta, abDeltaBits := ue5.BuildActivatableAbilitiesDeltaPayload(1, defaultHeroAbilities(heroGUID))
	s.sendBunch(peer, ue5.BuildSubobjectFieldBunch(heroCh, allocSeq(heroCh), nil, heroASCGUID, ue5.FieldASCActivatableAbilities, ue5.ASCMaxNetFieldIndex, abDelta, abDeltaBits))

	// Build & send 9: Export /Game/Spicewood/SWTypeSystemPackage SW_Player_Ability<N>
	// NetGUIDs in standalone non-partial bunches, then replicate
	// USWAbilitySystemComponent::SWAbilitySpecs (handles 23 & 24) with
	// HasPackageMapExports=false so SplitBunch splits and reassembles cleanly.
	s.sendNetGUIDExports(peer, heroCh, heroSWAbilityDefExports)
	swSpecsRep := ue5.NewRepWriter()
	swSpecsRep.WriteSWAbilitySpecsItems(ue5.RepASCSWAbilitySpecsItems, defaultHeroSWAbilitySpecs())
	swSpecsRep.WriteObjectGUID(ue5.RepASCSWAbilitySpecsOwner, heroASCGUID)
	swSpecsData, swSpecsBits := swSpecsRep.Finish()
	s.sendBunch(peer, ue5.BuildSubobjectUpdateBunch(heroCh, allocSeq(heroCh), nil, heroASCGUID, swSpecsData, swSpecsBits))

	// Fallback timer: normally ServerAcknowledgePossession triggers dismissal
	// immediately once the client finishes streaming Overworld sublevels (up to
	// ~45s on initial Camp load) and executes ClientRestart(heroGUID). Keep a
	// 75s safety fallback so we never fire SW.State.Movement.Immovable 1 -> 0
	// before Controller / InputStateMachine is bound.
	time.AfterFunc(75*time.Second, func() {
		select {
		case <-s.stopCh:
			return
		default:
			s.triggerTransitionDismiss(peer, false)
		}
	})

	s.broker.log.Info("spicewood overworld actors spawned",
		"party", s.partyID, "user", uid, "name", name, "playerId", playerID,
		"gsCh", gsCh, "psCh", psCh, "pcCh", pcCh, "heroCh", heroCh, "ascGUID", heroASCGUID)

	// Pre-export all mob & chest Blueprint package+CDO NetGUIDs on gsCh right
	// at spawn (t=0) so UE 5.6 FNetGUIDCache::GetObjectFromNetGUID (0x2eb4100 ->
	// StartAsyncLoadingPackage 0x2ebb6b0) finishes async-loading them from .ucas
	// during the Overworld loading screen — long before ensureWorldEntitiesSpawned
	// opens their ActorChannels once terrain collision settles.
	s.mu.Lock()
	worldAssetExports := peer.collectExportsLocked(
		guidClassATRHealth,
		guidPkgDungeons, guidCDOQuestRunner,
		guidPkgWoodenChest, guidCDOWoodenChest,
		guidPkgFancyChest, guidCDOFancyChest,
		guidPkgEndChest, guidCDOEndChest,
		guidPkgEmeraldPot, guidCDOEmeraldPot,
		guidPkgSpringStonePot, guidCDOSpringStonePot,
		guidPkgDropEmerald, guidCDODropEmerald,
		guidPkgDropSoul, guidCDODropSoul,
		guidPkgDropSpringStone, guidCDODropSpringStone,
		guidPkgNPCBlacksmith, guidCDONPCBlacksmith,
		guidPkgNPCEnchantsmith, guidCDONPCEnchantsmith,
		guidPkgNPCMerchant, guidCDONPCMerchant,
		guidPkgNPCQuestGiver, guidCDONPCQuestGiver,
		guidPkgProjPlayerBow, guidCDOProjPlayerBow,
		guidPkgProjPlayerCrossbow, guidCDOProjPlayerCrossbow,
		guidPkgProjSkeletonArrow, guidCDOProjSkeletonArrow,
		guidPkgProjSpiderWeb, guidCDOProjSpiderWeb,
		guidPkgProjPillagerArrow, guidCDOProjPillagerArrow,
		guidPkgProjSoulOrb, guidCDOProjSoulOrb,
		guidPkgMobZombie, guidCDOMobZombie,
		guidPkgMobSkeleton, guidCDOMobSkeleton,
		guidPkgMobSpider, guidCDOMobSpider,
		guidPkgMobCreeper, guidCDOMobCreeper,
		guidPkgMobSlime, guidCDOMobSlime,
		guidPkgMobVindicator, guidCDOMobVindicator,
		guidPkgMobPillager, guidCDOMobPillager,
		guidPkgMobWitch, guidCDOMobWitch,
		guidPkgMobEnderman, guidCDOMobEnderman,
		guidPkgMobVanguard, guidCDOMobVanguard,
		guidPkgMobGeomancer, guidCDOMobGeomancer,
		guidPkgMobRedstoneBoss, guidCDOMobRedstoneBoss,
		guidPkgMobMossBoss, guidCDOMobMossBoss,
		guidPkgMobSupremeEvoker, guidCDOMobSupremeEvoker,
		guidPkgMobSoulConstruct, guidCDOMobSoulConstruct,
	)
	s.mu.Unlock()
	if len(worldAssetExports) > 0 {
		s.sendNetGUIDExports(peer, gsCh, worldAssetExports)
	}

	// Cross-replicate simulated proxies between existing party members and this peer.
	for _, other := range others {
		s.replicateRemotePlayer(peer, other)
		s.replicateRemotePlayer(other, peer)
	}
	// Note: world mobs and interactive loot chests are replicated AFTER World
	// Partition terrain collision finishes streaming (see ensureWorldEntitiesSpawned)
	// so enemy capsules settle cleanly onto loaded Overworld ground instead of
	// falling through unloaded floor cells during the initial loading screen.
}

// ensureWorldEntitiesSpawned replicates BP_QuestRunner_C plus the active
// area's mobs, NPCs, and chests/pots to peer once World Partition terrain
// collision has streamed in.
func (s *session) ensureWorldEntitiesSpawned(peer *cleanPeer) {
	s.mu.Lock()
	if !peer.worldSpawned || peer.worldEntitiesSpawned {
		s.mu.Unlock()
		return
	}
	peer.worldEntitiesSpawned = true
	area := peer.activeAreaTag
	if area == "" {
		area = "SW.Area.Camp"
	}
	s.initWorldNPCsLocked()
	s.ensureAreaPopulatedLocked(area)
	uid := peer.primaryUserID
	s.mu.Unlock()
	s.spawnQuestRunnerOnPeer(peer)
	s.replicateAreaEntitiesToPeer(peer, area)
	s.broker.log.Info("spicewood world quest runner, NPCs, mobs & chests spawned on streamed terrain",
		"party", s.partyID, "user", uid, "area", area)
}

// replicateRemotePlayer spawns src's BasePlayerState and BP_AlexCharacter_C
// (including UInventoryManagerComponent + equipped ReplicatedItems so remote
// party members see live 3D weapons and armor) as RoleSimulatedProxy actors on dst.
func (s *session) replicateRemotePlayer(dst, src *cleanPeer) {
	s.mu.Lock()
	psGUID := src.playerStateGUID
	heroGUID := src.heroGUID
	heroInvGUID := src.heroInvGUID
	invRepKey := src.invRepKey
	if invRepKey <= 0 {
		invRepKey = 1
	}
	srcInv := cloneInventorySlots(src.inventory)
	playerID := src.playerID
	uid := src.primaryUserID
	name := src.displayName
	pos := src.spawnPos
	vel := src.heroVel
	rot := src.heroRot
	moveMode := src.heroMoveMode
	if moveMode == 0 {
		moveMode = ue5.MoveModeWalking
	}

	psCh := dst.allocActorChannelLocked(psGUID)
	psSeq := dst.nextChSeqLocked(psCh)
	psExports := dst.collectExportsLocked(guidPkgSWPlayerState, guidCDOBasePlayerState)

	heroCh := dst.allocActorChannelLocked(heroGUID)
	heroSeq := dst.nextChSeqLocked(heroCh)
	heroExports := dst.collectExportsLocked(guidPkgHeroBP, guidCDOHeroBP, guidPkgInventorySystem, guidClassInventoryManager)
	s.mu.Unlock()

	psRep := ue5.NewRepWriter()
	psRep.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	psRep.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	psRep.WriteInt32(ue5.RepPlayerStatePlayerID, playerID)
	if uid != "" {
		psRep.WriteUniqueNetIDRepl(ue5.RepPlayerStateUniqueID, "SPICEWOOD", uid)
	}
	psRep.WriteFString(ue5.RepPlayerStatePlayerNamePrivate, name)
	psData, psBits := psRep.Finish()
	s.sendBunch(dst, ue5.BuildActorOpenBunch(psCh, psSeq, psExports, ue5.NewActorParams{
		ActorGUID:     psGUID,
		ArchetypeGUID: guidCDOBasePlayerState,
		LevelGUID:     0,
	}, psData, psBits))

	if len(heroExports) > 0 {
		s.sendNetGUIDExports(dst, psCh, heroExports)
	}

	heroRep := ue5.NewRepWriter()
	heroRep.WriteBool(ue5.RepActorReplicateMovement, true)
	heroRep.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	heroRep.WriteRepMovement(ue5.RepActorReplicatedMovement, ue5.RepMovement{
		Location:       pos,
		LinearVelocity: vel,
		Rotation:       rot,
	})
	heroRep.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	heroRep.WriteObjectGUID(ue5.RepPawnPlayerState, psGUID)
	heroRep.WriteUint8(ue5.RepCharacterReplicatedMovementMode, moveMode)
	heroRep.WriteEnumBits(ue5.RepPlayerLoadedType, ue5.PlayerLoadedHot, 2)
	heroData, heroBits := heroRep.Finish()
	heroTail, heroTailBits := ue5.BuildDungeonsCharacterChannelOpenTail(tagPlayerDefinition)

	if heroInvGUID != 0 && len(srcInv) > 0 {
		invRep := ue5.NewRepWriter()
		invRep.WriteBool(ue5.RepComponentIsActive, true)
		invRep.WriteBool(ue5.RepComponentReplicates, true)
		invRepData, invRepBits := invRep.Finish()
		invDelta, invDeltaBits := ue5.BuildInventoryReplicatedItemsDeltaPayload(invRepKey, srcInv)
		s.sendBunch(dst, ue5.BuildActorOpenWithDynamicSubobjectDeltaBunch(heroCh, heroSeq, nil, ue5.NewActorParams{
			ActorGUID:           heroGUID,
			ArchetypeGUID:       guidCDOHeroBP,
			LevelGUID:           0,
			HasLocation:         true,
			Location:            pos,
			ChannelOpenTail:     heroTail,
			ChannelOpenTailBits: heroTailBits,
		}, heroData, heroBits, heroInvGUID, guidClassInventoryManager, invRepData, invRepBits, ue5.FieldInventoryReplicatedItems, ue5.InventoryMaxNetFieldIndex, invDelta, invDeltaBits))
		return
	}

	s.sendBunch(dst, ue5.BuildActorOpenBunch(heroCh, heroSeq, nil, ue5.NewActorParams{
		ActorGUID:           heroGUID,
		ArchetypeGUID:       guidCDOHeroBP,
		LevelGUID:           0,
		HasLocation:         true,
		Location:            pos,
		ChannelOpenTail:     heroTail,
		ChannelOpenTailBits: heroTailBits,
	}, heroData, heroBits))
}

// runWorldTicker sends periodic GameState world-time updates to joined peers
// so UE 5.6 clients stay synchronized and never hit ConnectionTimeout.
func (s *session) runWorldTicker() {
	ticker := time.NewTicker(worldTickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case now := <-ticker.C:
			elapsed := now.Sub(s.startedAt).Seconds()
			s.mu.Lock()
			var targets []*cleanPeer
			for addr, p := range s.peers {
				if now.Sub(p.lastSeen) > 90*time.Second {
					delete(s.peers, addr)
					continue
				}
				if p.worldSpawned {
					targets = append(targets, p)
				}
			}
			s.mu.Unlock()

			if len(targets) == 0 {
				continue
			}
			rw := ue5.NewRepWriter()
			rw.WriteFloat32(ue5.RepGameStateWorldTimeSeconds, float32(elapsed))
			rw.WriteFloat64(ue5.RepGameStateWorldTimeSecondsDbl, elapsed)
			repData, repBits := rw.Finish()

			for _, p := range targets {
				s.mu.Lock()
				gsCh, ok := p.actorChByGUID[guidGameState]
				if !ok {
					s.mu.Unlock()
					continue
				}
				gsSeq := p.nextChSeqLocked(gsCh)
				hpChg, soulChg, arrowChg := tickHeroRegenLocked(p, now)
				s.mu.Unlock()
				s.sendBunch(p, ue5.BuildActorUpdateBunch(gsCh, gsSeq, nil, repData, repBits))
				if hpChg {
					s.syncHeroHealth(p)
				}
				if soulChg {
					s.syncHeroSouls(p)
				}
				if arrowChg {
					s.syncHeroArrows(p)
				}
			}
		}
	}
}

// triggerTransitionDismiss toggles SW.State.TransitionScreenRequested and
// SW.State.Movement.Immovable (1 -> 0) on peer's locally-controlled Hero
// USWAbilitySystemComponent so UTransitionScreenComponent (0x551ec3c) calls
// WorldTransitionEnd -> SWUIViewport::RemoveLoadingScreen (0x47e5490) and
// APlayerCharacter::UpdateInputStateFromTagChange (0x54bfd94) emits
// SW.StateTree.Event.EnableAllInput on PC->InputStateMachine.
// When afterPossess is true (called from ServerAcknowledgePossession), it will
// still fire once even if the fallback timer fired earlier.
func (s *session) triggerTransitionDismiss(peer *cleanPeer, afterPossess bool) {
	s.mu.Lock()
	if !peer.worldSpawned {
		s.mu.Unlock()
		return
	}
	if afterPossess {
		if peer.inputUnlockedAfterPossess {
			s.mu.Unlock()
			return
		}
		peer.inputUnlockedAfterPossess = true
		peer.transitionDismissed = true
	} else {
		if peer.transitionDismissed {
			s.mu.Unlock()
			return
		}
		peer.transitionDismissed = true
	}
	heroCh, ok := peer.actorChByGUID[peer.heroGUID]
	if !ok {
		s.mu.Unlock()
		return
	}
	ascGUID := peer.heroASCGUID
	addSeq := peer.nextChSeqLocked(heroCh)
	uid := peer.primaryUserID
	s.mu.Unlock()

	// Step 1: Add SW.State.Life.Alive + SW.State.TransitionScreenRequested +
	// SW.State.Movement.Immovable so UTransitionScreenComponent sets field_d0=1
	// and APlayerCharacter::UpdateInputStateFromTagChange sees a 1 -> 0 edge.
	addRep := ue5.NewRepWriter()
	addRep.WriteMinimalReplicationTagCountMap(ue5.RepASCReplicatedLooseTags, []string{
		tagLifeAlive,
		tagTransitionScreenRequested,
		tagMovementImmovable,
	})
	addData, addBits := addRep.Finish()
	s.sendBunch(peer, ue5.BuildSubobjectUpdateBunch(heroCh, addSeq, nil, ascGUID, addData, addBits))

	s.broker.log.Info("spicewood transition & immovable tags added (1 -> 0 pending)",
		"party", s.partyID, "user", uid, "heroCh", heroCh, "ascGUID", ascGUID, "afterPossess", afterPossess)

	// Step 2: 300ms later, clear SW.State.TransitionScreenRequested and
	// SW.State.Movement.Immovable (keeping SW.State.Life.Alive active) to fire
	// WorldTransitionEnd AND SW.StateTree.Event.EnableAllInput on PC->InputStateMachine.
	time.AfterFunc(300*time.Millisecond, func() {
		select {
		case <-s.stopCh:
			return
		default:
		}
		s.mu.Lock()
		ch, ok := peer.actorChByGUID[peer.heroGUID]
		if !ok {
			s.mu.Unlock()
			return
		}
		clearSeq := peer.nextChSeqLocked(ch)
		s.mu.Unlock()

		clearRep := ue5.NewRepWriter()
		clearRep.WriteMinimalReplicationTagCountMap(ue5.RepASCReplicatedLooseTags, []string{tagLifeAlive})
		clearData, clearBits := clearRep.Finish()
		s.sendBunch(peer, ue5.BuildSubobjectUpdateBunch(ch, clearSeq, nil, ascGUID, clearData, clearBits))

		s.broker.log.Info("spicewood transition & immovable tags cleared (WorldTransitionEnd + EnableAllInput, Life.Alive active)",
			"party", s.partyID, "user", uid, "heroCh", ch, "ascGUID", ascGUID, "afterPossess", afterPossess)
	})
}

// pulseInputUnlock sends a clean SW.State.Movement.Immovable (1 -> 0) edge
// while keeping SW.State.Life.Alive active, ensuring EnableAllInput fires after
// TransitionScreen::CompletedInitialTransitions finishes initializing UI/input.
func (s *session) pulseInputUnlock(peer *cleanPeer) {
	s.mu.Lock()
	if !peer.worldSpawned || peer.inputUnlockedAfterTransitions {
		s.mu.Unlock()
		return
	}
	peer.inputUnlockedAfterTransitions = true
	heroCh, ok := peer.actorChByGUID[peer.heroGUID]
	if !ok {
		s.mu.Unlock()
		return
	}
	heroGUID := peer.heroGUID
	ascGUID := peer.heroASCGUID
	invGUID := peer.heroInvGUID
	addSeq := peer.nextChSeqLocked(heroCh)
	uid := peer.primaryUserID
	s.mu.Unlock()

	addRep := ue5.NewRepWriter()
	addRep.WriteMinimalReplicationTagCountMap(ue5.RepASCReplicatedLooseTags, []string{
		tagLifeAlive,
		tagMovementImmovable,
	})
	addData, addBits := addRep.Finish()
	s.sendBunch(peer, ue5.BuildSubobjectUpdateBunch(heroCh, addSeq, nil, ascGUID, addData, addBits))

	time.AfterFunc(300*time.Millisecond, func() {
		select {
		case <-s.stopCh:
			return
		default:
		}
		s.mu.Lock()
		ch, ok := peer.actorChByGUID[peer.heroGUID]
		if !ok {
			s.mu.Unlock()
			return
		}
		clearSeq := peer.nextChSeqLocked(ch)
		s.mu.Unlock()

		clearRep := ue5.NewRepWriter()
		clearRep.WriteMinimalReplicationTagCountMap(ue5.RepASCReplicatedLooseTags, []string{tagLifeAlive})
		clearData, clearBits := clearRep.Finish()
		s.sendBunch(peer, ue5.BuildSubobjectUpdateBunch(ch, clearSeq, nil, ascGUID, clearData, clearBits))

		// Re-sync ActivatableAbilities, SWAbilitySpecs, and
		// UInventoryManagerComponent::ReplicatedItems now that BeginPlay and
		// SWUI UIF_Store have finished binding their listeners.
		s.mu.Lock()
		abSeq := peer.nextChSeqLocked(ch)
		s.mu.Unlock()
		abDelta, abDeltaBits := ue5.BuildActivatableAbilitiesDeltaPayload(2, defaultHeroAbilities(heroGUID))
		s.sendBunch(peer, ue5.BuildSubobjectFieldBunch(ch, abSeq, nil, ascGUID, ue5.FieldASCActivatableAbilities, ue5.ASCMaxNetFieldIndex, abDelta, abDeltaBits))

		s.mu.Lock()
		swSeq := peer.nextChSeqLocked(ch)
		s.mu.Unlock()
		swSpecsRep := ue5.NewRepWriter()
		swSpecsRep.WriteSWAbilitySpecsItems(ue5.RepASCSWAbilitySpecsItems, defaultHeroSWAbilitySpecs())
		swSpecsRep.WriteObjectGUID(ue5.RepASCSWAbilitySpecsOwner, ascGUID)
		swSpecsData, swSpecsBits := swSpecsRep.Finish()
		s.sendBunch(peer, ue5.BuildSubobjectUpdateBunch(ch, swSeq, nil, ascGUID, swSpecsData, swSpecsBits))

		s.mu.Lock()
		peer.invRepKey++
		s.mu.Unlock()
		s.sendInventorySync(peer)
		s.syncHeroHealth(peer)
		s.syncHeroSouls(peer)
		s.syncHeroXP(peer)
		s.syncHeroCurrency(peer)
		s.syncHeroArrows(peer)
		s.syncHeroItemPower(peer)

		s.broker.log.Info("spicewood post-transition input unlock + inventory/abilities/attributes re-sync completed",
			"party", s.partyID, "user", uid, "heroCh", ch, "ascGUID", ascGUID, "invGUID", invGUID)

		// Fallback: ensure world mobs & chests spawn if ServerMovePacked hasn't
		// already triggered them after the Hero lands on streamed terrain.
		time.AfterFunc(25*time.Second, func() {
			select {
			case <-s.stopCh:
				return
			default:
				s.ensureWorldEntitiesSpawned(peer)
			}
		})
	})
}

func (s *session) allowDiagLog(peer *cleanPeer) bool {
	if s.broker.cfg.Observer != nil {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if peer.diagLogs >= 15 {
		return false
	}
	peer.diagLogs++
	return true
}

func (s *session) allowHeroDiagLog(peer *cleanPeer) bool {
	if s.broker.cfg.Observer != nil {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if peer.heroDiagLogs >= 25 {
		return false
	}
	peer.heroDiagLogs++
	return true
}

// handleActorBunch processes incoming client->server ActorChannel bunches
// (e.g. ServerNotifyLoadedWorld, ServerAcknowledgePossession, ServerMovePacked).
func (s *session) handleActorBunch(peer *cleanPeer, b *ue5.Bunch) {
	s.mu.Lock()
	actorGUID := peer.actorGUIDByCh[b.ChIndex]
	pcGUID := peer.controllerGUID
	heroGUID := peer.heroGUID
	uid := peer.primaryUserID
	s.mu.Unlock()

	blocks, err := ue5.ParseActorContentBlocks(b.Data, b.DataBits, b.HasPackageMapExports)
	if s.broker.cfg.Observer != nil {
		s.broker.log.Info("ue5 actor bunch c2s",
			"party", s.partyID, "user", uid,
			"ch", b.ChIndex, "actorGUID", actorGUID,
			"chSeq", b.ChSequence, "reliable", b.Reliable,
			"open", b.Open, "close", b.Close, "exports", b.HasPackageMapExports,
			"bits", b.DataBits, "blocks", len(blocks), "parseErr", err,
			"hex", hexPreview(b.Data))
	} else {
		s.broker.log.Debug("ue5 actor bunch c2s",
			"party", s.partyID, "user", uid,
			"ch", b.ChIndex, "actorGUID", actorGUID,
			"chSeq", b.ChSequence, "bits", b.DataBits, "blocks", len(blocks))
	}

	for i, blk := range blocks {
		if actorGUID == pcGUID && !blk.HasRepLayout && blk.IsActor {
			if rpc, rpcErr := ue5.ParseActorRPC(blk, ue5.PCMaxNetFieldIndex); rpcErr == nil {
				s.handlePlayerControllerRPC(peer, rpc)
				continue
			}
		}
		if actorGUID == heroGUID && !blk.HasRepLayout {
			if blk.IsActor {
				rpc, rpcErr := ue5.ParseActorRPC(blk, ue5.HeroMaxNetFieldIndex)
				if rpcErr == nil {
					s.handleHeroRPC(peer, rpc)
					continue
				}
				if s.allowHeroDiagLog(peer) {
					s.broker.log.Info("ue5 hero rpc parse error",
						"party", s.partyID, "ch", b.ChIndex, "reliable", b.Reliable,
						"bits", blk.PayloadBits, "hex", hexPreview(blk.Payload), "err", rpcErr)
				}
				continue
			}
			s.handleHeroSubobjectRPC(peer, blk)
			continue
		}
		if s.allowDiagLog(peer) {
			s.broker.log.Info("ue5 actor content block c2s",
				"party", s.partyID, "ch", b.ChIndex, "actorGUID", actorGUID,
				"idx", i, "hasRep", blk.HasRepLayout, "isActor", blk.IsActor,
				"subGUID", blk.SubobjectGUID, "subPath", blk.SubobjectPath,
				"bits", blk.PayloadBits, "hex", hexPreview(blk.Payload),
				"ascii", asciiPreview(blk.Payload, 180))
		}
	}
	s.sendAck(peer)
}

func (s *session) handleHeroRPC(peer *cleanPeer, rpc ue5.ActorRPC) {
	switch rpc.FieldNetIndex {
	case ue5.RPCHeroServerMovePacked:
		s.handleServerMovePacked(peer, rpc)
	case ue5.RPCHeroServerPlayerInMenu:
		s.broker.log.Debug("ue5 hero rpc Server_PlayerInMenu", "party", s.partyID)
	case ue5.RPCHeroServerPlayerOutDialogue:
		s.broker.log.Debug("ue5 hero rpc Server_PlayerOutDialogue", "party", s.partyID)
	case ue5.RPCHeroServerPlayerOutMenu:
		s.broker.log.Debug("ue5 hero rpc Server_PlayerOutMenu", "party", s.partyID)
	case ue5.RPCHeroSetReadyToPlayInternal:
		s.broker.log.Info("ue5 hero rpc SetReadyToPlayInternal", "party", s.partyID, "paramBits", rpc.ParamBits)
	case ue5.RPCHeroServerSetPlayerName:
		s.broker.log.Debug("ue5 hero rpc ServerSetPlayerName", "party", s.partyID, "paramBits", rpc.ParamBits)
	default:
		if s.allowHeroDiagLog(peer) {
			s.broker.log.Info("ue5 hero rpc c2s",
				"party", s.partyID, "fieldIdx", rpc.FieldNetIndex,
				"paramBits", rpc.ParamBits, "hex", hexPreview(rpc.ParamPayload))
		}
	}
}

func (s *session) handleServerMovePacked(peer *cleanPeer, rpc ue5.ActorRPC) {
	mv, err := ue5.ParseServerMovePacked(rpc.ParamPayload, rpc.ParamBits)
	if err != nil {
		if s.allowHeroDiagLog(peer) {
			s.broker.log.Info("ue5 hero ServerMovePacked parse error",
				"party", s.partyID, "paramBits", rpc.ParamBits, "hex", hexPreview(rpc.ParamPayload), "err", err)
		}
		return
	}

	now := time.Now()
	s.mu.Lock()
	prevPos := peer.spawnPos
	prevTS := peer.lastMoveTS
	prevMode := peer.heroMoveMode
	dt := float64(mv.TimeStamp - prevTS)
	var vel ue5.Vec3
	if peer.moveCount > 0 && dt > 0.001 && dt < 2.0 {
		vel = ue5.Vec3{
			X: (mv.Location.X - prevPos.X) / dt,
			Y: (mv.Location.Y - prevPos.Y) / dt,
			Z: (mv.Location.Z - prevPos.Z) / dt,
		}
	}
	peer.spawnPos = mv.Location
	peer.heroRot = mv.ControlRotation
	peer.heroVel = vel
	peer.heroMoveMode = mv.MovementMode
	peer.lastMoveTS = mv.TimeStamp
	peer.moveCount++
	moveCount := peer.moveCount
	heroCh := peer.actorChByGUID[peer.heroGUID]
	heroGUID := peer.heroGUID
	uid := peer.primaryUserID
	safePos := peer.initialSpawnPos
	holdingForTerrain := peer.levelsVisSeen && now.Sub(peer.levelsVisAt) < terrainStreamHoldWindow
	voidZ := voidThresholdForArea(peer.activeAreaTag)
	fellIntoVoid := mv.Location.Z < voidZ
	leavingHold := !holdingForTerrain && mv.MovementMode == ue5.MoveModeFlying
	var correctMode uint8
	needCorrection := false
	if holdingForTerrain {
		needCorrection = true
		correctMode = ue5.MoveModeFlying
		peer.spawnPos = safePos
		peer.heroVel = ue5.Vec3{}
		peer.heroMoveMode = ue5.MoveModeFlying
	} else if leavingHold || fellIntoVoid {
		needCorrection = true
		correctMode = ue5.MoveModeWalking
		peer.spawnPos = safePos
		peer.heroVel = ue5.Vec3{}
		peer.heroMoveMode = ue5.MoveModeWalking
	}

	// Wait until the Hero has stood steadily on streamed terrain (15 consecutive
	// uncorrected MoveModeWalking frames with |vz| < 60 cm/s above voidZ) before
	// spawning NPCs, chests, pots, and mobs so capsules never fall through
	// still-streaming World Partition floor cells right after leavingHold.
	if !holdingForTerrain && peer.levelsVisSeen && !needCorrection &&
		mv.MovementMode == ue5.MoveModeWalking && mv.Location.Z > voidZ+100 &&
		vel.Z > -60 && vel.Z < 60 {
		peer.stableWalkMoves++
	} else {
		peer.stableWalkMoves = 0
	}
	spawnEntitiesNow := !peer.worldEntitiesSpawned && peer.stableWalkMoves >= 15

	shouldBroadcast := moveCount == 1 || mv.MovementMode != prevMode || now.Sub(peer.lastMoveBroadcast) >= moveBroadcastInterval
	var targets []struct {
		peer *cleanPeer
		ch   uint32
	}
	if shouldBroadcast && !needCorrection {
		peer.lastMoveBroadcast = now
		for _, other := range s.peers {
			if other == peer || !other.worldSpawned {
				continue
			}
			if ch, ok := other.actorChByGUID[heroGUID]; ok {
				targets = append(targets, struct {
					peer *cleanPeer
					ch   uint32
				}{peer: other, ch: ch})
			}
		}
	}
	s.mu.Unlock()

	if moveCount == 1 || moveCount%30 == 0 || (needCorrection && moveCount%15 == 0) || s.broker.cfg.Observer != nil {
		s.broker.log.Info("spicewood hero ServerMovePacked",
			"party", s.partyID, "user", uid, "count", moveCount,
			"ts", mv.TimeStamp, "x", mv.Location.X, "y", mv.Location.Y, "z", mv.Location.Z,
			"ax", mv.Acceleration.X, "ay", mv.Acceleration.Y,
			"yaw", mv.ControlRotation.Yaw, "mode", mv.MovementMode, "corr", needCorrection)
	}

	// Hold above Camp while World Partition collision streams in, recover from
	// void falls, or ack good moves so the client frees its SavedMoves ring buffer.
	if heroCh != 0 {
		if needCorrection {
			s.sendBunch(peer, ue5.BuildClientMoveResponsePackedBunch(heroCh, mv.TimeStamp, false, safePos, ue5.Vec3{}, correctMode))
		} else {
			s.sendBunch(peer, ue5.BuildClientAckGoodMoveBunch(heroCh, mv.TimeStamp))
		}
	}
	if spawnEntitiesNow {
		s.ensureWorldEntitiesSpawned(peer)
	}

	// Replicate movement to other party members' simulated proxy channels.
	if len(targets) > 0 {
		rw := ue5.NewRepWriter()
		rw.WriteRepMovement(ue5.RepActorReplicatedMovement, ue5.RepMovement{
			Location:       mv.Location,
			LinearVelocity: vel,
			Rotation:       mv.ControlRotation,
		})
		rw.WriteUint8(ue5.RepCharacterReplicatedMovementMode, mv.MovementMode)
		repData, repBits := rw.Finish()
		for _, t := range targets {
			s.sendBunch(t.peer, ue5.BuildActorUnreliableUpdateBunch(t.ch, repData, repBits))
		}
	}
}

func (s *session) handleHeroSubobjectRPC(peer *cleanPeer, blk ue5.ActorContentBlock) {
	s.mu.Lock()
	ascGUID := peer.heroASCGUID
	invGUID := peer.heroInvGUID
	heroCh := peer.actorChByGUID[peer.heroGUID]
	s.mu.Unlock()

	if invGUID != 0 && blk.SubobjectGUID == invGUID {
		rpc, err := ue5.ParseActorRPC(blk, ue5.InventoryMaxNetFieldIndex)
		if err != nil {
			if s.allowHeroDiagLog(peer) {
				s.broker.log.Info("ue5 inventory rpc parse error",
					"party", s.partyID, "subGUID", blk.SubobjectGUID,
					"payloadBits", blk.PayloadBits, "hex", hexPreview(blk.Payload), "err", err)
			}
			return
		}
		switch rpc.FieldNetIndex {
		case ue5.RPCInventoryServerMarkCategoryAsViewed:
			s.broker.log.Debug("spicewood inventory rpc Server_MarkCategoryAsViewed",
				"party", s.partyID, "paramBits", rpc.ParamBits)
		case ue5.RPCInventoryServerTryDisenchantItem:
			s.broker.log.Info("spicewood inventory rpc Server_TryDisenchantItem",
				"party", s.partyID, "paramBits", rpc.ParamBits)
		case ue5.RPCInventoryServerTrySalvageItems:
			uids, parseErr := ue5.ParseInventorySalvageItems(rpc.ParamPayload, rpc.ParamBits)
			if parseErr != nil {
				s.broker.log.Info("spicewood inventory rpc Server_TrySalvageItems parse error",
					"party", s.partyID, "paramBits", rpc.ParamBits, "err", parseErr)
				return
			}
			s.mu.Lock()
			removed, earned := salvageItemsLocked(peer, uids)
			s.mu.Unlock()
			if len(uids) == 0 {
				s.broker.log.Debug("spicewood inventory rpc Server_TrySalvageItems (empty)",
					"party", s.partyID)
			} else {
				s.broker.log.Info("spicewood inventory rpc Server_TrySalvageItems",
					"party", s.partyID, "requested", len(uids), "removed", removed, "emeraldsEarned", earned)
			}
			if removed > 0 {
				s.sendInventorySync(peer)
				s.syncHeroCurrency(peer)
				s.saveHeroStateAsync(peer)
			}
		default:
			if s.allowHeroDiagLog(peer) {
				s.broker.log.Info("ue5 inventory rpc c2s",
					"party", s.partyID, "fieldIdx", rpc.FieldNetIndex,
					"paramBits", rpc.ParamBits, "hex", hexPreview(rpc.ParamPayload))
			}
		}
		return
	}

	if blk.SubobjectGUID == ascGUID || blk.SubobjectPath == "AbilitySystem" {
		rpc, err := ue5.ParseActorRPC(blk, ue5.ASCMaxNetFieldIndex)
		if err != nil {
			if s.allowHeroDiagLog(peer) {
				s.broker.log.Info("ue5 asc rpc parse error",
					"party", s.partyID, "subGUID", blk.SubobjectGUID,
					"payloadBits", blk.PayloadBits, "hex", hexPreview(blk.Payload), "err", err)
			}
			return
		}
		switch rpc.FieldNetIndex {
		case ue5.RPCASCServerTryActivateAbility:
			handle, inputPressed, pk, parseErr := ue5.ParseServerTryActivateAbility(rpc.ParamPayload, rpc.ParamBits)
			if parseErr != nil {
				s.broker.log.Info("ue5 asc ServerTryActivateAbility parse error",
					"party", s.partyID, "fieldIdx", rpc.FieldNetIndex, "err", parseErr)
				return
			}
			s.broker.log.Info("spicewood asc ServerTryActivateAbility",
				"party", s.partyID, "fieldIdx", rpc.FieldNetIndex,
				"handle", handle, "inputPressed", inputPressed, "predKey", pk.Current)
			if heroCh != 0 && ascGUID != 0 && handle > 0 {
				s.mu.Lock()
				seq := peer.nextChSeqLocked(heroCh)
				s.mu.Unlock()
				s.sendBunch(peer, ue5.BuildASCClientActivateAbilitySucceedBunch(heroCh, seq, ascGUID, handle, pk))
			}
			switch handle {
			case abilityHandleMeleeAttack:
				s.handlePlayerMeleeAttack(peer, false)
			case abilityHandleHeavyJumpAttack:
				s.handlePlayerMeleeAttack(peer, true)
			case abilityHandleHealthPotion:
				s.handleHealthPotionAbility(peer)
			case abilityHandleArtifact1, abilityHandleArtifact2, abilityHandleArtifact3:
				s.handleArtifactAbility(peer, handle)
			case abilityHandleRangedAttack:
				s.handleRangedAttackAbility(peer)
			case abilityHandleInteract:
				s.handleInteractAbility(peer)
			case abilityHandleReviveAlly:
				s.handleReviveAlly(peer)
			case abilityHandleItemUpgrade:
				s.handleItemUpgrade(peer, 0)
			case abilityHandleItemEnchant, abilityHandleItemEnchantUpgr:
				s.handleItemEnchant(peer, 0)
			case abilityHandleItemPurchase:
				s.handleItemPurchase(peer)
			case abilityHandleTrackQuest, abilityHandleActivateQuest:
				s.handleTrackOrActivateQuest(peer, nil)
			case abilityHandleTownTeleport:
				s.handleTownTeleport(peer)
			case abilityHandleTeleportPlayer, abilityHandleTeleportMinecart:
				s.handleAreaTeleportAbility(peer, nil)
			}
		case ue5.RPCASCServerTryActivateAbilityWithData:
			s.mu.Lock()
			numTagNodes := peer.numGameplayTagNodes
			s.mu.Unlock()
			handle, inputPressed, pk, ev, parseErr := ue5.ParseServerTryActivateAbilityWithEventData(rpc.ParamPayload, rpc.ParamBits, numTagNodes)
			if parseErr != nil {
				s.broker.log.Info("ue5 asc ServerTryActivateAbilityWithData parse error",
					"party", s.partyID, "fieldIdx", rpc.FieldNetIndex, "handle", handle,
					"paramBits", rpc.ParamBits, "hex", hexPreview(rpc.ParamPayload), "err", parseErr)
			}
			s.broker.log.Info("spicewood asc ServerTryActivateAbilityWithData",
				"party", s.partyID, "fieldIdx", rpc.FieldNetIndex,
				"handle", handle, "inputPressed", inputPressed, "predKey", pk.Current,
				"sessionUID", ev.SessionUID, "eventTag", ev.EventTag, "eventIdx", ev.EventTagNetIndex,
				"targetDataNum", ev.TargetDataNum)
			if heroCh != 0 && ascGUID != 0 && handle > 0 {
				s.mu.Lock()
				seq := peer.nextChSeqLocked(heroCh)
				s.mu.Unlock()
				s.sendBunch(peer, ue5.BuildASCClientActivateAbilitySucceedBunch(heroCh, seq, ascGUID, handle, pk))
			}
			if handle == abilityHandleItemEquip {
				if ev.SessionUID == 0 {
					s.broker.log.Info("spicewood GA_ItemEquip missing SessionUID",
						"party", s.partyID, "numTagNodes", numTagNodes,
						"paramBits", rpc.ParamBits, "hex", hexPreview(rpc.ParamPayload))
				} else {
					reqSlot := ""
					if len(ev.TargetTags) > 0 {
						reqSlot = ev.TargetTags[0]
					}
					s.mu.Lock()
					action, itemTag, targetSlot, changed := toggleEquipItemLocked(peer, ev.SessionUID, reqSlot)
					s.mu.Unlock()
					s.broker.log.Info("spicewood GA_ItemEquip applied",
						"party", s.partyID, "sessionUID", ev.SessionUID,
						"action", action, "item", itemTag, "slot", targetSlot, "changed", changed)
					if changed {
						s.sendInventorySync(peer)
						s.syncHeroItemPower(peer)
						s.saveHeroStateAsync(peer)
					}
				}
			}
			switch handle {
			case abilityHandleMeleeAttack:
				s.handlePlayerMeleeAttack(peer, false)
			case abilityHandleHeavyJumpAttack:
				s.handlePlayerMeleeAttack(peer, true)
			case abilityHandleHealthPotion:
				s.handleHealthPotionAbility(peer)
			case abilityHandleArtifact1, abilityHandleArtifact2, abilityHandleArtifact3:
				s.handleArtifactAbility(peer, handle)
			case abilityHandleRangedAttack:
				s.handleRangedAttackAbility(peer)
			case abilityHandleInteract:
				s.handleInteractAbility(peer)
			case abilityHandleReviveAlly:
				s.handleReviveAlly(peer)
			case abilityHandleItemUpgrade:
				s.handleItemUpgrade(peer, ev.SessionUID)
			case abilityHandleItemEnchant, abilityHandleItemEnchantUpgr:
				s.handleItemEnchant(peer, ev.SessionUID)
			case abilityHandleItemPurchase:
				s.handleItemPurchase(peer)
			case abilityHandleTrackQuest, abilityHandleActivateQuest:
				s.handleTrackOrActivateQuest(peer, ev.TargetTags)
			case abilityHandleTownTeleport:
				s.handleTownTeleport(peer)
			case abilityHandleTeleportPlayer, abilityHandleTeleportMinecart:
				s.handleAreaTeleportAbility(peer, ev.TargetTags)
			}
			// End instant server-completed inventory/vendor/quest abilities so the
			// owning client clears IsActive() and can immediately re-trigger them.
			if heroCh != 0 && ascGUID != 0 && (handle == abilityHandleItemEquip || handle == abilityHandleItemSeen || handle == abilityHandleItemFavourite ||
				handle == abilityHandleItemUpgrade || handle == abilityHandleItemEnchant || handle == abilityHandleItemEnchantUpgr ||
				handle == abilityHandleItemPurchase || handle == abilityHandleTrackQuest || handle == abilityHandleActivateQuest) {
				s.mu.Lock()
				endSeq := peer.nextChSeqLocked(heroCh)
				s.mu.Unlock()
				s.sendBunch(peer, ue5.BuildASCClientEndAbilityBunch(heroCh, endSeq, ascGUID, handle, pk))
			}
		case ue5.RPCASCServerSetReplicatedTargetData, ue5.RPCASCServerEndAbility, ue5.RPCASCServerCancelAbility, ue5.RPCASCServerAbilityRPCBatch,
			ue5.RPCASCServerSetInputPressed, ue5.RPCASCServerSetInputReleased:
			s.broker.log.Debug("spicewood asc rpc c2s",
				"party", s.partyID, "fieldIdx", rpc.FieldNetIndex, "paramBits", rpc.ParamBits)
		default:
			if s.allowHeroDiagLog(peer) {
				s.broker.log.Info("ue5 asc rpc c2s",
					"party", s.partyID, "fieldIdx", rpc.FieldNetIndex,
					"paramBits", rpc.ParamBits, "hex", hexPreview(rpc.ParamPayload))
			}
		}
		return
	}

	switch blk.SubobjectPath {
	case "TransitionScreen":
		s.broker.log.Info("spicewood player completed initial transitions",
			"party", s.partyID, "outerGUID", blk.SubobjectOuterGUID, "payloadBits", blk.PayloadBits)
		time.AfterFunc(600*time.Millisecond, func() {
			select {
			case <-s.stopCh:
				return
			default:
				s.pulseInputUnlock(peer)
			}
		})
	case "CharMoveComp":
		if s.allowHeroDiagLog(peer) {
			s.broker.log.Info("ue5 hero CharMoveComp rpc c2s",
				"party", s.partyID, "subGUID", blk.SubobjectGUID,
				"payloadBits", blk.PayloadBits, "hex", hexPreview(blk.Payload))
		}
	default:
		if s.allowHeroDiagLog(peer) {
			s.broker.log.Info("ue5 hero subobject rpc c2s",
				"party", s.partyID, "subGUID", blk.SubobjectGUID,
				"outerGUID", blk.SubobjectOuterGUID, "subPath", blk.SubobjectPath,
				"payloadBits", blk.PayloadBits, "hex", hexPreview(blk.Payload))
		}
	}
}

func (s *session) handlePlayerControllerRPC(peer *cleanPeer, rpc ue5.ActorRPC) {
	switch rpc.FieldNetIndex {
	case ue5.RPCServerAcknowledgePossession:
		var ackGUID uint64
		r := ue5.NewBitReader(rpc.ParamPayload, rpc.ParamBits)
		if has, err := r.ReadBit(); err == nil && has == 1 {
			ackGUID, _ = r.ReadIntPacked64()
		}
		s.mu.Lock()
		peer.possessedAcked = true
		uid := peer.primaryUserID
		s.mu.Unlock()
		s.broker.log.Info("spicewood player acknowledged hero possession",
			"party", s.partyID, "user", uid, "pawnGUID", ackGUID)
		s.triggerTransitionDismiss(peer, true)

	case ue5.RPCServerSetNetConnectionSpeed:
		var speed int32
		r := ue5.NewBitReader(rpc.ParamPayload, rpc.ParamBits)
		if has, err := r.ReadBit(); err == nil && has == 1 {
			speed, _ = r.ReadInt32()
		}
		if speed > 0 {
			s.mu.Lock()
			peer.netSpeed = speed
			s.mu.Unlock()
		}
		s.broker.log.Debug("ue5 pc rpc ServerSetNetConnectionSpeed",
			"party", s.partyID, "speed", speed)

	case ue5.RPCServerShortTimeout:
		s.broker.log.Debug("ue5 pc rpc ServerShortTimeout", "party", s.partyID)

	case ue5.RPCServerNotifyLoadedWorld:
		s.broker.log.Info("ue5 pc rpc ServerNotifyLoadedWorld",
			"party", s.partyID, "paramBits", rpc.ParamBits, "hex", hexPreview(rpc.ParamPayload))

	case ue5.RPCServerSetSpectatorLocation:
		s.broker.log.Debug("ue5 pc rpc ServerSetSpectatorLocation", "party", s.partyID, "paramBits", rpc.ParamBits)

	case ue5.RPCServerUpdateCamera:
		s.broker.log.Debug("ue5 pc rpc ServerUpdateCamera", "party", s.partyID, "paramBits", rpc.ParamBits)

	case ue5.RPCServerUpdateLevelVisibility:
		s.broker.log.Debug("ue5 pc rpc ServerUpdateLevelVisibility", "party", s.partyID, "paramBits", rpc.ParamBits)

	case ue5.RPCServerUpdateMultipleLevelsVis:
		s.mu.Lock()
		if !peer.levelsVisSeen {
			peer.levelsVisSeen = true
			peer.levelsVisAt = time.Now()
		}
		s.mu.Unlock()
		if s.broker.cfg.Observer != nil {
			s.broker.log.Info("ue5 pc rpc ServerUpdateMultipleLevelsVisibility",
				"party", s.partyID, "paramBits", rpc.ParamBits,
				"ascii", asciiPreview(rpc.ParamPayload, 220))
		} else {
			s.broker.log.Info("ue5 pc rpc ServerUpdateMultipleLevelsVisibility",
				"party", s.partyID, "paramBits", rpc.ParamBits)
		}

	default:
		if s.allowDiagLog(peer) {
			s.broker.log.Info("ue5 pc rpc c2s",
				"party", s.partyID, "fieldIdx", rpc.FieldNetIndex,
				"paramBits", rpc.ParamBits, "hex", hexPreview(rpc.ParamPayload))
		}
	}
}

func asciiPreview(b []byte, max int) string {
	if len(b) > max {
		b = b[:max]
	}
	out := make([]byte, len(b))
	for i, c := range b {
		if c >= 32 && c < 127 {
			out[i] = c
		} else {
			out[i] = '.'
		}
	}
	return string(out)
}
