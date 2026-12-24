package ue5

import (
	"errors"
	"fmt"
)

// Channel indices and names matching Engine/Config/BaseEngine.ini.
const (
	ChIndexControl    uint32 = 0
	ChIndexVoice      uint32 = 1
	ChIndexDataStream uint32 = 2

	MaxChSequence uint32 = 1024 // UE5 MAX_CHSEQUENCE (10 bits)
	MaxChannels   uint32 = 10240
	MaxPacket     uint32 = 1024          // UNetConnection::MaxPacket in Switch v1.2.2.0
	MaxPacketBits uint32 = MaxPacket * 8 // 8192 (13-bit SerializeInt for BunchDataBits)

	JitterClockUnset uint32 = 1023 // UE5 10-bit sentinel when jitter clock is unset
)

// CloseReason matches UE 5.6 EChannelCloseReason (4 bits).
type CloseReason uint8

const (
	CloseDestroyed CloseReason = 0
	CloseDormancy  CloseReason = 1
	CloseLevelUnld CloseReason = 2
	CloseRelevancy CloseReason = 3
	CloseTearOff   CloseReason = 4
)

// PacketHeader holds the UE 5.6 FNetPacketNotify header carried at the front
// of every non-handshake gameplay packet (immediately after the 6-bit prefix).
type PacketHeader struct {
	SessionID          uint8
	ClientID           uint8
	Seq                uint16    // 14-bit packet sequence
	AckedSeq           uint16    // 14-bit last received peer sequence
	History            uint64    // lower 64 bits of ack bitmask (words 0..1)
	HistoryWords       [8]uint32 // full up-to-256-bit FNetPacketNotify ack bitmask
	HistWords          uint8     // number of 32-bit history words (1..8)
	HasJitterClock     bool
	JitterClockTime    uint32 // 10-bit ms [0..999] or 1023 (unset)
	HasServerFrameTime bool
}

// Bunch represents one UE 5.6 FInBunch / FOutBunch inside a gameplay packet.
type Bunch struct {
	Control              bool
	Open                 bool
	Close                bool
	CloseReason          CloseReason
	IsReplicationPaused  bool
	Reliable             bool
	ChIndex              uint32
	HasPackageMapExports bool
	HasMustBeMappedGUIDs bool
	Partial              bool
	PartialInitial       bool
	PartialFinal         bool
	ChSequence           uint32
	ChName               string
	Data                 []byte
	DataBits             int
}

// ParseGamePacket decodes a non-handshake UE 5.6 UDP packet into its header
// and all contained bunches.
func ParseGamePacket(raw []byte) (*PacketHeader, []*Bunch, error) {
	r, err := NewPacketBitReader(raw)
	if err != nil {
		return nil, nil, err
	}
	// UE 5.6 gameplay packets carry two trailing termination '1' bits:
	// the outer PacketHandler termination bit (stripped above) and the inner
	// UNetConnection::LowLevelSend termination bit. Strip the inner bit.
	if err := r.StripInnerTerminationBit(); err != nil {
		return nil, nil, err
	}
	sessID, clientID, isHS, err := ParsePacketPrefix(r)
	if err != nil {
		return nil, nil, err
	}
	if isHS {
		return nil, nil, errors.New("ue5: expected gameplay packet, got handshake")
	}

	// FNetPacketNotify::ReadHeader (UE 5.x):
	//   uint32 PackedHeader = (Seq << 18) | (AckedSeq << 4) | (HistoryWordCount & 0xF)
	packed, err := r.ReadUint32()
	if err != nil {
		return nil, nil, err
	}
	seq := uint16((packed >> 18) & 0x3FFF)
	ackedSeq := uint16((packed >> 4) & 0x3FFF)
	wordCount := uint8((packed & 0xF) + 1)

	var history uint64
	var histWords [8]uint32
	for i := uint8(0); i < wordCount; i++ {
		w, err := r.ReadUint32()
		if err != nil {
			return nil, nil, err
		}
		if i < 8 {
			histWords[i] = w
		}
		if i < 2 {
			history |= uint64(w) << (uint(i) * 32)
		}
	}

	// UE 5.6 UNetConnection::ReceivedPacket (0x2e643d8..0x2e64424, 0x2e64610):
	//   1 bit bHasJitterClockTime;
	//   if 1:
	//     SerializeInt(JitterClockTime, 1024) (10 bits)
	//     ReadPacketInfo(bHasPacketInfo=1) (0x2e63e9c):
	//       1 bit bHasServerFrameTime; if 1 -> uint8 ServerFrameTime
	//   if 0:
	//     ReadPacketInfo(bHasPacketInfo=0) returns immediately without reading bits.
	var hasJitter bool
	var jitterClock uint32
	var hasServerFrameTime bool
	if r.BitsLeft() >= 1 {
		bj, err := r.ReadBit()
		if err != nil {
			return nil, nil, err
		}
		if bj != 0 {
			hasJitter = true
			jc, err := r.ReadInt(1024)
			if err != nil {
				return nil, nil, err
			}
			jitterClock = jc
			if r.BitsLeft() >= 1 {
				bf, err := r.ReadBit()
				if err != nil {
					return nil, nil, err
				}
				hasServerFrameTime = bf != 0
				if hasServerFrameTime && r.BitsLeft() >= 8 {
					if _, err := r.ReadUint8(); err != nil {
						return nil, nil, err
					}
				}
			}
		}
	}

	hdr := &PacketHeader{
		SessionID:          sessID,
		ClientID:           clientID,
		Seq:                seq,
		AckedSeq:           ackedSeq,
		History:            history,
		HistoryWords:       histWords,
		HistWords:          wordCount,
		HasJitterClock:     hasJitter,
		JitterClockTime:    jitterClock,
		HasServerFrameTime: hasServerFrameTime,
	}

	var bunches []*Bunch
	for r.BitsLeft() >= 8 {
		b, err := readBunch(r)
		if err != nil {
			return hdr, bunches, err
		}
		bunches = append(bunches, b)
	}
	return hdr, bunches, nil
}

func readBunch(r *BitReader) (*Bunch, error) {
	b := &Bunch{}
	v, err := r.ReadBit()
	if err != nil {
		return nil, err
	}
	b.Control = v != 0
	if b.Control {
		v, err = r.ReadBit()
		if err != nil {
			return nil, err
		}
		b.Open = v != 0
		v, err = r.ReadBit()
		if err != nil {
			return nil, err
		}
		b.Close = v != 0
		if b.Close {
			cr, err := r.ReadBits(4)
			if err != nil {
				return nil, err
			}
			b.CloseReason = CloseReason(cr)
		}
	}
	v, err = r.ReadBit()
	if err != nil {
		return nil, err
	}
	b.IsReplicationPaused = v != 0

	v, err = r.ReadBit()
	if err != nil {
		return nil, err
	}
	b.Reliable = v != 0

	chIdx, err := r.ReadIntPacked()
	if err != nil {
		return nil, err
	}
	b.ChIndex = chIdx

	v, err = r.ReadBit()
	if err != nil {
		return nil, err
	}
	b.HasPackageMapExports = v != 0

	v, err = r.ReadBit()
	if err != nil {
		return nil, err
	}
	b.HasMustBeMappedGUIDs = v != 0

	v, err = r.ReadBit()
	if err != nil {
		return nil, err
	}
	b.Partial = v != 0

	if b.Reliable {
		seq, err := r.ReadInt(MaxChSequence)
		if err != nil {
			return nil, err
		}
		b.ChSequence = seq
	}

	if b.Partial {
		v, err = r.ReadBit()
		if err != nil {
			return nil, err
		}
		b.PartialInitial = v != 0
		// UE 5.6 (EngineNetVer >= 36, 0x2e64dd4 & 0x2e656f0..0x2e6577c):
		// extra partial flag bit (bit 9) serialized between bPartialInitial and bPartialFinal.
		if _, err = r.ReadBit(); err != nil {
			return nil, err
		}
		v, err = r.ReadBit()
		if err != nil {
			return nil, err
		}
		b.PartialFinal = v != 0
	}

	if b.Reliable || b.Open {
		// Channel name: 1 bit bHardcoded; if 1 -> packed EName index, else FString + number.
		hardcoded, err := r.ReadBit()
		if err != nil {
			return nil, err
		}
		if hardcoded != 0 {
			nameIdx, err := r.ReadIntPacked()
			if err != nil {
				return nil, err
			}
			b.ChName = hardcodedChannelName(nameIdx)
		} else {
			nameStr, err := r.ReadFString()
			if err != nil {
				return nil, err
			}
			_, err = r.ReadInt32() // FName number
			if err != nil {
				return nil, err
			}
			b.ChName = nameStr
		}
	}

	// UE 5.6 UNetConnection::ReceivedPacket (0x2e65910):
	//   SerializeInt(BunchDataBits, MaxPacket * 8) -> 13 bits for MaxPacket=1024.
	dataBits, err := r.ReadInt(MaxPacketBits)
	if err != nil {
		return nil, err
	}
	if int(dataBits) > r.BitsLeft() {
		return nil, fmt.Errorf("ue5: bunch claims %d bits, only %d left", dataBits, r.BitsLeft())
	}
	bw := NewBitWriter(int(dataBits))
	rem := int(dataBits)
	for rem >= 8 {
		by, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		bw.WriteUint8(by)
		rem -= 8
	}
	if rem > 0 {
		bits, err := r.ReadBits(rem)
		if err != nil {
			return nil, err
		}
		bw.WriteBits(bits, rem)
	}
	b.Data = bw.Bytes()
	b.DataBits = int(dataBits)
	return b, nil
}

// MarshalGamePacket encodes a PacketHeader and zero or more Bunches into a
// wire-ready UE 5.6 UDP gameplay packet with trailing termination bit.
func MarshalGamePacket(hdr PacketHeader, bunches ...*Bunch) []byte {
	w := NewBitWriter(512)
	WritePacketPrefix(w, hdr.SessionID, hdr.ClientID, false)

	wordCount := hdr.HistWords
	if wordCount == 0 {
		wordCount = 1
	}
	if wordCount > 8 {
		wordCount = 8
	}
	packed := (uint32(hdr.Seq&0x3FFF) << 18) | (uint32(hdr.AckedSeq&0x3FFF) << 4) | uint32((wordCount-1)&0xF)
	w.WriteUint32(packed)
	for i := uint8(0); i < wordCount; i++ {
		if i < 2 {
			w.WriteUint32(uint32(hdr.History >> (uint(i) * 32)))
		} else {
			w.WriteUint32(0)
		}
	}

	// UE 5.6 JitterClockTime (bHasJitter=1, 10-bit clock or 1023 sentinel) + bHasServerFrameTime=0.
	w.WriteBit(1)
	jc := hdr.JitterClockTime
	if !hdr.HasJitterClock {
		jc = JitterClockUnset
	}
	w.WriteInt(jc, 1024)
	w.WriteBit(0)

	for _, b := range bunches {
		writeBunch(w, b)
	}
	// Inner UNetConnection termination bit + outer PacketHandler termination bit.
	w.AppendTerminationBit()
	w.AppendTerminationBit()
	return w.Bytes()
}

func writeBunch(w *BitWriter, b *Bunch) {
	if b.Control {
		w.WriteBit(1)
		if b.Open {
			w.WriteBit(1)
		} else {
			w.WriteBit(0)
		}
		if b.Close {
			w.WriteBit(1)
			w.WriteBits(uint64(b.CloseReason&0xF), 4)
		} else {
			w.WriteBit(0)
		}
	} else {
		w.WriteBit(0)
	}

	if b.IsReplicationPaused {
		w.WriteBit(1)
	} else {
		w.WriteBit(0)
	}
	if b.Reliable {
		w.WriteBit(1)
	} else {
		w.WriteBit(0)
	}
	w.WriteIntPacked(b.ChIndex)

	if b.HasPackageMapExports {
		w.WriteBit(1)
	} else {
		w.WriteBit(0)
	}
	if b.HasMustBeMappedGUIDs {
		w.WriteBit(1)
	} else {
		w.WriteBit(0)
	}
	if b.Partial {
		w.WriteBit(1)
	} else {
		w.WriteBit(0)
	}

	if b.Reliable {
		w.WriteInt(b.ChSequence%MaxChSequence, MaxChSequence)
	}
	if b.Partial {
		if b.PartialInitial {
			w.WriteBit(1)
		} else {
			w.WriteBit(0)
		}
		// UE 5.6 (EngineNetVer >= 36, 0x2e656f0..0x2e6577c): extra partial flag bit (0).
		w.WriteBit(0)
		if b.PartialFinal {
			w.WriteBit(1)
		} else {
			w.WriteBit(0)
		}
	}
	if b.Reliable || b.Open {
		name := b.ChName
		if name == "" {
			if b.ChIndex == ChIndexControl {
				name = "Control"
			} else {
				name = "Actor"
			}
		}
		if idx, ok := hardcodedChannelIndex(name); ok {
			w.WriteBit(1)
			w.WriteIntPacked(idx)
		} else {
			w.WriteBit(0)
			w.WriteFString(name)
			w.WriteInt32(0)
		}
	}

	dataBits := b.DataBits
	if dataBits == 0 && len(b.Data) > 0 {
		dataBits = len(b.Data) * 8
	}
	w.WriteInt(uint32(dataBits), MaxPacketBits)
	fullBytes := dataBits / 8
	remBits := dataBits % 8
	if fullBytes > 0 {
		w.WriteBytes(b.Data[:fullBytes])
	}
	if remBits > 0 {
		w.WriteBits(uint64(b.Data[fullBytes]), remBits)
	}
}

// UE 5.6 hardcoded EName indices verified in UNetConnection::ReceivedPacket
// (0x2e658cc -> 0xff Control, 0x2e658d4 -> 0x66 Actor, 0x2e65870 -> 0x100 Voice).
const (
	enameActor      uint32 = 102
	enameControl    uint32 = 255
	enameVoice      uint32 = 256
	enameDataStream uint32 = 304
)

func hardcodedChannelName(idx uint32) string {
	switch idx {
	case enameControl:
		return "Control"
	case enameActor:
		return "Actor"
	case enameVoice:
		return "Voice"
	case enameDataStream:
		return "DataStream"
	default:
		return fmt.Sprintf("EName(%d)", idx)
	}
}

func hardcodedChannelIndex(name string) (uint32, bool) {
	switch name {
	case "Control":
		return enameControl, true
	case "Actor":
		return enameActor, true
	case "Voice":
		return enameVoice, true
	case "DataStream":
		return enameDataStream, true
	default:
		return 0, false
	}
}

// PartialAssembler reassembles multi-packet UE 5.6 partial bunches per channel.
type PartialAssembler struct {
	byChannel map[uint32]*partialState
}

type partialState struct {
	initial Bunch
	buf     *BitWriter
}

func NewPartialAssembler() *PartialAssembler {
	return &PartialAssembler{byChannel: map[uint32]*partialState{}}
}

// Push feeds a bunch into the assembler. Non-partial bunches are returned
// immediately. Partial bunches return (nil, false) until PartialFinal arrives.
func (a *PartialAssembler) Push(b *Bunch) (*Bunch, bool) {
	if !b.Partial {
		return b, true
	}
	if b.PartialInitial {
		a.byChannel[b.ChIndex] = &partialState{
			initial: *b,
			buf:     NewBitWriter(b.DataBits * 2),
		}
	}
	st := a.byChannel[b.ChIndex]
	if st == nil {
		return nil, false
	}
	fullBytes := b.DataBits / 8
	remBits := b.DataBits % 8
	if fullBytes > 0 {
		st.buf.WriteBytes(b.Data[:fullBytes])
	}
	if remBits > 0 {
		st.buf.WriteBits(uint64(b.Data[fullBytes]), remBits)
	}
	if !b.PartialFinal {
		return nil, false
	}
	delete(a.byChannel, b.ChIndex)
	merged := st.initial
	merged.Close = b.Close
	merged.CloseReason = b.CloseReason
	merged.Partial = false
	merged.PartialInitial = false
	merged.PartialFinal = false
	merged.Data = st.buf.Bytes()
	merged.DataBits = st.buf.NumBits()
	return &merged, true
}
