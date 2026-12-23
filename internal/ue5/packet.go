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
	SessionID uint8
	ClientID  uint8
	Seq       uint16 // 14-bit packet sequence
	AckedSeq  uint16 // 14-bit last received peer sequence
	History   uint64 // up to 64-bit ack bitmask (optional words)
	HistWords uint8  // number of 32-bit history words (1..8)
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
	for i := uint8(0); i < wordCount; i++ {
		w, err := r.ReadUint32()
		if err != nil {
			return nil, nil, err
		}
		if i < 2 {
			history |= uint64(w) << (uint(i) * 32)
		}
	}

	// Optional packet jitter / timestamp bit (UE 5.x bHasServerFrameTime).
	// Read bunches until fewer than 8 bits remain.
	hdr := &PacketHeader{
		SessionID: sessID,
		ClientID:  clientID,
		Seq:       seq,
		AckedSeq:  ackedSeq,
		History:   history,
		HistWords: wordCount,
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

	dataBits, err := r.ReadIntPacked()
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

	for _, b := range bunches {
		writeBunch(w, b)
	}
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
	w.WriteIntPacked(uint32(dataBits))
	fullBytes := dataBits / 8
	remBits := dataBits % 8
	if fullBytes > 0 {
		w.WriteBytes(b.Data[:fullBytes])
	}
	if remBits > 0 {
		w.WriteBits(uint64(b.Data[fullBytes]), remBits)
	}
}

// UE5 hardcoded EName indices for standard channel names.
const (
	enameControl    uint32 = 301
	enameActor      uint32 = 302
	enameVoice      uint32 = 303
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
	byChannel map[uint32]*BitWriter
}

func NewPartialAssembler() *PartialAssembler {
	return &PartialAssembler{byChannel: map[uint32]*BitWriter{}}
}

// Push feeds a bunch into the assembler. Non-partial bunches are returned
// immediately. Partial bunches return (nil, false) until PartialFinal arrives.
func (a *PartialAssembler) Push(b *Bunch) (*Bunch, bool) {
	if !b.Partial {
		return b, true
	}
	if b.PartialInitial {
		a.byChannel[b.ChIndex] = NewBitWriter(b.DataBits * 2)
	}
	w := a.byChannel[b.ChIndex]
	if w == nil {
		return nil, false
	}
	fullBytes := b.DataBits / 8
	remBits := b.DataBits % 8
	if fullBytes > 0 {
		w.WriteBytes(b.Data[:fullBytes])
	}
	if remBits > 0 {
		w.WriteBits(uint64(b.Data[fullBytes]), remBits)
	}
	if !b.PartialFinal {
		return nil, false
	}
	delete(a.byChannel, b.ChIndex)
	merged := *b
	merged.Partial = false
	merged.PartialInitial = false
	merged.PartialFinal = false
	merged.Data = w.Bytes()
	merged.DataBits = w.NumBits()
	return &merged, true
}
