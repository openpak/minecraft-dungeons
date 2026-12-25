package ue5

import "math"

// Verified UE 5.6 NetField / RepLayout constants for Spicewood Phase 5
// retail-parity GameplayCues, AQuestRunner HUD replication, and ALootActor.
const (
	// USWAbilitySystemComponent GameplayCue multicast RPC FieldNetIndices
	// (verified from UAbilitySystemComponent 0x8e39cc0 indices 17..50 and
	// USWAbilitySystemComponent 0x90e5560 indices 58..59; MaxIndex+1 = 61).
	RPCASCNetMulticastInvokeGameplayCueAdded              uint32 = 25
	RPCASCNetMulticastInvokeGameplayCueAddedWithParams    uint32 = 26
	RPCASCNetMulticastInvokeGameplayCueExecuted           uint32 = 29
	RPCASCNetMulticastInvokeGameplayCueExecutedWithParams uint32 = 31
	RPCASCMulticastExecuteReliableGameplayCue             uint32 = 59

	// ALootActor (0x94cbf38..0x94cc038) CPF_Net property handles (inherits AActor 1..15).
	RepLootActorASC           uint32 = 16
	RepLootActorTypeComponent uint32 = 17
	// RepLootActorUnlocked = 18 is defined in actor.go.

	// AQuestRunner (/Script/Dungeons.QuestRunner, Default__QuestRunner,
	// verified from 0x94f0218..0x94f0290, 0x546ad70, and 0x5559498).
	// Inherits AInfo -> AActor (10 NetFields 0..9, RepLayout handles 1..15).
	// Own CPF_Net props: ReplicatedQuests (NetField 10, handle 16),
	// ReplicatedTasks (NetField 11, handle 17), PlayerFocusedQuests (NetField 12, handle 18).
	// Own Net RPC: MulticastBroadcastSoundEventEnded (NetField 13).
	// Total NetFields = 14 -> GetMaxIndex()+1 = 15.
	QuestRunnerMaxNetFieldIndex        uint32 = 15
	FieldQuestRunnerReplicatedQuests   uint32 = 10 // FQuestReplicationContainer CustomDelta
	FieldQuestRunnerReplicatedTasks    uint32 = 11 // FTaskReplicationContainer CustomDelta
	RepQuestRunnerPlayerFocusedQuests  uint32 = 18 // TArray<FFocusedQuestData> (OnRep_PlayerFocusedQuests)
)

// EQuestState values verified from main.elf 0x7a29e23 (3 bits in FQuestReplicationItem::NetSerialize 0x54742cc).
const (
	QuestStateNotSet      uint8 = 0
	QuestStateLocked      uint8 = 1
	QuestStateActive      uint8 = 2
	QuestStateAvailable   uint8 = 3
	QuestStateCompleted   uint8 = 4
	QuestStateFailed      uint8 = 5
	QuestStateUnavailable uint8 = 6
)

// EQuestTaskState values verified from main.elf 0x7a29e37 (2 bits in FTaskReplicationItem::NetSerialize 0x5481620).
const (
	QuestTaskStateNotSet    uint8 = 0
	QuestTaskStateActive    uint8 = 1
	QuestTaskStateCompleted uint8 = 2
	QuestTaskStateFailed    uint8 = 3
)

// GameplayCueParams models UE 5.6 FGameplayCueParameters (verified against
// FGameplayCueParameters::NetSerialize at 0x3b94670 in Switch v1.2.2.0 main.elf).
type GameplayCueParams struct {
	NormalizedMagnitude  float32
	RawMagnitude         float32
	HasLocation          bool
	Location             Vec3
	InstigatorGUID       uint64
	EffectCauserGUID     uint64
	SourceObjectGUID     uint64
	AggregatedSourceTags []string
	AggregatedTargetTags []string
}

// WriteGameplayCueParameters encodes FGameplayCueParameters::NetSerialize
// (verified against 0x3b94670: 12-bit RepBits, AggregatedSourceTags,
// AggregatedTargetTags, then each bit-flagged optional field).
func WriteGameplayCueParameters(w *BitWriter, p GameplayCueParams) {
	var repBits uint16
	if p.NormalizedMagnitude != 0 {
		repBits |= 0x001
	}
	if p.RawMagnitude != 0 {
		repBits |= 0x002
	}
	if p.HasLocation {
		repBits |= 0x008
	}
	if p.InstigatorGUID != 0 {
		repBits |= 0x020
	}
	if p.EffectCauserGUID != 0 {
		repBits |= 0x040
	}
	if p.SourceObjectGUID != 0 {
		repBits |= 0x080
	}

	w.WriteBits(uint64(repBits), 12)
	w.WriteGameplayTagContainer(p.AggregatedSourceTags)
	w.WriteGameplayTagContainer(p.AggregatedTargetTags)
	if repBits&0x001 != 0 {
		w.WriteUint32(math.Float32bits(p.NormalizedMagnitude))
	}
	if repBits&0x002 != 0 {
		w.WriteUint32(math.Float32bits(p.RawMagnitude))
	}
	if repBits&0x008 != 0 {
		WritePackedVector10(w, p.Location)
	}
	if repBits&0x020 != 0 {
		w.WriteIntPacked64(p.InstigatorGUID)
	}
	if repBits&0x040 != 0 {
		w.WriteIntPacked64(p.EffectCauserGUID)
	}
	if repBits&0x080 != 0 {
		w.WriteIntPacked64(p.SourceObjectGUID)
	}
}

// WritePackedVector10 encodes UE 5.6 FVector_NetQuantize10::NetSerialize
// (0x27108e0, scale=10, EngineNetVer 42 >= 23, two's-complement signed bits
// with bit 6 = 1 indicating 1/scale quantization).
func WritePackedVector10(w *BitWriter, v Vec3) {
	sx := int64(math.Round(v.X * 10.0))
	sy := int64(math.Round(v.Y * 10.0))
	sz := int64(math.Round(v.Z * 10.0))
	maxAbs := uint64(0)
	for _, c := range []int64{sx, sy, sz} {
		a := uint64(c)
		if c < 0 {
			a = uint64(-c)
		}
		if a > maxAbs {
			maxAbs = a
		}
	}
	// Fall back to full 64-bit IEEE doubles (bits=0, highFlag=1 => flags=0x40)
	// if any scaled component exceeds 29-bit magnitude.
	if maxAbs >= (1 << 29) {
		w.WriteInt(0x40, 0x80)
		w.WriteFloat64(v.X)
		w.WriteFloat64(v.Y)
		w.WriteFloat64(v.Z)
		return
	}
	// Minimum two's-complement signed bit width holding [-2^(n-1), 2^(n-1)-1].
	numBits := 2
	for (uint64(1) << uint(numBits-1)) <= maxAbs {
		numBits++
	}
	// flags = 0x40 | numBits (highFlag=1 => multiply by 1/10 on decode).
	w.WriteInt(uint32(0x40|numBits), 0x80)
	mask := (uint64(1) << uint(numBits)) - 1
	w.WriteBits(uint64(sx)&mask, numBits)
	w.WriteBits(uint64(sy)&mask, numBits)
	w.WriteBits(uint64(sz)&mask, numBits)
}

// BuildASCExecuteReliableGameplayCueBunch builds a reliable
// USWAbilitySystemComponent::Multicast_ExecuteReliableGameplayCue(FGameplayTag, FGameplayCueParameters)
// RPC bunch (FieldNetIndex=59 on USWAbilitySystemComponent, verified at 0x90e4628).
func BuildASCExecuteReliableGameplayCueBunch(chIndex, chSeq uint32, ascGUID uint64, cueTag string, params GameplayCueParams) *Bunch {
	pw := NewBitWriter(192)
	// Param 0: GameplayCueTag (FGameplayTag)
	if cueTag != "" {
		pw.WriteBit(1)
		pw.WriteGameplayTag(cueTag)
	} else {
		pw.WriteBit(0)
	}
	// Param 1: GameplayCueParameters (FGameplayCueParameters)
	hasParams := params.NormalizedMagnitude != 0 || params.RawMagnitude != 0 ||
		params.HasLocation || params.InstigatorGUID != 0 ||
		params.EffectCauserGUID != 0 || params.SourceObjectGUID != 0 ||
		len(params.AggregatedSourceTags) > 0 || len(params.AggregatedTargetTags) > 0
	if hasParams {
		pw.WriteBit(1)
		WriteGameplayCueParameters(pw, params)
	} else {
		pw.WriteBit(0)
	}
	return BuildSubobjectFieldBunch(chIndex, chSeq, nil, ascGUID, RPCASCMulticastExecuteReliableGameplayCue, ASCMaxNetFieldIndex, pw.Bytes(), pw.NumBits())
}

// QuestPlayerStateEntry models one FPlayerSpecificQuestData element inside
// FQuestReplicationItem::NetSerialize (0x54742cc -> sub_488c348):
// PackageMap->SerializeObject(APlayerState) + 3-bit EQuestState.
// Required for UQuest::IsPlayerSynced (0x4895fd0, 0x5557cc0, 0x5557df0) and
// AQuestRunner::GetQuestDetailsUiInfo (0x55610d0 -> 0x5560d70) to treat the
// local player as synchronized and eligible for quest progress.
type QuestPlayerStateEntry struct {
	PlayerStateGUID uint64 // APlayerState* NetGUID
	State           uint8  // 3-bit EQuestState matching the quest's State
}

// QuestReplicationEntry models one FQuestReplicationItem inside
// AQuestRunner::ReplicatedQuests (verified against 0x54742cc).
type QuestReplicationEntry struct {
	ElementID    int32                   // FastArraySerializer ReplicationID (1-based)
	QuestIdIndex uint8                   // 8-bit index into QuestLibraries (e.g. CA00=8, CA01=0)
	State        uint8                   // 3-bit EQuestState (QuestStateActive=2, Completed=4, etc.)
	PlayerStates []QuestPlayerStateEntry // Up to 15 per-player sync entries (sub_488c348)
}

// BuildQuestReplicationDeltaPayload encodes FQuestReplicationContainer::NetDeltaSerialize
// (0x5474740 -> sub_54763d0 -> vtable_8b8dcb8::slot_6 0x2b33260 ->
// FRepLayout::DeltaSerializeFastArrayProperty 0x30f07c0 -> FRepLayout::ReceiveProperties_r
// 0x30e7830 -> FStructProperty::NetSerializeItem 0x45ff58 ->
// FQuestReplicationItem::NetSerialize 0x54742cc + sub_488c348) using FastArray Path A.
//
// Path A (bSupportsFastArrayDeltaStructSerialization=1) is mandatory on Switch v1.2.2.0:
// FQuestReplicationItem's raw C++ constructor (0x5478280, used on Path B) leaves
// uint16 QuestIdIndex (+0x0c) uninitialized, causing FQuestReplicationItem::NetSerialize
// (0x54742cc -> sub_4231770) to reject garbage >= 256 before reading Ar. Path A allocates
// via FScriptArrayHelper::AddValues (0x3ff0f0) -> FStructProperty::InitializeValueInternal
// (0x4608c0) -> UScriptStruct::InitializeStruct, which Memzeroes +0x0c to 0 first.
func BuildQuestReplicationDeltaPayload(arrayRepKey int32, items []QuestReplicationEntry) ([]byte, int) {
	w := NewBitWriter(128 + len(items)*96)
	w.WriteBit(1)                   // bSupportsFastArrayDeltaStructSerialization = 1 (Path A)
	w.WriteInt32(arrayRepKey)       // ArrayReplicationKey
	w.WriteInt32(-1)                // BaseReplicationKey (-1 = full sync)
	w.WriteInt32(0)                 // NumDeletes
	w.WriteInt32(int32(len(items))) // NumChanged
	for i, it := range items {
		elemID := it.ElementID
		if elemID <= 0 {
			elemID = int32(i + 1)
		}
		w.WriteInt32(elemID)
		// FRepLayout::DeltaSerializeFastArrayProperty (0x30f07c0 L_30f100c):
		// 1-bit bHasData=1, Handle=1 (single STRUCT_NetSerializeNative cmd for
		// FQuestReplicationItem), FQuestReplicationItem::NetSerialize (0x54742cc),
		// Handle=0 terminator.
		w.WriteBit(1)      // bHasData = 1
		w.WriteIntPacked(1) // Handle = 1
		w.WriteBits(uint64(it.QuestIdIndex), 8)
		w.WriteBits(uint64(it.State&0x7), 3)
		w.WriteBit(0) // State bool flag 1
		w.WriteBit(0) // State bool flag 2
		psCount := len(it.PlayerStates)
		if psCount > 15 {
			psCount = 15
		}
		w.WriteBits(uint64(psCount), 4)
		for j := 0; j < psCount; j++ {
			// FPlayerSpecificQuestData::NetSerialize (0x488c348):
			// SerializeObject(APlayerState) + 3-bit EQuestState.
			w.WriteIntPacked64(it.PlayerStates[j].PlayerStateGUID)
			w.WriteBits(uint64(it.PlayerStates[j].State&0x7), 3)
		}
		w.WriteIntPacked(0) // Handle = 0 (end of element)
	}
	return w.Bytes(), w.NumBits()
}

// TaskReplicationEntry models one FTaskReplicationItem inside
// AQuestRunner::ReplicatedTasks (verified against 0x5481620).
type TaskReplicationEntry struct {
	ElementID          int32  // FastArraySerializer ReplicationID (1-based)
	TaskIdIndex        uint16 // 11-bit task index (0..2047)
	CompletedTaskCount uint8  // 7-bit progress counter (0..127)
	State              uint8  // 2-bit EQuestTaskState (Active=1, Completed=2)
}

// BuildTaskReplicationDeltaPayload encodes FTaskReplicationContainer::NetDeltaSerialize
// (0x5481bc4 -> Path A FRepLayout::DeltaSerializeFastArrayProperty 0x30f07c0 ->
// FTaskReplicationItem::NetSerialize 0x5481620). Path A is mandatory for the same
// reason as ReplicatedQuests: raw C++ ctor 0x5484c50 leaves TaskIdIndex (+0x0c)
// uninitialized, causing sub_4231890 (< 2048) to abort on Path B.
func BuildTaskReplicationDeltaPayload(arrayRepKey int32, items []TaskReplicationEntry) ([]byte, int) {
	w := NewBitWriter(128 + len(items)*80)
	w.WriteBit(1)                   // bSupportsFastArrayDeltaStructSerialization = 1 (Path A)
	w.WriteInt32(arrayRepKey)       // ArrayReplicationKey
	w.WriteInt32(-1)                // BaseReplicationKey (-1 = full sync)
	w.WriteInt32(0)                 // NumDeletes
	w.WriteInt32(int32(len(items))) // NumChanged
	for i, it := range items {
		elemID := it.ElementID
		if elemID <= 0 {
			elemID = int32(i + 1)
		}
		w.WriteInt32(elemID)
		w.WriteBit(1)      // bHasData = 1
		w.WriteIntPacked(1) // Handle = 1 (FTaskReplicationItem NetSerialize cmd)
		// FTaskReplicationItem::NetSerialize (0x5481620): 27 bits when TagContainerCount=0.
		w.WriteBits(uint64(it.TaskIdIndex&0x7ff), 11)
		w.WriteBits(uint64(it.CompletedTaskCount&0x7f), 7)
		w.WriteBits(uint64(it.State&0x3), 2)
		w.WriteBit(0)     // flag 1
		w.WriteBit(0)     // flag 2
		w.WriteBits(0, 5) // TaskTagContainers count = 0
		w.WriteIntPacked(0) // Handle = 0 (end of element)
	}
	return w.Bytes(), w.NumBits()
}

// FocusedQuestEntry models one FFocusedQuestData element in
// AQuestRunner::PlayerFocusedQuests (verified at 0x94ecfc8..0x94ed050:
// WeakObjectPtr<APlayerState> PlayerState + FString QuestId, EPropertyGenFlags=0x15).
type FocusedQuestEntry struct {
	PlayerStateGUID uint64 // APlayerState* NetGUID
	QuestID         string // FString QuestId (e.g. "CA00", "CA01")
}

// WritePlayerFocusedQuests writes AQuestRunner::PlayerFocusedQuests (handle 18,
// TArray<FFocusedQuestData>, 2 sub-handles per element: PlayerState=1, QuestId=2).
func (rw *RepWriter) WritePlayerFocusedQuests(handle uint32, entries []FocusedQuestEntry) {
	const handlesPerEntry = 2
	rw.writeHandle(handle)
	rw.w.WriteUint16(uint16(len(entries)))
	for k, e := range entries {
		base := uint32(k) * handlesPerEntry
		rw.w.WriteIntPacked(base + 1)
		rw.w.WriteIntPacked64(e.PlayerStateGUID)
		rw.w.WriteIntPacked(base + 2)
		rw.w.WriteFString(e.QuestID)
	}
	rw.w.WriteIntPacked(0)
}

// BuildActorCustomDeltaBunch builds a reliable ActorChannel CustomDelta property
// bunch targeting the root channel actor (bIsActor=1, bHasRepLayout=0), used for
// AQuestRunner::ReplicatedQuests (FieldNetIndex=10) and ReplicatedTasks (11).
func BuildActorCustomDeltaBunch(chIndex, chSeq uint32, exports []NetGUIDExport, fieldNetIndex, maxFieldNetIndex uint32, deltaPayload []byte, deltaBits int) *Bunch {
	blk := NewBitWriter(64 + deltaBits)
	blk.WriteInt(fieldNetIndex, maxFieldNetIndex)
	blk.WriteIntPacked(uint32(deltaBits))
	writePayloadBits(blk, deltaPayload, deltaBits)

	w := NewBitWriter(128 + blk.NumBits())
	hasExports := len(exports) > 0
	if hasExports {
		WriteNetGUIDExports(w, exports)
	}
	WriteActorContentBlock(w, false, blk.Bytes(), blk.NumBits())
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
