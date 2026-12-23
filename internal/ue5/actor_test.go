package ue5

import (
	"math"
	"testing"
)

func TestIntPacked64RoundTrip(t *testing.T) {
	vals := []uint64{0, 1, 2, 3, 127, 128, 255, 16383, 16384, 1<<32 - 1, 1<<48 + 7}
	for _, want := range vals {
		w := NewBitWriter(128)
		w.WriteIntPacked64(want)
		r := NewBitReader(w.Bytes(), w.NumBits())
		got, err := r.ReadIntPacked64()
		if err != nil {
			t.Fatalf("ReadIntPacked64(%d): %v", want, err)
		}
		if got != want {
			t.Fatalf("ReadIntPacked64: got %d want %d", got, want)
		}
		if r.BitsLeft() != 0 {
			t.Fatalf("ReadIntPacked64(%d): %d trailing bits", want, r.BitsLeft())
		}
	}
}

func TestWriteNetGUIDExportsLayout(t *testing.T) {
	exports := []NetGUIDExport{
		{GUID: 3, OuterGUID: 0, Path: "/Script/SpicewoodGAS"},
		{GUID: 5, OuterGUID: 3, Path: "Default__SpicewoodGASGameState"},
	}
	w := NewBitWriter(256)
	WriteNetGUIDExports(w, exports)

	r := NewBitReader(w.Bytes(), w.NumBits())
	// bHasRepLayoutExport = 0
	repFlag, err := r.ReadBit()
	if err != nil || repFlag != 0 {
		t.Fatalf("bHasRepLayoutExport: got %d err=%v", repFlag, err)
	}
	// NumGUIDs = 2
	num, err := r.ReadInt32()
	if err != nil || num != 2 {
		t.Fatalf("NumGUIDs: got %d err=%v", num, err)
	}
	// Entry 0: GUID=3, Flags=0x01, Outer=0 (no flags), Path="/Script/SpicewoodGAS"
	g0, _ := r.ReadIntPacked64()
	f0, _ := r.ReadUint8()
	o0, _ := r.ReadIntPacked64()
	p0, _ := r.ReadFString()
	if g0 != 3 || f0 != ExportFlagHasPath || o0 != 0 || p0 != "/Script/SpicewoodGAS" {
		t.Fatalf("entry 0 mismatch: guid=%d flags=%#x outer=%d path=%q", g0, f0, o0, p0)
	}
	// Entry 1: GUID=5, Flags=0x01, Outer=3 + OuterFlags=0, Path="Default__SpicewoodGASGameState"
	g1, _ := r.ReadIntPacked64()
	f1, _ := r.ReadUint8()
	o1, _ := r.ReadIntPacked64()
	of1, _ := r.ReadUint8()
	p1, _ := r.ReadFString()
	if g1 != 5 || f1 != ExportFlagHasPath || o1 != 3 || of1 != 0 || p1 != "Default__SpicewoodGASGameState" {
		t.Fatalf("entry 1 mismatch: guid=%d flags=%#x outer=%d outerFlags=%#x path=%q", g1, f1, o1, of1, p1)
	}
	if r.BitsLeft() != 0 {
		t.Fatalf("unexpected trailing bits: %d", r.BitsLeft())
	}
}

func TestWriteNewActorHeaderWithLocationAndTail(t *testing.T) {
	w := NewBitWriter(512)
	WriteNewActorHeader(w, NewActorParams{
		ActorGUID:       6,
		ArchetypeGUID:   11,
		LevelGUID:       0,
		HasLocation:     true,
		Location:        Vec3{X: 100.5, Y: -250.25, Z: 300.0},
		ChannelOpenTail: []byte{0},
	})

	r := NewBitReader(w.Bytes(), w.NumBits())
	ag, _ := r.ReadIntPacked64()
	cg, _ := r.ReadIntPacked64()
	lg, _ := r.ReadIntPacked64()
	if ag != 6 || cg != 11 || lg != 0 {
		t.Fatalf("GUIDs mismatch: actor=%d arch=%d level=%d", ag, cg, lg)
	}
	hasLoc, _ := r.ReadBit()
	useQuant, _ := r.ReadBit()
	vecFlags, _ := r.ReadInt(0x80)
	x, _ := r.ReadFloat64()
	y, _ := r.ReadFloat64()
	z, _ := r.ReadFloat64()
	if hasLoc != 1 || useQuant != 1 || vecFlags != 0x40 || x != 100.5 || y != -250.25 || z != 300.0 {
		t.Fatalf("Location mismatch: hasLoc=%d quant=%d flags=%#x vec=(%v,%v,%v)", hasLoc, useQuant, vecFlags, x, y, z)
	}
	hasRot, _ := r.ReadBit()
	hasScale, _ := r.ReadBit()
	hasVel, _ := r.ReadBit()
	netIdx, _ := r.ReadUint8()
	if hasRot != 0 || hasScale != 0 || hasVel != 0 || netIdx != 0 {
		t.Fatalf("tail mismatch: rot=%d scale=%d vel=%d netIdx=%d", hasRot, hasScale, hasVel, netIdx)
	}
	if r.BitsLeft() != 0 {
		t.Fatalf("unexpected trailing bits: %d", r.BitsLeft())
	}
}

func TestRepWriterAndContentBlock(t *testing.T) {
	rw := NewRepWriter()
	rw.WriteBool(RepGameStateReplicatedHasBegun, true)
	rw.WriteRole(RepActorRole, RoleAuthority)
	rw.WriteRole(RepActorRemoteRole, RoleSimulatedProxy)
	rw.WriteObjectGUID(RepGameStateGameModeClass, 7)
	rw.WriteInt32(RepPlayerStatePlayerID, 42)
	rw.WriteFloat32(RepGameStateWorldTimeSeconds, 12.5)
	rw.WriteFloat64(RepGameStateWorldTimeSecondsDbl, 12.5)
	rw.WriteFString(RepPlayerStatePlayerNamePrivate, "Tobagin")
	rw.WriteUniqueNetIDRepl(RepPlayerStateUniqueID, "SPICEWOOD", "uuid-1234")
	repBytes, repBits := rw.Finish()

	// Verify content block wrapper + RepLayout bit-exact decoding.
	cw := NewBitWriter(512)
	WriteActorContentBlock(cw, true, repBytes, repBits)
	cr := NewBitReader(cw.Bytes(), cw.NumBits())
	hasRep, _ := cr.ReadBit()
	isActor, _ := cr.ReadBit()
	payloadBits, _ := cr.ReadIntPacked()
	if hasRep != 1 || isActor != 1 || int(payloadBits) != repBits {
		t.Fatalf("content block header mismatch: hasRep=%d isActor=%d bits=%d want %d", hasRep, isActor, payloadBits, repBits)
	}

	// Read inner RepLayout payload.
	bDoChecksum, _ := cr.ReadBit()
	if bDoChecksum != 0 {
		t.Fatalf("expected bDoChecksum=0, got %d", bDoChecksum)
	}
	// Handle 18 (bool true)
	h, _ := cr.ReadIntPacked()
	bv, _ := cr.ReadBit()
	if h != RepGameStateReplicatedHasBegun || bv != 1 {
		t.Fatalf("bool mismatch: h=%d v=%d", h, bv)
	}
	// Handle 14 (RoleAuthority=3, 3 bits for EngineNetVer > 16)
	h, _ = cr.ReadIntPacked()
	rv, _ := cr.ReadBits(3)
	if h != RepActorRole || rv != uint64(RoleAuthority) {
		t.Fatalf("role mismatch: h=%d v=%d", h, rv)
	}
	// Handle 5 (RoleSimulatedProxy=1, 3 bits for EngineNetVer > 16)
	h, _ = cr.ReadIntPacked()
	rv, _ = cr.ReadBits(3)
	if h != RepActorRemoteRole || rv != uint64(RoleSimulatedProxy) {
		t.Fatalf("remote role mismatch: h=%d v=%d", h, rv)
	}
	// Handle 16 (ObjectGUID=7)
	h, _ = cr.ReadIntPacked()
	og, _ := cr.ReadIntPacked64()
	if h != RepGameStateGameModeClass || og != 7 {
		t.Fatalf("object guid mismatch: h=%d v=%d", h, og)
	}
	// Handle 17 (int32=42)
	h, _ = cr.ReadIntPacked()
	i32, _ := cr.ReadInt32()
	if h != RepPlayerStatePlayerID || i32 != 42 {
		t.Fatalf("int32 mismatch: h=%d v=%d", h, i32)
	}
	// Handle 19 (float32=12.5)
	h, _ = cr.ReadIntPacked()
	u32, _ := cr.ReadUint32()
	if h != RepGameStateWorldTimeSeconds || math.Float32frombits(u32) != 12.5 {
		t.Fatalf("float32 mismatch: h=%d v=%v", h, math.Float32frombits(u32))
	}
	// Handle 20 (float64=12.5)
	h, _ = cr.ReadIntPacked()
	f64, _ := cr.ReadFloat64()
	if h != RepGameStateWorldTimeSecondsDbl || f64 != 12.5 {
		t.Fatalf("float64 mismatch: h=%d v=%v", h, f64)
	}
	// Handle 26 (FString="Tobagin")
	h, _ = cr.ReadIntPacked()
	str, _ := cr.ReadFString()
	if h != RepPlayerStatePlayerNamePrivate || str != "Tobagin" {
		t.Fatalf("fstring mismatch: h=%d v=%q", h, str)
	}
	// Handle 25 (UniqueNetIdRepl)
	h, _ = cr.ReadIntPacked()
	encFlags, _ := cr.ReadUint8()
	ossType, _ := cr.ReadFString()
	uid, _ := cr.ReadFString()
	if h != RepPlayerStateUniqueID || encFlags != 0xF8 || ossType != "SPICEWOOD" || uid != "uuid-1234" {
		t.Fatalf("unique id mismatch: h=%d flags=%#x oss=%q id=%q", h, encFlags, ossType, uid)
	}
	// Terminator handle=0
	h, _ = cr.ReadIntPacked()
	if h != 0 {
		t.Fatalf("expected terminator 0, got %d", h)
	}
	if cr.BitsLeft() != 0 {
		t.Fatalf("unexpected trailing bits: %d", cr.BitsLeft())
	}
}

func TestActorOpenBunchAndSplitRoundTrip(t *testing.T) {
	exports := []NetGUIDExport{
		{GUID: 3, OuterGUID: 0, Path: "/Script/SpicewoodGAS"},
		{GUID: 5, OuterGUID: 3, Path: "Default__SpicewoodGASGameState"},
	}
	rw := NewRepWriter()
	rw.WriteRole(RepActorRole, RoleAuthority)
	rw.WriteRole(RepActorRemoteRole, RoleSimulatedProxy)
	rw.WriteBool(RepGameStateReplicatedHasBegun, true)
	repData, repBits := rw.Finish()

	b := BuildActorOpenBunch(2, 101, exports, NewActorParams{
		ActorGUID:     2,
		ArchetypeGUID: 5,
		LevelGUID:     0,
	}, repData, repBits)

	// Marshal and parse back as a full gameplay UDP packet.
	raw := MarshalGamePacket(PacketHeader{Seq: 50, AckedSeq: 10, History: 1, HistWords: 1}, b)
	hdr, bunches, err := ParseGamePacket(raw)
	if err != nil || len(bunches) != 1 {
		t.Fatalf("ParseGamePacket: bunches=%d err=%v", len(bunches), err)
	}
	if hdr.Seq != 50 || bunches[0].ChIndex != 2 || bunches[0].ChName != "Actor" || !bunches[0].Open || !bunches[0].HasPackageMapExports {
		t.Fatalf("unexpected parsed actor bunch: %+v", bunches[0])
	}
	if bunches[0].DataBits != b.DataBits {
		t.Fatalf("DataBits mismatch: got %d want %d", bunches[0].DataBits, b.DataBits)
	}

	// Verify SplitBunch + PartialAssembler reassembles identically.
	parts := SplitBunch(b, 128)
	if len(parts) < 2 {
		t.Fatalf("expected >=2 partial bunches, got %d", len(parts))
	}
	asm := NewPartialAssembler()
	var merged *Bunch
	for i, p := range parts {
		if p.ChSequence != (101+uint32(i))%MaxChSequence {
			t.Fatalf("part %d ChSequence=%d want %d", i, p.ChSequence, 101+i)
		}
		if m, ok := asm.Push(p); ok {
			merged = m
		}
	}
	if merged == nil || merged.DataBits != b.DataBits {
		t.Fatalf("reassembled bunch mismatch: merged=%+v want bits=%d", merged, b.DataBits)
	}
}
