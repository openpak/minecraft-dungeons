package ue5

import (
	"math"
	"testing"
)

func TestGameplayCueParametersAndRPC(t *testing.T) {
	params := GameplayCueParams{
		RawMagnitude:   42.5,
		HasLocation:    true,
		Location:       Vec3{X: -267120, Y: -12790, Z: 6312},
		InstigatorGUID: 8,
	}
	b := BuildASCExecuteReliableGameplayCueBunch(7, 15, 1001, "GameplayCue.SW.Death.Generic", params)
	if !b.Reliable || b.ChIndex != 7 || b.ChSequence != 15 {
		t.Fatalf("unexpected bunch header: %+v", b)
	}
	// Verify server->client subobject content block header (WriteSubobjectContentBlock):
	// hasRep=0, isActor=0, guid=1001, bStablyNamed=1, payloadBits.
	r0 := NewBitReader(b.Data, b.DataBits)
	hasRep, _ := r0.ReadBit()
	isActor, _ := r0.ReadBit()
	subGUID, _ := r0.ReadIntPacked64()
	stablyNamed, _ := r0.ReadBit()
	pBits, _ := r0.ReadIntPacked()
	if hasRep != 0 || isActor != 0 || subGUID != 1001 || stablyNamed != 1 || pBits == 0 {
		t.Fatalf("unexpected subobject block header: hasRep=%d isActor=%d guid=%d stable=%d bits=%d",
			hasRep, isActor, subGUID, stablyNamed, pBits)
	}
	fieldIdx, err := r0.ReadInt(ASCMaxNetFieldIndex)
	if err != nil || fieldIdx != RPCASCMulticastExecuteReliableGameplayCue {
		t.Fatalf("FieldNetIndex=%d err=%v want %d", fieldIdx, err, RPCASCMulticastExecuteReliableGameplayCue)
	}
	paramBits, err := r0.ReadIntPacked()
	if err != nil || int(paramBits) > r0.BitsLeft() {
		t.Fatalf("paramBits=%d bitsLeft=%d err=%v", paramBits, r0.BitsLeft(), err)
	}

	// Verify exact bit-level decoding of GameplayCueTag + GameplayCueParameters.
	r := r0
	hasTag, _ := r.ReadBit()
	if hasTag != 1 {
		t.Fatalf("expected hasTag=1")
	}
	tag, _, err := ReadGameplayTag(r, 0)
	if err != nil || tag != "GameplayCue.SW.Death.Generic" {
		t.Fatalf("tag=%q err=%v", tag, err)
	}
	hasParams, _ := r.ReadBit()
	if hasParams != 1 {
		t.Fatalf("expected hasParams=1")
	}
	repBits, _ := r.ReadBits(12)
	if repBits != (0x002 | 0x008 | 0x020) {
		t.Fatalf("repBits=0x%x want 0x2a", repBits)
	}
	srcEmpty, _ := r.ReadBit()
	tgtEmpty, _ := r.ReadBit()
	if srcEmpty != 1 || tgtEmpty != 1 {
		t.Fatalf("expected empty tag containers (1,1), got (%d,%d)", srcEmpty, tgtEmpty)
	}
	rawMagBits, _ := r.ReadUint32()
	if math.Abs(float64(math.Float32frombits(rawMagBits))-42.5) > 0.01 {
		t.Fatalf("RawMagnitude=%v want 42.5", math.Float32frombits(rawMagBits))
	}
	loc, err := ReadPackedVector(r, 10.0)
	if err != nil {
		t.Fatalf("ReadPackedVector: %v", err)
	}
	if math.Abs(loc.X-(-267120)) > 0.2 || math.Abs(loc.Y-(-12790)) > 0.2 || math.Abs(loc.Z-6312) > 0.2 {
		t.Fatalf("loc=%+v mismatch", loc)
	}
	inst, err := r.ReadIntPacked64()
	if err != nil || inst != 8 {
		t.Fatalf("instigator=%d err=%v", inst, err)
	}
	if r.BitsLeft() != 0 {
		t.Fatalf("expected 0 trailing bits, got %d", r.BitsLeft())
	}
}

func TestQuestAndTaskReplicationPayloads(t *testing.T) {
	qPayload, qBits := BuildQuestReplicationDeltaPayload(1, []QuestReplicationEntry{
		{
			ElementID: 1, QuestIdIndex: 8, State: QuestStateActive,
			PlayerStates: []QuestPlayerStateEntry{{PlayerStateGUID: 4, State: QuestStateActive}},
		},
		{ElementID: 2, QuestIdIndex: 0, State: QuestStateAvailable},
	})
	// Header: 1 + 4*32 = 129 bits;
	// Item 1: 32 (ElementID) + 17 + 8 (IntPacked64(4)) + 3 (State) = 60 bits;
	// Item 2: 32 (ElementID) + 17 = 49 bits -> 129 + 60 + 49 = 238 bits.
	if qBits != 238 {
		t.Fatalf("quest delta bits=%d want 238", qBits)
	}
	// Verify exact bit-level decode of PlayerSpecificQuestData (sub_488c348).
	qr := NewBitReader(qPayload, qBits)
	_, _ = qr.ReadBit() // Path B
	_, _ = qr.ReadInt32()
	_, _ = qr.ReadInt32()
	_, _ = qr.ReadInt32()
	numChanged, _ := qr.ReadInt32()
	elem1, _ := qr.ReadInt32()
	qIdx1, _ := qr.ReadBits(8)
	qSt1, _ := qr.ReadBits(3)
	_, _ = qr.ReadBits(2)
	psCnt1, _ := qr.ReadBits(4)
	psGUID1, err := qr.ReadIntPacked64()
	psSt1, _ := qr.ReadBits(3)
	if err != nil || numChanged != 2 || elem1 != 1 || qIdx1 != 8 || qSt1 != uint64(QuestStateActive) ||
		psCnt1 != 1 || psGUID1 != 4 || psSt1 != uint64(QuestStateActive) {
		t.Fatalf("unexpected quest delta item 1: num=%d elem=%d idx=%d st=%d psCnt=%d psGUID=%d psSt=%d err=%v",
			numChanged, elem1, qIdx1, qSt1, psCnt1, psGUID1, psSt1, err)
	}
	b := BuildActorCustomDeltaBunch(9, 2, nil, FieldQuestRunnerReplicatedQuests, QuestRunnerMaxNetFieldIndex, qPayload, qBits)
	blocks, err := ParseActorContentBlocks(b.Data, b.DataBits, false)
	if err != nil || len(blocks) != 1 || blocks[0].HasRepLayout {
		t.Fatalf("unexpected blocks: err=%v blocks=%+v", err, blocks)
	}
	rpc, err := ParseActorRPC(blocks[0], QuestRunnerMaxNetFieldIndex)
	if err != nil || rpc.FieldNetIndex != FieldQuestRunnerReplicatedQuests {
		t.Fatalf("ParseActorRPC quest delta: err=%v field=%d", err, rpc.FieldNetIndex)
	}

	tPayload, tBits := BuildTaskReplicationDeltaPayload(1, []TaskReplicationEntry{
		{ElementID: 1, TaskIdIndex: 3, CompletedTaskCount: 2, State: QuestTaskStateActive},
	})
	// Header: 129 bits; per item: 32 + 27 = 59 bits -> 188 bits.
	if tBits != 188 {
		t.Fatalf("task delta bits=%d want 188", tBits)
	}
	_ = tPayload

	rw := NewRepWriter()
	rw.WritePlayerFocusedQuests(RepQuestRunnerPlayerFocusedQuests, []FocusedQuestEntry{
		{PlayerStateGUID: 4, QuestID: "CA00"},
	})
	data, bits := rw.Finish()
	if len(data) == 0 || bits == 0 {
		t.Fatalf("empty focused quests RepLayout")
	}
	// Verify FFocusedQuestData encodes QuestId as FString (0x94ed008 EPropertyGenFlags=0x15).
	fr := NewBitReader(data, bits)
	_, _ = fr.ReadBit() // bDoChecksum
	h, _ := fr.ReadIntPacked()
	arrLen, _ := fr.ReadUint16()
	sub1, _ := fr.ReadIntPacked()
	psGUID, _ := fr.ReadIntPacked64()
	sub2, _ := fr.ReadIntPacked()
	qid, err := fr.ReadFString()
	if err != nil || h != RepQuestRunnerPlayerFocusedQuests || arrLen != 1 || sub1 != 1 || psGUID != 4 || sub2 != 2 || qid != "CA00" {
		t.Fatalf("unexpected focused quest decode: h=%d len=%d sub1=%d ps=%d sub2=%d qid=%q err=%v",
			h, arrLen, sub1, psGUID, sub2, qid, err)
	}
}
