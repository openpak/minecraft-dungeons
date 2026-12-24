package ue5

import (
	"math"
	"math/bits"
)

// UE 5.6 ENetRole values (EngineNetVer 42 > 16: FByteProperty::NetSerializeItem
// at 0x42ae48 serializes 64 - clz(ROLE_MAX=4) = 3 bits via SerializeBits).
const (
	RoleNone            uint8 = 0
	RoleSimulatedProxy  uint8 = 1
	RoleAutonomousProxy uint8 = 2
	RoleAuthority       uint8 = 3
)

// Verified 1-based FRepLayout RelativeHandle indices extracted from Switch v1.2.2.0
// UClass PropPointers reflection tables in main.elf.
const (
	// AActor (handles 1..15; FRepAttachment expands into 6 sub-handles 6..11).
	RepActorReplicateMovement    uint32 = 1
	RepActorHidden               uint32 = 2
	RepActorTearOff              uint32 = 3
	RepActorCanBeDamaged         uint32 = 4
	RepActorRemoteRole           uint32 = 5
	RepActorReplicatedMovement   uint32 = 12
	RepActorOwner                uint32 = 13
	RepActorRole                 uint32 = 14
	RepActorInstigator           uint32 = 15

	// AGameStateBase (inherits AActor 1..15).
	RepGameStateGameModeClass         uint32 = 16
	RepGameStateSpectatorClass        uint32 = 17
	RepGameStateReplicatedHasBegun    uint32 = 18
	RepGameStateWorldTimeSeconds      uint32 = 19
	RepGameStateWorldTimeSecondsDbl   uint32 = 20

	// AController (inherits AActor 1..15).
	RepControllerPlayerState uint32 = 16
	RepControllerPawn        uint32 = 17

	// APlayerState (inherits AActor 1..15).
	RepPlayerStateScore             uint32 = 16
	RepPlayerStatePlayerID          uint32 = 17
	RepPlayerStateCompressedPing    uint32 = 18
	RepPlayerStateIsSpectator       uint32 = 19
	RepPlayerStateOnlySpectator     uint32 = 20
	RepPlayerStateIsABot            uint32 = 21
	RepPlayerStateIsInactive        uint32 = 22
	RepPlayerStateFromPreviousLevel uint32 = 23
	RepPlayerStateStartTime         uint32 = 24
	RepPlayerStateUniqueID          uint32 = 25
	RepPlayerStatePlayerNamePrivate uint32 = 26

	// APawn (inherits AActor 1..15; Switch v1.2.2.0 includes RemoteViewPitch16).
	RepPawnRemoteViewPitch16 uint32 = 16
	RepPawnRemoteViewPitch   uint32 = 17
	RepPawnPlayerState       uint32 = 18
	RepPawnController        uint32 = 19

	// ACharacter (inherits APawn 1..19; FBasedMovementInfo has no custom NetSerializer
	// and expands into 8 handles 20..27; verified from main.elf 0x8b1fd50..0x8b1fe90).
	RepCharacterReplicatedMovementMode uint32 = 34

	// ABaseCharacter (inherits ACharacter 1..48; RepRootMotion expands into 12 handles
	// 37..48 because FRotator has custom NetSerialize=1; bIsCrouched=32 and
	// bProxyIsJumpForceApplied=33 precede ReplicatedMovementMode=34).
	RepBaseCharacterLookAtActor uint32 = 49
	RepBaseCharacterWorldState  uint32 = 50 // ECharacterWorldState (2 bits: 0=InWorld)

	// APlayerCharacter (inherits ABaseCharacter 1..50; verified from 0x94dbe48).
	RepPlayerStateUI            uint32 = 51
	RepPlayerLoadedType         uint32 = 52 // APlayerCharacterInternal_ELoadedType (2 bits: 0=NotLoaded, 1=LoadedIntroReady, 2=LoadedHot)
	RepPlayerKnownSafePositions uint32 = 53
	RepPlayerCarriedActor       uint32 = 54

	// APlayerCharacterInternal_ELoadedType values (0x94d9fe0, max=2 -> 2 bits via 0x42ae48).
	PlayerLoadedNotLoaded   uint8 = 0
	PlayerLoadedIntroReady  uint8 = 1
	PlayerLoadedHot         uint8 = 2

	// UE 5.6 EMovementMode values for ACharacter::ReplicatedMovementMode.
	MoveModeNone       uint8 = 0
	MoveModeWalking    uint8 = 1
	MoveModeNavWalking uint8 = 2
	MoveModeFalling    uint8 = 3
	MoveModeSwimming   uint8 = 4
	MoveModeFlying     uint8 = 5
	MoveModeCustom     uint8 = 6

	// ALootActor (inherits ADungeonsActor -> AActor 1..15; ASC=16, TypeComponent=17,
	// bLootUnlocked=18 triggers OnRep_ActivatedLoot).
	RepLootActorUnlocked uint32 = 18

	// UActorComponent (handles 1..2; bIsActive=1, bReplicates=2 sorted by offset 0xb8 + name).
	RepComponentIsActive   uint32 = 1
	RepComponentReplicates uint32 = 2

	// UGameplayTasksComponent (inherits UActorComponent 1..2; SimulatedTasks=3 at 0x8dfeed0).
	RepGameplayTasksSimulatedTasks uint32 = 3

	// UAbilitySystemComponent (inherits UGameplayTasksComponent 1..3; all 14 CPF_Net props
	// in 0x8e39b80..0x8e39c88 occupy 1 handle each, handles 4..17).
	RepASCOwnerActor               uint32 = 6
	RepASCAvatarActor              uint32 = 7
	RepASCActivatableAbilities     uint32 = 8
	RepASCMinimalReplicationTags   uint32 = 14
	RepASCSpawnedAttributes        uint32 = 15
	RepASCReplicatedLooseTags      uint32 = 16
	RepASCReplicatedPredictionKeys uint32 = 17

	// USWAbilitySystemComponent (inherits UAbilitySystemComponent 1..17; verified 0x90e5740:
	// GameplayCue* arrays=18..20, HasSpawned@0x12c1 (0x468e31c)=21, SWReplicatedTags=22,
	// SWAbilitySpecs expands into .Items=23 and .Owner=24, LooseKeyValuesReplicated=25).
	RepASCHasSpawned          uint32 = 21
	RepASCSWReplicatedTags    uint32 = 22
	RepASCSWAbilitySpecsItems uint32 = 23
	RepASCSWAbilitySpecsOwner uint32 = 24

	// USWAbilitySystemComponent FClassNetCache indices (verified from 0x8e39b80 + 0x8e39cc0 +
	// 0x90e5560 + 0x90e55e0: 2+1+14+34+7+2 = 60 total NetFields; UActorChannel::ReadFieldHeaderAndPayload
	// at 0x2b24d80 calls SerializeInt(FieldNetIndex, GetMaxIndex() + 1) = 61).
	ASCMaxNetFieldIndex uint32 = 61

	FieldASCActivatableAbilities               uint32 = 7  // FGameplayAbilitySpecContainer CustomDelta
	RPCASCClientActivateAbilityFailed          uint32 = 17 // (FGameplayAbilitySpecHandle, FPredictionKey)
	RPCASCClientActivateAbilitySucceed         uint32 = 18 // (FGameplayAbilitySpecHandle, FPredictionKey)
	RPCASCClientActivateAbilitySucceedWithData uint32 = 19 // (FGameplayAbilitySpecHandle, FPredictionKey, FGameplayEventData)
	RPCASCClientCancelAbility                  uint32 = 20
	RPCASCClientEndAbility                     uint32 = 21
	RPCASCServerAbilityRPCBatch                uint32 = 35
	RPCASCServerCancelAbility                  uint32 = 36
	RPCASCServerEndAbility                     uint32 = 40
	RPCASCServerSetInputPressed                uint32 = 43
	RPCASCServerSetInputReleased               uint32 = 44
	RPCASCServerSetReplicatedTargetData        uint32 = 46 // (FGameplayAbilitySpecHandle, FPredictionKey, FGameplayAbilityTargetDataHandle, FGameplayTag, FPredictionKey)
	RPCASCServerTryActivateAbility             uint32 = 49 // (FGameplayAbilitySpecHandle, bool, FPredictionKey)
	RPCASCServerTryActivateAbilityWithData     uint32 = 50 // (FGameplayAbilitySpecHandle, bool, FPredictionKey, FGameplayEventData)

	// UInventoryManagerComponent FClassNetCache indices (verified from 0x93eb768 + 0x93ebaa0:
	// UActorComponent 0..1 + 4 CPF_Net props 2..5 + 5 Net RPCs 6..10 = 11 total NetFields;
	// ReadFieldHeaderAndPayload at 0x2b24d80 passes GetMaxIndex() + 1 = 12).
	InventoryMaxNetFieldIndex              uint32 = 12
	FieldInventoryReplicatedItems          uint32 = 2  // FSlotEntryContainerReplicated CustomDelta
	RPCInventoryServerMarkCategoryAsViewed uint32 = 8  // UInventoryManagerComponent::Server_MarkCategoryAsViewed(FGameplayTag)
	RPCInventoryServerTryDisenchantItem    uint32 = 9  // UInventoryManagerComponent::Server_TryDisenchantItem(FItemUID)
	RPCInventoryServerTrySalvageItems      uint32 = 10 // UInventoryManagerComponent::Server_TrySalvageItems(TArray<FItemUID>)

	// GameplayTagContainer size bits from DefaultGameplayTags.ini: NumBitsForContainerSize=6.
	GameplayTagContainerSizeBits = 6

	// Verified 1-based FRepLayout RelativeHandle constants for /Script/SpicewoodGAS
	// UATR_* AttributeSets (0 parent CPF_Net props; each FGameplayAttributeData
	// expands into 2 float32 handles BaseValue/CurrentValue at base/base+1;
	// scalar int32 fields occupy 1 handle). Extracted from Switch v1.2.2.0 main.elf.

	// ATR_Health (0x921d248, 17 CPF_Net props -> handles 1..32).
	RepATRHealthBase                     uint32 = 1
	RepATRHealthMinBase                  uint32 = 3
	RepATRHealthMaxBase                  uint32 = 5
	RepATRHealthThresholdBase            uint32 = 7
	RepATRReceiveHealingMultBase         uint32 = 9
	RepATRApplyHealingMultBase           uint32 = 11
	RepATRPassiveHealingPctBase          uint32 = 13
	RepATRHealthPotionBaseCooldownBase   uint32 = 19
	RepATRHealthPotionCooldownMultBase   uint32 = 21
	RepATRHealthPotionHealingMultBase    uint32 = 25
	RepATRHealthPotionChargesBase        uint32 = 27
	RepATRHealthPotionChargesMaxBase     uint32 = 29
	RepATRHealthPotionChargesCurrent     uint32 = 31 // int32 (off=0x178, 1 handle)
	RepATRHealthPotionChargesMaxCurrent  uint32 = 32 // int32 (off=0x17c, 1 handle)

	// ATR_Soul (0x9223830, 6 CPF_Net props -> handles 1..12).
	RepATRSoulsBase                      uint32 = 1
	RepATRSoulsMaxBase                   uint32 = 3
	RepATRSoulsMinBase                   uint32 = 5
	RepATRSoulsPassiveRegenBase          uint32 = 7
	RepATRSoulGatheringBase              uint32 = 9
	RepATRSoulChargeMagnitudeBase        uint32 = 11

	// ATR_XP (0x92254e0, 9 CPF_Net props -> handles 1..18).
	RepATRXPBase                         uint32 = 1
	RepATRXPForNextLevelBase             uint32 = 3
	RepATRLevelBase                      uint32 = 5
	RepATRLevelMaxBase                   uint32 = 7
	RepATREnchantmentPointsBase          uint32 = 9
	RepATREnchantmentPointsCapBase       uint32 = 11
	RepATREnchantmentPointsMaxBase       uint32 = 13
	RepATREnchantmentPointsMinBase       uint32 = 15
	RepATRXPYieldMultBase                uint32 = 17

	// ATR_Currency (0x9219f88, 11 CPF_Net props -> handles 1..22).
	RepATREmeraldsBase                   uint32 = 1
	RepATREmeraldsMaxBase                uint32 = 3
	RepATREmeraldsMinBase                uint32 = 5
	RepATRMaxAdditionalEmeraldsBase      uint32 = 13
	RepATRSpringStoneBase                uint32 = 17
	RepATRSpringStoneMaxBase             uint32 = 19
	RepATRSpringStoneMinBase             uint32 = 21

	// ATR_RangedAttack (0x9221f70, 21 CPF_Net props -> handles 1..42).
	RepATRRangedAttackSpeedBase          uint32 = 1
	RepATRRangedVelocityMultBase         uint32 = 3
	RepATRRangedAmmoCountBase            uint32 = 5
	RepATRRangedAmmoCountMaxBase         uint32 = 7
	RepATRRangedAmmoCountMinBase         uint32 = 9
	RepATRRangedRechargeTimeBase         uint32 = 11
	RepATRRangedRechargeDelayBase        uint32 = 13
	RepATRRangedRechargeMultBase         uint32 = 15
	RepATRRangedLowAmmoCountBase         uint32 = 17
	RepATRRangedCurrentAmmoPctBase       uint32 = 19

	// ATR_Movement (0x92202f0, 18 CPF_Net props -> handles 1..36).
	RepATRMovementSpeedBase              uint32 = 1
	RepATRMovementSpeedMultBase          uint32 = 3
	RepATRMovementFrictionBase           uint32 = 5
	RepATRMovementFrictionMultBase       uint32 = 7
	RepATRMovementRotationBase           uint32 = 9
	RepATRMovementRotationMultBase       uint32 = 11
	RepATRMovementGravityBase            uint32 = 13
	RepATRGravityScaleBase               uint32 = 15
	RepATRAirControlBase                 uint32 = 17
	RepATRRollCooldownBase               uint32 = 19
	RepATRRollCooldownModBase            uint32 = 21
	RepATRRollChargesBase                uint32 = 23
	RepATRRollChargesMaxBase             uint32 = 25
	RepATRRollChargesMinBase             uint32 = 27
	RepATRMassBase                       uint32 = 29
	RepATRInteractionRangeBase           uint32 = 31

	// ATR_MeleeAttack (0x921ec30, 5 CPF_Net props -> handles 1..10).
	RepATRMeleeAttackSpeedBase           uint32 = 1
	RepATRMeleeAttackRangeBase           uint32 = 3
	RepATRMeleeVerticalRangeBase         uint32 = 5

	// ATR_ItemPower (0x921ddd8, 13 CPF_Net props -> handles 1..26).
	RepATRItemPowerArmorBase             uint32 = 1
	RepATRItemPowerArtifact0Base         uint32 = 7
	RepATRItemPowerArtifact1Base         uint32 = 11
	RepATRItemPowerArtifact2Base         uint32 = 15
	RepATRItemPowerMeleeWeaponBase       uint32 = 19
	RepATRItemPowerRangedWeaponBase      uint32 = 23

	// ATR_Jump (0x921e1b0, 3 CPF_Net props -> handles 1..6).
	RepATRJumpCoyoteTimeBase             uint32 = 1
	RepATRJumpVerticalMultBase           uint32 = 3
	RepATRJumpHorizontalMultBase         uint32 = 5

	// ATR_Damage (0x921c0d0, 44 CPF_Net props -> handles 1..88).
	RepATRBaseDamageMultBase             uint32 = 1
	RepATRMeleeDamageMultBase            uint32 = 3
	RepATRRangedDamageMultBase           uint32 = 11
	RepATRArtifactDamageMultBase         uint32 = 15
	RepATRCriticalHitMultBase            uint32 = 55

	// ATR_Artifact (0x9218a98, 1 CPF_Net prop -> handles 1..2).
	RepATRArtifactCooldownMultBase       uint32 = 1

	// MinimalReplicationTagCountBits from DefaultGame.ini:99 (Switch v1.2.2.0).
	MinimalReplicationTagCountBits = 10

	// BP_GameplayPlayerController_C FClassNetCache RPC field indices (verified against
	// live Switch v1.2.2.0 ActorChannel captures: ServerSetSpectatorLocation=80,
	// ServerShortTimeout=82, ServerSetNetConnectionSpeed=107; MaxNetFieldIndex in [109,128] -> 7 bits).
	PCMaxNetFieldIndex uint32 = 128

	RPCClientRestart                       uint32 = 41 // APlayerController::ClientRestart(APawn* NewPawn)
	RPCClientSetViewTarget                 uint32 = 52 // APlayerController::ClientSetViewTarget
	RPCServerAcknowledgePossession         uint32 = 68 // APlayerController::ServerAcknowledgePossession(APawn* P)
	RPCServerNotifyLoadedWorld             uint32 = 76 // APlayerController::ServerNotifyLoadedWorld
	RPCServerSetSpectatorLocation          uint32 = 80 // APlayerController::ServerSetSpectatorLocation
	RPCServerShortTimeout                  uint32 = 82 // APlayerController::ServerShortTimeout
	RPCServerUpdateCamera                  uint32 = 86 // APlayerController::ServerUpdateCamera
	RPCServerUpdateLevelVisibility         uint32 = 87 // APlayerController::ServerUpdateLevelVisibility
	RPCServerUpdateMultipleLevelsVis       uint32 = 88  // APlayerController::ServerUpdateMultipleLevelsVisibility
	RPCServerSetNetConnectionSpeed         uint32 = 107 // AGameplayPlayerController::ServerSetNetConnectionSpeed(int32)

	// BP_PlayerCharacter_C FClassNetCache RPC field indices (verified against
	// main.elf FuncMap hierarchy + live Switch v1.2.2.0 ch=7 captures:
	// AActor=10, APawn=4, ACharacter=11 props + 17 RPCs (25..41),
	// ADungeonsBaseCharacter=2 props + 3 RPCs (42..46),
	// APlayerCharacter=4 props + 5 RPCs (47..55); 6-bit FieldNetIndex -> Max=64).
	HeroMaxNetFieldIndex uint32 = 64

	RPCHeroClientAckGoodMove        uint32 = 25 // ACharacter::ClientAckGoodMove(float TimeStamp)
	RPCHeroClientMoveResponsePacked uint32 = 32 // ACharacter::ClientMoveResponsePacked
	RPCHeroServerMovePacked         uint32 = 41 // ACharacter::ServerMovePacked(FCharacterServerMovePackedBits)
	RPCHeroServerPlayerInMenu       uint32 = 52 // APlayerCharacter::Server_PlayerInMenu() (0x34)
	RPCHeroServerPlayerOutDialogue  uint32 = 53 // APlayerCharacter::Server_PlayerOutDialogue() (0x35)
	RPCHeroServerPlayerOutMenu      uint32 = 54 // APlayerCharacter::Server_PlayerOutMenu() (0x36)
	RPCHeroSetReadyToPlayInternal   uint32 = 55 // APlayerCharacter::SetReadyToPlayInternal()
	RPCHeroServerSetPlayerName      uint32 = 58 // APlayerCharacter::Server_*(FString PlayerName)
)

// NetGUIDExportFlags matches UE 5.6 FNetGUIDCache::InternalLoadObject (0x2eb1d3c).
const (
	ExportFlagHasPath            uint8 = 0x01
	ExportFlagNoLoad             uint8 = 0x02
	ExportFlagHasNetworkChecksum uint8 = 0x04
)

// NetGUIDExport defines one NetGUID path entry exported at the start of an
// ActorChannel bunch when bHasPackageMapExports is true.
// Static objects (packages, classes, CDOs) MUST use odd GUIDs (3, 5, 7, ...);
// dynamically spawned actors MUST use even GUIDs (2, 4, 6, ...).
type NetGUIDExport struct {
	GUID      uint64
	OuterGUID uint64 // 0 for root packages (e.g. "/Script/SpicewoodGAS")
	Path      string
}

// WriteIntPacked64 implements UE 5.6 FArchive::SerializeIntPacked64 used for
// FNetworkGUID on the wire (7 bits/byte, bit 0 = continuation flag).
func (w *BitWriter) WriteIntPacked64(val uint64) {
	for {
		chunk := uint8((val & 0x7F) << 1)
		val >>= 7
		if val != 0 {
			chunk |= 1
		}
		w.WriteUint8(chunk)
		if val == 0 {
			break
		}
	}
}

// ReadIntPacked64 decodes UE 5.6 SerializeIntPacked64.
func (r *BitReader) ReadIntPacked64() (uint64, error) {
	var val uint64
	var shift uint
	for i := 0; i < 10; i++ {
		b, err := r.ReadUint8()
		if err != nil {
			return 0, err
		}
		val |= uint64(b>>1) << shift
		if b&1 == 0 {
			return val, nil
		}
		shift += 7
	}
	return 0, ErrBitUnderflow
}

// WriteNetGUIDExports writes a UPackageMapClient::ReceiveNetGUIDBunch payload
// (verified against 0x2eb4fa0 and InternalLoadObject at 0x2eb1d3c).
// Parents MUST appear before children in exports.
func WriteNetGUIDExports(w *BitWriter, exports []NetGUIDExport) {
	w.WriteBit(0) // bHasRepLayoutExport = 0
	w.WriteInt32(int32(len(exports)))
	for _, e := range exports {
		w.WriteIntPacked64(e.GUID)
		w.WriteUint8(ExportFlagHasPath) // bHasPath=1, bNoLoad=0, bHasNetworkChecksum=0
		if e.OuterGUID == 0 {
			w.WriteIntPacked64(0)
		} else {
			w.WriteIntPacked64(e.OuterGUID)
			w.WriteUint8(0) // Outer already exported; ExportFlags=0
		}
		w.WriteFString(e.Path)
	}
}

// Vec3 is a 64-bit UE 5 Large World Coordinates vector.
type Vec3 struct {
	X, Y, Z float64
}

// Rotator is a UE 5 Euler rotation in degrees.
type Rotator struct {
	Pitch, Yaw, Roll float64
}

// RepMovement models UE 5.6 FRepMovement (AActor::ReplicatedMovement, handle 12,
// verified against FRepMovement::NetSerialize at 0x2bb73d0).
type RepMovement struct {
	Location       Vec3
	LinearVelocity Vec3
	Rotation       Rotator
}

// ReadPackedVector decodes UE 5.6 ReadPackedVector<Scale> (verified against
// 0x2bb7250, 0x27108e0 <10>, and 0x2710ab0 <100> for EngineNetVer 42 >= 23).
func ReadPackedVector(r *BitReader, scale float64) (Vec3, error) {
	flags, err := r.ReadInt(0x80)
	if err != nil {
		return Vec3{}, err
	}
	bits := int(flags & 0x3f)
	highFlag := flags >= 0x40
	if bits == 0 {
		if highFlag {
			x, err := r.ReadFloat64()
			if err != nil {
				return Vec3{}, err
			}
			y, err := r.ReadFloat64()
			if err != nil {
				return Vec3{}, err
			}
			z, err := r.ReadFloat64()
			if err != nil {
				return Vec3{}, err
			}
			return Vec3{X: x, Y: y, Z: z}, nil
		}
		xb, err := r.ReadUint32()
		if err != nil {
			return Vec3{}, err
		}
		yb, err := r.ReadUint32()
		if err != nil {
			return Vec3{}, err
		}
		zb, err := r.ReadUint32()
		if err != nil {
			return Vec3{}, err
		}
		return Vec3{
			X: float64(math.Float32frombits(xb)),
			Y: float64(math.Float32frombits(yb)),
			Z: float64(math.Float32frombits(zb)),
		}, nil
	}
	readSigned := func() (int64, error) {
		raw, err := r.ReadBits(bits)
		if err != nil {
			return 0, err
		}
		if bits < 64 && (raw&(uint64(1)<<uint(bits-1))) != 0 {
			raw |= ^uint64(0) << uint(bits)
		}
		return int64(raw), nil
	}
	xi, err := readSigned()
	if err != nil {
		return Vec3{}, err
	}
	yi, err := readSigned()
	if err != nil {
		return Vec3{}, err
	}
	zi, err := readSigned()
	if err != nil {
		return Vec3{}, err
	}
	v := Vec3{X: float64(xi), Y: float64(yi), Z: float64(zi)}
	if highFlag && scale > 0 {
		inv := 1.0 / scale
		v.X *= inv
		v.Y *= inv
		v.Z *= inv
	}
	return v, nil
}

// WriteRotatorCompressedByte serializes FRotator::SerializeCompressed (0x164c88),
// used by FRepMovement when RotationQuantizationLevel == ByteComponents (0).
func WriteRotatorCompressedByte(w *BitWriter, rot Rotator) {
	writeComp := func(deg float64) {
		b := uint8(int64(math.Floor(deg*256.0/360.0+0.5)) & 0xff)
		if b != 0 {
			w.WriteBit(1)
			w.WriteUint8(b)
		} else {
			w.WriteBit(0)
		}
	}
	writeComp(rot.Pitch)
	writeComp(rot.Yaw)
	writeComp(rot.Roll)
}

// ReadRotatorCompressedShort decodes FRotator::SerializeCompressedShort (0x164ef0,
// called by FRotator::NetSerialize at 0x1651a4).
func ReadRotatorCompressedShort(r *BitReader) (Rotator, error) {
	readComp := func() (float64, error) {
		nonZero, err := r.ReadBit()
		if err != nil {
			return 0, err
		}
		if nonZero == 0 {
			return 0, nil
		}
		u, err := r.ReadUint16()
		if err != nil {
			return 0, err
		}
		return float64(u) * (360.0 / 65536.0), nil
	}
	p, err := readComp()
	if err != nil {
		return Rotator{}, err
	}
	y, err := readComp()
	if err != nil {
		return Rotator{}, err
	}
	ro, err := readComp()
	if err != nil {
		return Rotator{}, err
	}
	return Rotator{Pitch: p, Yaw: y, Roll: ro}, nil
}

// NewActorParams configures UPackageMapClient::SerializeNewActor (0x2eb26c0).
type NewActorParams struct {
	ActorGUID      uint64 // even NetGUID (2, 4, 6, ...)
	ArchetypeGUID  uint64 // odd NetGUID pointing to CDO (Default__...)
	LevelGUID      uint64 // 0 -> World->PersistentLevel
	HasLocation    bool
	Location       Vec3
	HasScale       bool
	Scale          Vec3
	HasVelocity    bool
	Velocity       Vec3
	// Optional OnActorChannelOpen tail (e.g. 5 bytes for APlayerController::OnActorChannelOpen,
	// or ADungeonsBaseCharacter::OnActorChannelOpen via BuildDungeonsCharacterChannelOpenTail).
	// When ChannelOpenTailBits > 0, exactly that many bits are written; otherwise full bytes of ChannelOpenTail.
	ChannelOpenTail     []byte
	ChannelOpenTailBits int
}

// BuildDungeonsCharacterChannelOpenTail encodes the payload read by
// ADungeonsBaseCharacter::OnActorChannelOpen (Switch v1.2.2.0 0x54abf8c,
// inherited by APlayerCharacter / BP_AlexCharacter_C):
//   - FName field_950 (definition row tag, e.g. "SW.Player") via
//     UPackageMap::StaticSerializeName (0x33d224): when non-empty,
//     bHardcoded=0 + FString + int32(0); when empty, bHardcoded=1 +
//     SerializeIntPacked(0) (NAME_None). When non-None, OnActorChannelOpen
//     invokes sub_45f8cf0 to apply the DT_PlayerDefinition row (attaching
//     client components such as BP_CustomInputMappingComponent_C, traits,
//     attributes, and abilities).
//   - uint64 field_958 (64 bits = 0)
//   - TArray<UObject*> Count via 0x337550 (int32 = 0, 32 bits)
// Without this tail, OnActorChannelOpen consumes the initial RepLayout block
// and corrupts Hero replication (leaving LocalRole=ROLE_SimulatedProxy).
func BuildDungeonsCharacterChannelOpenTail(definitionTag string) ([]byte, int) {
	w := NewBitWriter(256)
	if definitionTag == "" {
		w.WriteBit(1)       // bHardcoded = 1 (0x33d224)
		w.WriteIntPacked(0) // EName::NAME_None = 0 -> field_950 = NAME_None
	} else {
		w.WriteFName(definitionTag) // bHardcoded = 0 + FString + int32(0)
	}
	w.WriteUint64(0) // field_958 = 0
	w.WriteInt32(0)  // TArray<UObject*>.Num = 0 (0x337550)
	return w.Bytes(), w.NumBits()
}

// WritePackedVectorLWC serializes an FVector using UE 5.6 ReadPackedVector<10>
// (0x27108e0 -> 0x109b7a0) in full double precision: 7-bit Flags=0x40 (Bits=0,
// bUseDoubles=1) followed by 3x IEEE-754 float64 (X, Y, Z). This avoids the
// ArVer.FileVersionUE5 < 1004 float32 fallback in operator<<(FArchive&, FVector&)
// at 0x1651e0 when bUseQuantized=0 on net connections.
func WritePackedVectorLWC(w *BitWriter, v Vec3) {
	w.WriteInt(0x40, 0x80) // 7 bits: Bits=0, bUseDoubles=1 -> 192-bit 3x float64 (0x109b938)
	w.WriteFloat64(v.X)
	w.WriteFloat64(v.Y)
	w.WriteFloat64(v.Z)
}

// WriteNewActorHeader serializes UPackageMapClient::SerializeNewActor for a
// dynamically spawned actor plus optional Actor::OnActorChannelOpen payload.
// Verified against Switch v1.2.2.0 0x2eb26c0 (EngineNetVer 42 > 12).
func WriteNewActorHeader(w *BitWriter, p NewActorParams) {
	w.WriteIntPacked64(p.ActorGUID)
	w.WriteIntPacked64(p.ArchetypeGUID)
	w.WriteIntPacked64(p.LevelGUID) // EngineNetVer >= 5 always serializes LevelGUID

	if p.HasLocation {
		w.WriteBit(1) // bSerializeLocation = 1
		w.WriteBit(1) // bUseQuantized = 1 -> ReadPackedVector<10> (0x27108e0 -> 0x109b7a0)
		WritePackedVectorLWC(w, p.Location)
	} else {
		w.WriteBit(0)
	}

	w.WriteBit(0) // bSerializeRotation = 0

	if p.HasScale {
		w.WriteBit(1)
		w.WriteBit(1) // bUseQuantized = 1 -> ReadPackedVector<10>
		WritePackedVectorLWC(w, p.Scale)
	} else {
		w.WriteBit(0)
	}

	if p.HasVelocity {
		w.WriteBit(1)
		w.WriteBit(1) // bUseQuantized = 1 -> ReadPackedVector<10>
		WritePackedVectorLWC(w, p.Velocity)
	} else {
		w.WriteBit(0)
	}

	if p.ChannelOpenTailBits > 0 {
		writePayloadBits(w, p.ChannelOpenTail, p.ChannelOpenTailBits)
	} else if len(p.ChannelOpenTail) > 0 {
		w.WriteBytes(p.ChannelOpenTail)
	}
}

// WriteActorContentBlock writes one UActorChannel content block header and
// payload for the channel's main Actor (verified against 0x2b23f8c).
func WriteActorContentBlock(w *BitWriter, hasRepLayout bool, payload []byte, payloadBits int) {
	if hasRepLayout {
		w.WriteBit(1)
	} else {
		w.WriteBit(0)
	}
	w.WriteBit(1) // bIsActor = 1
	w.WriteIntPacked(uint32(payloadBits))
	writePayloadBits(w, payload, payloadBits)
}

// WriteSubobjectContentBlock writes one server->client UActorChannel content
// block header and payload for a stably-named default subobject (verified
// against UActorChannel::WriteContentBlockHeader at 0x2b23f8c: SubObjectGUID
// precedes bStablyNamed=1).
func WriteSubobjectContentBlock(w *BitWriter, hasRepLayout bool, subobjectGUID uint64, stablyNamed bool, payload []byte, payloadBits int) {
	if hasRepLayout {
		w.WriteBit(1)
	} else {
		w.WriteBit(0)
	}
	w.WriteBit(0) // bIsActor = 0
	w.WriteIntPacked64(subobjectGUID)
	if stablyNamed {
		w.WriteBit(1) // bStablyNamed = 1
	} else {
		w.WriteBit(0)
	}
	w.WriteIntPacked(uint32(payloadBits))
	writePayloadBits(w, payload, payloadBits)
}

// WriteDynamicSubobjectContentBlock writes one server->client UActorChannel
// content block header and payload for a dynamically created subobject (such as
// ATR_Movement) matching UActorChannel::WriteContentBlockHeader at 0x2b23f8c:
// bHasRepLayout, bIsActor=0, SubObjectGUID, bStablyNamed=0, bDeleteSubObject=0,
// SubObjectClassGUID, bOuterIsActor (plus OuterGUID if 0), PayloadBits, Payload.
func WriteDynamicSubobjectContentBlock(w *BitWriter, hasRepLayout bool, subobjectGUID, classGUID uint64, outerIsActor bool, outerGUID uint64, payload []byte, payloadBits int) {
	if hasRepLayout {
		w.WriteBit(1)
	} else {
		w.WriteBit(0)
	}
	w.WriteBit(0) // bIsActor = 0
	w.WriteIntPacked64(subobjectGUID)
	w.WriteBit(0) // bStablyNamed = 0
	w.WriteBit(0) // bDeleteSubObject = 0
	w.WriteIntPacked64(classGUID)
	if outerIsActor {
		w.WriteBit(1) // bOuterIsActor = 1 (Outer = Channel Actor)
	} else {
		w.WriteBit(0)
		w.WriteIntPacked64(outerGUID)
	}
	w.WriteIntPacked(uint32(payloadBits))
	writePayloadBits(w, payload, payloadBits)
}

func writePayloadBits(w *BitWriter, payload []byte, payloadBits int) {
	fullBytes := payloadBits / 8
	remBits := payloadBits % 8
	if fullBytes > 0 {
		w.WriteBytes(payload[:fullBytes])
	}
	if remBits > 0 {
		w.WriteBits(uint64(payload[fullBytes]), remBits)
	}
}

// ActorContentBlock represents one decoded UActorChannel content block from an
// incoming client->server ActorChannel bunch.
type ActorContentBlock struct {
	HasRepLayout       bool
	IsActor            bool
	SubobjectGUID      uint64
	SubobjectOuterGUID uint64
	SubobjectPath      string
	Payload            []byte
	PayloadBits        int
}

// readInlineNetGUIDObject decodes UPackageMapClient::InternalLoadObject on a
// client->server content block header. When GUID == 1 (FNetworkGUID::GetDefault),
// the client inline-exports an unmapped stably-named subobject with ExportFlags,
// OuterGUID (recursively if OuterGUID == 1, bare if already mapped), Path, and
// optional 32-bit network checksum.
func readInlineNetGUIDObject(r *BitReader, depth int) (guid, outerGUID uint64, path string, err error) {
	if depth > 8 {
		return 0, 0, "", ErrBitUnderflow
	}
	guid, err = r.ReadIntPacked64()
	if err != nil {
		return 0, 0, "", err
	}
	if guid != 1 {
		return guid, 0, "", nil
	}
	flags, err := r.ReadUint8()
	if err != nil {
		return 0, 0, "", err
	}
	if flags&ExportFlagHasPath != 0 {
		outerGUID, _, _, err = readInlineNetGUIDObject(r, depth+1)
		if err != nil {
			return 0, 0, "", err
		}
		path, err = r.ReadFString()
		if err != nil {
			return 0, 0, "", err
		}
	}
	if flags&ExportFlagHasNetworkChecksum != 0 {
		if _, err := r.ReadUint32(); err != nil {
			return 0, 0, "", err
		}
	}
	return guid, outerGUID, path, nil
}

// ParseActorContentBlocks parses one or more UActorChannel content blocks from
// a non-open ActorChannel bunch (optionally skipping a leading NetGUID export
// block when hasPackageMapExports is true).
func ParseActorContentBlocks(data []byte, dataBits int, hasPackageMapExports bool) ([]ActorContentBlock, error) {
	r := NewBitReader(data, dataBits)
	if hasPackageMapExports {
		bRepExport, err := r.ReadBit()
		if err != nil {
			return nil, err
		}
		if bRepExport != 0 {
			return nil, ErrBitUnderflow
		}
		numGUIDs, err := r.ReadInt32()
		if err != nil || numGUIDs < 0 || numGUIDs > 1024 {
			return nil, ErrBitUnderflow
		}
		for i := int32(0); i < numGUIDs; i++ {
			if _, err := r.ReadIntPacked64(); err != nil {
				return nil, err
			}
			flags, err := r.ReadUint8()
			if err != nil {
				return nil, err
			}
			if flags&ExportFlagHasPath != 0 {
				outer, err := r.ReadIntPacked64()
				if err != nil {
					return nil, err
				}
				if outer != 0 {
					// Consume outer flags if non-zero (ExportFlags=0 when already exported).
					of, err := r.ReadUint8()
					if err != nil {
						return nil, err
					}
					if of&ExportFlagHasPath != 0 {
						return nil, ErrBitUnderflow
					}
				}
				if _, err := r.ReadFString(); err != nil {
					return nil, err
				}
			}
			if flags&ExportFlagHasNetworkChecksum != 0 {
				if _, err := r.ReadUint32(); err != nil {
					return nil, err
				}
			}
		}
	}

	var blocks []ActorContentBlock
	for r.BitsLeft() >= 10 {
		hasRep, err := r.ReadBit()
		if err != nil {
			return blocks, err
		}
		isActor, err := r.ReadBit()
		if err != nil {
			return blocks, err
		}
		blk := ActorContentBlock{
			HasRepLayout: hasRep != 0,
			IsActor:      isActor != 0,
		}
		if !blk.IsActor {
			// Client->server subobject content block header (0x2b23f8c): when
			// !Connection->IsServer(), WriteContentBlockHeader calls
			// SerializeObject(SubObject) without bStablyNamed. Unmapped stably-named
			// subobjects (e.g. TransitionScreen, CharMoveComp) serialize GUID=1
			// followed by ExportFlags + OuterGUID + Path + optional checksum.
			guid, outerGUID, subPath, err := readInlineNetGUIDObject(r, 0)
			if err != nil {
				return blocks, err
			}
			blk.SubobjectGUID = guid
			blk.SubobjectOuterGUID = outerGUID
			blk.SubobjectPath = subPath
		}
		payloadBits, err := r.ReadIntPacked()
		if err != nil {
			return blocks, err
		}
		if int(payloadBits) > r.BitsLeft() {
			return blocks, ErrBitUnderflow
		}
		bw := NewBitWriter(int(payloadBits))
		rem := int(payloadBits)
		for rem >= 8 {
			by, err := r.ReadUint8()
			if err != nil {
				return blocks, err
			}
			bw.WriteUint8(by)
			rem -= 8
		}
		if rem > 0 {
			bits, err := r.ReadBits(rem)
			if err != nil {
				return blocks, err
			}
			bw.WriteBits(bits, rem)
		}
		blk.Payload = bw.Bytes()
		blk.PayloadBits = int(payloadBits)
		blocks = append(blocks, blk)
	}
	return blocks, nil
}

// RepWriter builds a UE 5.6 FRepLayout::SendProperties payload (0x30e52d0).
// FRepLayout::ReceiveProperties (0x30e7428) scans commands linearly by
// RelativeHandle and requires WaitingHandle == 0 at end of payload, so
// handles MUST be written in strictly ascending order.
type RepWriter struct {
	w          *BitWriter
	lastHandle uint32
}

// NewRepWriter starts a new RepLayout property payload with bDoChecksum = 0.
func NewRepWriter() *RepWriter {
	w := NewBitWriter(256)
	w.WriteBit(0) // bDoChecksum = 0
	return &RepWriter{w: w}
}

func (rw *RepWriter) writeHandle(handle uint32) {
	if handle == 0 || handle <= rw.lastHandle {
		panic("ue5.RepWriter: handles must be written in strictly ascending 1-based order")
	}
	rw.lastHandle = handle
	rw.w.WriteIntPacked(handle)
}

func (rw *RepWriter) WriteBool(handle uint32, v bool) {
	rw.writeHandle(handle)
	if v {
		rw.w.WriteBit(1)
	} else {
		rw.w.WriteBit(0)
	}
}

func (rw *RepWriter) WriteRole(handle uint32, role uint8) {
	rw.writeHandle(handle)
	rw.w.WriteBits(uint64(role&3), 3)
}

// WriteEnumBits writes a replicated UEnum property using the exact bit width
// computed by FByteProperty::NetSerializeItem (0x42ae48: 64 - clz(MaxEnumValue)).
func (rw *RepWriter) WriteEnumBits(handle uint32, val uint8, numBits int) {
	rw.writeHandle(handle)
	rw.w.WriteBits(uint64(val), numBits)
}

func (rw *RepWriter) WriteObjectGUID(handle uint32, guid uint64) {
	rw.writeHandle(handle)
	rw.w.WriteIntPacked64(guid)
}

// WriteObjectArray writes a UE 5.6 REPCMD_DynamicArray of UObject* GUIDs
// (verified against FRepLayout::SendProperties_r at 0x30e6570: packed handle,
// uint16 ArrayNum, then 1-based element index + IntPacked64 GUID, terminated
// by packed 0).
func (rw *RepWriter) WriteObjectArray(handle uint32, guids []uint64) {
	rw.writeHandle(handle)
	rw.w.WriteUint16(uint16(len(guids)))
	for i, g := range guids {
		rw.w.WriteIntPacked(uint32(i + 1))
		rw.w.WriteIntPacked64(g)
	}
	rw.w.WriteIntPacked(0)
}

// WriteGameplayAttributeData writes both BaseValue (baseHandle) and
// CurrentValue (baseHandle+1) of an FGameplayAttributeData struct (0x8e3fb68).
func (rw *RepWriter) WriteGameplayAttributeData(baseHandle uint32, baseVal, curVal float32) {
	rw.WriteFloat32(baseHandle, baseVal)
	rw.WriteFloat32(baseHandle+1, curVal)
}

func (rw *RepWriter) WriteUint8(handle uint32, v uint8) {
	rw.writeHandle(handle)
	rw.w.WriteUint8(v)
}

func (rw *RepWriter) WriteInt32(handle uint32, v int32) {
	rw.writeHandle(handle)
	rw.w.WriteInt32(v)
}

// WriteRepMovement serializes AActor::ReplicatedMovement (handle 12, verified
// against FRepMovement::NetSerialize at 0x2bb73d0 for EngineNetVer 42 >= 35).
func (rw *RepWriter) WriteRepMovement(handle uint32, m RepMovement) {
	rw.writeHandle(handle)
	rw.w.WriteBits(0, 4) // bSimulatedPhysicSleep=0, bRepPhysics=0, bRepServerFrame=0, bRepServerPhysicsHandle=0
	WritePackedVectorLWC(rw.w, m.Location)
	WriteRotatorCompressedByte(rw.w, m.Rotation)
	WritePackedVectorLWC(rw.w, m.LinearVelocity)
	rw.w.WriteBit(0) // bRepAcceleration = 0 (EngineNetVer >= 35)
}

func (rw *RepWriter) WriteFloat32(handle uint32, v float32) {
	rw.writeHandle(handle)
	rw.w.WriteUint32(math.Float32bits(v))
}

func (rw *RepWriter) WriteFloat64(handle uint32, v float64) {
	rw.writeHandle(handle)
	rw.w.WriteFloat64(v)
}

func (rw *RepWriter) WriteFString(handle uint32, s string) {
	rw.writeHandle(handle)
	rw.w.WriteFString(s)
}

// WriteUniqueNetIDRepl writes a Spicewood FUniqueNetIdRepl matching the live
// Switch v1.2.2.0 wire encoding (EncodingFlags=0xF8 TypeHash::Other + Type + ID).
func (rw *RepWriter) WriteUniqueNetIDRepl(handle uint32, ossType, id string) {
	rw.writeHandle(handle)
	if id == "" {
		rw.w.WriteUint8(0x03) // IsEncoded=1 | IsEmpty=1 (0x2eade50)
		return
	}
	rw.w.WriteUint8(0xF8) // IsEncoded=0, TypeHash=31 (Other) -> FString Type + FString ID (0x2eaece0)
	rw.w.WriteFString(ossType)
	rw.w.WriteFString(id)
}

// WriteFName serializes a non-hardcoded FName using UE 5.6 UPackageMap::SerializeName
// (bHardcoded=0, FString Name, int32 Number=0).
func (w *BitWriter) WriteFName(name string) {
	w.WriteBit(0) // bHardcoded = 0
	w.WriteFString(name)
	w.WriteInt32(0) // Number = 0
}

// ReadFName decodes UE 5.6 UPackageMap::SerializeName (0x33d224).
func (r *BitReader) ReadFName() (string, error) {
	bHardcoded, err := r.ReadBit()
	if err != nil {
		return "", err
	}
	if bHardcoded != 0 {
		if _, err := r.ReadIntPacked(); err != nil {
			return "", err
		}
		return "", nil
	}
	name, err := r.ReadFString()
	if err != nil {
		return "", err
	}
	if _, err := r.ReadInt32(); err != nil {
		return "", err
	}
	return name, nil
}

// WriteGameplayTag serializes an FGameplayTag using UE 5.6 FGameplayTag::NetSerialize_Packed
// (verified at 0x25b3404 for EngineNetVer 42 >= 36: bUseFastReplication=0,
// bUseDynamicReplication=0, followed by Ar << TagName).
func (w *BitWriter) WriteGameplayTag(tag string) {
	w.WriteBit(0) // bUseFastReplication = 0
	w.WriteBit(0) // bUseDynamicReplication = 0
	if tag == "" {
		w.WriteBit(1)       // bHardcoded = 1
		w.WriteIntPacked(0) // EName::NAME_None = 0
		return
	}
	w.WriteFName(tag)
}

// WriteGameplayTagContainer serializes an FGameplayTagContainer (verified against
// 0x25b3130 and DefaultGameplayTags.ini NumBitsForContainerSize=6):
// 1-bit bEmpty; if 0, 6-bit tag count followed by packed FGameplayTag entries.
func (w *BitWriter) WriteGameplayTagContainer(tags []string) {
	if len(tags) == 0 {
		w.WriteBit(1) // bEmpty = 1
		return
	}
	w.WriteBit(0) // bEmpty = 0
	n := len(tags)
	if n > (1<<GameplayTagContainerSizeBits)-1 {
		n = (1 << GameplayTagContainerSizeBits) - 1
	}
	w.WriteBits(uint64(n), GameplayTagContainerSizeBits)
	for i := 0; i < n; i++ {
		w.WriteGameplayTag(tags[i])
	}
}

// WriteGameplayTag writes a single FGameplayTag property inside FRepLayout.
func (rw *RepWriter) WriteGameplayTag(handle uint32, tag string) {
	rw.writeHandle(handle)
	rw.w.WriteGameplayTag(tag)
}

// WriteGameplayTagContainer writes an FGameplayTagContainer property inside FRepLayout.
func (rw *RepWriter) WriteGameplayTagContainer(handle uint32, tags []string) {
	rw.writeHandle(handle)
	rw.w.WriteGameplayTagContainer(tags)
}

// WriteMinimalReplicationTagCountMap serializes a Spicewood FMinimalReplicationTagCountMap
// property (verified against 0x3b94f80 and DefaultGame.ini MinimalReplicationTagCountBits=10).
func (rw *RepWriter) WriteMinimalReplicationTagCountMap(handle uint32, tags []string) {
	rw.writeHandle(handle)
	rw.w.WriteBits(uint64(len(tags)), MinimalReplicationTagCountBits)
	for _, tag := range tags {
		rw.w.WriteGameplayTag(tag)
	}
}

// SWGameplayAbilitySpec models one replicated FSWGameplayAbilitySpec entry in
// USWAbilitySystemComponent::SWAbilitySpecs.Items (verified against 0x90f6158,
// 0x90f9218, and FRepLayout::ReceiveProperties_r 0x30e7830).
// Each element has 5 replicated leaf handles (props [5..8] and FFastArraySerializerItem
// base props carry CPF_RepSkip = 0x80000000; FItemUID 0x90b4100 has 1 uint64 handle):
//   1: Handle.Handle (int32)
//   2: Definition (UAbilityDefinitionExtended* NetGUID)
//   3: OwnerUID.UID (uint64)
//   4: GrantingType (FGameplayTag)
//   5: ActivationRequiredEventTags (FGameplayTagContainer)
type SWGameplayAbilitySpec struct {
	Handle                      int32
	DefinitionGUID              uint64
	OwnerUID                    uint64
	GrantingType                string
	ActivationRequiredEventTags []string
}

// WriteSWAbilitySpecsItems writes USWAbilitySystemComponent::SWAbilitySpecs.Items
// (handle 23) as a UE 5.6 FRepLayout REPCMD_DynamicArray of FSWGameplayAbilitySpec
// (verified against FRepLayout::ReceiveProperties_r at 0x30e7830 lines 105-238:
// uint16 ArrayNum, then continuous flat 1-based handles k*5 + 1..5 across all
// elements, terminated by a single packed 0).
func (rw *RepWriter) WriteSWAbilitySpecsItems(handle uint32, specs []SWGameplayAbilitySpec) {
	const handlesPerSpec = 5
	rw.writeHandle(handle)
	rw.w.WriteUint16(uint16(len(specs)))
	for k, sp := range specs {
		base := uint32(k) * handlesPerSpec
		rw.w.WriteIntPacked(base + 1)
		rw.w.WriteInt32(sp.Handle)
		rw.w.WriteIntPacked(base + 2)
		rw.w.WriteIntPacked64(sp.DefinitionGUID)
		if sp.OwnerUID != 0 {
			rw.w.WriteIntPacked(base + 3)
			rw.w.WriteUint64(sp.OwnerUID)
		}
		if sp.GrantingType != "" {
			rw.w.WriteIntPacked(base + 4)
			rw.w.WriteGameplayTag(sp.GrantingType)
		}
		if len(sp.ActivationRequiredEventTags) > 0 {
			rw.w.WriteIntPacked(base + 5)
			rw.w.WriteGameplayTagContainer(sp.ActivationRequiredEventTags)
		}
	}
	rw.w.WriteIntPacked(0)
}

// GameplayAbilitySpec models one replicated FGameplayAbilitySpec entry in
// UAbilitySystemComponent::ActivatableAbilities (verified against 0x8e06060
// and FGameplayAbilitySpecContainer::NetDeltaSerialize 0x3aad218).
type GameplayAbilitySpec struct {
	Handle             int32    // FGameplayAbilitySpecHandle::Handle (1-based)
	AbilityCDOGUID     uint64   // Static odd NetGUID of Default__GA_*
	Level              int32    // Ability level (typically 1)
	InputID            int32    // Legacy InputID (typically -1)
	SourceObjectGUID   uint64   // Typically Hero ActorGUID
	DynamicAbilityTags []string // EnhancedInputTag / AbilityCallsign tags
}

// BuildActivatableAbilitiesDeltaPayload encodes an FFastArraySerializer delta
// payload for UAbilitySystemComponent::ActivatableAbilities (FieldNetIndex=7 on
// USWAbilitySystemComponent).
//
// Verified against Switch v1.2.2.0 main.elf:
//   - FFastArraySerializer ctor (0x109c424) initializes DeltaFlags = 2
//     (HasDeltaBeenRequested bit 1 = 1).
//   - FRepLayout::ReceiveCustomDeltaProperty (0x30eaca4 line 55) reads 1 leading
//     bit into Parms.bSupportsFastArrayDeltaStructSerialization (x2+0x4f).
//   - FGameplayAbilitySpecContainer::NetDeltaSerialize (0x3aad218 line 543)
//     branches to Path A (DeltaSerializeStructs) when (DeltaFlags&2)!=0 &&
//     bSupportsFastArrayDeltaStructSerialization!=0; writing 0 forces Path B
//     (ReadDeltaHeader 0x33919b0 + INetSerializeCB::NetSerializeStruct 0x2b32e10
//     -> FRepLayout::SerializeProperties_r 0x30e55a0 + SerializeArray 0x30ee5b0):
//     flat sequential non-RepSkip fields of FGameplayAbilitySpec (0x8e06060)
//     with no handles or bHasData bit.
func BuildActivatableAbilitiesDeltaPayload(arrayRepKey int32, specs []GameplayAbilitySpec) ([]byte, int) {
	w := NewBitWriter(512 + len(specs)*256)
	w.WriteBit(0)                   // ReceiveCustomDeltaProperty (0x30eaca4): bSupportsFastArrayDeltaStructSerialization = 0 -> Path B (NetSerializeStruct)
	w.WriteInt32(arrayRepKey)       // ArrayReplicationKey
	w.WriteInt32(-1)                // BaseReplicationKey (-1 = full initial sync)
	w.WriteInt32(0)                 // NumDeletes
	w.WriteInt32(int32(len(specs))) // NumChanged
	for i, sp := range specs {
		w.WriteInt32(int32(i + 1))                    // ElementID (ReplicationID)
		w.WriteInt32(sp.Handle)                       // [0] Handle.Handle
		w.WriteIntPacked64(sp.AbilityCDOGUID)         // [1] Ability (UGameplayAbility* CDO)
		w.WriteInt32(sp.Level)                        // [2] Level
		w.WriteInt32(sp.InputID)                      // [3] InputID
		w.WriteIntPacked64(sp.SourceObjectGUID)       // [4] SourceObject (TWeakObjectPtr<UObject>)
		w.WriteGameplayTagContainer(sp.DynamicAbilityTags) // [11] DynamicAbilityTags
		w.WriteUint16(0)                              // [15] ReplicatedInstances (TArray<UGameplayAbility*>, 0x30ee5b0)
	}
	return w.Bytes(), w.NumBits()
}

// PredictionKey models UE 5.6 FPredictionKey (verified against 0x3b972b0 for
// EngineNetVer=42 > 33 where DeprecatedBasePredictionKey omits bHasBase).
type PredictionKey struct {
	Current           uint16
	IsServerInitiated bool
}

// ReadPredictionKey decodes FPredictionKey::NetSerialize (0x3b972b0, EngineNetVer=42).
func ReadPredictionKey(r *BitReader) (PredictionKey, error) {
	valid, err := r.ReadBit()
	if err != nil {
		return PredictionKey{}, err
	}
	srvInit, err := r.ReadBit()
	if err != nil {
		return PredictionKey{}, err
	}
	pk := PredictionKey{IsServerInitiated: srvInit != 0}
	if valid != 0 {
		cur, err := r.ReadUint16()
		if err != nil {
			return PredictionKey{}, err
		}
		pk.Current = cur
	}
	return pk, nil
}

// WritePredictionKey encodes FPredictionKey::NetSerialize (0x3b972b0, EngineNetVer=42).
func WritePredictionKey(w *BitWriter, pk PredictionKey) {
	valid := pk.Current > 0
	if valid {
		w.WriteBit(1)
	} else {
		w.WriteBit(0)
	}
	if pk.IsServerInitiated {
		w.WriteBit(1)
	} else {
		w.WriteBit(0)
	}
	if valid {
		w.WriteUint16(pk.Current)
	}
}

// ParseServerTryActivateAbility decodes the RPC parameter payload of
// UAbilitySystemComponent::ServerTryActivateAbility (FieldNetIndex=49) or the
// leading 3 parameters of ServerTryActivateAbilityWithEventData (FieldNetIndex=50).
func ParseServerTryActivateAbility(paramPayload []byte, paramBits int) (handle int32, inputPressed bool, pk PredictionKey, err error) {
	r := NewBitReader(paramPayload, paramBits)
	// Param 0: FGameplayAbilitySpecHandle (struct with 1 int32 field Handle)
	if has, e := r.ReadBit(); e != nil {
		return 0, false, PredictionKey{}, e
	} else if has != 0 {
		h, e := r.ReadInt32()
		if e != nil {
			return 0, false, PredictionKey{}, e
		}
		handle = h
	}
	// Param 1: bool InputPressed (1 bit directly in UE5 RPC RepLayout)
	if b, e := r.ReadBit(); e != nil {
		return 0, false, PredictionKey{}, e
	} else {
		inputPressed = b != 0
	}
	// Param 2: FPredictionKey (custom NetSerialize)
	if has, e := r.ReadBit(); e != nil {
		return 0, false, PredictionKey{}, e
	} else if has != 0 {
		p, e := ReadPredictionKey(r)
		if e != nil {
			return 0, false, PredictionKey{}, e
		}
		pk = p
	}
	return handle, inputPressed, pk, nil
}

// TagNetIndexBits returns NetIndexTrueBitNum for UE 5.6 GameplayTag fast
// replication given the client's NMT_Login NumGameplayTagNodes count.
// Valid net indices span [0, numGameplayTagNodes] inclusive (InvalidTagNetIndex
// == numGameplayTagNodes), requiring bits.Len(uint(numGameplayTagNodes)) bits.
func TagNetIndexBits(numGameplayTagNodes int) int {
	if numGameplayTagNodes <= 0 {
		return 13 // Spicewood Switch v1.2.2.0 default (~5000 tags -> 13 bits)
	}
	n := bits.Len(uint(numGameplayTagNodes))
	if n < 1 {
		return 1
	}
	if n > 16 {
		return 16
	}
	return n
}

// GameplayTagNetIndexFirstBitSegment matches DefaultGameplayTags.ini
// NetIndexFirstBitSegment=16 (verified against 0x25b1430).
const GameplayTagNetIndexFirstBitSegment = 16

// ReadGameplayTag decodes FGameplayTag::NetSerialize (0x25b3404, EngineNetVer=42)
// supporting both FastReplication=0 (FName) and FastReplication=1 (NetIndex via
// SerializeTagNetIndex at 0x25b1430).
func ReadGameplayTag(r *BitReader, tagNetIndexBits int) (tag string, netIndex uint16, err error) {
	useFast, err := r.ReadBit()
	if err != nil {
		return "", 0, err
	}
	if useFast == 0 {
		useDyn, err := r.ReadBit()
		if err != nil {
			return "", 0, err
		}
		if useDyn != 0 {
			// Dynamic tag replication is disabled in Spicewood (bDynamicReplication=False).
			return "", 0, nil
		}
		name, err := r.ReadFName()
		if err != nil {
			return "", 0, err
		}
		return name, 0, nil
	}
	if tagNetIndexBits <= 0 {
		tagNetIndexBits = 13
	}
	if tagNetIndexBits <= GameplayTagNetIndexFirstBitSegment {
		v, err := r.ReadBits(tagNetIndexBits)
		if err != nil {
			return "", 0, err
		}
		return "", uint16(v), nil
	}
	v, err := r.ReadBits(GameplayTagNetIndexFirstBitSegment + 1)
	if err != nil {
		return "", 0, err
	}
	if v&(1<<GameplayTagNetIndexFirstBitSegment) != 0 {
		hi, err := r.ReadBits(tagNetIndexBits - GameplayTagNetIndexFirstBitSegment)
		if err != nil {
			return "", 0, err
		}
		mask := uint64((1 << GameplayTagNetIndexFirstBitSegment) - 1)
		v = (v & mask) | (hi << GameplayTagNetIndexFirstBitSegment)
	}
	return "", uint16(v), nil
}

// ReadGameplayTagContainer decodes FGameplayTagContainer::NetSerialize (0x25b3130,
// DefaultGameplayTags.ini NumBitsForContainerSize=6).
func ReadGameplayTagContainer(r *BitReader, tagNetIndexBits int) (tags []string, netIndices []uint16, err error) {
	isEmpty, err := r.ReadBit()
	if err != nil {
		return nil, nil, err
	}
	if isEmpty != 0 {
		return nil, nil, nil
	}
	count, err := r.ReadBits(GameplayTagContainerSizeBits)
	if err != nil {
		return nil, nil, err
	}
	for i := uint64(0); i < count; i++ {
		t, idx, err := ReadGameplayTag(r, tagNetIndexBits)
		if err != nil {
			return tags, netIndices, err
		}
		tags = append(tags, t)
		netIndices = append(netIndices, idx)
	}
	return tags, netIndices, nil
}

// GameplayEventData holds decoded fields from FGameplayEventData (0x8e41890)
// sent in ServerTryActivateAbilityWithEventData (FieldNetIndex=50), including
// FSWGameplayEventData::NetSerialize (0x4553170) SessionUID from TargetData[0].
type GameplayEventData struct {
	EventTag          string
	EventTagNetIndex  uint16
	InstigatorGUID    uint64
	TargetGUID        uint64
	OptionalObjGUID   uint64
	OptionalObj2GUID  uint64
	InstigatorTags    []string
	TargetTags        []string
	TargetTagIndices  []uint16
	EventMagnitude    float32
	TargetDataUnique  uint8
	TargetDataNum     uint8
	TargetDataStruct  uint8
	SessionUID        uint64
}

// ParseServerTryActivateAbilityWithEventData decodes all 4 parameters of
// UAbilitySystemComponent::ServerTryActivateAbilityWithEventData (FieldNetIndex=50):
// (FGameplayAbilitySpecHandle, bool InputPressed, FPredictionKey, FGameplayEventData).
func ParseServerTryActivateAbilityWithEventData(paramPayload []byte, paramBits int, numGameplayTagNodes int) (handle int32, inputPressed bool, pk PredictionKey, ev GameplayEventData, err error) {
	r := NewBitReader(paramPayload, paramBits)
	// Param 0: FGameplayAbilitySpecHandle
	if has, e := r.ReadBit(); e != nil {
		return 0, false, PredictionKey{}, ev, e
	} else if has != 0 {
		h, e := r.ReadInt32()
		if e != nil {
			return 0, false, PredictionKey{}, ev, e
		}
		handle = h
	}
	// Param 1: bool InputPressed
	if b, e := r.ReadBit(); e != nil {
		return 0, false, PredictionKey{}, ev, e
	} else {
		inputPressed = b != 0
	}
	// Param 2: FPredictionKey
	if has, e := r.ReadBit(); e != nil {
		return 0, false, PredictionKey{}, ev, e
	} else if has != 0 {
		p, e := ReadPredictionKey(r)
		if e != nil {
			return 0, false, PredictionKey{}, ev, e
		}
		pk = p
	}
	if r.BitsLeft() <= 0 {
		return handle, inputPressed, pk, ev, nil
	}

	tagBits := TagNetIndexBits(numGameplayTagNodes)

	// Param 3: FGameplayEventData (0x8e41840, 10 flat sequential fields under
	// a single top-level bHasData bit per UE 5.6 FRepLayout::SendPropertiesForRPC
	// -> SerializeProperties_r 0x30e55a0; verified against live Switch v1.2.2.0
	// GA_ItemEquip 311-bit capture).
	hasEv, e := r.ReadBit()
	if e != nil || hasEv == 0 {
		return handle, inputPressed, pk, ev, e
	}

	// [0] EventTag (FGameplayTag)
	if t, idx, e := ReadGameplayTag(r, tagBits); e != nil {
		return handle, inputPressed, pk, ev, e
	} else {
		ev.EventTag = t
		ev.EventTagNetIndex = idx
	}
	// [1] Instigator (AActor*)
	if g, e := r.ReadIntPacked64(); e != nil {
		return handle, inputPressed, pk, ev, e
	} else {
		ev.InstigatorGUID = g
	}
	// [2] Target (AActor*)
	if g, e := r.ReadIntPacked64(); e != nil {
		return handle, inputPressed, pk, ev, e
	} else {
		ev.TargetGUID = g
	}
	// [3] OptionalObject (UObject*)
	if g, e := r.ReadIntPacked64(); e != nil {
		return handle, inputPressed, pk, ev, e
	} else {
		ev.OptionalObjGUID = g
	}
	// [4] OptionalObject2 (UObject*)
	if g, e := r.ReadIntPacked64(); e != nil {
		return handle, inputPressed, pk, ev, e
	} else {
		ev.OptionalObj2GUID = g
	}
	// [5] ContextHandle (FGameplayEffectContextHandle)
	if bValid, e := r.ReadBit(); e != nil {
		return handle, inputPressed, pk, ev, e
	} else if bValid != 0 {
		// Non-empty GameplayEffectContext has variable subclass layout;
		// stop cleanly after decoding the core header.
		return handle, inputPressed, pk, ev, nil
	}
	// [6] InstigatorTags (FGameplayTagContainer)
	if tags, _, e := ReadGameplayTagContainer(r, tagBits); e != nil {
		return handle, inputPressed, pk, ev, e
	} else {
		ev.InstigatorTags = tags
	}
	// [7] TargetTags (FGameplayTagContainer)
	if tags, indices, e := ReadGameplayTagContainer(r, tagBits); e != nil {
		return handle, inputPressed, pk, ev, e
	} else {
		ev.TargetTags = tags
		ev.TargetTagIndices = indices
	}
	// [8] EventMagnitude (float32)
	if u, e := r.ReadUint32(); e != nil {
		return handle, inputPressed, pk, ev, e
	} else {
		ev.EventMagnitude = math.Float32frombits(u)
	}
	// [9] TargetData (FGameplayAbilityTargetDataHandle::NetSerialize 0x3b3ed20:
	// uint8 UniqueId at 0x3b3ed70, uint8 DataNum at 0x3b3ed80, then per entry:
	// uint8 StructIndex via 0x3b37130 + FSWGameplayEventData::NetSerialize 0x4553170).
	if r.BitsLeft() >= 16 {
		uid, e := r.ReadUint8()
		if e != nil {
			return handle, inputPressed, pk, ev, e
		}
		ev.TargetDataUnique = uid
		dataNum, e := r.ReadUint8()
		if e != nil {
			return handle, inputPressed, pk, ev, e
		}
		ev.TargetDataNum = dataNum
		if dataNum >= 1 && r.BitsLeft() >= 72 {
			sidx, e := r.ReadUint8()
			if e != nil {
				return handle, inputPressed, pk, ev, e
			}
			ev.TargetDataStruct = sidx
			// FSWGameplayEventData::NetSerialize (0x4553170) writes uint64 SessionUID first.
			sessUID, e := r.ReadUint64()
			if e != nil {
				return handle, inputPressed, pk, ev, e
			}
			ev.SessionUID = sessUID
		}
	}
	return handle, inputPressed, pk, ev, nil
}

// ParseInventorySalvageItems decodes the RPC parameter payload of
// UInventoryManagerComponent::Server_TrySalvageItems(TArray<FItemUID>) (FieldNetIndex=10).
func ParseInventorySalvageItems(paramPayload []byte, paramBits int) ([]uint64, error) {
	r := NewBitReader(paramPayload, paramBits)
	has, err := r.ReadBit()
	if err != nil || has == 0 {
		return nil, err
	}
	n, err := r.ReadIntPacked()
	if err != nil {
		return nil, err
	}
	if n > 256 {
		n = 256
	}
	out := make([]uint64, 0, n)
	for i := uint32(0); i < n; i++ {
		if r.BitsLeft() < 64 {
			break
		}
		uid, err := r.ReadUint64()
		if err != nil {
			return out, err
		}
		out = append(out, uid)
	}
	return out, nil
}

// BuildNetGUIDExportBunch builds a standalone reliable ActorChannel bunch
// carrying only NetGUID exports (no content blocks). In UE 5.6
// UChannel::ReceivedNextBunch (0x2b17270 line 304), a PartialInitial bunch with
// bHasPackageMapExports=1 skips AppendDataFromChecked and discards all trailing
// payload bits; sending NetGUID exports in their own small non-partial bunch
// immediately before any large/split bunch (such as ActivatableAbilities or
// UInventoryManagerComponent) ensures UChannel::ReceivedRawBunch (0x2b16ae0)
// registers every GUID cleanly before partial reassembly starts.
func BuildNetGUIDExportBunch(chIndex, chSeq uint32, exports []NetGUIDExport) *Bunch {
	w := NewBitWriter(256 + len(exports)*64)
	WriteNetGUIDExports(w, exports)
	return &Bunch{
		Reliable:             true,
		ChIndex:              chIndex,
		HasPackageMapExports: true,
		ChSequence:           chSeq,
		ChName:               "Actor",
		Data:                 w.Bytes(),
		DataBits:             w.NumBits(),
	}
}

// BuildSubobjectFieldBunch builds a reliable ActorChannel bunch with a single
// bHasRepLayout=0 content block on a stably-named default subobject (used for
// CustomDelta properties such as AbilitySystem.ActivatableAbilities and
// subobject RPCs such as AbilitySystem.ClientActivateAbilitySucceed).
func BuildSubobjectFieldBunch(chIndex, chSeq uint32, exports []NetGUIDExport, subobjectGUID uint64, fieldNetIndex, maxFieldNetIndex uint32, payload []byte, payloadBits int) *Bunch {
	blk := NewBitWriter(64 + payloadBits)
	blk.WriteInt(fieldNetIndex, maxFieldNetIndex)
	blk.WriteIntPacked(uint32(payloadBits))
	writePayloadBits(blk, payload, payloadBits)

	w := NewBitWriter(256 + blk.NumBits())
	hasExports := len(exports) > 0
	if hasExports {
		WriteNetGUIDExports(w, exports)
	}
	WriteSubobjectContentBlock(w, false, subobjectGUID, true, blk.Bytes(), blk.NumBits())
	return &Bunch{
		Reliable:             true,
		ChIndex:              chIndex,
		HasPackageMapExports: hasExports,
		ChSequence:           chSeq,
		ChName:               "Actor",
		Data:                 w.Bytes(),
		DataBits:             w.NumBits(),
	}
}

// BuildASCClientActivateAbilitySucceedBunch builds a reliable
// UAbilitySystemComponent::ClientActivateAbilitySucceed(Handle, PredictionKey)
// RPC bunch (FieldNetIndex=18 on USWAbilitySystemComponent) confirming a
// client-predicted ability activation without rollback.
func BuildASCClientActivateAbilitySucceedBunch(chIndex, chSeq uint32, ascGUID uint64, abilityHandle int32, pk PredictionKey) *Bunch {
	pw := NewBitWriter(96)
	// Param 0: FGameplayAbilitySpecHandle (non-default bit + int32)
	if abilityHandle != 0 {
		pw.WriteBit(1)
		pw.WriteInt32(abilityHandle)
	} else {
		pw.WriteBit(0)
	}
	// Param 1: FPredictionKey (non-default bit + NetSerialize)
	if pk.Current > 0 || pk.IsServerInitiated {
		pw.WriteBit(1)
		WritePredictionKey(pw, pk)
	} else {
		pw.WriteBit(0)
	}
	return BuildSubobjectFieldBunch(chIndex, chSeq, nil, ascGUID, RPCASCClientActivateAbilitySucceed, ASCMaxNetFieldIndex, pw.Bytes(), pw.NumBits())
}

// BuildASCClientEndAbilityBunch builds a reliable
// UAbilitySystemComponent::ClientEndAbility(AbilityToEnd, ActivationInfo) RPC
// bunch (FieldNetIndex=21 on USWAbilitySystemComponent, verified against
// 0x8e35420 / 0x8e05b80 / 0x8e057e8) so instant server-completed abilities
// such as GA_ItemEquip, GA_ItemSeen, and GA_ItemFavourite transition back to
// inactive on the owning client and can be re-activated immediately.
func BuildASCClientEndAbilityBunch(chIndex, chSeq uint32, ascGUID uint64, abilityHandle int32, pk PredictionKey) *Bunch {
	pw := NewBitWriter(96)
	// Param 0: FGameplayAbilitySpecHandle
	if abilityHandle != 0 {
		pw.WriteBit(1)
		pw.WriteInt32(abilityHandle)
	} else {
		pw.WriteBit(0)
	}
	// Param 1: FGameplayAbilityActivationInfo (0x8e05b80, 3 flat fields under
	// 1 top-level bHasData bit: EGameplayAbilityActivationMode 3-bit enum
	// Confirmed=3, bool bCanBeEndedByOtherInstance=0, FPredictionKey).
	pw.WriteBit(1)
	pw.WriteBits(3, 3) // EGameplayAbilityActivationMode::Confirmed (3)
	pw.WriteBit(0)     // bCanBeEndedByOtherInstance = false
	WritePredictionKey(pw, pk)
	return BuildSubobjectFieldBunch(chIndex, chSeq, nil, ascGUID, RPCASCClientEndAbility, ASCMaxNetFieldIndex, pw.Bytes(), pw.NumBits())
}

// ItemData models Spicewood FItemData (verified against FItemData::NetSerialize
// 0x45ac070 and FItemProgression::NetSerialize 0x45abb60; ItemPower at +0x5c/+0x60
// is IEEE 754 float32, verified in 0x523e484, 0x5249bc0, 0x524f8b0).
type ItemData struct {
	TypeTag         string  // e.g. "SW.Item.Sword"
	SessionUID      uint64  // unique per-session item ID
	OwningPlayerID  int32   // 0 if unowned
	RarityTag       string  // e.g. "SW.Rarity.Common"
	ItemPower       float32 // Base & current item power (float32 at +0x5c/+0x60)
	Level           uint8   // 2-bit ItemProgression.CurrentLevel (0..3)
	PickupTimestamp uint64
}

// WriteItemData serializes Spicewood FItemData::NetSerialize (0x45ac070).
func WriteItemData(w *BitWriter, it ItemData) {
	w.WriteGameplayTag(it.TypeTag)
	w.WriteUint64(it.SessionUID)
	if it.OwningPlayerID != 0 {
		w.WriteBit(1)
		w.WriteInt32(it.OwningPlayerID)
	} else {
		w.WriteBit(0)
	}
	w.WriteGameplayTag(it.RarityTag)
	w.WriteIntPacked(0)                      // EffectsNum = 0
	w.WriteUint8(0)                          // EffectRerolls = 0
	w.WriteUint32(math.Float32bits(it.ItemPower)) // ItemPower base (+0x5c, float32)
	w.WriteUint32(math.Float32bits(it.ItemPower)) // ItemPower current (+0x60, float32)
	// ItemProgression (0x45abb60): 2-bit CurrentLevel, 1-bit hasXP=0, 2-bit ArrayNum=0
	w.WriteBits(uint64(it.Level&3), 2)
	w.WriteBit(0)     // CurrentXP == 0
	w.WriteBits(0, 2) // LevelEffects ArrayNum = 0
	// 3 tag-flag bits (g_b029c20, g_b029c28, g_b029c30)
	w.WriteBit(0)
	w.WriteBit(0)
	w.WriteBit(0)
	w.WriteBit(0)          // TargetSlotOverride = none
	w.WriteGameplayTag("") // DropSource = NAME_None
	w.WriteBit(0)          // QuestSource = none
	w.WriteUint64(it.PickupTimestamp)
}

// InventoryEntry models Spicewood FInventoryEntry (verified against 0x5209524).
type InventoryEntry struct {
	ItemData     ItemData
	StackCount   int32  // 1 uses compact 0-bit default
	EquippedSlot string // e.g. "SW.ItemSlot.Equipment.MeleeWeapon"
}

// WriteInventoryEntry serializes Spicewood FInventoryEntry::NetSerialize (0x5209524).
func WriteInventoryEntry(w *BitWriter, e InventoryEntry) {
	WriteItemData(w, e.ItemData)
	if e.StackCount != 0 && e.StackCount != 1 {
		w.WriteBit(1)
		w.WriteInt32(e.StackCount)
	} else {
		w.WriteBit(0) // defaults to 1
	}
	if e.EquippedSlot != "" {
		w.WriteBit(1)
		w.WriteGameplayTag(e.EquippedSlot)
	} else {
		w.WriteBit(0)
	}
	w.WriteBit(0) // HasMetadata = 0
}

// InventorySlotEntry models one FSlotEntry inside
// UInventoryManagerComponent::ReplicatedItems (0x93e8e50).
type InventorySlotEntry struct {
	SlotTag      string   // e.g. "SW.ItemSlot.Equipment.MeleeWeapon"
	AllowedTypes []string // e.g. ["SW.Item.Property.MeleeWeapon"]
	Items        []InventoryEntry
}

// BuildInventoryReplicatedItemsDeltaPayload encodes an FFastArraySerializer
// delta payload for UInventoryManagerComponent::ReplicatedItems (FieldNetIndex=2,
// MaxNetFieldIndex=12). Writing bSupportsFastArrayDeltaStructSerialization = 0
// keeps FSlotEntryContainerReplicated::NetDeltaSerialize (0x5209d80 line 599)
// on Path B (ReadDeltaHeader 0x4542e80 + NetSerializeStruct 0x2b32e10 ->
// 0x30e55a0 + 0x30ee5b0): flat sequential fields of FSlotEntry (0x93e8e50)
// with no handles or bHasData bit.
func BuildInventoryReplicatedItemsDeltaPayload(arrayRepKey int32, slots []InventorySlotEntry) ([]byte, int) {
	w := NewBitWriter(512 + len(slots)*256)
	w.WriteBit(0) // ReceiveCustomDeltaProperty (0x30eaca4): bSupportsFastArrayDeltaStructSerialization = 0 -> Path B (NetSerializeStruct)
	w.WriteInt32(arrayRepKey)
	w.WriteInt32(-1)
	w.WriteInt32(0)
	w.WriteInt32(int32(len(slots)))
	for i, sl := range slots {
		w.WriteInt32(int32(i + 1))                    // ElementID (ReplicationID)
		w.WriteGameplayTag(sl.SlotTag)                // [0] TypeTag (FGameplayTag)
		w.WriteGameplayTagContainer(sl.AllowedTypes)  // [1] AllowedTypes (FGameplayTagContainer)
		w.WriteBit(0)                                 // [2] PrivateSlot (bool)
		w.WriteBit(0)                                 // [3] bDisabledByLevelRequirement (bool)
		w.WriteUint16(uint16(len(sl.Items)))          // [5] ItemInventoryEntries (TArray<FInventoryEntry>, 0x30ee5b0)
		for _, ent := range sl.Items {
			WriteInventoryEntry(w, ent)
		}
	}
	return w.Bytes(), w.NumBits()
}

// BuildDynamicSubobjectFieldBunch sends a single bHasRepLayout=0 CustomDelta
// property or RPC block targeting an already-spawned dynamic subobject
// (Outer = Channel Actor, e.g. UInventoryManagerComponent::ReplicatedItems).
func BuildDynamicSubobjectFieldBunch(chIndex, chSeq uint32, exports []NetGUIDExport, dynGUID, classGUID uint64, fieldNetIndex, maxFieldNetIndex uint32, deltaPayload []byte, deltaBits int) *Bunch {
	blk := NewBitWriter(64 + deltaBits)
	blk.WriteInt(fieldNetIndex, maxFieldNetIndex)
	blk.WriteIntPacked(uint32(deltaBits))
	writePayloadBits(blk, deltaPayload, deltaBits)

	w := NewBitWriter(256 + blk.NumBits())
	hasExports := len(exports) > 0
	if hasExports {
		WriteNetGUIDExports(w, exports)
	}
	WriteDynamicSubobjectContentBlock(w, false, dynGUID, classGUID, true, 0, blk.Bytes(), blk.NumBits())
	return &Bunch{
		Reliable:             true,
		ChIndex:              chIndex,
		HasPackageMapExports: hasExports,
		ChSequence:           chSeq,
		ChName:               "Actor",
		Data:                 w.Bytes(),
		DataBits:             w.NumBits(),
	}
}

// BuildDynamicSubobjectWithCustomDeltaBunch creates a dynamic subobject
// (Outer = Channel Actor, e.g. UInventoryManagerComponent) with its initial
// RepLayout block followed immediately by a CustomDelta property block on the
// same dynamic subobject.
func BuildDynamicSubobjectWithCustomDeltaBunch(chIndex, chSeq uint32, exports []NetGUIDExport, dynGUID, classGUID uint64, repData []byte, repBits int, fieldNetIndex, maxFieldNetIndex uint32, deltaPayload []byte, deltaBits int) *Bunch {
	blk := NewBitWriter(64 + deltaBits)
	blk.WriteInt(fieldNetIndex, maxFieldNetIndex)
	blk.WriteIntPacked(uint32(deltaBits))
	writePayloadBits(blk, deltaPayload, deltaBits)

	w := NewBitWriter(512 + repBits + blk.NumBits())
	hasExports := len(exports) > 0
	if hasExports {
		WriteNetGUIDExports(w, exports)
	}
	WriteDynamicSubobjectContentBlock(w, true, dynGUID, classGUID, true, 0, repData, repBits)
	WriteDynamicSubobjectContentBlock(w, false, dynGUID, classGUID, true, 0, blk.Bytes(), blk.NumBits())
	return &Bunch{
		Reliable:             true,
		ChIndex:              chIndex,
		HasPackageMapExports: hasExports,
		ChSequence:           chSeq,
		ChName:               "Actor",
		Data:                 w.Bytes(),
		DataBits:             w.NumBits(),
	}
}

// Finish writes the terminating Handle=0 and returns (bytes, numBits).
func (rw *RepWriter) Finish() ([]byte, int) {
	rw.w.WriteIntPacked(0)
	return rw.w.Bytes(), rw.w.NumBits()
}

// ActorRPC represents a decoded UE 5.6 ActorChannel RPC content block
// (bHasRepLayout=0).
type ActorRPC struct {
	FieldNetIndex uint32
	ParamPayload  []byte
	ParamBits     int
}

// ParseActorRPC decodes a single bHasRepLayout=0 content block's FieldNetIndex
// and RPC parameter payload using the target class's MaxNetFieldIndex.
func ParseActorRPC(blk ActorContentBlock, maxFieldNetIndex uint32) (ActorRPC, error) {
	r := NewBitReader(blk.Payload, blk.PayloadBits)
	fieldIdx, err := r.ReadInt(maxFieldNetIndex)
	if err != nil {
		return ActorRPC{}, err
	}
	paramBits, err := r.ReadIntPacked()
	if err != nil {
		return ActorRPC{}, err
	}
	if int(paramBits) > r.BitsLeft() {
		return ActorRPC{}, ErrBitUnderflow
	}
	bw := NewBitWriter(int(paramBits))
	rem := int(paramBits)
	for rem >= 8 {
		by, err := r.ReadUint8()
		if err != nil {
			return ActorRPC{}, err
		}
		bw.WriteUint8(by)
		rem -= 8
	}
	if rem > 0 {
		bits, err := r.ReadBits(rem)
		if err != nil {
			return ActorRPC{}, err
		}
		bw.WriteBits(bits, rem)
	}
	return ActorRPC{
		FieldNetIndex: fieldIdx,
		ParamPayload:  bw.Bytes(),
		ParamBits:     int(paramBits),
	}, nil
}

// BuildActorRPCBunch builds an ActorChannel RPC bunch (bHasRepLayout=0, bIsActor=1)
// using UE 5.6 FClassNetCache FieldNetIndex + packed parameter payload bit count.
func BuildActorRPCBunch(chIndex, chSeq uint32, reliable bool, fieldNetIndex, maxFieldNetIndex uint32, paramPayload []byte, paramBits int) *Bunch {
	blk := NewBitWriter(64 + paramBits)
	blk.WriteInt(fieldNetIndex, maxFieldNetIndex)
	blk.WriteIntPacked(uint32(paramBits))
	writePayloadBits(blk, paramPayload, paramBits)

	w := NewBitWriter(blk.NumBits() + 32)
	WriteActorContentBlock(w, false, blk.Bytes(), blk.NumBits())
	return &Bunch{
		Reliable:   reliable,
		ChIndex:    chIndex,
		ChSequence: chSeq,
		ChName:     "Actor",
		Data:       w.Bytes(),
		DataBits:   w.NumBits(),
	}
}

// ServerMoveData holds the decoded NewMoveData from ACharacter::ServerMovePacked
// (verified against FCharacterServerMovePackedBits::NetSerialize 0x26c3504,
// FCharacterNetworkMoveDataContainer::Serialize 0x29e3b88, and
// FCharacterNetworkMoveData::Serialize 0x29e3dbc).
type ServerMoveData struct {
	TimeStamp           float32
	Acceleration        Vec3
	Location            Vec3
	ControlRotation     Rotator
	CompressedMoveFlags uint8
	MovementBaseGUID    uint64
	MovementMode        uint8
}

// ParseServerMovePacked decodes the RPC parameter payload of
// ACharacter::ServerMovePacked (FieldNetIndex=41 on BP_PlayerCharacter_C).
func ParseServerMovePacked(paramPayload []byte, paramBits int) (ServerMoveData, error) {
	r := NewBitReader(paramPayload, paramBits)
	hasParam, err := r.ReadBit()
	if err != nil {
		return ServerMoveData{}, err
	}
	if hasParam == 0 {
		return ServerMoveData{}, nil
	}
	numBits, err := r.ReadIntPacked()
	if err != nil {
		return ServerMoveData{}, err
	}
	if int(numBits) > r.BitsLeft() || numBits == 0 {
		return ServerMoveData{}, ErrBitUnderflow
	}
	bw := NewBitWriter(int(numBits))
	rem := int(numBits)
	for rem >= 8 {
		by, err := r.ReadUint8()
		if err != nil {
			return ServerMoveData{}, err
		}
		bw.WriteUint8(by)
		rem -= 8
	}
	if rem > 0 {
		bits, err := r.ReadBits(rem)
		if err != nil {
			return ServerMoveData{}, err
		}
		bw.WriteBits(bits, rem)
	}
	ir := NewBitReader(bw.Bytes(), int(numBits))
	tsBits, err := ir.ReadUint32()
	if err != nil {
		return ServerMoveData{}, err
	}
	accel, err := ReadPackedVector(ir, 10.0)
	if err != nil {
		return ServerMoveData{}, err
	}
	loc, err := ReadPackedVector(ir, 100.0)
	if err != nil {
		return ServerMoveData{}, err
	}
	rot, err := ReadRotatorCompressedShort(ir)
	if err != nil {
		return ServerMoveData{}, err
	}
	var moveFlags uint8
	if b, err := ir.ReadBit(); err != nil {
		return ServerMoveData{}, err
	} else if b != 0 {
		moveFlags, err = ir.ReadUint8()
		if err != nil {
			return ServerMoveData{}, err
		}
	}
	var baseGUID uint64
	if b, err := ir.ReadBit(); err != nil {
		return ServerMoveData{}, err
	} else if b != 0 {
		baseGUID, err = ir.ReadIntPacked64()
		if err != nil {
			return ServerMoveData{}, err
		}
	}
	if b, err := ir.ReadBit(); err != nil {
		return ServerMoveData{}, err
	} else if b != 0 {
		if _, err := ir.ReadFName(); err != nil {
			return ServerMoveData{}, err
		}
	}
	moveMode := MoveModeWalking
	if b, err := ir.ReadBit(); err != nil {
		return ServerMoveData{}, err
	} else if b != 0 {
		moveMode, err = ir.ReadUint8()
		if err != nil {
			return ServerMoveData{}, err
		}
	}
	return ServerMoveData{
		TimeStamp:           math.Float32frombits(tsBits),
		Acceleration:        accel,
		Location:            loc,
		ControlRotation:     rot,
		CompressedMoveFlags: moveFlags,
		MovementBaseGUID:    baseGUID,
		MovementMode:        moveMode,
	}, nil
}

// BuildClientAckGoodMoveBunch builds an unreliable ACharacter::ClientAckGoodMove(float TimeStamp)
// RPC bunch (FieldNetIndex=25 on BP_PlayerCharacter_C) so the client frees its
// SavedMoves buffer cleanly while walking.
func BuildClientAckGoodMoveBunch(chIndex uint32, timeStamp float32) *Bunch {
	pw := NewBitWriter(40)
	pw.WriteBit(1) // param 0 non-default
	pw.WriteUint32(math.Float32bits(timeStamp))
	return BuildActorRPCBunch(chIndex, 0, false, RPCHeroClientAckGoodMove, HeroMaxNetFieldIndex, pw.Bytes(), pw.NumBits())
}

// BuildClientMoveResponsePackedBunch builds an unreliable ACharacter::ClientMoveResponsePacked
// RPC bunch (FieldNetIndex=32 on BP_PlayerCharacter_C, verified against 0x2968e44,
// FCharacterMoveResponsePackedBits::NetSerialize 0x26c3504,
// FCharacterMoveResponseDataContainer::Serialize 0x29e6534, and FVector::NetSerialize 0x16e638
// with EngineNetVer=42 writing 3 raw little-endian float64s per vector).
// When goodMove is true, sends a minimal good-move ack (33 inner bits).
// When goodMove is false, sends a server position/velocity/movement-mode correction
// (used to hold a spawning Hero above Overworld terrain while World Partition cells stream in
// and for void-fall recovery).
func BuildClientMoveResponsePackedBunch(chIndex uint32, timeStamp float32, goodMove bool, loc, vel Vec3, moveMode uint8) *Bunch {
	inner := NewBitWriter(512)
	if goodMove {
		inner.WriteBit(1) // bGoodMove = 1
		inner.WriteUint32(math.Float32bits(timeStamp))
	} else {
		inner.WriteBit(0) // bGoodMove = 0 (correction)
		inner.WriteUint32(math.Float32bits(timeStamp))
		inner.WriteBit(0) // bHasBase
		inner.WriteBit(0) // bHasRotation
		inner.WriteBit(0) // bRootMotionMontageCorrection
		inner.WriteBit(0) // bRootMotionSourceCorrection
		// NewLocation (FVector::NetSerialize 0x16e638, EngineNetVer=42 -> 3x float64)
		inner.WriteUint64(math.Float64bits(loc.X))
		inner.WriteUint64(math.Float64bits(loc.Y))
		inner.WriteUint64(math.Float64bits(loc.Z))
		// NewVelocity (FVector::NetSerialize 0x16e638, EngineNetVer=42 -> 3x float64)
		inner.WriteUint64(math.Float64bits(vel.X))
		inner.WriteUint64(math.Float64bits(vel.Y))
		inner.WriteUint64(math.Float64bits(vel.Z))
		inner.WriteBit(0) // bHasAngularVelocity
		inner.WriteBit(0) // bHasBaseObject
		inner.WriteBit(0) // bHasBaseBoneName
		if moveMode != MoveModeWalking {
			inner.WriteBit(1)
			inner.WriteUint8(moveMode)
		} else {
			inner.WriteBit(0) // defaults to MOVE_Walking (1)
		}
		inner.WriteBit(0) // bHasBaseRelativePosition
		inner.WriteBit(0) // bServerHasBaseComponent
	}
	pw := NewBitWriter(inner.NumBits() + 32)
	pw.WriteBit(1) // param 0 non-default
	pw.WriteIntPacked(uint32(inner.NumBits()))
	writePayloadBits(pw, inner.Bytes(), inner.NumBits())
	return BuildActorRPCBunch(chIndex, 0, false, RPCHeroClientMoveResponsePacked, HeroMaxNetFieldIndex, pw.Bytes(), pw.NumBits())
}

// BuildActorUnreliableUpdateBunch builds an unreliable ActorChannel RepLayout
// update bunch (used for high-frequency ReplicatedMovement replication to
// simulated proxies without stalling reliable channel sequences).
func BuildActorUnreliableUpdateBunch(chIndex uint32, repData []byte, repBits int) *Bunch {
	w := NewBitWriter(repBits + 32)
	WriteActorContentBlock(w, true, repData, repBits)
	return &Bunch{
		Reliable: false,
		ChIndex:  chIndex,
		ChName:   "Actor",
		Data:     w.Bytes(),
		DataBits: w.NumBits(),
	}
}

// BuildClientRestartBunch builds APlayerController::ClientRestart(APawn* NewPawn)
// (FieldNetIndex=41 on BP_GameplayPlayerController_C) so the client exits
// NAME_Spectating, binds camera/input to pawnGUID, and replies with
// ServerAcknowledgePossession.
func BuildClientRestartBunch(chIndex, chSeq uint32, pawnGUID uint64) *Bunch {
	pw := NewBitWriter(32)
	if pawnGUID != 0 {
		pw.WriteBit(1) // param 0 non-default
		pw.WriteIntPacked64(pawnGUID)
	} else {
		pw.WriteBit(0)
	}
	return BuildActorRPCBunch(chIndex, chSeq, true, RPCClientRestart, PCMaxNetFieldIndex, pw.Bytes(), pw.NumBits())
}

// BuildSubobjectUpdateBunch assembles a reliable ActorChannel RepLayout update
// targeting a stably-named default subobject (e.g. BP_PlayerCharacter_C.AbilitySystem).
func BuildSubobjectUpdateBunch(chIndex, chSeq uint32, exports []NetGUIDExport, subobjectGUID uint64, repData []byte, repBits int) *Bunch {
	w := NewBitWriter(256 + repBits)
	hasExports := len(exports) > 0
	if hasExports {
		WriteNetGUIDExports(w, exports)
	}
	WriteSubobjectContentBlock(w, true, subobjectGUID, true, repData, repBits)
	return &Bunch{
		Reliable:             true,
		ChIndex:              chIndex,
		HasPackageMapExports: hasExports,
		ChSequence:           chSeq,
		ChName:               "Actor",
		Data:                 w.Bytes(),
		DataBits:             w.NumBits(),
	}
}

// DynamicSubobjectRep bundles one dynamic subobject's GUID, UClass GUID, and
// RepLayout payload for multi-subobject ActorChannel bunches.
type DynamicSubobjectRep struct {
	GUID      uint64
	ClassGUID uint64
	Data      []byte
	Bits      int
}

// BuildDynamicSubobjectsBunch creates or updates multiple dynamically spawned
// subobjects (Outer = Channel Actor) in a single reliable bunch and optionally
// appends a trailing stably-named subobject update block (e.g., registering all
// UATR_* attribute sets in AbilitySystem.SpawnedAttributes).
func BuildDynamicSubobjectsBunch(chIndex, chSeq uint32, exports []NetGUIDExport, subs []DynamicSubobjectRep, followGUID uint64, followData []byte, followBits int) *Bunch {
	est := 256 + followBits
	for _, s := range subs {
		est += 96 + s.Bits
	}
	w := NewBitWriter(est)
	hasExports := len(exports) > 0
	if hasExports {
		WriteNetGUIDExports(w, exports)
	}
	for _, s := range subs {
		WriteDynamicSubobjectContentBlock(w, true, s.GUID, s.ClassGUID, true, 0, s.Data, s.Bits)
	}
	if followGUID != 0 && followBits > 0 {
		WriteSubobjectContentBlock(w, true, followGUID, true, followData, followBits)
	}
	return &Bunch{
		Reliable:             true,
		ChIndex:              chIndex,
		HasPackageMapExports: hasExports,
		ChSequence:           chSeq,
		ChName:               "Actor",
		Data:                 w.Bytes(),
		DataBits:             w.NumBits(),
	}
}

// BuildDynamicSubobjectBunch assembles a reliable ActorChannel RepLayout bunch
// that creates or updates a dynamically spawned subobject (Outer = Channel Actor)
// and optionally appends a second stably-named subobject update block (e.g.
// registering ATR_Movement in AbilitySystem.SpawnedAttributes in the same bunch).
func BuildDynamicSubobjectBunch(chIndex, chSeq uint32, exports []NetGUIDExport, dynGUID, classGUID uint64, dynData []byte, dynBits int, followGUID uint64, followData []byte, followBits int) *Bunch {
	w := NewBitWriter(384 + dynBits + followBits)
	hasExports := len(exports) > 0
	if hasExports {
		WriteNetGUIDExports(w, exports)
	}
	WriteDynamicSubobjectContentBlock(w, true, dynGUID, classGUID, true, 0, dynData, dynBits)
	if followGUID != 0 && followBits > 0 {
		WriteSubobjectContentBlock(w, true, followGUID, true, followData, followBits)
	}
	return &Bunch{
		Reliable:             true,
		ChIndex:              chIndex,
		HasPackageMapExports: hasExports,
		ChSequence:           chSeq,
		ChName:               "Actor",
		Data:                 w.Bytes(),
		DataBits:             w.NumBits(),
	}
}

// BuildActorOpenBunch assembles a complete ActorChannel initial open bunch
// (NetGUID exports + SerializeNewActor + optional OnActorChannelOpen tail +
// optional initial RepLayout content block).
func BuildActorOpenBunch(chIndex, chSeq uint32, exports []NetGUIDExport, actor NewActorParams, repData []byte, repBits int) *Bunch {
	w := NewBitWriter(512)
	hasExports := len(exports) > 0
	if hasExports {
		WriteNetGUIDExports(w, exports)
	}
	WriteNewActorHeader(w, actor)
	if repBits > 0 {
		WriteActorContentBlock(w, true, repData, repBits)
	}
	return &Bunch{
		Control:              true,
		Open:                 true,
		Reliable:             true,
		ChIndex:              chIndex,
		HasPackageMapExports: hasExports,
		ChSequence:           chSeq,
		ChName:               "Actor",
		Data:                 w.Bytes(),
		DataBits:             w.NumBits(),
	}
}

// BuildActorOpenWithDynamicSubobjectDeltaBunch assembles an ActorChannel
// initial open bunch (Open=1) that spawns the actor and immediately creates a
// dynamic subobject with its RepLayout block AND a CustomDelta property block
// in the same initial ProcessBunch — BEFORE the newly spawned actor calls
// PostNetInit()/DispatchBeginPlay(). Because HasActorBegunPlay() is still false
// when ReadContentBlockHeader calls OnSubobjectCreatedFromReplication ->
// RegisterComponent(), the subobject's BeginPlay() is deferred until AFTER the
// CustomDelta block has populated its replicated array (preventing
// UInventoryManagerComponent::BeginPlay 0x524b338 -> 0x52487d0 -> 0x525bca0
// from pre-inserting empty ReplicationID=-1 equipment slots ahead of ours).
func BuildActorOpenWithDynamicSubobjectDeltaBunch(chIndex, chSeq uint32, exports []NetGUIDExport, actor NewActorParams, repData []byte, repBits int, dynGUID, classGUID uint64, subRepData []byte, subRepBits int, fieldNetIndex, maxFieldNetIndex uint32, deltaPayload []byte, deltaBits int) *Bunch {
	blk := NewBitWriter(64 + deltaBits)
	blk.WriteInt(fieldNetIndex, maxFieldNetIndex)
	blk.WriteIntPacked(uint32(deltaBits))
	writePayloadBits(blk, deltaPayload, deltaBits)

	w := NewBitWriter(512 + repBits + subRepBits + blk.NumBits())
	hasExports := len(exports) > 0
	if hasExports {
		WriteNetGUIDExports(w, exports)
	}
	WriteNewActorHeader(w, actor)
	if repBits > 0 {
		WriteActorContentBlock(w, true, repData, repBits)
	}
	WriteDynamicSubobjectContentBlock(w, true, dynGUID, classGUID, true, 0, subRepData, subRepBits)
	WriteDynamicSubobjectContentBlock(w, false, dynGUID, classGUID, true, 0, blk.Bytes(), blk.NumBits())
	return &Bunch{
		Control:              true,
		Open:                 true,
		Reliable:             true,
		ChIndex:              chIndex,
		HasPackageMapExports: hasExports,
		ChSequence:           chSeq,
		ChName:               "Actor",
		Data:                 w.Bytes(),
		DataBits:             w.NumBits(),
	}
}

// BuildActorCloseBunch builds a reliable ActorChannel close bunch
// (EChannelCloseReason::Destroyed = 0) so clients despawn a destroyed actor
// such as a defeated mob or respawning chest cleanly.
func BuildActorCloseBunch(chIndex, chSeq uint32) *Bunch {
	return &Bunch{
		Control:     true,
		Close:       true,
		CloseReason: 0, // EChannelCloseReason::Destroyed
		Reliable:    true,
		ChIndex:     chIndex,
		ChSequence:  chSeq,
		ChName:      "Actor",
	}
}

// BuildActorUpdateBunch assembles a reliable ActorChannel property update bunch.
func BuildActorUpdateBunch(chIndex, chSeq uint32, exports []NetGUIDExport, repData []byte, repBits int) *Bunch {
	w := NewBitWriter(256)
	hasExports := len(exports) > 0
	if hasExports {
		WriteNetGUIDExports(w, exports)
	}
	WriteActorContentBlock(w, true, repData, repBits)
	return &Bunch{
		Reliable:             true,
		ChIndex:              chIndex,
		HasPackageMapExports: hasExports,
		ChSequence:           chSeq,
		ChName:               "Actor",
		Data:                 w.Bytes(),
		DataBits:             w.NumBits(),
	}
}

// SplitBunch splits a reliable bunch whose payload exceeds maxPayloadBits into
// ordered partial bunches (PartialInitial .. PartialFinal) with consecutive
// ChSequence values. Non-oversized bunches are returned unchanged.
func SplitBunch(b *Bunch, maxPayloadBits int) []*Bunch {
	if maxPayloadBits <= 0 || b.DataBits <= maxPayloadBits {
		return []*Bunch{b}
	}
	// Align chunk size to whole bytes for fast slicing.
	chunkBits := (maxPayloadBits / 8) * 8
	if chunkBits < 64 {
		chunkBits = 64
	}
	r := NewBitReader(b.Data, b.DataBits)
	var out []*Bunch
	seq := b.ChSequence
	first := true
	for r.BitsLeft() > 0 {
		take := chunkBits
		if take > r.BitsLeft() {
			take = r.BitsLeft()
		}
		cw := NewBitWriter(take)
		rem := take
		for rem >= 8 {
			by, _ := r.ReadUint8()
			cw.WriteUint8(by)
			rem -= 8
		}
		if rem > 0 {
			bits, _ := r.ReadBits(rem)
			cw.WriteBits(bits, rem)
		}
		last := r.BitsLeft() == 0
		part := &Bunch{
			Control:              first && b.Control,
			Open:                 first && b.Open,
			Close:                last && b.Close,
			CloseReason:          b.CloseReason,
			Reliable:             b.Reliable,
			ChIndex:              b.ChIndex,
			HasPackageMapExports: first && b.HasPackageMapExports,
			HasMustBeMappedGUIDs: first && b.HasMustBeMappedGUIDs,
			Partial:              true,
			PartialInitial:       first,
			PartialFinal:         last,
			ChSequence:           seq % MaxChSequence,
			ChName:               b.ChName,
			Data:                 cw.Bytes(),
			DataBits:             cw.NumBits(),
		}
		out = append(out, part)
		seq++
		first = false
	}
	return out
}
