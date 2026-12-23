package ue5

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
	"net/netip"
	"sync"
	"time"
)

// Verified constants from Minecraft Dungeons II (Switch v1.2.2.0, UE 5.6):
//   - net.MinHandshakeVersion     = 3 (0x9a801e0)
//   - net.CurrentHandshakeVersion = 4 (0x9a801e4)
//   - EngineNetworkVersion        = 42 (0x2a, GUID 62915CA3-1C8E4BF7-A30E12C7-C8219DF7)
//   - GameNetworkVersion          = 0  (GUID CC400D24-E0E94E7B-9BF9A283-DCC0C027)
const (
	MinHandshakeVersion     uint8  = 3
	CurrentHandshakeVersion uint8  = 4
	EngineNetworkVersion    uint32 = 42
	GameNetworkVersion      uint32 = 0

	// CookieSize is the 20-byte stateless handshake cookie size (SHA-1/truncated HMAC).
	CookieSize = 20

	// PacketSeqMask masks the 14-bit UE5 packet sequence number derived from Cookie[0..3].
	PacketSeqMask uint16 = 0x3FFF
)

// HandshakePacketType matches UE 5.6 EHandshakePacketType.
type HandshakePacketType uint8

const (
	HandshakeInitialPacket   HandshakePacketType = 0
	HandshakeChallenge       HandshakePacketType = 1
	HandshakeResponse        HandshakePacketType = 2
	HandshakeAck             HandshakePacketType = 3
	HandshakeRestart         HandshakePacketType = 4
	HandshakeRestartResponse HandshakePacketType = 5
	HandshakeVersionUpgrade  HandshakePacketType = 6
)

func (t HandshakePacketType) String() string {
	switch t {
	case HandshakeInitialPacket:
		return "InitialPacket"
	case HandshakeChallenge:
		return "Challenge"
	case HandshakeResponse:
		return "Response"
	case HandshakeAck:
		return "Ack"
	case HandshakeRestart:
		return "RestartHandshake"
	case HandshakeRestartResponse:
		return "RestartResponse"
	case HandshakeVersionUpgrade:
		return "VersionUpgrade"
	default:
		return "Unknown"
	}
}

// HandshakePacket represents one parsed UE 5.6 StatelessConnectHandlerComponent
// handshake datagram (versions 3 and 4).
type HandshakePacket struct {
	SessionID             uint8 // 2 bits (v3+)
	ClientID              uint8 // 3 bits (v3+)
	RestartHandshake      bool  // 1 bit
	MinVersion            uint8 // 1 byte
	CurVersion            uint8 // 1 byte
	PacketType            HandshakePacketType
	SentPacketCount       uint8  // 1 byte
	NetworkVersion        uint32 // 4 bytes (v2+)
	EngineNetworkFeatures uint16 // 2 bytes (v2+)
	SecretID              uint8  // 1 bit
	Timestamp             float64
	Cookie                [CookieSize]byte
	HasOrigCookie         bool
	OrigCookie            [CookieSize]byte
}

// InitialSequences returns the 14-bit (initialServerSeq, initialClientSeq)
// derived from the first 4 bytes of Cookie, matching UE 5.6 0x2eca1e8..0x2eca200.
func (p *HandshakePacket) InitialSequences() (serverSeq, clientSeq uint16) {
	serverSeq = binary.LittleEndian.Uint16(p.Cookie[0:2]) & PacketSeqMask
	clientSeq = binary.LittleEndian.Uint16(p.Cookie[2:4]) & PacketSeqMask
	return serverSeq, clientSeq
}

var (
	ErrNotHandshake     = errors.New("ue5: not a handshake packet")
	ErrUnsupportedHSVer = errors.New("ue5: unsupported handshake version")
	ErrInvalidCookie    = errors.New("ue5: invalid handshake cookie")
	ErrStaleTimestamp   = errors.New("ue5: stale handshake timestamp")
)

// ParsePacketPrefix reads the 6-bit UE 5.6 v3/v4 prefix shared by every packet:
// SessionID (2 bits), ClientID (3 bits), and bHandshakePacket (1 bit).
func ParsePacketPrefix(r *BitReader) (sessionID, clientID uint8, isHandshake bool, err error) {
	s, err := r.ReadBits(2)
	if err != nil {
		return 0, 0, false, err
	}
	c, err := r.ReadBits(3)
	if err != nil {
		return 0, 0, false, err
	}
	hs, err := r.ReadBit()
	if err != nil {
		return 0, 0, false, err
	}
	return uint8(s), uint8(c), hs != 0, nil
}

// WritePacketPrefix writes the 6-bit UE 5.6 v3/v4 prefix.
func WritePacketPrefix(w *BitWriter, sessionID, clientID uint8, isHandshake bool) {
	w.WriteBits(uint64(sessionID&0x3), 2)
	w.WriteBits(uint64(clientID&0x7), 3)
	if isHandshake {
		w.WriteBit(1)
	} else {
		w.WriteBit(0)
	}
}

// ParseHandshakePacket decodes a UE 5.6 StatelessConnect handshake UDP datagram.
// Returns (pkt, true, nil) for a handshake packet, (nil, false, nil) if the
// datagram is a non-handshake gameplay packet, or an error if malformed.
func ParseHandshakePacket(raw []byte) (*HandshakePacket, bool, error) {
	r, err := NewPacketBitReader(raw)
	if err != nil {
		return nil, false, err
	}
	sessID, clientID, isHS, err := ParsePacketPrefix(r)
	if err != nil {
		return nil, false, err
	}
	if !isHS {
		return nil, false, nil
	}
	restartBit, err := r.ReadBit()
	if err != nil {
		return nil, true, err
	}
	minVer, err := r.ReadUint8()
	if err != nil {
		return nil, true, err
	}
	curVer, err := r.ReadUint8()
	if err != nil {
		return nil, true, err
	}
	if curVer < MinHandshakeVersion || curVer > CurrentHandshakeVersion {
		return nil, true, ErrUnsupportedHSVer
	}
	pktType, err := r.ReadUint8()
	if err != nil {
		return nil, true, err
	}
	sentCount, err := r.ReadUint8()
	if err != nil {
		return nil, true, err
	}
	netVer, err := r.ReadUint32()
	if err != nil {
		return nil, true, err
	}
	netFeatures, err := r.ReadUint16()
	if err != nil {
		return nil, true, err
	}
	secretID, err := r.ReadBit()
	if err != nil {
		return nil, true, err
	}
	ts, err := r.ReadFloat64()
	if err != nil {
		return nil, true, err
	}
	cookieBytes, err := r.ReadBytes(CookieSize)
	if err != nil {
		return nil, true, err
	}
	pkt := &HandshakePacket{
		SessionID:             sessID,
		ClientID:              clientID,
		RestartHandshake:      restartBit != 0,
		MinVersion:            minVer,
		CurVersion:            curVer,
		PacketType:            HandshakePacketType(pktType),
		SentPacketCount:       sentCount,
		NetworkVersion:        netVer,
		EngineNetworkFeatures: netFeatures,
		SecretID:              secretID,
		Timestamp:             ts,
	}
	copy(pkt.Cookie[:], cookieBytes)
	if pkt.RestartHandshake && r.BytesLeft() >= CookieSize {
		origBytes, err := r.ReadBytes(CookieSize)
		if err != nil {
			return nil, true, err
		}
		pkt.HasOrigCookie = true
		copy(pkt.OrigCookie[:], origBytes)
	}
	return pkt, true, nil
}

// Marshal encodes a HandshakePacket in UE 5.6 StatelessConnect wire format
// including random anti-amplification padding (8..16 bytes) and termination bit.
func (p *HandshakePacket) Marshal() []byte {
	w := NewBitWriter(512)
	curVer := p.CurVersion
	if curVer == 0 {
		curVer = CurrentHandshakeVersion
	}
	minVer := p.MinVersion
	if minVer == 0 {
		minVer = MinHandshakeVersion
	}
	WritePacketPrefix(w, p.SessionID, p.ClientID, true)
	if p.RestartHandshake {
		w.WriteBit(1)
	} else {
		w.WriteBit(0)
	}
	w.WriteUint8(minVer)
	w.WriteUint8(curVer)
	w.WriteUint8(uint8(p.PacketType))
	w.WriteUint8(p.SentPacketCount)
	w.WriteUint32(p.NetworkVersion)
	w.WriteUint16(p.EngineNetworkFeatures)
	w.WriteBit(p.SecretID & 1)
	w.WriteFloat64(p.Timestamp)
	w.WriteBytes(p.Cookie[:])
	if p.RestartHandshake && p.HasOrigCookie {
		w.WriteBytes(p.OrigCookie[:])
	}
	// CapHandshakePacket adds 8..16 random padding bytes in UE 5.6 (0x2eca4a0..0x2eca574).
	var pad [12]byte
	_, _ = rand.Read(pad[:])
	w.WriteBytes(pad[:])
	w.AppendTerminationBit()
	return w.Bytes()
}

// StatelessHandshake manages server-side UE 5.6 StatelessConnect challenges,
// cookie verification, and rotating HMAC secrets.
type StatelessHandshake struct {
	mu           sync.Mutex
	secrets      [2][32]byte
	activeSecret uint8
	startTime    time.Time
	maxCookieAge float64 // seconds
}

// NewStatelessHandshake creates a StatelessHandshake with fresh random secrets.
func NewStatelessHandshake() *StatelessHandshake {
	h := &StatelessHandshake{
		startTime:    time.Now(),
		maxCookieAge: 30.0,
	}
	_, _ = rand.Read(h.secrets[0][:])
	_, _ = rand.Read(h.secrets[1][:])
	return h
}

func (h *StatelessHandshake) nowSeconds() float64 {
	return time.Since(h.startTime).Seconds() + 1.0
}

func (h *StatelessHandshake) computeCookie(addr netip.AddrPort, secretID uint8, ts float64) [CookieSize]byte {
	h.mu.Lock()
	secret := h.secrets[secretID&1]
	h.mu.Unlock()

	mac := hmac.New(sha256.New, secret[:])
	var tsBuf [8]byte
	binary.LittleEndian.PutUint64(tsBuf[:], math.Float64bits(ts))
	mac.Write(tsBuf[:])
	mac.Write([]byte(addr.String()))
	sum := mac.Sum(nil)
	var cookie [CookieSize]byte
	copy(cookie[:], sum[:CookieSize])
	return cookie
}

// Handle processes an incoming HandshakePacket from addr.
//   - For InitialPacket -> returns a Challenge packet to send back (verified=false).
//   - For Response -> verifies HMAC cookie and timestamp; returns an Ack packet
//     and verified=true with the accepted HandshakePacket (whose InitialSequences
//     seed the connection's packet IDs).
//   - For RestartResponse -> verifies and returns Ack.
func (h *StatelessHandshake) Handle(addr netip.AddrPort, in *HandshakePacket) (reply []byte, verified bool, err error) {
	switch in.PacketType {
	case HandshakeInitialPacket, HandshakeRestart:
		ts := h.nowSeconds()
		h.mu.Lock()
		secID := h.activeSecret
		h.mu.Unlock()
		cookie := h.computeCookie(addr, secID, ts)
		out := &HandshakePacket{
			SessionID:             in.SessionID,
			ClientID:              in.ClientID,
			RestartHandshake:      in.RestartHandshake,
			MinVersion:            MinHandshakeVersion,
			CurVersion:            in.CurVersion,
			PacketType:            HandshakeChallenge,
			SentPacketCount:       in.SentPacketCount,
			NetworkVersion:        in.NetworkVersion,
			EngineNetworkFeatures: in.EngineNetworkFeatures,
			SecretID:              secID,
			Timestamp:             ts,
			Cookie:                cookie,
		}
		return out.Marshal(), false, nil

	case HandshakeResponse, HandshakeRestartResponse:
		now := h.nowSeconds()
		if in.Timestamp <= 0 || math.Abs(now-in.Timestamp) > h.maxCookieAge {
			return nil, false, ErrStaleTimestamp
		}
		expected := h.computeCookie(addr, in.SecretID, in.Timestamp)
		if !hmac.Equal(in.Cookie[:], expected[:]) {
			return nil, false, ErrInvalidCookie
		}
		out := &HandshakePacket{
			SessionID:             in.SessionID,
			ClientID:              in.ClientID,
			RestartHandshake:      in.RestartHandshake,
			MinVersion:            MinHandshakeVersion,
			CurVersion:            in.CurVersion,
			PacketType:            HandshakeAck,
			SentPacketCount:       in.SentPacketCount,
			NetworkVersion:        in.NetworkVersion,
			EngineNetworkFeatures: in.EngineNetworkFeatures,
			SecretID:              in.SecretID,
			Timestamp:             in.Timestamp,
			Cookie:                in.Cookie,
		}
		return out.Marshal(), true, nil

	default:
		return nil, false, nil
	}
}
