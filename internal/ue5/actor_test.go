package ue5

import (
	"encoding/hex"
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

func TestDungeonsCharacterChannelOpenTailLayout(t *testing.T) {
	// Empty definitionTag encodes NAME_None (1 + 8 + 64 + 32 = 105 bits).
	noneTail, noneTailBits := BuildDungeonsCharacterChannelOpenTail("")
	if noneTailBits != 105 {
		t.Fatalf("noneTailBits = %d, want 105", noneTailBits)
	}
	nr := NewBitReader(noneTail, noneTailBits)
	if n, err := nr.ReadFName(); err != nil || n != "" {
		t.Fatalf("NAME_None FName mismatch: name=%q err=%v", n, err)
	}
	if v, err := nr.ReadBits(64); err != nil || v != 0 {
		t.Fatalf("NAME_None field_958 mismatch: %#x err=%v", v, err)
	}
	if c, err := nr.ReadInt32(); err != nil || c != 0 || nr.BitsLeft() != 0 {
		t.Fatalf("NAME_None count mismatch: %d err=%v left=%d", c, err, nr.BitsLeft())
	}

	// Non-empty definitionTag ("SW.Player") encodes bHardcoded=0 + FString + int32(0),
	// followed by uint64(0) and int32(0), keeping the Actor RepLayout aligned.
	tail, tailBits := BuildDungeonsCharacterChannelOpenTail("SW.Player")

	heroRep := NewRepWriter()
	heroRep.WriteBool(RepActorReplicateMovement, true)
	heroRep.WriteRole(RepActorRemoteRole, RoleAutonomousProxy)
	heroRep.WriteObjectGUID(RepActorOwner, 6)
	heroRep.WriteRole(RepActorRole, RoleAuthority)
	heroRep.WriteObjectGUID(RepPawnPlayerState, 4)
	heroRep.WriteObjectGUID(RepPawnController, 6)
	heroRep.WriteUint8(RepCharacterReplicatedMovementMode, MoveModeWalking)
	repData, repBits := heroRep.Finish()

	b := BuildActorOpenBunch(7, 1, nil, NewActorParams{
		ActorGUID:           8,
		ArchetypeGUID:       21,
		LevelGUID:           0,
		HasLocation:         true,
		Location:            Vec3{X: -267120, Y: -12790, Z: 6392},
		ChannelOpenTail:     tail,
		ChannelOpenTailBits: tailBits,
	}, repData, repBits)

	r := NewBitReader(b.Data, b.DataBits)
	// SerializeNewActor header
	ag, _ := r.ReadIntPacked64()
	cg, _ := r.ReadIntPacked64()
	lg, _ := r.ReadIntPacked64()
	if ag != 8 || cg != 21 || lg != 0 {
		t.Fatalf("GUIDs mismatch: %d %d %d", ag, cg, lg)
	}
	hasLoc, _ := r.ReadBit()
	useQuant, _ := r.ReadBit()
	loc, err := ReadPackedVector(r, 10.0)
	if err != nil || hasLoc != 1 || useQuant != 1 || loc.X != -267120 || loc.Y != -12790 || loc.Z != 6392 {
		t.Fatalf("Location mismatch: err=%v hasLoc=%d quant=%d loc=%+v", err, hasLoc, useQuant, loc)
	}
	_, _ = r.ReadBit() // rot
	_, _ = r.ReadBit() // scale
	_, _ = r.ReadBit() // vel

	// ADungeonsBaseCharacter::OnActorChannelOpen (0x54abf8c):
	// FName ("SW.Player"), uint64(0), int32(0).
	name, err := r.ReadFName()
	if err != nil || name != "SW.Player" {
		t.Fatalf("OnActorChannelOpen FName mismatch: name=%q err=%v", name, err)
	}
	f958, err := r.ReadBits(64)
	if err != nil || f958 != 0 {
		t.Fatalf("OnActorChannelOpen field_958 mismatch: %#x err=%v", f958, err)
	}
	arrCnt, err := r.ReadInt32()
	if err != nil || arrCnt != 0 {
		t.Fatalf("OnActorChannelOpen TArray count mismatch: %d err=%v", arrCnt, err)
	}

	// Content block header immediately follows (bHasRepLayout=1, bIsActor=1, PayloadBits=repBits).
	hasRep, _ := r.ReadBit()
	isActor, _ := r.ReadBit()
	pBits, _ := r.ReadIntPacked()
	if hasRep != 1 || isActor != 1 || int(pBits) != repBits {
		t.Fatalf("content block header mismatch: hasRep=%d isActor=%d pBits=%d want %d", hasRep, isActor, pBits, repBits)
	}
	// Verify initial RepLayout bDoChecksum=0 + Handle 1 (bReplicateMovement=1) + Handle 5 (RemoteRole=2).
	ck, _ := r.ReadBit()
	h1, _ := r.ReadIntPacked()
	v1, _ := r.ReadBit()
	h5, _ := r.ReadIntPacked()
	v5, _ := r.ReadBits(3)
	if ck != 0 || h1 != RepActorReplicateMovement || v1 != 1 || h5 != RepActorRemoteRole || v5 != uint64(RoleAutonomousProxy) {
		t.Fatalf("RepLayout mismatch: ck=%d h1=%d v1=%d h5=%d v5=%d", ck, h1, v1, h5, v5)
	}
}

func TestRepWriterAndContentBlock(t *testing.T) {
	rw := NewRepWriter()
	rw.WriteRole(RepActorRemoteRole, RoleSimulatedProxy)
	rw.WriteRole(RepActorRole, RoleAuthority)
	rw.WriteObjectGUID(RepGameStateGameModeClass, 7)
	rw.WriteInt32(RepPlayerStatePlayerID, 42)
	rw.WriteBool(RepGameStateReplicatedHasBegun, true)
	rw.WriteFloat32(RepGameStateWorldTimeSeconds, 12.5)
	rw.WriteFloat64(RepGameStateWorldTimeSecondsDbl, 12.5)
	rw.WriteUniqueNetIDRepl(RepPlayerStateUniqueID, "SPICEWOOD", "uuid-1234")
	rw.WriteFString(RepPlayerStatePlayerNamePrivate, "Tobagin")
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
	// Handle 5 (RoleSimulatedProxy=1, 3 bits for EngineNetVer > 16)
	h, _ := cr.ReadIntPacked()
	rv, _ := cr.ReadBits(3)
	if h != RepActorRemoteRole || rv != uint64(RoleSimulatedProxy) {
		t.Fatalf("remote role mismatch: h=%d v=%d", h, rv)
	}
	// Handle 14 (RoleAuthority=3, 3 bits for EngineNetVer > 16)
	h, _ = cr.ReadIntPacked()
	rv, _ = cr.ReadBits(3)
	if h != RepActorRole || rv != uint64(RoleAuthority) {
		t.Fatalf("role mismatch: h=%d v=%d", h, rv)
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
	// Handle 18 (bool true)
	h, _ = cr.ReadIntPacked()
	bv, _ := cr.ReadBit()
	if h != RepGameStateReplicatedHasBegun || bv != 1 {
		t.Fatalf("bool mismatch: h=%d v=%d", h, bv)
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
	// Handle 25 (UniqueNetIdRepl)
	h, _ = cr.ReadIntPacked()
	encFlags, _ := cr.ReadUint8()
	ossType, _ := cr.ReadFString()
	uid, _ := cr.ReadFString()
	if h != RepPlayerStateUniqueID || encFlags != 0xF8 || ossType != "SPICEWOOD" || uid != "uuid-1234" {
		t.Fatalf("unique id mismatch: h=%d flags=%#x oss=%q id=%q", h, encFlags, ossType, uid)
	}
	// Handle 26 (FString="Tobagin")
	h, _ = cr.ReadIntPacked()
	str, _ := cr.ReadFString()
	if h != RepPlayerStatePlayerNamePrivate || str != "Tobagin" {
		t.Fatalf("fstring mismatch: h=%d v=%q", h, str)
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
	rw.WriteRole(RepActorRemoteRole, RoleSimulatedProxy)
	rw.WriteRole(RepActorRole, RoleAuthority)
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

func TestParseRealSwitchV1220PlayerControllerRPCs(t *testing.T) {
	// Real Switch v1.2.2.0 ch=6 blk0: ServerSetNetConnectionSpeed(100000), 48 bits.
	b0, _ := hex.DecodeString("6ba1a0860100")
	rpc0, err := ParseActorRPC(ActorContentBlock{
		HasRepLayout: false,
		IsActor:      true,
		Payload:      b0,
		PayloadBits:  48,
	}, PCMaxNetFieldIndex)
	if err != nil {
		t.Fatalf("ParseActorRPC blk0: %v", err)
	}
	if rpc0.FieldNetIndex != RPCServerSetNetConnectionSpeed || rpc0.ParamBits != 33 {
		t.Fatalf("blk0 mismatch: idx=%d paramBits=%d", rpc0.FieldNetIndex, rpc0.ParamBits)
	}
	r0 := NewBitReader(rpc0.ParamPayload, rpc0.ParamBits)
	has, _ := r0.ReadBit()
	speed, _ := r0.ReadInt32()
	if has != 1 || speed != 100000 || r0.BitsLeft() != 0 {
		t.Fatalf("ServerSetNetConnectionSpeed param mismatch: has=%d speed=%d left=%d", has, speed, r0.BitsLeft())
	}

	// Real Switch v1.2.2.0 ch=6 blk1: ServerShortTimeout(), 15 bits.
	b1, _ := hex.DecodeString("5200")
	rpc1, err := ParseActorRPC(ActorContentBlock{
		HasRepLayout: false,
		IsActor:      true,
		Payload:      b1,
		PayloadBits:  15,
	}, PCMaxNetFieldIndex)
	if err != nil {
		t.Fatalf("ParseActorRPC blk1: %v", err)
	}
	if rpc1.FieldNetIndex != RPCServerShortTimeout || rpc1.ParamBits != 0 {
		t.Fatalf("blk1 mismatch: idx=%d paramBits=%d", rpc1.FieldNetIndex, rpc1.ParamBits)
	}
}

func TestBuildClientRestartBunchRoundTrip(t *testing.T) {
	b := BuildClientRestartBunch(6, 540, 8)
	if !b.Reliable || b.ChIndex != 6 || b.ChSequence != 540 || b.ChName != "Actor" {
		t.Fatalf("unexpected ClientRestart bunch header: %+v", b)
	}
	blocks, err := ParseActorContentBlocks(b.Data, b.DataBits, false)
	if err != nil || len(blocks) != 1 {
		t.Fatalf("ParseActorContentBlocks: len=%d err=%v", len(blocks), err)
	}
	if blocks[0].HasRepLayout || !blocks[0].IsActor {
		t.Fatalf("unexpected content block flags: %+v", blocks[0])
	}
	rpc, err := ParseActorRPC(blocks[0], PCMaxNetFieldIndex)
	if err != nil {
		t.Fatalf("ParseActorRPC: %v", err)
	}
	if rpc.FieldNetIndex != RPCClientRestart {
		t.Fatalf("FieldNetIndex: got %d want %d", rpc.FieldNetIndex, RPCClientRestart)
	}
	r := NewBitReader(rpc.ParamPayload, rpc.ParamBits)
	has, _ := r.ReadBit()
	pawnGUID, _ := r.ReadIntPacked64()
	if has != 1 || pawnGUID != 8 || r.BitsLeft() != 0 {
		t.Fatalf("ClientRestart param mismatch: has=%d pawnGUID=%d left=%d", has, pawnGUID, r.BitsLeft())
	}
}

func TestSubobjectMinimalReplicationTagCountMapLayout(t *testing.T) {
	rw := NewRepWriter()
	rw.WriteMinimalReplicationTagCountMap(RepASCReplicatedLooseTags, []string{"SW.State.TransitionScreenRequested"})
	repData, repBits := rw.Finish()

	b := BuildSubobjectUpdateBunch(7, 541, []NetGUIDExport{{
		GUID:      101,
		OuterGUID: 8,
		Path:      "AbilitySystem",
	}}, 101, repData, repBits)

	if !b.Reliable || !b.HasPackageMapExports || b.ChIndex != 7 {
		t.Fatalf("unexpected subobject bunch header: %+v", b)
	}
	r := NewBitReader(b.Data, b.DataBits)
	// Skip NetGUID export (1 entry: 101 -> Outer 8 -> "AbilitySystem").
	bRepExp, _ := r.ReadBit()
	numExp, _ := r.ReadInt32()
	g, _ := r.ReadIntPacked64()
	f, _ := r.ReadUint8()
	o, _ := r.ReadIntPacked64()
	of, _ := r.ReadUint8()
	p, _ := r.ReadFString()
	if bRepExp != 0 || numExp != 1 || g != 101 || f != ExportFlagHasPath || o != 8 || of != 0 || p != "AbilitySystem" {
		t.Fatalf("subobject export mismatch: g=%d f=%#x o=%d of=%#x p=%q", g, f, o, of, p)
	}
	// Content block header (0x2b23f8c): bHasRepLayout=1, bIsActor=0, SubObjectGUID=101, bStablyNamed=1, PayloadBits.
	hasRep, _ := r.ReadBit()
	isActor, _ := r.ReadBit()
	subGUID, _ := r.ReadIntPacked64()
	stablyNamed, _ := r.ReadBit()
	payBits, _ := r.ReadIntPacked()
	if hasRep != 1 || isActor != 0 || subGUID != 101 || stablyNamed != 1 || int(payBits) != repBits {
		t.Fatalf("subobject content block mismatch: hasRep=%d isActor=%d subGUID=%d stably=%d bits=%d want %d",
			hasRep, isActor, subGUID, stablyNamed, payBits, repBits)
	}
	// Inner RepLayout payload: bDoChecksum=0, handle=16 (after UGameplayTasksComponent::SimulatedTasks=3),
	// 10-bit count=1, bFast=0, bDyn=0, bHardcoded=0, FString, int32(0), handle=0.
	chk, _ := r.ReadBit()
	h, _ := r.ReadIntPacked()
	cnt, _ := r.ReadBits(MinimalReplicationTagCountBits)
	fast, _ := r.ReadBit()
	dyn, _ := r.ReadBit()
	hard, _ := r.ReadBit()
	tag, _ := r.ReadFString()
	num, _ := r.ReadInt32()
	term, _ := r.ReadIntPacked()
	if chk != 0 || h != 16 || cnt != 1 || fast != 0 || dyn != 0 || hard != 0 ||
		tag != "SW.State.TransitionScreenRequested" || num != 0 || term != 0 || r.BitsLeft() != 0 {
		t.Fatalf("tag count map mismatch: chk=%d h=%d cnt=%d fast=%d dyn=%d hard=%d tag=%q num=%d term=%d left=%d",
			chk, h, cnt, fast, dyn, hard, tag, num, term, r.BitsLeft())
	}
}

func TestParseRealSwitchV1220TransitionScreenSubobjectRPC(t *testing.T) {
	// Real Switch v1.2.2.0 ch=7 chSeq=230 (245 bits): inline-exported unmapped
	// stably-named subobject "TransitionScreen" (GUID=1, Flags=0x05, Outer=8,
	// Checksum=0x20d38905) invoking ServerSetAllInitialTransitionsCompleted(true).
	raw, _ := hex.DecodeString("0814404400000050c985b9cda5d1a5bdb94d8dc99595b90114244e83582c10")
	blocks, err := ParseActorContentBlocks(raw, 245, false)
	if err != nil {
		t.Fatalf("ParseActorContentBlocks: %v", err)
	}
	if len(blocks) != 1 {
		t.Fatalf("expected 1 block, got %d", len(blocks))
	}
	blk := blocks[0]
	if blk.HasRepLayout || blk.IsActor || blk.SubobjectGUID != 1 || blk.SubobjectOuterGUID != 8 ||
		blk.SubobjectPath != "TransitionScreen" || blk.PayloadBits != 11 {
		t.Fatalf("unexpected subobject block: %+v", blk)
	}
}

func TestParseRealSwitchV1220HeroMenuRPCs(t *testing.T) {
	// Live Switch v1.2.2.0 ch=7 Hero RPCs: Server_PlayerInMenu (0x34) and
	// Server_PlayerOutMenu (0x36), 14-bit blocks (6-bit FieldNetIndex + 8-bit ParamBits=0).
	for _, tc := range []struct {
		hexStr  string
		wantIdx uint32
	}{
		{"3400", RPCHeroServerPlayerInMenu},
		{"3600", RPCHeroServerPlayerOutMenu},
	} {
		raw, _ := hex.DecodeString(tc.hexStr)
		rpc, err := ParseActorRPC(ActorContentBlock{
			HasRepLayout: false,
			IsActor:      true,
			Payload:      raw,
			PayloadBits:  14,
		}, HeroMaxNetFieldIndex)
		if err != nil {
			t.Fatalf("ParseActorRPC(%s): %v", tc.hexStr, err)
		}
		if rpc.FieldNetIndex != tc.wantIdx || rpc.ParamBits != 0 {
			t.Fatalf("ParseActorRPC(%s): got idx=%d paramBits=%d want idx=%d", tc.hexStr, rpc.FieldNetIndex, rpc.ParamBits, tc.wantIdx)
		}
	}
}

func TestReadPackedVectorQuantizedAndLWC(t *testing.T) {
	// Full LWC float64 path (Flags=0x40 -> Bits=0, bUseDoubles=1).
	w := NewBitWriter(256)
	WritePackedVectorLWC(w, Vec3{X: -267120.5, Y: -12790.25, Z: 6292.0})
	r := NewBitReader(w.Bytes(), w.NumBits())
	got, err := ReadPackedVector(r, 100.0)
	if err != nil {
		t.Fatalf("ReadPackedVector LWC: %v", err)
	}
	if got.X != -267120.5 || got.Y != -12790.25 || got.Z != 6292.0 || r.BitsLeft() != 0 {
		t.Fatalf("ReadPackedVector LWC mismatch: got=%+v left=%d", got, r.BitsLeft())
	}

	// Quantized signed integer path (scale=100, Bits=26, Flags=26|0x40=0x5a).
	w2 := NewBitWriter(128)
	w2.WriteInt(0x40|26, 0x80)
	// X=-26712000 (int64 two's complement 26-bit), Y=-1279000, Z=629200
	qx, qy, qz := int64(-26712000), int64(-1279000), int64(629200)
	w2.WriteBits(uint64(qx)&((1<<26)-1), 26)
	w2.WriteBits(uint64(qy)&((1<<26)-1), 26)
	w2.WriteBits(uint64(qz)&((1<<26)-1), 26)
	r2 := NewBitReader(w2.Bytes(), w2.NumBits())
	got2, err := ReadPackedVector(r2, 100.0)
	if err != nil {
		t.Fatalf("ReadPackedVector quantized: %v", err)
	}
	if math.Abs(got2.X+267120.0) > 0.02 || math.Abs(got2.Y+12790.0) > 0.02 || math.Abs(got2.Z-6292.0) > 0.02 {
		t.Fatalf("ReadPackedVector quantized mismatch: got=%+v", got2)
	}
}

func TestWriteRepMovementAndParseServerMovePacked(t *testing.T) {
	// 1. RepMovement round-trip check against FRepMovement::NetSerialize (0x2bb73d0).
	rw := NewRepWriter()
	rw.WriteRepMovement(RepActorReplicatedMovement, RepMovement{
		Location:       Vec3{X: -267120, Y: -12790, Z: 6292},
		LinearVelocity: Vec3{X: 350, Y: -120, Z: 0},
		Rotation:       Rotator{Pitch: 0, Yaw: 130, Roll: 0},
	})
	rw.WriteUint8(RepCharacterReplicatedMovementMode, MoveModeWalking)
	repBytes, repBits := rw.Finish()

	r := NewBitReader(repBytes, repBits)
	chk, _ := r.ReadBit()
	h, _ := r.ReadIntPacked()
	flags, _ := r.ReadBits(4)
	loc, err := ReadPackedVector(r, 1.0)
	if err != nil {
		t.Fatalf("ReadPackedVector loc: %v", err)
	}
	pNZ, _ := r.ReadBit()
	yNZ, _ := r.ReadBit()
	yByte, _ := r.ReadUint8()
	rNZ, _ := r.ReadBit()
	vel, err := ReadPackedVector(r, 1.0)
	if err != nil {
		t.Fatalf("ReadPackedVector vel: %v", err)
	}
	bRepAcc, _ := r.ReadBit()
	hMode, _ := r.ReadIntPacked()
	mode, _ := r.ReadUint8()
	term, _ := r.ReadIntPacked()
	if chk != 0 || h != RepActorReplicatedMovement || flags != 0 ||
		loc.X != -267120 || loc.Y != -12790 || loc.Z != 6292 ||
		pNZ != 0 || yNZ != 1 || yByte == 0 || rNZ != 0 ||
		vel.X != 350 || vel.Y != -120 || vel.Z != 0 ||
		bRepAcc != 0 || hMode != RepCharacterReplicatedMovementMode || mode != MoveModeWalking ||
		term != 0 || r.BitsLeft() != 0 {
		t.Fatalf("RepMovement layout mismatch: chk=%d h=%d flags=%d loc=%+v yByte=%d vel=%+v acc=%d hMode=%d mode=%d term=%d left=%d",
			chk, h, flags, loc, yByte, vel, bRepAcc, hMode, mode, term, r.BitsLeft())
	}

	// 2. Build a synthetic FCharacterServerMovePackedBits matching 0x26c3504 + 0x29e3dbc
	// and verify ParseServerMovePacked decodes Location, Acceleration, Rotation, and MovementMode.
	inner := NewBitWriter(512)
	inner.WriteUint32(math.Float32bits(14.25)) // TimeStamp
	WritePackedVectorLWC(inner, Vec3{X: 500, Y: 0, Z: 0})
	WritePackedVectorLWC(inner, Vec3{X: -266950.5, Y: -12710.25, Z: 6292.0})
	// ControlRotation (SerializeCompressedShort): Pitch=0, Yaw=90 (16384), Roll=0
	inner.WriteBit(0)
	inner.WriteBit(1)
	inner.WriteUint16(16384)
	inner.WriteBit(0)
	// CompressedMoveFlags = 0, MovementBase = nil, MovementBaseBoneName = None, MovementMode = MOVE_Walking (0 bit)
	inner.WriteBit(0)
	inner.WriteBit(0)
	inner.WriteBit(0)
	inner.WriteBit(0)

	param := NewBitWriter(512)
	param.WriteBit(1) // bHasParam = 1
	param.WriteIntPacked(uint32(inner.NumBits()))
	writePayloadBits(param, inner.Bytes(), inner.NumBits())

	mv, err := ParseServerMovePacked(param.Bytes(), param.NumBits())
	if err != nil {
		t.Fatalf("ParseServerMovePacked: %v", err)
	}
	if mv.TimeStamp != 14.25 || mv.Location.X != -266950.5 || mv.Location.Y != -12710.25 || mv.Location.Z != 6292.0 ||
		math.Abs(mv.ControlRotation.Yaw-90.0) > 0.01 || mv.MovementMode != MoveModeWalking {
		t.Fatalf("ParseServerMovePacked mismatch: %+v", mv)
	}

	// 3. BuildClientAckGoodMoveBunch round-trip.
	ackB := BuildClientAckGoodMoveBunch(7, 14.25)
	if ackB.Reliable || ackB.ChIndex != 7 {
		t.Fatalf("unexpected ClientAckGoodMove bunch: %+v", ackB)
	}
	blks, err := ParseActorContentBlocks(ackB.Data, ackB.DataBits, false)
	if err != nil || len(blks) != 1 {
		t.Fatalf("ParseActorContentBlocks(ack): len=%d err=%v", len(blks), err)
	}
	rpc, err := ParseActorRPC(blks[0], HeroMaxNetFieldIndex)
	if err != nil || rpc.FieldNetIndex != RPCHeroClientAckGoodMove {
		t.Fatalf("ParseActorRPC(ack): rpc=%+v err=%v", rpc, err)
	}
	ar := NewBitReader(rpc.ParamPayload, rpc.ParamBits)
	has, _ := ar.ReadBit()
	tsRaw, _ := ar.ReadUint32()
	if has != 1 || math.Float32frombits(tsRaw) != 14.25 {
		t.Fatalf("ClientAckGoodMove param mismatch: has=%d ts=%v", has, math.Float32frombits(tsRaw))
	}

	// 4. BuildClientMoveResponsePackedBunch round-trip (goodMove=false, MoveModeFlying).
	corrB := BuildClientMoveResponsePackedBunch(7, 14.25, false, Vec3{X: -267120, Y: -12790, Z: 6392}, Vec3{}, MoveModeFlying)
	if corrB.Reliable || corrB.ChIndex != 7 {
		t.Fatalf("unexpected ClientMoveResponsePacked bunch: %+v", corrB)
	}
	cblks, err := ParseActorContentBlocks(corrB.Data, corrB.DataBits, false)
	if err != nil || len(cblks) != 1 {
		t.Fatalf("ParseActorContentBlocks(corr): len=%d err=%v", len(cblks), err)
	}
	crpc, err := ParseActorRPC(cblks[0], HeroMaxNetFieldIndex)
	if err != nil || crpc.FieldNetIndex != RPCHeroClientMoveResponsePacked {
		t.Fatalf("ParseActorRPC(corr): rpc=%+v err=%v", crpc, err)
	}
	cr := NewBitReader(crpc.ParamPayload, crpc.ParamBits)
	chas, _ := cr.ReadBit()
	innerBits, _ := cr.ReadIntPacked()
	if chas != 1 || innerBits != 435 {
		t.Fatalf("ClientMoveResponsePacked outer mismatch: has=%d innerBits=%d", chas, innerBits)
	}
	bGood, _ := cr.ReadBit()
	cts, _ := cr.ReadUint32()
	bBase, _ := cr.ReadBit()
	bRot, _ := cr.ReadBit()
	bRM1, _ := cr.ReadBit()
	bRM2, _ := cr.ReadBit()
	lx, _ := cr.ReadUint64()
	ly, _ := cr.ReadUint64()
	lz, _ := cr.ReadUint64()
	vx, _ := cr.ReadUint64()
	vy, _ := cr.ReadUint64()
	vz, _ := cr.ReadUint64()
	bAng, _ := cr.ReadBit()
	bBaseObj, _ := cr.ReadBit()
	bBaseBone, _ := cr.ReadBit()
	bHasMode, _ := cr.ReadBit()
	gotMode, _ := cr.ReadUint8()
	bRel, _ := cr.ReadBit()
	bSrvBase, _ := cr.ReadBit()
	if bGood != 0 || math.Float32frombits(cts) != 14.25 ||
		bBase != 0 || bRot != 0 || bRM1 != 0 || bRM2 != 0 ||
		math.Float64frombits(lx) != -267120 || math.Float64frombits(ly) != -12790 || math.Float64frombits(lz) != 6392 ||
		math.Float64frombits(vx) != 0 || math.Float64frombits(vy) != 0 || math.Float64frombits(vz) != 0 ||
		bAng != 0 || bBaseObj != 0 || bBaseBone != 0 ||
		bHasMode != 1 || gotMode != MoveModeFlying || bRel != 0 || bSrvBase != 0 || cr.BitsLeft() != 0 {
		t.Fatalf("ClientMoveResponsePacked inner mismatch: bGood=%d ts=%v loc=(%v,%v,%v) mode=%d left=%d",
			bGood, math.Float32frombits(cts), math.Float64frombits(lx), math.Float64frombits(ly), math.Float64frombits(lz), gotMode, cr.BitsLeft())
	}
}

func TestDynamicSubobjectAndATRMovementLayout(t *testing.T) {
	atr := NewRepWriter()
	atr.WriteGameplayAttributeData(RepATRMovementSpeedBase, 700.0, 700.0)
	atr.WriteGameplayAttributeData(RepATRMovementSpeedMultBase, 1.0, 1.0)
	atrData, atrBits := atr.Finish()

	asc := NewRepWriter()
	asc.WriteObjectGUID(RepASCOwnerActor, 8)
	asc.WriteObjectArray(RepASCSpawnedAttributes, []uint64{10})
	ascData, ascBits := asc.Finish()

	b := BuildDynamicSubobjectBunch(7, 50, []NetGUIDExport{
		{GUID: 23, OuterGUID: 3, Path: "ATR_Movement"},
		{GUID: 101, OuterGUID: 8, Path: "AbilitySystem"},
	}, 10, 23, atrData, atrBits, 101, ascData, ascBits)

	if !b.Reliable || !b.HasPackageMapExports || b.ChIndex != 7 || b.ChSequence != 50 {
		t.Fatalf("unexpected dynamic subobject bunch header: %+v", b)
	}

	r := NewBitReader(b.Data, b.DataBits)
	// Skip NetGUID exports (2 entries).
	bRepExp, _ := r.ReadBit()
	numExp, _ := r.ReadInt32()
	if bRepExp != 0 || numExp != 2 {
		t.Fatalf("export header mismatch: repExp=%d num=%d", bRepExp, numExp)
	}
	for i := 0; i < 2; i++ {
		_, _ = r.ReadIntPacked64()
		_, _ = r.ReadUint8()
		_, _ = r.ReadIntPacked64()
		_, _ = r.ReadUint8()
		_, _ = r.ReadFString()
	}

	// Content block 1: dynamic subobject ATR_Movement (GUID=10, Class=23, OuterIsActor=1).
	hasRep, _ := r.ReadBit()
	isActor, _ := r.ReadBit()
	subGUID, _ := r.ReadIntPacked64()
	stablyNamed, _ := r.ReadBit()
	delSub, _ := r.ReadBit()
	clsGUID, _ := r.ReadIntPacked64()
	outerIsActor, _ := r.ReadBit()
	pBits, _ := r.ReadIntPacked()
	if hasRep != 1 || isActor != 0 || subGUID != 10 || stablyNamed != 0 || delSub != 0 || clsGUID != 23 || outerIsActor != 1 || int(pBits) != atrBits {
		t.Fatalf("block 1 header mismatch: hasRep=%d isActor=%d sub=%d stable=%d del=%d cls=%d outerAct=%d bits=%d want=%d",
			hasRep, isActor, subGUID, stablyNamed, delSub, clsGUID, outerIsActor, pBits, atrBits)
	}
	// Verify ATR_Movement RepLayout payload (MovementSpeed=700, MovementSpeedMultiplier=1).
	chk, _ := r.ReadBit()
	h1, _ := r.ReadIntPacked()
	v1, _ := r.ReadUint32()
	h2, _ := r.ReadIntPacked()
	v2, _ := r.ReadUint32()
	h3, _ := r.ReadIntPacked()
	v3, _ := r.ReadUint32()
	h4, _ := r.ReadIntPacked()
	v4, _ := r.ReadUint32()
	term1, _ := r.ReadIntPacked()
	if chk != 0 || h1 != 1 || math.Float32frombits(v1) != 700.0 ||
		h2 != 2 || math.Float32frombits(v2) != 700.0 ||
		h3 != 3 || math.Float32frombits(v3) != 1.0 ||
		h4 != 4 || math.Float32frombits(v4) != 1.0 || term1 != 0 {
		t.Fatalf("ATR_Movement payload mismatch: chk=%d h=(%d,%d,%d,%d) term=%d", chk, h1, h2, h3, h4, term1)
	}

	// Content block 2: stably-named AbilitySystem (GUID=101, SpawnedAttributes=[10]).
	hasRep2, _ := r.ReadBit()
	isActor2, _ := r.ReadBit()
	subGUID2, _ := r.ReadIntPacked64()
	stablyNamed2, _ := r.ReadBit()
	pBits2, _ := r.ReadIntPacked()
	if hasRep2 != 1 || isActor2 != 0 || subGUID2 != 101 || stablyNamed2 != 1 || int(pBits2) != ascBits {
		t.Fatalf("block 2 header mismatch: hasRep=%d isActor=%d sub=%d stable=%d bits=%d want=%d",
			hasRep2, isActor2, subGUID2, stablyNamed2, pBits2, ascBits)
	}
	chk2, _ := r.ReadBit()
	ho, _ := r.ReadIntPacked()
	og, _ := r.ReadIntPacked64()
	ha, _ := r.ReadIntPacked()
	arrLen, _ := r.ReadUint16()
	idx1, _ := r.ReadIntPacked()
	el1, _ := r.ReadIntPacked64()
	arrTerm, _ := r.ReadIntPacked()
	term2, _ := r.ReadIntPacked()
	if chk2 != 0 || ho != RepASCOwnerActor || og != 8 ||
		ha != RepASCSpawnedAttributes || arrLen != 1 || idx1 != 1 || el1 != 10 ||
		arrTerm != 0 || term2 != 0 || r.BitsLeft() != 0 {
		t.Fatalf("AbilitySystem SpawnedAttributes mismatch: chk=%d ho=%d og=%d ha=%d len=%d idx=%d el=%d arrTerm=%d term=%d left=%d",
			chk2, ho, og, ha, arrLen, idx1, el1, arrTerm, term2, r.BitsLeft())
	}
}

func TestActivatableAbilitiesAndASCActivationRPC(t *testing.T) {
	// 1. ActivatableAbilities FastArray delta payload + CustomDelta subobject bunch.
	delta, deltaBits := BuildActivatableAbilitiesDeltaPayload(1, []GameplayAbilitySpec{
		{
			Handle:             1,
			AbilityCDOGUID:     31,
			Level:              1,
			InputID:            -1,
			SourceObjectGUID:   8,
			DynamicAbilityTags: []string{"SW.Input.DodgeForward", "SW.AbilityCallsign.ForwardRoll"},
		},
	})
	b := BuildSubobjectFieldBunch(7, 10, nil, 101, FieldASCActivatableAbilities, ASCMaxNetFieldIndex, delta, deltaBits)
	if !b.Reliable || b.ChIndex != 7 || b.ChSequence != 10 {
		t.Fatalf("unexpected subobject field bunch: %+v", b)
	}
	r := NewBitReader(delta, deltaBits)
	supportsDelta, _ := r.ReadBit()
	repKey, _ := r.ReadInt32()
	baseKey, _ := r.ReadInt32()
	numDel, _ := r.ReadInt32()
	numChg, _ := r.ReadInt32()
	elemID, _ := r.ReadInt32()
	if supportsDelta != 0 || repKey != 1 || baseKey != -1 || numDel != 0 || numChg != 1 || elemID != 1 {
		t.Fatalf("FastArray header mismatch: supportsDelta=%d rep=%d base=%d del=%d chg=%d id=%d", supportsDelta, repKey, baseKey, numDel, numChg, elemID)
	}
	// Path B (NetSerializeStruct 0x2b32e10 -> 0x30e55a0): flat sequential fields.
	gotHandle, _ := r.ReadInt32()
	gotAbility, _ := r.ReadIntPacked64()
	gotLevel, _ := r.ReadInt32()
	gotInputID, _ := r.ReadInt32()
	gotSource, _ := r.ReadIntPacked64()
	if gotHandle != 1 || gotAbility != 31 || gotLevel != 1 || gotInputID != -1 || gotSource != 8 {
		t.Fatalf("AbilitySpec flat fields mismatch: h=%d ab=%d lvl=%d in=%d src=%d", gotHandle, gotAbility, gotLevel, gotInputID, gotSource)
	}

	// 2. ServerTryActivateAbility -> ClientActivateAbilitySucceed round-trip.
	pw := NewBitWriter(128)
	pw.WriteBit(1)
	pw.WriteInt32(4) // Handle = 4 (GA_Roll)
	pw.WriteBit(1)   // InputPressed = true
	pw.WriteBit(1)   // PredictionKey present
	WritePredictionKey(pw, PredictionKey{Current: 42, IsServerInitiated: false})

	gotH, gotPressed, gotPK, err := ParseServerTryActivateAbility(pw.Bytes(), pw.NumBits())
	if err != nil {
		t.Fatalf("ParseServerTryActivateAbility: %v", err)
	}
	if gotH != 4 || !gotPressed || gotPK.Current != 42 || gotPK.IsServerInitiated {
		t.Fatalf("ServerTryActivateAbility mismatch: h=%d pressed=%v pk=%+v", gotH, gotPressed, gotPK)
	}

	ack := BuildASCClientActivateAbilitySucceedBunch(7, 11, 101, gotH, gotPK)
	if !ack.Reliable || ack.ChIndex != 7 || ack.ChSequence != 11 {
		t.Fatalf("unexpected ClientActivateAbilitySucceed bunch: %+v", ack)
	}

	// 3. ClientEndAbility round-trip check (FieldNetIndex=21, FGameplayAbilitySpecHandle + FGameplayAbilityActivationInfo).
	endB := BuildASCClientEndAbilityBunch(7, 12, 1001, 14, PredictionKey{Current: 3})
	if !endB.Reliable || endB.ChIndex != 7 || endB.ChSequence != 12 {
		t.Fatalf("unexpected ClientEndAbility bunch: %+v", endB)
	}
	er := NewBitReader(endB.Data, endB.DataBits)
	hasRep, _ := er.ReadBit()
	isAct, _ := er.ReadBit()
	subG, _ := er.ReadIntPacked64()
	stably, _ := er.ReadBit()
	blkBits, _ := er.ReadIntPacked()
	fIdx, _ := er.ReadInt(ASCMaxNetFieldIndex)
	pBits, _ := er.ReadIntPacked()
	p0Has, _ := er.ReadBit()
	p0H, _ := er.ReadInt32()
	p1Has, _ := er.ReadBit()
	actMode, _ := er.ReadBits(3)
	canEnd, _ := er.ReadBit()
	endPK, err := ReadPredictionKey(er)
	if err != nil || hasRep != 0 || isAct != 0 || subG != 1001 || stably != 1 || blkBits == 0 ||
		fIdx != RPCASCClientEndAbility || pBits == 0 || p0Has != 1 || p0H != 14 ||
		p1Has != 1 || actMode != 3 || canEnd != 0 || endPK.Current != 3 || er.BitsLeft() != 0 {
		t.Fatalf("ClientEndAbility layout mismatch: fIdx=%d h=%d mode=%d canEnd=%d pk=%+v left=%d err=%v",
			fIdx, p0H, actMode, canEnd, endPK, er.BitsLeft(), err)
	}
}

func TestInventoryManagerDynamicSubobjectWithCustomDelta(t *testing.T) {
	invRep := NewRepWriter()
	invRep.WriteBool(RepComponentIsActive, true)
	invRep.WriteBool(RepComponentReplicates, true)
	invRepData, invRepBits := invRep.Finish()

	delta, deltaBits := BuildInventoryReplicatedItemsDeltaPayload(1, []InventorySlotEntry{{
		SlotTag:      "SW.ItemSlot.Equipment.MeleeWeapon",
		AllowedTypes: []string{"SW.Item.Property.MeleeWeapon"},
		Items: []InventoryEntry{{
			ItemData: ItemData{
				TypeTag:        "SW.Item.Sword",
				SessionUID:     1001,
				OwningPlayerID: 1,
				RarityTag:      "SW.Rarity.Common",
				ItemPower:      12.0,
				Level:          1,
			},
			StackCount:   1,
			EquippedSlot: "SW.ItemSlot.Equipment.MeleeWeapon",
		}},
	}})
	// Verify FItemData.ItemPower encodes as IEEE 754 float32 (0x41400000 for 12.0).
	iw := NewBitWriter(256)
	WriteItemData(iw, ItemData{
		TypeTag:        "SW.Item.Sword",
		SessionUID:     1001,
		OwningPlayerID: 1,
		RarityTag:      "SW.Rarity.Common",
		ItemPower:      12.0,
		Level:          1,
	})
	ir := NewBitReader(iw.Bytes(), iw.NumBits())
	_, _ = ir.ReadBits(2) // TypeTag flags
	_, _ = ir.ReadFName()
	uid, _ := ir.ReadUint64()
	hasOwn, _ := ir.ReadBit()
	ownID, _ := ir.ReadInt32()
	_, _ = ir.ReadBits(2) // RarityTag flags
	_, _ = ir.ReadFName()
	effNum, _ := ir.ReadIntPacked()
	rerolls, _ := ir.ReadUint8()
	basePow, _ := ir.ReadUint32()
	curPow, _ := ir.ReadUint32()
	if uid != 1001 || hasOwn != 1 || ownID != 1 || effNum != 0 || rerolls != 0 ||
		math.Float32frombits(basePow) != 12.0 || math.Float32frombits(curPow) != 12.0 {
		t.Fatalf("FItemData float32 ItemPower mismatch: uid=%d own=%d/%d eff=%d rer=%d base=%v cur=%v",
			uid, hasOwn, ownID, effNum, rerolls, math.Float32frombits(basePow), math.Float32frombits(curPow))
	}
	b := BuildDynamicSubobjectWithCustomDeltaBunch(7, 12, []NetGUIDExport{
		{GUID: 25, OuterGUID: 0, Path: "/Script/InventorySystem"},
		{GUID: 27, OuterGUID: 25, Path: "InventoryManagerComponent"},
	}, 10, 27, invRepData, invRepBits, FieldInventoryReplicatedItems, InventoryMaxNetFieldIndex, delta, deltaBits)
	if !b.Reliable || !b.HasPackageMapExports || b.ChIndex != 7 || b.DataBits <= 0 {
		t.Fatalf("unexpected inventory bunch: %+v", b)
	}
	fb := BuildDynamicSubobjectFieldBunch(7, 13, nil, 10, 27, FieldInventoryReplicatedItems, InventoryMaxNetFieldIndex, delta, deltaBits)
	if !fb.Reliable || fb.HasPackageMapExports || fb.ChIndex != 7 || fb.ChSequence != 13 || fb.DataBits <= 0 {
		t.Fatalf("unexpected dynamic subobject field bunch: %+v", fb)
	}
	ob := BuildActorOpenWithDynamicSubobjectDeltaBunch(7, 1, nil, NewActorParams{
		ActorGUID:     8,
		ArchetypeGUID: 21,
		HasLocation:   true,
		Location:      Vec3{X: -267120, Y: -12790, Z: 6392},
	}, invRepData, invRepBits, 10, 27, invRepData, invRepBits, FieldInventoryReplicatedItems, InventoryMaxNetFieldIndex, delta, deltaBits)
	if !ob.Control || !ob.Open || !ob.Reliable || ob.HasPackageMapExports || ob.ChIndex != 7 || ob.DataBits <= fb.DataBits {
		t.Fatalf("unexpected actor open with dynamic subobject delta bunch: %+v", ob)
	}
	r := NewBitReader(delta, deltaBits)
	supportsDelta, _ := r.ReadBit()
	repKey, _ := r.ReadInt32()
	baseKey, _ := r.ReadInt32()
	numDel, _ := r.ReadInt32()
	numChg, _ := r.ReadInt32()
	if supportsDelta != 0 || repKey != 1 || baseKey != -1 || numDel != 0 || numChg != 1 {
		t.Fatalf("Inventory FastArray header mismatch: supportsDelta=%d rep=%d base=%d del=%d chg=%d", supportsDelta, repKey, baseKey, numDel, numChg)
	}
}

func TestRepWriterEnforcesAscendingHandles(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("expected panic on out-of-order RepWriter handle")
		}
	}()
	rw := NewRepWriter()
	rw.WriteUint8(RepCharacterReplicatedMovementMode, MoveModeWalking)
	rw.WriteRepMovement(RepActorReplicatedMovement, RepMovement{})
}

func TestParseServerTryActivateAbilityWithEventData(t *testing.T) {
	// 1. Live Switch v1.2.2.0 311-bit GA_ItemEquip (handle=14, AXE SessionUID=1005)
	// capture with NumGameplayTagNodes=18426 (15-bit TagNetIndex).
	liveHex, _ := hex.DecodeString("1d0000006c0060f30d0400008082652400000000808080f60100000000000080ffffff7f8a0800")
	lh, lpressed, lpk, lev, lerr := ParseServerTryActivateAbilityWithEventData(liveHex, 311, 18426)
	if lerr != nil {
		t.Fatalf("live GA_ItemEquip parse error: %v", lerr)
	}
	if lh != 14 || lpressed || lpk.Current != 3 || lev.EventTagNetIndex != 7142 ||
		lev.InstigatorGUID != 8 || len(lev.TargetTagIndices) != 1 || lev.TargetTagIndices[0] != 9317 ||
		lev.TargetDataUnique != 0 || lev.TargetDataNum != 1 || lev.TargetDataStruct != 1 || lev.SessionUID != 1005 {
		t.Fatalf("live GA_ItemEquip mismatch: h=%d pressed=%v pk=%+v ev=%+v", lh, lpressed, lpk, lev)
	}

	// 2. Synthetic round-trip with FName TargetTags.
	w := NewBitWriter(512)
	// Param 0: Handle = 14 (GA_ItemEquip)
	w.WriteBit(1)
	w.WriteInt32(14)
	// Param 1: InputPressed = false
	w.WriteBit(0)
	// Param 2: PredictionKey = 3
	w.WriteBit(1)
	WritePredictionKey(w, PredictionKey{Current: 3})
	// Param 3: FGameplayEventData (single top-level bHasData=1 + 10 flat fields)
	w.WriteBit(1)
	// [0] EventTag (FastReplication=1, 13-bit NetIndex = 412)
	w.WriteBit(1)
	w.WriteBits(412, 13)
	// [1..4] Instigator=8, Target=0, OptionalObject=0, OptionalObject2=0
	w.WriteIntPacked64(8)
	w.WriteIntPacked64(0)
	w.WriteIntPacked64(0)
	w.WriteIntPacked64(0)
	// [5] ContextHandle bValid=0
	w.WriteBit(0)
	// [6] InstigatorTags bEmpty=1
	w.WriteBit(1)
	// [7] TargetTags (1 tag, FName)
	w.WriteGameplayTagContainer([]string{"SW.ItemSlot.Equipment.MeleeWeapon"})
	// [8] EventMagnitude = 0.0f
	w.WriteUint32(0)
	// [9] TargetData (UniqueId=0, DataNum=1, StructIdx=1, SessionUID=1005)
	w.WriteUint8(0)
	w.WriteUint8(1)
	w.WriteUint8(1)
	w.WriteUint64(1005)

	handle, pressed, pk, ev, err := ParseServerTryActivateAbilityWithEventData(w.Bytes(), w.NumBits(), 5000)
	if err != nil {
		t.Fatalf("ParseServerTryActivateAbilityWithEventData error: %v", err)
	}
	if handle != 14 || pressed || pk.Current != 3 {
		t.Fatalf("header mismatch: handle=%d pressed=%v pk=%+v", handle, pressed, pk)
	}
	if ev.EventTagNetIndex != 412 || ev.InstigatorGUID != 8 || len(ev.TargetTags) != 1 ||
		ev.TargetTags[0] != "SW.ItemSlot.Equipment.MeleeWeapon" || ev.TargetDataUnique != 0 ||
		ev.TargetDataNum != 1 || ev.TargetDataStruct != 1 || ev.SessionUID != 1005 {
		t.Fatalf("event data mismatch: %+v", ev)
	}
}

func TestWriteSWAbilitySpecsItems(t *testing.T) {
	rw := NewRepWriter()
	rw.WriteSWAbilitySpecsItems(RepASCSWAbilitySpecsItems, []SWGameplayAbilitySpec{
		{Handle: 14, DefinitionGUID: 81, GrantingType: "SW.Player"},
		{Handle: 11, DefinitionGUID: 93, OwnerUID: 1004, GrantingType: "SW.Player", ActivationRequiredEventTags: []string{"SW.Event.Item.Equip"}},
	})
	rw.WriteObjectGUID(RepASCSWAbilitySpecsOwner, 1001)
	data, numBits := rw.Finish()

	r := NewBitReader(data, numBits)
	chk, _ := r.ReadBit()
	hArr, _ := r.ReadIntPacked()
	arrNum, _ := r.ReadUint16()
	if chk != 0 || hArr != RepASCSWAbilitySpecsItems || arrNum != 2 {
		t.Fatalf("header mismatch: chk=%d h=%d num=%d", chk, hArr, arrNum)
	}
	// Element 0 (base=0): handles 1, 2, 4
	h0_1, _ := r.ReadIntPacked()
	v0_h, _ := r.ReadInt32()
	h0_2, _ := r.ReadIntPacked()
	v0_d, _ := r.ReadIntPacked64()
	h0_4, _ := r.ReadIntPacked()
	v0_g, _, err := ReadGameplayTag(r, 13)
	if err != nil || h0_1 != 1 || v0_h != 14 || h0_2 != 2 || v0_d != 81 || h0_4 != 4 || v0_g != "SW.Player" {
		t.Fatalf("elem 0 mismatch: h=(%d,%d,%d) v=(%d,%d,%q) err=%v", h0_1, h0_2, h0_4, v0_h, v0_d, v0_g, err)
	}
	// Element 1 (base=5): handles 6, 7, 8, 9, 10
	h1_1, _ := r.ReadIntPacked()
	v1_h, _ := r.ReadInt32()
	h1_2, _ := r.ReadIntPacked()
	v1_d, _ := r.ReadIntPacked64()
	h1_3, _ := r.ReadIntPacked()
	v1_o, _ := r.ReadUint64()
	h1_4, _ := r.ReadIntPacked()
	v1_g, _, _ := ReadGameplayTag(r, 13)
	h1_5, _ := r.ReadIntPacked()
	v1_t, _, err := ReadGameplayTagContainer(r, 13)
	if err != nil || h1_1 != 6 || v1_h != 11 || h1_2 != 7 || v1_d != 93 || h1_3 != 8 || v1_o != 1004 ||
		h1_4 != 9 || v1_g != "SW.Player" || h1_5 != 10 || len(v1_t) != 1 || v1_t[0] != "SW.Event.Item.Equip" {
		t.Fatalf("elem 1 mismatch: h=(%d,%d,%d,%d,%d) v=(%d,%d,%d,%q,%v) err=%v",
			h1_1, h1_2, h1_3, h1_4, h1_5, v1_h, v1_d, v1_o, v1_g, v1_t, err)
	}
	arrTerm, _ := r.ReadIntPacked()
	hOwn, _ := r.ReadIntPacked()
	vOwn, _ := r.ReadIntPacked64()
	repTerm, _ := r.ReadIntPacked()
	if arrTerm != 0 || hOwn != RepASCSWAbilitySpecsOwner || vOwn != 1001 || repTerm != 0 || r.BitsLeft() != 0 {
		t.Fatalf("trailer mismatch: arrTerm=%d hOwn=%d vOwn=%d repTerm=%d left=%d", arrTerm, hOwn, vOwn, repTerm, r.BitsLeft())
	}
}

func TestParseInventorySalvageItems(t *testing.T) {
	w := NewBitWriter(256)
	w.WriteBit(1)
	w.WriteIntPacked(2)
	w.WriteUint64(1005)
	w.WriteUint64(1006)
	uids, err := ParseInventorySalvageItems(w.Bytes(), w.NumBits())
	if err != nil || len(uids) != 2 || uids[0] != 1005 || uids[1] != 1006 {
		t.Fatalf("ParseInventorySalvageItems mismatch: uids=%v err=%v", uids, err)
	}
}
