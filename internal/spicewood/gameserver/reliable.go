package gameserver

import (
	"time"

	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

const (
	reliableMaxQueue         = 512
	reliableMaxRetries       = 10
	reliableMaxTTL           = 30 * time.Second
	reliableNakMinInterval   = 150 * time.Millisecond
	reliableTimeoutInterval  = 1000 * time.Millisecond
	reliableMaxBackoff       = 4000 * time.Millisecond
	reliableMaxPerTick       = 8
	reliableRetransmitPace   = 2 * time.Millisecond
	reliableActivePeerWindow = 1500 * time.Millisecond
)

// reliableOutEntry tracks one outgoing reliable UE 5.6 bunch (or single
// partial chunk) awaiting confirmation via the peer's FNetPacketNotify
// AckedSeq + History bitmask.
type reliableOutEntry struct {
	part      *ue5.Bunch
	lastSeq   uint16
	sentSeqs  []uint16 // recent packet Seqs carrying this part (handles out-of-order ACKs)
	sentAt    time.Time
	firstSent time.Time
	naked     bool
	retries   int
}

// enqueueReliableLocked records a freshly transmitted reliable bunch part on p
// so packet loss over Internet UDP is healed via FNetPacketNotify ACK/NAK.
func (p *cleanPeer) enqueueReliableLocked(part *ue5.Bunch, pktSeq uint16, now time.Time) {
	if part == nil || !part.Reliable {
		return
	}
	if len(p.outReliable) >= reliableMaxQueue {
		// Drop the oldest entry to bound memory if a peer stalls silently.
		p.outReliable = p.outReliable[1:]
	}
	p.outReliable = append(p.outReliable, &reliableOutEntry{
		part:      part,
		lastSeq:   pktSeq,
		sentSeqs:  []uint16{pktSeq},
		sentAt:    now,
		firstSent: now,
	})
}

func historyHasBit(words [8]uint32, bit uint) bool {
	if bit >= 256 {
		return false
	}
	return (words[bit/32] & (uint32(1) << (bit % 32))) != 0
}

// processPacketAckLocked applies an incoming UE 5.6 FNetPacketNotify header
// (AckedSeq + up to 256-bit History bitmask, where bit 0 is AckedSeq and bit k
// is (AckedSeq - k) & PacketSeqMask) to retire acknowledged reliable bunches
// and mark explicitly NAK'd bunches for fast retransmission.
func (p *cleanPeer) processPacketAckLocked(ackedSeq uint16, historyWords [8]uint32, histWords uint8) {
	if len(p.outReliable) == 0 {
		return
	}
	validBits := uint(histWords) * 32
	if validBits == 0 {
		validBits = 32
	}
	if validBits > 256 {
		validBits = 256
	}

	dst := p.outReliable[:0]
	for _, e := range p.outReliable {
		acked := false
		for _, seq := range e.sentSeqs {
			age := uint((ackedSeq - seq) & ue5.PacketSeqMask)
			if age < validBits && historyHasBit(historyWords, age) {
				acked = true
				break
			}
		}
		if acked {
			continue
		}
		// Only mark explicitly NAK'd when the peer's AckedSeq has advanced past
		// e.lastSeq and that sequence bit is explicitly 0 inside the peer's
		// history window (or fell past the 256-bit window without being ACKed).
		lastAge := uint((ackedSeq - e.lastSeq) & ue5.PacketSeqMask)
		if lastAge >= 1 && lastAge < 8192 {
			if lastAge >= validBits || !historyHasBit(historyWords, lastAge) {
				e.naked = true
			}
		}
		dst = append(dst, e)
	}
	p.outReliable = dst
}

// tickReliableRetransmit runs at 10 Hz and retransmits any NAK'd or timed-out
// reliable bunches so multi-part FastArray deltas (such as BP_QuestRunner_C's
// 1073-task ReplicatedTasks) and actor spawns never stall on UDP packet loss.
// Timeout-based retransmissions pause whenever the peer is silent (> 1.5s, e.g.
// during synchronous Switch map/blueprint asset loading) so we never flood the
// client's 256-packet FNetPacketNotify sequence window during load hitches.
func (s *session) tickReliableRetransmit(now time.Time) {
	type txItem struct {
		peer  *cleanPeer
		entry *reliableOutEntry
	}
	var toSend []txItem

	s.mu.Lock()
	for _, peer := range s.peers {
		if len(peer.outReliable) == 0 {
			continue
		}
		peerActive := !peer.lastSeen.IsZero() && now.Sub(peer.lastSeen) <= reliableActivePeerWindow
		// Prune permanently expired entries first.
		kept := peer.outReliable[:0]
		sentForPeer := 0
		for _, e := range peer.outReliable {
			if e.retries >= reliableMaxRetries || now.Sub(e.firstSent) > reliableMaxTTL {
				continue
			}
			kept = append(kept, e)
			if !peerActive || sentForPeer >= reliableMaxPerTick {
				continue
			}
			elapsed := now.Sub(e.sentAt)
			timeout := reliableTimeoutInterval << min(e.retries, 2)
			if timeout > reliableMaxBackoff {
				timeout = reliableMaxBackoff
			}
			if (e.naked && elapsed >= reliableNakMinInterval) || elapsed >= timeout {
				toSend = append(toSend, txItem{peer: peer, entry: e})
				sentForPeer++
			}
		}
		peer.outReliable = kept
	}
	s.mu.Unlock()

	for i, item := range toSend {
		if i > 0 {
			time.Sleep(reliableRetransmitPace)
		}
		peer := item.peer
		e := item.entry

		s.mu.Lock()
		peer.outSeq = (peer.outSeq + 1) & ue5.PacketSeqMask
		seq := peer.outSeq
		acked := peer.inSeq
		hist := peer.inHistory
		if hist == 0 {
			hist = 1
		}
		sessID := peer.sessionID
		clientID := peer.clientID
		e.lastSeq = seq
		e.sentSeqs = append(e.sentSeqs, seq)
		if len(e.sentSeqs) > 4 {
			e.sentSeqs = e.sentSeqs[len(e.sentSeqs)-4:]
		}
		e.sentAt = now
		e.naked = false
		e.retries++
		retries := e.retries
		pending := len(peer.outReliable)
		s.mu.Unlock()

		raw := ue5.MarshalGamePacket(ue5.PacketHeader{
			SessionID: sessID,
			ClientID:  clientID,
			Seq:       seq,
			AckedSeq:  acked,
			History:   hist,
			HistWords: 1,
		}, e.part)
		_, _ = s.conn.WriteToUDPAddrPort(raw, peer.addr)
		s.observe("s2c", peer.addr.String(), raw, false, nil, nil, nil, 1)
		if retries == 1 || retries%5 == 0 {
			s.broker.log.Info("spicewood reliable bunch retransmitted",
				"party", s.partyID, "ch", e.part.ChIndex, "chSeq", e.part.ChSequence,
				"partial", e.part.Partial, "retries", retries, "pending", pending)
		}
	}
}
