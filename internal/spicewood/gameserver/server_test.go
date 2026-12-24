package gameserver

import (
	"bytes"
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/spicewood"
	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

func dialUDP(t *testing.T, port int) *net.UDPConn {
	t.Helper()
	c, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		t.Fatalf("DialUDP(%d): %v", port, err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func readUDP(t *testing.T, c *net.UDPConn) []byte {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 4096)
	n, err := c.Read(buf)
	if err != nil {
		t.Fatalf("UDP read: %v", err)
	}
	return buf[:n]
}

func doClientHandshake(t *testing.T, c *net.UDPConn) (serverSeq, clientSeq uint16) {
	t.Helper()
	initPkt := &ue5.HandshakePacket{
		MinVersion:            ue5.MinHandshakeVersion,
		CurVersion:            ue5.CurrentHandshakeVersion,
		PacketType:            ue5.HandshakeInitialPacket,
		SentPacketCount:       1,
		NetworkVersion:        ue5.EngineNetworkVersion,
		EngineNetworkFeatures: 0,
	}
	if _, err := c.Write(initPkt.Marshal()); err != nil {
		t.Fatalf("write init: %v", err)
	}
	chal, isHS, err := ue5.ParseHandshakePacket(readUDP(t, c))
	if err != nil || !isHS || chal.PacketType != ue5.HandshakeChallenge {
		t.Fatalf("expected challenge, got isHS=%v pkt=%+v err=%v", isHS, chal, err)
	}
	resp := *chal
	resp.PacketType = ue5.HandshakeResponse
	if _, err := c.Write(resp.Marshal()); err != nil {
		t.Fatalf("write resp: %v", err)
	}
	ack, isHS, err := ue5.ParseHandshakePacket(readUDP(t, c))
	if err != nil || !isHS || ack.PacketType != ue5.HandshakeAck {
		t.Fatalf("expected ack, got isHS=%v pkt=%+v err=%v", isHS, ack, err)
	}
	return ack.InitialSequences()
}

func TestCleanRoomEndToEndLoginAndJoin(t *testing.T) {
	ws := spicewood.NewWSHub()
	pm := spicewood.NewPartyManager(ws, "", "WestEurope")

	alice := &spicewood.Identity{AccountID: "acct-a", ProfileID: "prof-alice", DisplayName: "Alice", Platform: "SWITCH"}
	bob := &spicewood.Identity{AccountID: "acct-b", ProfileID: "prof-bob", DisplayName: "Bob", Platform: "SWITCH"}
	party := pm.CreateParty(alice, "FRIENDS", true, "char-alice", nil)

	var charLookups []string
	var lookupMu sync.Mutex
	broker := NewBroker(Config{
		BindIP:        "127.0.0.1",
		PublicIP:      "127.0.0.1",
		DefaultRegion: "WestEurope",
		PartyLookup:   pm.GetParty,
		CharacterLookup: func(_ context.Context, charID string) (*spicewood.Character, error) {
			lookupMu.Lock()
			charLookups = append(charLookups, charID)
			lookupMu.Unlock()
			return &spicewood.Character{ID: charID}, nil
		},
	})
	t.Cleanup(broker.Close)
	pm.SetAllocator(broker)

	// POST /gamesession allocates clean-room UE 5.6 UDP session automatically.
	updated, errCode := pm.RequestGameSession(alice, party.ID, []string{"WestEurope"})
	if errCode != "" || updated == nil || updated.GameSession == nil || len(updated.GameSession.Ports) == 0 {
		t.Fatalf("RequestGameSession: err=%q party=%+v", errCode, updated)
	}
	port := updated.GameSession.Ports[0].Port

	// 1. Alice connects over real UDP, completes StatelessConnect v4 + ControlChannel login.
	cAlice := dialUDP(t, port)
	sSeq, cSeq := doClientHandshake(t, cAlice)

	sendCtrl := func(c *net.UDPConn, seq, ack uint16, chSeq uint32, open bool, data []byte, bits int) {
		raw := ue5.MarshalGamePacket(ue5.PacketHeader{Seq: seq, AckedSeq: ack, History: 1, HistWords: 1}, &ue5.Bunch{
			Control:    open,
			Open:       open,
			Reliable:   true,
			ChIndex:    ue5.ChIndexControl,
			ChSequence: chSeq,
			ChName:     "Control",
			Data:       data,
			DataBits:   bits,
		})
		if _, err := c.Write(raw); err != nil {
			t.Fatalf("sendCtrl: %v", err)
		}
	}

	// NMT_Hello -> NMT_Challenge
	helloBytes, helloBits := ue5.EncodeHello(ue5.HelloMsg{
		IsLittleEndian:       1,
		RemoteNetworkVersion: ue5.EngineNetworkVersion,
	})
	cSeq = (cSeq + 1) & ue5.PacketSeqMask
	sendCtrl(cAlice, cSeq, sSeq, 1, true, helloBytes, helloBits)

	hdr, bunches, err := ue5.ParseGamePacket(readUDP(t, cAlice))
	if err != nil || len(bunches) != 1 {
		t.Fatalf("expected NMT_Challenge packet: bunches=%d err=%v", len(bunches), err)
	}
	sSeq = hdr.Seq
	msg, err := ue5.DecodeControlMessage(bunches[0].Data, bunches[0].DataBits)
	if err != nil || msg.Type != ue5.NMTChallenge || msg.Challenge.Challenge == "" {
		t.Fatalf("expected NMT_Challenge, got %+v err=%v", msg, err)
	}

	// NMT_Login -> NMT_Welcome (Overworld)
	loginBytes, loginBits := ue5.EncodeLogin(ue5.LoginMsg{
		ClientResponse:     msg.Challenge.Challenge,
		RequestURL:         "/Game/Spicewood/Maps/Overworld/Overworld?PrimaryUserId=prof-alice?PartyUserId=prof-alice?ActiveCharacter=char-alice?Platform=SWITCH?NumGameplayTagNodes=842?ODTCheck=bom1?FeatureCheck=77",
		UniqueIDBytes:      []byte("prof-alice"),
		OnlinePlatformName: "SWITCH",
	})
	cSeq = (cSeq + 1) & ue5.PacketSeqMask
	sendCtrl(cAlice, cSeq, sSeq, 2, false, loginBytes, loginBits)

	hdr, bunches, err = ue5.ParseGamePacket(readUDP(t, cAlice))
	if err != nil || len(bunches) != 1 {
		t.Fatalf("expected NMT_Welcome packet: bunches=%d err=%v", len(bunches), err)
	}
	sSeq = hdr.Seq
	msg, err = ue5.DecodeControlMessage(bunches[0].Data, bunches[0].DataBits)
	if err != nil || msg.Type != ue5.NMTWelcome || msg.Welcome.MapName != DefaultOverworldMap {
		t.Fatalf("expected NMT_Welcome Overworld, got %+v err=%v", msg, err)
	}

	// NMT_Netspeed + NMT_Join
	nsBytes, nsBits := ue5.EncodeNetspeed(ue5.NetspeedMsg{NewNetSpeed: 80000})
	cSeq = (cSeq + 1) & ue5.PacketSeqMask
	sendCtrl(cAlice, cSeq, sSeq, 3, false, nsBytes, nsBits)
	hdr, _, err = ue5.ParseGamePacket(readUDP(t, cAlice))
	if err != nil {
		t.Fatalf("expected ack after Netspeed: %v", err)
	}
	sSeq = hdr.Seq

	jBytes, jBits := ue5.EncodeJoin()
	cSeq = (cSeq + 1) & ue5.PacketSeqMask
	sendCtrl(cAlice, cSeq, sSeq, 4, false, jBytes, jBits)

	// After NMT_Join, server spawns GameState (ch4), PlayerState (ch5),
	// PlayerController (ch6), binds PlayerState.Owner = PC (ch5), pre-exports
	// Hero/Inventory NetGUIDs on ch5 (non-partial), spawns Hero +
	// UInventoryManagerComponent + starter ReplicatedItems on ch7
	// (HasPackageMapExports=false, may span partial bunches), and sends PC
	// Pawn possession update (ch6).
	wantPrefix := []struct {
		ch   uint32
		open bool
	}{
		{4, true},
		{5, true},
		{6, true},
		{5, false}, // BasePlayerState.Owner = BP_GameplayPlayerController_C
		{5, false}, // pre-Hero NetGUID export bunch
	}
	for i, w := range wantPrefix {
		raw := readUDP(t, cAlice)
		if len(raw) > 600 {
			t.Fatalf("actor packet %d too large (%d bytes)", i, len(raw))
		}
		hdr, bunches, err = ue5.ParseGamePacket(raw)
		if err != nil || len(bunches) != 1 {
			t.Fatalf("actor packet %d parse: bunches=%d err=%v", i, len(bunches), err)
		}
		sSeq = hdr.Seq
		b := bunches[0]
		if b.ChIndex != w.ch || b.Open != w.open || b.ChName != "Actor" {
			t.Fatalf("actor packet %d: got ch=%d open=%v name=%q want ch=%d open=%v",
				i, b.ChIndex, b.Open, b.ChName, w.ch, w.open)
		}
		if i == 3 {
			blocks, err := ue5.ParseActorContentBlocks(b.Data, b.DataBits, b.HasPackageMapExports)
			if err != nil || len(blocks) != 1 || !blocks[0].HasRepLayout || !blocks[0].IsActor {
				t.Fatalf("PlayerState Owner update invalid blocks: %+v err=%v", blocks, err)
			}
			r := ue5.NewBitReader(blocks[0].Payload, blocks[0].PayloadBits)
			if _, err := r.ReadBit(); err != nil {
				t.Fatalf("read bDoChecksum: %v", err)
			}
			h, err := r.ReadIntPacked()
			if err != nil || h != ue5.RepActorOwner {
				t.Fatalf("expected RepActorOwner (%d), got %d err=%v", ue5.RepActorOwner, h, err)
			}
			ownerGUID, err := r.ReadIntPacked64()
			if err != nil || ownerGUID == 0 {
				t.Fatalf("expected non-zero PC Owner GUID on PlayerState, got %d err=%v", ownerGUID, err)
			}
		}
	}
	// Read Hero open bunch (ch7, Open=true on first packet, HasPackageMapExports=false,
	// reassembled cleanly if split across partial packets).
	for partIdx := 0; ; partIdx++ {
		raw := readUDP(t, cAlice)
		if len(raw) > 600 {
			t.Fatalf("hero packet %d too large (%d bytes)", partIdx, len(raw))
		}
		hdr, bunches, err = ue5.ParseGamePacket(raw)
		if err != nil || len(bunches) != 1 {
			t.Fatalf("hero packet %d parse: bunches=%d err=%v", partIdx, len(bunches), err)
		}
		sSeq = hdr.Seq
		b := bunches[0]
		if b.ChIndex != 7 || b.HasPackageMapExports || b.Open != (partIdx == 0) {
			t.Fatalf("hero packet %d: got ch=%d open=%v exports=%v", partIdx, b.ChIndex, b.Open, b.HasPackageMapExports)
		}
		if !b.Partial || b.PartialFinal {
			break
		}
	}
	// Next packet is PC Pawn possession update on ch6.
	{
		raw := readUDP(t, cAlice)
		hdr, bunches, err = ue5.ParseGamePacket(raw)
		if err != nil || len(bunches) != 1 {
			t.Fatalf("possess packet parse: bunches=%d err=%v", len(bunches), err)
		}
		sSeq = hdr.Seq
		b := bunches[0]
		if b.ChIndex != 6 || b.Open || b.ChName != "Actor" {
			t.Fatalf("possess packet: got ch=%d open=%v name=%q want ch=6 open=false", b.ChIndex, b.Open, b.ChName)
		}
	}

	// Sending a client->server ActorChannel RPC bunch (e.g. ServerNotifyLoadedWorld) gets ACKed.
	cSeq = (cSeq + 1) & ue5.PacketSeqMask
	rpcRaw := ue5.MarshalGamePacket(ue5.PacketHeader{Seq: cSeq, AckedSeq: sSeq, History: 1, HistWords: 1}, &ue5.Bunch{
		Reliable:   true,
		ChIndex:    6,
		ChSequence: 1,
		ChName:     "Actor",
		Data:       []byte{0x01, 0x02, 0x03},
		DataBits:   24,
	})
	if _, err := cAlice.Write(rpcRaw); err != nil {
		t.Fatalf("write actor rpc: %v", err)
	}
	if _, _, err := ue5.ParseGamePacket(readUDP(t, cAlice)); err != nil {
		t.Fatalf("expected ack after client ActorChannel RPC: %v", err)
	}

	snap, ok := broker.Snapshot(party.ID)
	if !ok || snap.Mode != ModeCleanRoom || len(snap.JoinedPlayers) != 1 || !snap.JoinedPlayers[0].Joined {
		t.Fatalf("unexpected clean-room snapshot: ok=%v snap=%+v", ok, snap)
	}
	if snap.JoinedPlayers[0].ActiveCharacter != "char-alice" || snap.JoinedPlayers[0].NetSpeed != 80000 {
		t.Fatalf("unexpected player snapshot: %+v", snap.JoinedPlayers[0])
	}

	// 2. Unauthorized Bob (not in party) must receive NMT_Failure("NOT_IN_PARTY").
	cBob := dialUDP(t, port)
	bsSeq, bcSeq := doClientHandshake(t, cBob)
	bcSeq = (bcSeq + 1) & ue5.PacketSeqMask
	sendCtrl(cBob, bcSeq, bsSeq, 1, true, helloBytes, helloBits)
	hdr, bunches, _ = ue5.ParseGamePacket(readUDP(t, cBob))
	bsSeq = hdr.Seq
	msg, _ = ue5.DecodeControlMessage(bunches[0].Data, bunches[0].DataBits)

	badLogin, badBits := ue5.EncodeLogin(ue5.LoginMsg{
		ClientResponse:     msg.Challenge.Challenge,
		RequestURL:         "/Game/Spicewood/Maps/Overworld/Overworld?PrimaryUserId=" + bob.ProfileID + "?ActiveCharacter=char-bob?Platform=SWITCH",
		OnlinePlatformName: "SWITCH",
	})
	bcSeq = (bcSeq + 1) & ue5.PacketSeqMask
	sendCtrl(cBob, bcSeq, bsSeq, 2, false, badLogin, badBits)
	_, bunches, err = ue5.ParseGamePacket(readUDP(t, cBob))
	if err != nil || len(bunches) != 1 {
		t.Fatalf("expected NMT_Failure for unauthorized Bob: %v", err)
	}
	msg, _ = ue5.DecodeControlMessage(bunches[0].Data, bunches[0].DataBits)
	if msg.Type != ue5.NMTFailure || msg.Failure.ErrorMsg != "NOT_IN_PARTY" {
		t.Fatalf("expected NOT_IN_PARTY failure, got %+v", msg)
	}

	lookupMu.Lock()
	if len(charLookups) != 1 || charLookups[0] != "char-alice" {
		t.Fatalf("expected character lookup for char-alice, got %v", charLookups)
	}
	lookupMu.Unlock()
}

func TestListenRelayForwardsBetweenHostAndMultipleGuestsWithObserver(t *testing.T) {
	ws := spicewood.NewWSHub()
	pm := spicewood.NewPartyManager(ws, "", "WestEurope")

	alice := &spicewood.Identity{AccountID: "acct-a", ProfileID: "prof-alice", DisplayName: "Alice", Platform: "SWITCH"}
	bob := &spicewood.Identity{AccountID: "acct-b", ProfileID: "prof-bob", DisplayName: "Bob", Platform: "SWITCH"}
	party := pm.CreateParty(alice, "FRIENDS", true, "char-alice", nil)

	var obsMu sync.Mutex
	var observedHS int
	broker := NewBroker(Config{
		BindIP:        "127.0.0.1",
		PublicIP:      "127.0.0.1",
		DefaultRegion: "WestEurope",
		PartyLookup:   pm.GetParty,
		Observer: func(o PacketObservation) {
			if o.IsHandshake {
				obsMu.Lock()
				observedHS++
				obsMu.Unlock()
			}
		},
	})
	t.Cleanup(broker.Close)
	pm.SetAllocator(broker)

	// Non-owner cannot allocate host relay.
	if _, _, errCode := pm.AllocateHostRelay(bob, party.ID, "WestEurope"); errCode != "NOT_ALLOWED" {
		t.Fatalf("expected NOT_ALLOWED for non-owner, got %q", errCode)
	}

	// Owner allocates Listen-Server UDP Relay.
	alloc, updated, errCode := pm.AllocateHostRelay(alice, party.ID, "WestEurope")
	if errCode != "" || alloc == nil || updated == nil || updated.GameSession == nil {
		t.Fatalf("AllocateHostRelay: err=%q alloc=%+v", errCode, alloc)
	}
	if updated.GameSession.Ports[0].Port != alloc.Port {
		t.Fatalf("GameSession port %d != relay port %d", updated.GameSession.Ports[0].Port, alloc.Port)
	}

	// Host Switch binds its ?listen UDP socket to the relay using OPKHOST\0<token>.
	hostConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("host ListenUDP: %v", err)
	}
	t.Cleanup(func() { _ = hostConn.Close() })
	relayAddr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: alloc.Port}

	if _, err := hostConn.WriteToUDP([]byte(HostBindMagic+alloc.HostToken), relayAddr); err != nil {
		t.Fatalf("host bind write: %v", err)
	}
	_ = hostConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	ackBuf := make([]byte, 64)
	n, _, err := hostConn.ReadFromUDP(ackBuf)
	if err != nil || string(ackBuf[:n]) != HostBindAck {
		t.Fatalf("expected %q, got %q err=%v", HostBindAck, string(ackBuf[:n]), err)
	}

	// Guest 1 and Guest 2 both connect to the SAME GamePort (unmodded Switch clients!).
	g1 := dialUDP(t, alloc.Port)
	g2 := dialUDP(t, alloc.Port)

	hs1 := (&ue5.HandshakePacket{
		MinVersion:     ue5.MinHandshakeVersion,
		CurVersion:     ue5.CurrentHandshakeVersion,
		PacketType:     ue5.HandshakeInitialPacket,
		NetworkVersion: ue5.EngineNetworkVersion,
	}).Marshal()
	hs2 := (&ue5.HandshakePacket{
		MinVersion:      ue5.MinHandshakeVersion,
		CurVersion:      ue5.CurrentHandshakeVersion,
		PacketType:      ue5.HandshakeInitialPacket,
		SentPacketCount: 2,
		NetworkVersion:  ue5.EngineNetworkVersion,
	}).Marshal()

	if _, err := g1.Write(hs1); err != nil {
		t.Fatalf("g1 write: %v", err)
	}
	buf := make([]byte, 4096)
	_ = hostConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, from1, err := hostConn.ReadFromUDP(buf)
	if err != nil || !bytes.Equal(buf[:n], hs1) {
		t.Fatalf("host did not receive g1 packet intact: err=%v", err)
	}

	if _, err := g2.Write(hs2); err != nil {
		t.Fatalf("g2 write: %v", err)
	}
	_ = hostConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, from2, err := hostConn.ReadFromUDP(buf)
	if err != nil || !bytes.Equal(buf[:n], hs2) {
		t.Fatalf("host did not receive g2 packet intact: err=%v", err)
	}
	if from1.Port == from2.Port {
		t.Fatalf("expected distinct source ports for g1 (%d) and g2 (%d) so host UIpNetDriver separates UIpConnections", from1.Port, from2.Port)
	}

	// Host replies to each guest via their distinct source ports -> each guest receives its exact reply.
	reply1 := []byte("reply-to-guest-1")
	reply2 := []byte("reply-to-guest-2")
	_, _ = hostConn.WriteToUDP(reply1, from1)
	_, _ = hostConn.WriteToUDP(reply2, from2)

	if got := readUDP(t, g1); !bytes.Equal(got, reply1) {
		t.Fatalf("g1 got %q want %q", got, reply1)
	}
	if got := readUDP(t, g2); !bytes.Equal(got, reply2) {
		t.Fatalf("g2 got %q want %q", got, reply2)
	}

	obsMu.Lock()
	gotHS := observedHS
	obsMu.Unlock()
	if gotHS < 2 {
		t.Fatalf("expected passive observer to decode >=2 UE5 handshakes, got %d", gotHS)
	}
}

func TestSessionReleaseClearsPartyGameSession(t *testing.T) {
	pm := spicewood.NewPartyManager(nil, "", "WestEurope")
	b := NewBroker(Config{
		BindIP:            "127.0.0.1",
		PublicIP:          "127.0.0.1",
		DefaultRegion:     "WestEurope",
		IdleTimeout:       150 * time.Millisecond,
		PartyLookup:       pm.GetParty,
		OnSessionReleased: pm.ClearGameSession,
	})
	defer b.Close()
	pm.SetAllocator(b)

	owner := &spicewood.Identity{AccountID: "acct-1", ProfileID: "prof-1", DisplayName: "Owner", Platform: "SWITCH"}
	p := pm.CreateParty(owner, "FRIENDS", true, "char-1", nil)
	snap, code := pm.RequestGameSession(owner, p.ID, []string{"WestEurope"})
	if code != "" || snap == nil || snap.GameSession == nil {
		t.Fatalf("RequestGameSession failed: code=%q snap=%v", code, snap)
	}

	// Wait for idle timeout to fire ReleaseParty -> OnSessionReleased -> ClearGameSession.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cur := pm.GetParty(p.ID); cur != nil && cur.GameSession == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if cur := pm.GetParty(p.ID); cur == nil || cur.GameSession != nil {
		t.Fatalf("expected idle release to clear party.GameSession, got %+v", cur)
	}

	// Solo reconnect must also clear any stale GameSession attached to the party.
	snap2, code := pm.RequestGameSession(owner, p.ID, []string{"WestEurope"})
	if code != "" || snap2 == nil || snap2.GameSession == nil {
		t.Fatalf("second RequestGameSession failed: code=%q", code)
	}
	reconn := pm.EnsurePartyOnConnect(owner, "char-1", nil)
	if reconn == nil || reconn.GameSession != nil {
		t.Fatalf("expected solo EnsurePartyOnConnect to clear stale GameSession, got %+v", reconn)
	}
}

func TestCleanRoomMultiplayerReplication(t *testing.T) {
	ws := spicewood.NewWSHub()
	pm := spicewood.NewPartyManager(ws, "", "WestEurope")

	alice := &spicewood.Identity{AccountID: "acct-a", ProfileID: "prof-alice", DisplayName: "Alice", Platform: "SWITCH"}
	bob := &spicewood.Identity{AccountID: "acct-b", ProfileID: "prof-bob", DisplayName: "Bob", Platform: "SWITCH"}
	party := pm.CreateParty(alice, "PUBLIC", true, "char-alice", nil)
	if joined, code := pm.JoinByCode(bob, party.Code, "char-bob", nil); code != "" || joined == nil {
		t.Fatalf("Bob JoinPartyByCode failed: code=%q", code)
	}

	broker := NewBroker(Config{
		BindIP:        "127.0.0.1",
		PublicIP:      "127.0.0.1",
		DefaultRegion: "WestEurope",
		PartyLookup:   pm.GetParty,
	})
	t.Cleanup(broker.Close)
	pm.SetAllocator(broker)

	updated, errCode := pm.RequestGameSession(alice, party.ID, []string{"WestEurope"})
	if errCode != "" || updated == nil || updated.GameSession == nil {
		t.Fatalf("RequestGameSession: err=%q", errCode)
	}
	port := updated.GameSession.Ports[0].Port

	joinPeer := func(profID, charID string) (*net.UDPConn, uint16, uint16) {
		c := dialUDP(t, port)
		sSeq, cSeq := doClientHandshake(t, c)
		sendCtrl := func(chSeq uint32, open bool, data []byte, bits int) {
			cSeq = (cSeq + 1) & ue5.PacketSeqMask
			raw := ue5.MarshalGamePacket(ue5.PacketHeader{Seq: cSeq, AckedSeq: sSeq, History: 1, HistWords: 1}, &ue5.Bunch{
				Control: open, Open: open, Reliable: true,
				ChIndex: ue5.ChIndexControl, ChSequence: chSeq, ChName: "Control",
				Data: data, DataBits: bits,
			})
			if _, err := c.Write(raw); err != nil {
				t.Fatalf("sendCtrl: %v", err)
			}
		}
		hb, hbits := ue5.EncodeHello(ue5.HelloMsg{IsLittleEndian: 1, RemoteNetworkVersion: ue5.EngineNetworkVersion})
		sendCtrl(1, true, hb, hbits)
		hdr, bunches, err := ue5.ParseGamePacket(readUDP(t, c))
		if err != nil || len(bunches) != 1 {
			t.Fatalf("challenge: %v", err)
		}
		sSeq = hdr.Seq
		msg, _ := ue5.DecodeControlMessage(bunches[0].Data, bunches[0].DataBits)

		lb, lbits := ue5.EncodeLogin(ue5.LoginMsg{
			ClientResponse:     msg.Challenge.Challenge,
			RequestURL:         "/Game/Spicewood/Maps/Overworld/Overworld?PrimaryUserId=" + profID + "?PartyUserId=" + profID + "?ActiveCharacter=" + charID + "?Platform=SWITCH",
			OnlinePlatformName: "SWITCH",
		})
		sendCtrl(2, false, lb, lbits)
		hdr, _, err = ue5.ParseGamePacket(readUDP(t, c))
		if err != nil {
			t.Fatalf("welcome: %v", err)
		}
		sSeq = hdr.Seq

		jb, jbits := ue5.EncodeJoin()
		sendCtrl(3, false, jb, jbits)
		return c, sSeq, cSeq
	}

	// Alice joins -> receives her initial actor bunches (ch 4..7 open + possess +
	// ClientRestart on ch 6 + AbilitySystem init + ActivatableAbilities + InventoryManagerComponent).
	cAlice, _, _ := joinPeer("prof-alice", "char-alice")
	gotClientRestart := false
	aliceOwnCh := map[uint32]bool{}
	aliceLastChSeq := map[uint32]uint32{}
	for i := 0; i < 32; i++ {
		_ = cAlice.SetReadDeadline(time.Now().Add(250 * time.Millisecond))
		buf := make([]byte, 2048)
		n, err := cAlice.Read(buf)
		if err != nil {
			break
		}
		_, bunches, err := ue5.ParseGamePacket(buf[:n])
		if err != nil || len(bunches) != 1 {
			t.Fatalf("alice initial actor %d: bunches=%d err=%v", i, len(bunches), err)
		}
		b := bunches[0]
		if b.Partial && b.HasPackageMapExports {
			t.Fatalf("alice ch=%d partial bunch must not carry HasPackageMapExports (UChannel::ReceivedNextBunch 0x2b17270 discards trailing payload): %+v", b.ChIndex, b)
		}
		if b.Partial && !b.PartialFinal && b.DataBits%8 != 0 {
			t.Fatalf("alice ch=%d non-final partial bunch must be byte-aligned (0x2b17270:309), got %d bits", b.ChIndex, b.DataBits)
		}
		if b.Reliable {
			if prev, ok := aliceLastChSeq[b.ChIndex]; ok {
				want := (prev + 1) % ue5.MaxChSequence
				if b.ChSequence != want {
					t.Fatalf("alice ch=%d ChSequence collision/gap: prev=%d got=%d want=%d (partial=%v)", b.ChIndex, prev, b.ChSequence, want, b.Partial)
				}
			}
			aliceLastChSeq[b.ChIndex] = b.ChSequence
		}
		if b.Open {
			aliceOwnCh[b.ChIndex] = true
		}
		if b.ChIndex == 6 && !b.Open {
			if blks, berr := ue5.ParseActorContentBlocks(b.Data, b.DataBits, b.HasPackageMapExports); berr == nil {
				for _, blk := range blks {
					if !blk.HasRepLayout && blk.IsActor {
						if rpc, rerr := ue5.ParseActorRPC(blk, ue5.PCMaxNetFieldIndex); rerr == nil && rpc.FieldNetIndex == ue5.RPCClientRestart {
							gotClientRestart = true
						}
					}
				}
			}
		}
	}
	if !gotClientRestart || !aliceOwnCh[4] || !aliceOwnCh[5] || !aliceOwnCh[6] || !aliceOwnCh[7] {
		t.Fatalf("alice initial spawn incomplete: gotClientRestart=%v openCh=%v", gotClientRestart, aliceOwnCh)
	}

	// Bob joins -> Bob receives his own bunches + 2 simulated-proxy bunches for Alice (ch 8,9)
	// plus initial Overworld mobs & loot chests (ch >= 10).
	cBob, _, _ := joinPeer("prof-bob", "char-bob")
	bobOpenCh := map[uint32]bool{}
	for i := 0; i < 64 && len(bobOpenCh) < 6; i++ {
		_, bunches, err := ue5.ParseGamePacket(readUDP(t, cBob))
		if err != nil || len(bunches) != 1 {
			t.Fatalf("bob actor %d: bunches=%d err=%v", i, len(bunches), err)
		}
		if bunches[0].Open {
			bobOpenCh[bunches[0].ChIndex] = true
		}
	}
	for _, ch := range []uint32{4, 5, 6, 7, 8, 9} {
		if !bobOpenCh[ch] {
			t.Fatalf("bob missing opened ActorChannel %d (got %v)", ch, bobOpenCh)
		}
	}

	// Alice simultaneously receives 2 simulated-proxy channels for Bob (ch 8, 9).
	for i := 0; i < 64 && (!aliceOwnCh[8] || !aliceOwnCh[9]); i++ {
		_, bunches, err := ue5.ParseGamePacket(readUDP(t, cAlice))
		if err != nil || len(bunches) != 1 {
			t.Fatalf("alice remote actor %d: bunches=%d err=%v", i, len(bunches), err)
		}
		if bunches[0].Open {
			aliceOwnCh[bunches[0].ChIndex] = true
		}
	}
	if !aliceOwnCh[8] || !aliceOwnCh[9] {
		t.Fatalf("alice missing Bob simulated proxy channels 8 & 9 (got %v)", aliceOwnCh)
	}

	// Alice sends ServerMovePacked on Hero ch=7 -> Alice gets ClientAckGoodMove
	// and Bob receives ReplicatedMovement update on Alice's simulated proxy ch=9!
	inner := ue5.NewBitWriter(512)
	inner.WriteUint32(0x41200000) // float32(10.0)
	ue5.WritePackedVectorLWC(inner, ue5.Vec3{X: 700, Y: 0, Z: 0})
	ue5.WritePackedVectorLWC(inner, ue5.Vec3{X: -266800, Y: -12750, Z: 6292})
	inner.WriteBit(0)
	inner.WriteBit(1)
	inner.WriteUint16(16384) // Yaw 90
	inner.WriteBit(0)
	inner.WriteBit(0) // flags=0
	inner.WriteBit(0) // base=nil
	inner.WriteBit(0) // bone=None
	inner.WriteBit(0) // mode=Walking

	param := ue5.NewBitWriter(512)
	param.WriteBit(1)
	param.WriteIntPacked(uint32(inner.NumBits()))
	for i := 0; i < inner.NumBits(); i++ {
		b := (inner.Bytes()[i>>3] >> uint(i&7)) & 1
		param.WriteBit(b)
	}
	moveBunch := ue5.BuildActorRPCBunch(7, 0, false, ue5.RPCHeroServerMovePacked, ue5.HeroMaxNetFieldIndex, param.Bytes(), param.NumBits())
	moveRaw := ue5.MarshalGamePacket(ue5.PacketHeader{Seq: 500, AckedSeq: 1, History: 1, HistWords: 1}, moveBunch)
	if _, err := cAlice.Write(moveRaw); err != nil {
		t.Fatalf("alice write ServerMovePacked: %v", err)
	}

	// Alice should receive ClientAckGoodMove on ch=7 (skip any trailing partial
	// chunks of world mobs/chests or Bob's simulated proxy Hero+Inventory open bunch).
	var ackBunch *ue5.Bunch
	for i := 0; i < 64; i++ {
		_, aBunches, err := ue5.ParseGamePacket(readUDP(t, cAlice))
		if err != nil || len(aBunches) != 1 {
			t.Fatalf("alice read packet %d: bunches=%+v err=%v", i, aBunches, err)
		}
		if aBunches[0].ChIndex == 7 && !aBunches[0].Reliable {
			ackBunch = aBunches[0]
			break
		}
	}
	if ackBunch == nil {
		t.Fatalf("alice did not receive ClientAckGoodMove on ch=7")
	}
	aBlks, err := ue5.ParseActorContentBlocks(ackBunch.Data, ackBunch.DataBits, false)
	if err != nil || len(aBlks) != 1 {
		t.Fatalf("alice ack content blocks: len=%d err=%v", len(aBlks), err)
	}
	aRPC, err := ue5.ParseActorRPC(aBlks[0], ue5.HeroMaxNetFieldIndex)
	if err != nil || aRPC.FieldNetIndex != ue5.RPCHeroClientAckGoodMove {
		t.Fatalf("alice expected RPCHeroClientAckGoodMove, got rpc=%+v err=%v", aRPC, err)
	}

	// Bob should receive Alice's updated ReplicatedMovement on ch=9 (Alice's simulated proxy Hero).
	var bobMoveBunch *ue5.Bunch
	for i := 0; i < 96; i++ {
		_, bBunches, err := ue5.ParseGamePacket(readUDP(t, cBob))
		if err != nil || len(bBunches) != 1 {
			t.Fatalf("bob read packet %d: bunches=%+v err=%v", i, bBunches, err)
		}
		if bBunches[0].ChIndex == 9 && !bBunches[0].Reliable {
			bobMoveBunch = bBunches[0]
			break
		}
	}
	if bobMoveBunch == nil {
		t.Fatalf("bob expected unreliable ReplicatedMovement on ch=9")
	}

	// Verify server snapshot updated Alice's live coordinates & MoveCount.
	snap, ok := broker.Snapshot(party.ID)
	if !ok {
		t.Fatalf("missing snapshot")
	}
	foundAlice := false
	for _, pl := range snap.JoinedPlayers {
		if pl.PrimaryUserID == "prof-alice" {
			foundAlice = true
			if pl.MoveCount != 1 || pl.PosX != -266800 || pl.PosY != -12750 || pl.PosZ != 6292 {
				t.Fatalf("alice position not updated in snapshot: %+v", pl)
			}
		}
	}
	if !foundAlice {
		t.Fatalf("alice missing from snapshot")
	}
}

func TestToggleEquipAndSalvageInventory(t *testing.T) {
	peer := &cleanPeer{
		inventory: defaultHeroEquipment(1, 0),
		invRepKey: 1,
	}
	// Equip Axe (1005) from MeleeWeapon bag -> swaps Sword (1001) to bag.
	action, item, slot, changed := toggleEquipItemLocked(peer, 1005, "")
	if !changed || action != "equip" || item != "SW.Item.Axe" || slot != "SW.ItemSlot.Equipment.MeleeWeapon" {
		t.Fatalf("equip axe failed: action=%q item=%q slot=%q changed=%v", action, item, slot, changed)
	}
	if peer.invRepKey != 2 {
		t.Fatalf("expected invRepKey=2, got %d", peer.invRepKey)
	}
	if got := peer.inventory[0].Items; len(got) != 1 || got[0].ItemData.SessionUID != 1005 || got[0].EquippedSlot != "SW.ItemSlot.Equipment.MeleeWeapon" {
		t.Fatalf("expected Axe equipped in slot 0, got %+v", got)
	}
	if got := peer.inventory[4].Items; len(got) != 1 || got[0].ItemData.SessionUID != 1001 || got[0].EquippedSlot != "" {
		t.Fatalf("expected Sword moved to melee bag, got %+v", got)
	}

	// Calling again on equipped Axe (1005) unequips it back to bag.
	action, item, slot, changed = toggleEquipItemLocked(peer, 1005, "")
	if !changed || action != "unequip" || item != "SW.Item.Axe" || slot != "SW.ItemSlot.Inventory.MeleeWeapon" {
		t.Fatalf("unequip axe failed: action=%q item=%q slot=%q changed=%v", action, item, slot, changed)
	}
	if len(peer.inventory[0].Items) != 0 || len(peer.inventory[4].Items) != 2 {
		t.Fatalf("unexpected melee slot/bag counts after unequip: eq=%d bag=%d", len(peer.inventory[0].Items), len(peer.inventory[4].Items))
	}

	// Salvaging 1005 (in bag) removes it and awards Emeralds, while 1002 (equipped Bow) is protected.
	removed, earned := salvageItemsLocked(peer, []uint64{1005, 1002})
	if removed != 1 || earned <= 0 {
		t.Fatalf("expected 1 item salvaged awarding emeralds, got removed=%d earned=%v", removed, earned)
	}
	if len(peer.inventory[1].Items) != 1 || peer.inventory[1].Items[0].ItemData.SessionUID != 1002 {
		t.Fatalf("equipped Bow should not be salvaged: %+v", peer.inventory[1].Items)
	}
	if len(peer.inventory[4].Items) != 1 || peer.inventory[4].Items[0].ItemData.SessionUID != 1001 {
		t.Fatalf("expected only Sword remaining in melee bag, got %+v", peer.inventory[4].Items)
	}
}
