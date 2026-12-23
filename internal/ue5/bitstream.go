// Package ue5 implements a clean-room Unreal Engine 5.6 UDP networking stack
// (bitstream, StatelessConnect handshake v3/v4, NetConnection packet/ack/bunch
// framing, and ControlChannel login protocol) targeting Minecraft Dungeons II
// (Spicewood, Switch v1.2.2.0, EngineNetworkVersion 42).
package ue5

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"unicode/utf16"
)

var (
	ErrBitUnderflow  = errors.New("ue5: bitstream underflow")
	ErrInvalidString = errors.New("ue5: invalid FString")
	ErrMaxBound      = errors.New("ue5: SerializeInt max must be > 0")
)

// BitWriter packs bits LSB-first matching Unreal Engine's FBitWriter.
type BitWriter struct {
	buf     []byte
	numBits int
}

// NewBitWriter allocates a BitWriter with capacity for at least capBits bits.
func NewBitWriter(capBits int) *BitWriter {
	capBytes := (capBits + 7) / 8
	if capBytes < 64 {
		capBytes = 64
	}
	return &BitWriter{buf: make([]byte, 0, capBytes)}
}

// NumBits returns the total number of bits written.
func (w *BitWriter) NumBits() int { return w.numBits }

// Bytes returns a copy of the underlying byte buffer (zero-padded in the final byte).
func (w *BitWriter) Bytes() []byte {
	n := (w.numBits + 7) / 8
	out := make([]byte, n)
	copy(out, w.buf[:n])
	return out
}

// WriteBit appends a single bit (0 or 1).
func (w *BitWriter) WriteBit(b uint8) {
	byteIdx := w.numBits >> 3
	bitIdx := uint(w.numBits & 7)
	if byteIdx >= len(w.buf) {
		w.buf = append(w.buf, 0)
	}
	if b&1 != 0 {
		w.buf[byteIdx] |= 1 << bitIdx
	}
	w.numBits++
}

// WriteBits appends the lowest count bits of val (LSB-first).
func (w *BitWriter) WriteBits(val uint64, count int) {
	for i := 0; i < count; i++ {
		w.WriteBit(uint8((val >> uint(i)) & 1))
	}
}

// WriteBytes appends raw bytes bit-aligned at the current bit offset.
func (w *BitWriter) WriteBytes(b []byte) {
	if w.numBits&7 == 0 {
		byteIdx := w.numBits >> 3
		if byteIdx == len(w.buf) {
			w.buf = append(w.buf, b...)
		} else {
			w.buf = append(w.buf[:byteIdx], b...)
		}
		w.numBits += len(b) * 8
		return
	}
	for _, v := range b {
		w.WriteBits(uint64(v), 8)
	}
}

func (w *BitWriter) WriteUint8(v uint8)   { w.WriteBits(uint64(v), 8) }
func (w *BitWriter) WriteUint16(v uint16) { w.WriteBits(uint64(v), 16) }
func (w *BitWriter) WriteUint32(v uint32) { w.WriteBits(uint64(v), 32) }
func (w *BitWriter) WriteInt32(v int32)   { w.WriteBits(uint64(uint32(v)), 32) }
func (w *BitWriter) WriteUint64(v uint64) { w.WriteBits(v, 64) }
func (w *BitWriter) WriteFloat64(v float64) {
	w.WriteUint64(math.Float64bits(v))
}

// WriteInt implements Unreal Engine's FBitWriter::SerializeInt(Value, ValueMax).
// It emits the minimum bits needed to represent values in [0, maxVal).
func (w *BitWriter) WriteInt(val, maxVal uint32) {
	if maxVal <= 1 {
		return
	}
	var newVal uint32
	for mask := uint32(1); newVal+mask < maxVal && mask != 0; mask <<= 1 {
		if val&mask != 0 {
			w.WriteBit(1)
			newVal |= mask
		} else {
			w.WriteBit(0)
		}
	}
}

// WriteIntPacked implements Unreal Engine's FBitWriter::SerializeIntPacked.
// 7 data bits per byte, bit 0 of each byte is the "more bytes follow" flag.
func (w *BitWriter) WriteIntPacked(val uint32) {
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

// WriteFString encodes an Unreal FString (int32 length + NUL-terminated ASCII or UTF-16LE).
func (w *BitWriter) WriteFString(s string) {
	if s == "" {
		w.WriteInt32(0)
		return
	}
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 || s[i] == 0 {
			ascii = false
			break
		}
	}
	if ascii {
		w.WriteInt32(int32(len(s) + 1))
		w.WriteBytes([]byte(s))
		w.WriteUint8(0)
		return
	}
	u16 := utf16.Encode([]rune(s))
	w.WriteInt32(-int32(len(u16) + 1))
	var tmp [2]byte
	for _, c := range u16 {
		binary.LittleEndian.PutUint16(tmp[:], c)
		w.WriteBytes(tmp[:])
	}
	w.WriteUint16(0)
}

// AppendTerminationBit appends the trailing '1' bit Unreal uses to determine
// exact bit length of UDP packets (packet bit length = position of last '1' bit).
func (w *BitWriter) AppendTerminationBit() {
	w.WriteBit(1)
}

// BitReader reads LSB-first bits matching Unreal Engine's FBitReader.
type BitReader struct {
	buf     []byte
	pos     int
	numBits int
}

// NewBitReader creates a BitReader over buf with exact bit count numBits.
func NewBitReader(buf []byte, numBits int) *BitReader {
	if numBits < 0 {
		numBits = 0
	}
	if max := len(buf) * 8; numBits > max {
		numBits = max
	}
	return &BitReader{buf: buf, numBits: numBits}
}

// NewPacketBitReader trims Unreal's trailing termination '1' bit from a raw UDP
// packet and returns a BitReader positioned at bit 0.
func NewPacketBitReader(raw []byte) (*BitReader, error) {
	if len(raw) == 0 {
		return nil, ErrBitUnderflow
	}
	last := raw[len(raw)-1]
	if last == 0 {
		return nil, errors.New("ue5: missing trailing termination bit")
	}
	// Find highest set bit in the final byte; that bit is the termination marker.
	termBit := 7
	for termBit > 0 && (last&(1<<uint(termBit))) == 0 {
		termBit--
	}
	numBits := (len(raw)-1)*8 + termBit
	return NewBitReader(raw, numBits), nil
}

func (r *BitReader) Pos() int       { return r.pos }
func (r *BitReader) NumBits() int   { return r.numBits }
func (r *BitReader) BitsLeft() int  { return r.numBits - r.pos }
func (r *BitReader) BytesLeft() int { return r.BitsLeft() / 8 }

// StripInnerTerminationBit trims the inner UNetConnection trailing '1' bit
// (seeking backwards from numBits-1 for the last set bit, up to 8 bits).
func (r *BitReader) StripInnerTerminationBit() error {
	for i := r.numBits - 1; i >= r.pos && i >= r.numBits-8; i-- {
		if (r.buf[i>>3]>>uint(i&7))&1 != 0 {
			r.numBits = i
			return nil
		}
	}
	return errors.New("ue5: missing inner packet termination bit")
}

// ReadBit reads one bit.
func (r *BitReader) ReadBit() (uint8, error) {
	if r.pos >= r.numBits {
		return 0, ErrBitUnderflow
	}
	b := (r.buf[r.pos>>3] >> uint(r.pos&7)) & 1
	r.pos++
	return b, nil
}

// ReadBits reads count bits (0..64) LSB-first.
func (r *BitReader) ReadBits(count int) (uint64, error) {
	if count < 0 || count > 64 {
		return 0, fmt.Errorf("ue5: invalid bit count %d", count)
	}
	if r.pos+count > r.numBits {
		return 0, ErrBitUnderflow
	}
	var out uint64
	for i := 0; i < count; i++ {
		b := (r.buf[r.pos>>3] >> uint(r.pos&7)) & 1
		out |= uint64(b) << uint(i)
		r.pos++
	}
	return out, nil
}

// ReadBytes reads n bytes starting at the current bit offset.
func (r *BitReader) ReadBytes(n int) ([]byte, error) {
	if n < 0 || r.pos+n*8 > r.numBits {
		return nil, ErrBitUnderflow
	}
	out := make([]byte, n)
	if r.pos&7 == 0 {
		start := r.pos >> 3
		copy(out, r.buf[start:start+n])
		r.pos += n * 8
		return out, nil
	}
	for i := 0; i < n; i++ {
		v, err := r.ReadBits(8)
		if err != nil {
			return nil, err
		}
		out[i] = byte(v)
	}
	return out, nil
}

func (r *BitReader) ReadUint8() (uint8, error) {
	v, err := r.ReadBits(8)
	return uint8(v), err
}

func (r *BitReader) ReadUint16() (uint16, error) {
	v, err := r.ReadBits(16)
	return uint16(v), err
}

func (r *BitReader) ReadUint32() (uint32, error) {
	v, err := r.ReadBits(32)
	return uint32(v), err
}

func (r *BitReader) ReadInt32() (int32, error) {
	v, err := r.ReadUint32()
	return int32(v), err
}

func (r *BitReader) ReadUint64() (uint64, error) {
	return r.ReadBits(64)
}

func (r *BitReader) ReadFloat64() (float64, error) {
	v, err := r.ReadUint64()
	return math.Float64frombits(v), err
}

// ReadInt implements Unreal Engine's FBitReader::SerializeInt(Value, ValueMax).
func (r *BitReader) ReadInt(maxVal uint32) (uint32, error) {
	if maxVal == 0 {
		return 0, ErrMaxBound
	}
	if maxVal == 1 {
		return 0, nil
	}
	var val uint32
	for mask := uint32(1); val+mask < maxVal && mask != 0; mask <<= 1 {
		b, err := r.ReadBit()
		if err != nil {
			return 0, err
		}
		if b != 0 {
			val |= mask
		}
	}
	return val, nil
}

// ReadIntPacked implements Unreal Engine's FBitReader::SerializeIntPacked.
func (r *BitReader) ReadIntPacked() (uint32, error) {
	var val uint32
	var shift uint
	for i := 0; i < 5; i++ {
		b, err := r.ReadUint8()
		if err != nil {
			return 0, err
		}
		val |= uint32(b>>1) << shift
		if b&1 == 0 {
			return val, nil
		}
		shift += 7
	}
	return 0, errors.New("ue5: packed int overflow")
}

// ReadFString reads a length-prefixed Unreal FString (ASCII or UTF-16LE).
func (r *BitReader) ReadFString() (string, error) {
	n, err := r.ReadInt32()
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", nil
	}
	const maxChars = 65536
	if n > 0 {
		if n > maxChars {
			return "", ErrInvalidString
		}
		raw, err := r.ReadBytes(int(n))
		if err != nil {
			return "", err
		}
		if len(raw) > 0 && raw[len(raw)-1] == 0 {
			raw = raw[:len(raw)-1]
		}
		return string(raw), nil
	}
	u16Len := -int(n)
	if u16Len > maxChars {
		return "", ErrInvalidString
	}
	raw, err := r.ReadBytes(u16Len * 2)
	if err != nil {
		return "", err
	}
	units := make([]uint16, u16Len)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	if len(units) > 0 && units[len(units)-1] == 0 {
		units = units[:len(units)-1]
	}
	return string(utf16.Decode(units)), nil
}

// RemainingBits copies the unread tail of the reader into a fresh byte slice
// alongside the exact unread bit count.
func (r *BitReader) RemainingBits() ([]byte, int) {
	rem := r.BitsLeft()
	if rem <= 0 {
		return nil, 0
	}
	w := NewBitWriter(rem)
	for rem >= 8 {
		v, _ := r.ReadBits(8)
		w.WriteUint8(uint8(v))
		rem -= 8
	}
	if rem > 0 {
		v, _ := r.ReadBits(rem)
		w.WriteBits(v, rem)
	}
	return w.Bytes(), w.NumBits()
}
