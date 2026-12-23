package ue5

import (
	"bytes"
	"encoding/hex"
	"net/netip"
	"testing"
)

func TestBitStreamRoundTrip(t *testing.T) {
	w := NewBitWriter(256)
	w.WriteBit(1)
	w.WriteBits(0b10110, 5)
	w.WriteInt(731, MaxChSequence)
	w.WriteIntPacked(0)
	w.WriteIntPacked(42)
	w.WriteIntPacked(123456)
	w.WriteFString("")
	w.WriteFString("Overworld")
	w.WriteFString("こんにちは🎮")
	w.WriteFloat64(1234.5678)
	w.AppendTerminationBit()

	r, err := NewPacketBitReader(w.Bytes())
	if err != nil {
		t.Fatalf("NewPacketBitReader: %v", err)
	}
	if b, _ := r.ReadBit(); b != 1 {
		t.Fatalf("bit = %d", b)
	}
	if v, _ := r.ReadBits(5); v != 0b10110 {
		t.Fatalf("bits5 = %b", v)
	}
	if v, _ := r.ReadInt(MaxChSequence); v != 731 {
		t.Fatalf("int = %d", v)
	}
	for _, want := range []uint32{0, 42, 123456} {
		got, err := r.ReadIntPacked()
		if err != nil || got != want {
			t.Fatalf("packed want %d got %d err %v", want, got, err)
		}
	}
	for _, want := range []string{"", "Overworld", "こんにちは🎮"} {
		got, err := r.ReadFString()
		if err != nil || got != want {
			t.Fatalf("fstring want %q got %q err %v", want, got, err)
		}
	}
	if f, err := r.ReadFloat64(); err != nil || f != 1234.5678 {
		t.Fatalf("float64 = %v err %v", f, err)
	}
	if r.BitsLeft() != 0 {
		t.Fatalf("bits left = %d", r.BitsLeft())
	}
}

func TestStatelessHandshakeV4RoundTrip(t *testing.T) {
	hs := NewStatelessHandshake()
	peer := netip.MustParseAddrPort("203.0.113.10:54321")

	initPkt := &HandshakePacket{
		SessionID:             0,
		ClientID:              0,
		MinVersion:            MinHandshakeVersion,
		CurVersion:            CurrentHandshakeVersion,
		PacketType:            HandshakeInitialPacket,
		SentPacketCount:       1,
		NetworkVersion:        EngineNetworkVersion,
		EngineNetworkFeatures: 0,
	}
	rawInit := initPkt.Marshal()
	parsedInit, isHS, err := ParseHandshakePacket(rawInit)
	if err != nil || !isHS {
		t.Fatalf("ParseHandshakePacket init: isHS=%v err=%v", isHS, err)
	}
	if parsedInit.CurVersion != CurrentHandshakeVersion || parsedInit.NetworkVersion != EngineNetworkVersion {
		t.Fatalf("unexpected init fields: %+v", parsedInit)
	}

	rawChallenge, verified, err := hs.Handle(peer, parsedInit)
	if err != nil || verified || len(rawChallenge) == 0 {
		t.Fatalf("Handle init: verified=%v len=%d err=%v", verified, len(rawChallenge), err)
	}
	chal, isHS, err := ParseHandshakePacket(rawChallenge)
	if err != nil || !isHS || chal.PacketType != HandshakeChallenge {
		t.Fatalf("Parse challenge: isHS=%v pkt=%+v err=%v", isHS, chal, err)
	}

	// Client echoes cookie/timestamp as HandshakeResponse.
	resp := *chal
	resp.PacketType = HandshakeResponse
	parsedResp, isHS, err := ParseHandshakePacket(resp.Marshal())
	if err != nil || !isHS {
		t.Fatalf("Parse resp: %v", err)
	}

	// Tampered cookie must be rejected.
	bad := *parsedResp
	bad.Cookie[0] ^= 0xFF
	if _, ok, err := hs.Handle(peer, &bad); err == nil || ok {
		t.Fatalf("expected invalid cookie error, got ok=%v err=%v", ok, err)
	}

	rawAck, verified, err := hs.Handle(peer, parsedResp)
	if err != nil || !verified || len(rawAck) == 0 {
		t.Fatalf("Handle resp: verified=%v err=%v", verified, err)
	}
	ack, isHS, err := ParseHandshakePacket(rawAck)
	if err != nil || !isHS || ack.PacketType != HandshakeAck {
		t.Fatalf("Parse ack: isHS=%v pkt=%+v err=%v", isHS, ack, err)
	}
	if ack.Timestamp != -1.0 || ack.SecretID != 1 || ack.SentPacketCount != 0 {
		t.Fatalf("unexpected ack fields (UE5 requires Timestamp=-1.0, SecretID=1, SentPacketCount=0): %+v", ack)
	}
	sSeq, cSeq := ack.InitialSequences()
	if sSeq > PacketSeqMask || cSeq > PacketSeqMask {
		t.Fatalf("invalid initial sequences: %d %d", sSeq, cSeq)
	}
}

func TestStatelessHandshakeRealSwitchV1220Capture(t *testing.T) {
	// Live InitialPacket captured from Minecraft Dungeons II (Switch v1.2.2.0, UE 5.6).
	rawInit, err := hex.DecodeString(
		"a4010280001c96154a00000000000000" +
			"00000000000000000000000000000000" +
			"0000000000000018e5aebc08e9a4f92f" +
			"0a45095c01",
	)
	if err != nil {
		t.Fatalf("decode hex: %v", err)
	}
	initPkt, isHS, err := ParseHandshakePacket(rawInit)
	if err != nil || !isHS {
		t.Fatalf("ParseHandshakePacket: isHS=%v err=%v", isHS, err)
	}
	if initPkt.SessionID != 0 || initPkt.ClientID != 1 || initPkt.MinVersion != 3 || initPkt.CurVersion != 4 ||
		initPkt.PacketType != HandshakeInitialPacket || initPkt.SentPacketCount != 1 ||
		initPkt.NetworkVersion != 2485857336 || initPkt.EngineNetworkFeatures != 0 {
		t.Fatalf("unexpected Switch v1.2.2.0 init fields: %+v", initPkt)
	}

	hs := NewStatelessHandshake()
	peer := netip.MustParseAddrPort("198.51.100.7:39211")
	rawChal, verified, err := hs.Handle(peer, initPkt)
	if err != nil || verified {
		t.Fatalf("Handle init: verified=%v err=%v", verified, err)
	}
	chal, isHS, err := ParseHandshakePacket(rawChal)
	if err != nil || !isHS || chal.PacketType != HandshakeChallenge || chal.Timestamp <= 0 {
		t.Fatalf("Parse challenge: isHS=%v pkt=%+v err=%v", isHS, chal, err)
	}

	resp := *chal
	resp.PacketType = HandshakeResponse
	resp.SentPacketCount = 2
	parsedResp, isHS, err := ParseHandshakePacket(resp.Marshal())
	if err != nil || !isHS {
		t.Fatalf("Parse resp: %v", err)
	}
	rawAck, verified, err := hs.Handle(peer, parsedResp)
	if err != nil || !verified {
		t.Fatalf("Handle resp: verified=%v err=%v", verified, err)
	}
	ack, isHS, err := ParseHandshakePacket(rawAck)
	if err != nil || !isHS || ack.PacketType != HandshakeAck || ack.Timestamp != -1.0 || ack.SecretID != 1 {
		t.Fatalf("Parse ack: isHS=%v pkt=%+v err=%v", isHS, ack, err)
	}
}

func TestGamePacketControlAndPartialReassembly(t *testing.T) {
	url := "/Game/Spicewood/Maps/Overworld/Overworld?PrimaryUserId=prof-1?PartyUserId=prof-1?ActiveCharacter=char-uuid-1?Platform=SWITCH?NumGameplayTagNodes=842?ODTCheck=abc123?FeatureCheck=99?SplitscreenCount=2"
	data, bits := EncodeLogin(LoginMsg{
		ClientResponse:     "chal-1",
		RequestURL:         url,
		UniqueIDBytes:      []byte("prof-1"),
		OnlinePlatformName: "SWITCH",
	})

	// Split into two partial bunches to test PartialAssembler.
	midBytes := len(data) / 2
	b1 := &Bunch{
		Control:        true,
		Open:           true,
		Reliable:       true,
		ChIndex:        ChIndexControl,
		ChSequence:     1,
		ChName:         "Control",
		Partial:        true,
		PartialInitial: true,
		Data:           data[:midBytes],
		DataBits:       midBytes * 8,
	}
	b2 := &Bunch{
		Reliable:     true,
		ChIndex:      ChIndexControl,
		ChSequence:   2,
		ChName:       "Control",
		Partial:      true,
		PartialFinal: true,
		Data:         data[midBytes:],
		DataBits:     bits - midBytes*8,
	}

	raw := MarshalGamePacket(PacketHeader{Seq: 100, AckedSeq: 99, History: 1, HistWords: 1}, b1, b2)
	if _, isHS, err := ParseHandshakePacket(raw); err != nil || isHS {
		t.Fatalf("gameplay packet misclassified as handshake: isHS=%v err=%v", isHS, err)
	}
	hdr, bunches, err := ParseGamePacket(raw)
	if err != nil {
		t.Fatalf("ParseGamePacket: %v", err)
	}
	if hdr.Seq != 100 || hdr.AckedSeq != 99 || len(bunches) != 2 {
		t.Fatalf("unexpected hdr=%+v len=%d", hdr, len(bunches))
	}

	asm := NewPartialAssembler()
	if _, ok := asm.Push(bunches[0]); ok {
		t.Fatal("first partial should not complete")
	}
	full, ok := asm.Push(bunches[1])
	if !ok {
		t.Fatal("second partial should complete")
	}
	if !bytes.Equal(full.Data, data) {
		t.Fatalf("reassembled data mismatch")
	}

	msg, err := DecodeControlMessage(full.Data, full.DataBits)
	if err != nil || msg.Type != NMTLogin || msg.Login == nil {
		t.Fatalf("DecodeControlMessage: msg=%+v err=%v", msg, err)
	}
	opts := ParseSpicewoodLoginURL(msg.Login.RequestURL)
	if opts.PrimaryUserID != "prof-1" || opts.PartyUserID != "prof-1" ||
		opts.ActiveCharacter != "char-uuid-1" || opts.Platform != "SWITCH" ||
		opts.NumGameplayTagNodes != 842 || opts.ODTCheck != "abc123" ||
		opts.FeatureCheck != 99 || opts.SplitscreenCount != 2 {
		t.Fatalf("unexpected SpicewoodLoginOptions: %+v", opts)
	}
}
