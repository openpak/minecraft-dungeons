// Package gameserver implements OpenPak's hybrid open-source Minecraft Dungeons II
// (Spicewood, UE 5.6) UDP game server broker:
//
//  1. Clean-Room Headless UE 5.6 Server (ModeCleanRoom):
//     Speaks stock UE 5.6 UIpNetDriver UDP directly on GamePort — StatelessConnect
//     handshake v3/v4, FNetPacketNotify ack/seq, ControlChannel (NMT_Hello ->
//     NMT_Challenge -> NMT_Login -> NMT_Welcome -> NMT_Netspeed -> NMT_Join),
//     Spicewood PreLogin validation against PartyManager & Store, and Overworld
//     session tracking with zero client patches required.
//
//  2. Listen-Server UDP Relay (ModeListenRelay):
//     Allocates a NAT-traversing GamePort UDP relay for a party host running a
//     local ?listen world, emits Party:ServerReady with the relay's ip:port so
//     unmodded guest Switches join directly, and optionally runs non-intrusive
//     UE 5.6 packet/bunch observation to accelerate clean-room gameplay parity.
package gameserver

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/spicewood"
	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

const (
	// DefaultOverworldMap and DefaultGameMode match DefaultEngine.ini
	// (ServerDefaultMap and GlobalDefaultGameMode in Switch v1.2.2.0).
	DefaultOverworldMap = "/Game/Spicewood/Maps/Overworld/Overworld"
	DefaultGameMode     = "/Game/GameModes/Ingame/BP_DungeonsGameMode_NoGameFlow.BP_DungeonsGameMode_NoGameFlow_C"

	// HostBindMagic prefixes the 40-byte host registration packet:
	// "OPKHOST\x00" + 32-char hex hostToken.
	HostBindMagic = "OPKHOST\x00"
	HostBindAck   = "OPKHOST\x01OK"

	maxPacketSize = 4096
	maxNetSpeed   = 100000 // MaxInternetClientRate in DefaultEngine.ini
	maxGuests     = 3
)

// Mode identifies how a live party session is backed.
type Mode string

const (
	ModeCleanRoom   Mode = "clean-room"
	ModeListenRelay Mode = "listen-relay"
)

// PacketObservation is emitted by the optional Observer hook in both modes so
// dev sessions can capture decoded UE 5.6 ControlChannel/ActorChannel metadata
// without mutating relayed traffic.
type PacketObservation struct {
	PartyID     string
	Mode        Mode
	Direction   string // "c2s", "s2c", "guest->host", "host->guest"
	Peer        string
	IsHandshake bool
	Handshake   *ue5.HandshakePacket
	Header      *ue5.PacketHeader
	ControlMsgs []*ue5.DecodedControlMessage
	BunchCount  int
	Bytes       int
	At          time.Time
}

// Config configures a hybrid Spicewood UDP Broker.
type Config struct {
	Log           *slog.Logger
	BindIP        string // local bind IP, e.g. "0.0.0.0" or "127.0.0.1"
	PublicIP      string // IPv4 advertised on Party:ServerReady
	PortMin       int    // inclusive UDP port range start (0 = ephemeral OS port)
	PortMax       int    // inclusive UDP port range end
	DefaultRegion string // e.g. "WestEurope"
	MapName       string // defaults to DefaultOverworldMap
	GameMode      string // defaults to DefaultGameMode
	IdleTimeout   time.Duration

	// PartyLookup resolves live party membership for PreLogin validation.
	PartyLookup func(partyID string) *spicewood.Party
	// CharacterLookup resolves a player's cloud character during Login.
	CharacterLookup func(ctx context.Context, characterID string) (*spicewood.Character, error)
	// AccountLatestStateLookup falls back to the account's most recently saved
	// openpakState when the client creates a fresh online character ID on reboot.
	AccountLatestStateLookup func(ctx context.Context, accountID string) (*spicewood.Character, error)
	// CharacterDataSave persists updated character_data JSON (inventory, currencies,
	// XP/level, quest progress) across sessions.
	CharacterDataSave func(ctx context.Context, characterID string, data []byte) error
	// Observer receives decoded UE 5.6 packet metadata (optional).
	Observer func(PacketObservation)
	// OnSessionReleased is called whenever a party's UDP session is closed or
	// expires on idle timeout so PartyManager can clear stale GameSession info.
	OnSessionReleased func(partyID string)
}

// Stats summarizes live sessions for /seen and diagnostics.
type Stats struct {
	ActiveSessions   int `json:"active_sessions"`
	CleanRoomCount   int `json:"clean_room_sessions"`
	ListenRelayCount int `json:"listen_relay_sessions"`
	ConnectedPlayers int `json:"connected_players"`
}

// Broker manages live Clean-Room and Listen-Server Relay UDP sessions.
type Broker struct {
	cfg      Config
	log      *slog.Logger
	mu       sync.Mutex
	sessions map[string]*session // partyID -> session
	usedPort map[int]bool
	closed   bool
}

// NewBroker constructs a hybrid Clean-Room + Listen-Server Relay Broker.
func NewBroker(cfg Config) *Broker {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if strings.TrimSpace(cfg.BindIP) == "" {
		cfg.BindIP = "0.0.0.0"
	}
	if strings.TrimSpace(cfg.DefaultRegion) == "" {
		cfg.DefaultRegion = "WestEurope"
	}
	if strings.TrimSpace(cfg.MapName) == "" {
		cfg.MapName = DefaultOverworldMap
	}
	if strings.TrimSpace(cfg.GameMode) == "" {
		cfg.GameMode = DefaultGameMode
	}
	if cfg.IdleTimeout <= 0 {
		cfg.IdleTimeout = 15 * time.Minute
	}
	return &Broker{
		cfg:      cfg,
		log:      cfg.Log,
		sessions: map[string]*session{},
		usedPort: map[int]bool{},
	}
}

// ParsePortRange parses "22980-22989" or "22980" into (min, max).
func ParsePortRange(spec string) (int, int, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return 0, 0, nil
	}
	if a, b, ok := strings.Cut(spec, "-"); ok {
		lo, err1 := strconv.Atoi(strings.TrimSpace(a))
		hi, err2 := strconv.Atoi(strings.TrimSpace(b))
		if err1 != nil || err2 != nil || lo <= 0 || hi < lo || hi > 65535 {
			return 0, 0, fmt.Errorf("invalid UDP port range %q", spec)
		}
		return lo, hi, nil
	}
	p, err := strconv.Atoi(spec)
	if err != nil || p <= 0 || p > 65535 {
		return 0, 0, fmt.Errorf("invalid UDP port %q", spec)
	}
	return p, p, nil
}

// Close stops all live UDP sessions and releases all ports.
func (b *Broker) Close() {
	b.mu.Lock()
	b.closed = true
	toClose := make([]*session, 0, len(b.sessions))
	for _, s := range b.sessions {
		toClose = append(toClose, s)
	}
	b.sessions = map[string]*session{}
	b.usedPort = map[int]bool{}
	b.mu.Unlock()
	for _, s := range toClose {
		s.stop()
	}
}

// Stats returns a snapshot of active sessions and connected players.
func (b *Broker) Stats() Stats {
	b.mu.Lock()
	defer b.mu.Unlock()
	var st Stats
	st.ActiveSessions = len(b.sessions)
	for _, s := range b.sessions {
		if s.mode == ModeCleanRoom {
			st.CleanRoomCount++
		} else {
			st.ListenRelayCount++
		}
		st.ConnectedPlayers += s.playerCount()
	}
	return st
}

// SessionSnapshot describes a live session (used for tests & diagnostics).
type SessionSnapshot struct {
	PartyID       string
	Mode          Mode
	Port          int
	HostBound     bool
	JoinedPlayers []PlayerSnapshot
}

// PlayerSnapshot describes one player connected to a Clean-Room UE 5.6 session.
type PlayerSnapshot struct {
	Addr                string
	PrimaryUserID       string
	PartyUserID         string
	ActiveCharacter     string
	Platform            string
	NumGameplayTagNodes int
	ODTCheck            string
	FeatureCheck        uint32
	NetSpeed            int32
	Joined              bool
	PosX                float64
	PosY                float64
	PosZ                float64
	MoveCount           uint64
}

// Snapshot returns the current state of partyID's session, if any.
func (b *Broker) Snapshot(partyID string) (*SessionSnapshot, bool) {
	b.mu.Lock()
	s := b.sessions[partyID]
	b.mu.Unlock()
	if s == nil {
		return nil, false
	}
	return s.snapshot(), true
}

// AllocateSession implements spicewood.GameServerAllocator: starts (or reuses)
// a Clean-Room headless UE 5.6 UDP session for party and returns its GameSessionInfo.
func (b *Broker) AllocateSession(party *spicewood.Party, regions []string) (*spicewood.GameSessionInfo, error) {
	if party == nil || party.ID == "" {
		return nil, errors.New("missing party")
	}
	region := b.cfg.DefaultRegion
	if len(regions) > 0 && strings.TrimSpace(regions[0]) != "" {
		region = strings.TrimSpace(regions[0])
	}

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil, errors.New("broker closed")
	}
	if existing := b.sessions[party.ID]; existing != nil {
		gs := b.gameSessionInfoLocked(existing)
		b.mu.Unlock()
		return gs, nil
	}
	conn, port, err := b.bindUDPLocked()
	if err != nil {
		b.mu.Unlock()
		return nil, err
	}
	s := newCleanRoomSession(b, party.ID, region, conn, port)
	b.sessions[party.ID] = s
	gs := b.gameSessionInfoLocked(s)
	b.mu.Unlock()

	go s.runCleanRoom()
	b.log.Info("spicewood clean-room session started", "party", party.ID, "port", port, "region", region)
	return gs, nil
}

// AllocateHostRelay implements spicewood.GameServerAllocator: allocates a
// NAT-traversing Listen-Server UDP relay for party's owner.
func (b *Broker) AllocateHostRelay(party *spicewood.Party, region string) (*spicewood.HostRelayAllocation, error) {
	if party == nil || party.ID == "" {
		return nil, errors.New("missing party")
	}
	if strings.TrimSpace(region) == "" {
		region = b.cfg.DefaultRegion
	}

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil, errors.New("broker closed")
	}
	// Replace any prior session for this party (e.g. upgrading clean-room -> listen-relay).
	var old *session
	if prev := b.sessions[party.ID]; prev != nil {
		old = prev
		delete(b.sessions, party.ID)
		delete(b.usedPort, prev.port)
	}
	conn, port, err := b.bindUDPLocked()
	if err != nil {
		b.mu.Unlock()
		if old != nil {
			old.stop()
		}
		return nil, err
	}
	var tokBytes [16]byte
	_, _ = rand.Read(tokBytes[:])
	token := hex.EncodeToString(tokBytes[:])

	s := newListenRelaySession(b, party.ID, region, conn, port, token)
	b.sessions[party.ID] = s
	pubIP := b.publicIP(conn)
	b.mu.Unlock()

	if old != nil {
		old.stop()
	}

	go s.runListenRelay()
	b.log.Info("spicewood listen-relay allocated", "party", party.ID, "port", port, "region", region)
	return &spicewood.HostRelayAllocation{
		PartyID:     party.ID,
		Region:      region,
		IPv4Address: pubIP,
		Port:        port,
		HostToken:   token,
		BindPrefix:  HostBindMagic,
		ExpiresAt:   time.Now().UTC().Add(b.cfg.IdleTimeout),
	}, nil
}

// ReleaseParty implements spicewood.GameServerAllocator.
func (b *Broker) ReleaseParty(partyID string) {
	b.mu.Lock()
	s := b.sessions[partyID]
	if s != nil {
		delete(b.sessions, partyID)
		delete(b.usedPort, s.port)
	}
	b.mu.Unlock()
	if s != nil {
		s.stop()
		b.log.Info("spicewood game session released", "party", partyID, "mode", s.mode, "port", s.port)
		if b.cfg.OnSessionReleased != nil {
			b.cfg.OnSessionReleased(partyID)
		}
	}
}

func (b *Broker) bindUDPLocked() (*net.UDPConn, int, error) {
	ip := net.ParseIP(b.cfg.BindIP)
	if b.cfg.PortMin > 0 && b.cfg.PortMax >= b.cfg.PortMin {
		for p := b.cfg.PortMin; p <= b.cfg.PortMax; p++ {
			if b.usedPort[p] {
				continue
			}
			c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: p})
			if err != nil {
				continue
			}
			b.usedPort[p] = true
			return c, p, nil
		}
		return nil, 0, fmt.Errorf("no free UDP ports in range %d-%d", b.cfg.PortMin, b.cfg.PortMax)
	}
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: 0})
	if err != nil {
		return nil, 0, err
	}
	port := c.LocalAddr().(*net.UDPAddr).Port
	b.usedPort[port] = true
	return c, port, nil
}

func (b *Broker) publicIP(conn *net.UDPConn) string {
	if ip := strings.TrimSpace(b.cfg.PublicIP); ip != "" {
		return ip
	}
	if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok && addr.IP != nil && !addr.IP.IsUnspecified() {
		return addr.IP.String()
	}
	return "127.0.0.1"
}

func (b *Broker) gameSessionInfoLocked(s *session) *spicewood.GameSessionInfo {
	return &spicewood.GameSessionInfo{
		ServerID:    string(s.mode) + "-" + s.partyID,
		Region:      s.region,
		IPv4Address: b.publicIP(s.conn),
		Ports: []spicewood.GamePortInfo{{
			Name:     "GamePort",
			Port:     s.port,
			Protocol: "UDP",
		}},
	}
}

// --- Session implementation (Clean-Room + Listen-Relay) ---

type peerState int

const (
	peerHandshaked peerState = iota
	peerChallenged
	peerWelcomed
	peerJoined
)

type cleanPeer struct {
	addr                netip.AddrPort
	sessionID           uint8
	clientID            uint8
	state               peerState
	outSeq              uint16
	inSeq               uint16
	inHistory           uint64
	outReliable         []*reliableOutEntry
	initOutChSeq        uint32
	chOutSeq            map[uint32]uint32
	chInSeq             map[uint32]uint32
	chHasInSeq          map[uint32]bool
	nextActorCh         uint32
	actorChByGUID       map[uint64]uint32
	actorGUIDByCh       map[uint32]uint64
	exportedGUIDs       map[uint64]bool
	challenge           string
	asm                 *ue5.PartialAssembler
	primaryUserID       string
	partyUserID         string
	displayName         string
	activeCharacter     string
	loadedChar          *spicewood.Character
	platform            string
	numGameplayTagNodes int
	odtCheck            string
	featureCheck        uint32
	netSpeed            int32
	slotIdx             int
	playerID            int32
	playerStateGUID     uint64
	controllerGUID      uint64
	heroGUID            uint64
	heroASCGUID         uint64
	heroInvGUID         uint64
	heroAttrGUIDs       heroAttributeGUIDs
	inventory           []ue5.InventorySlotEntry
	invRepKey           int32
	nextItemUID         uint64
	heroLevel           int32
	heroXP              float32
	heroEnchantPoints   float32
	heroHealth          float32
	heroMaxHealth       float32
	heroPotionCharges   int32
	heroPotionMax       int32
	heroPotionReadyAt   time.Time
	heroSouls           float32
	heroMaxSouls        float32
	heroEmeralds        float32
	heroSpringStones    float32
	heroArrows          float32
	heroMaxArrows       float32
	heroDowned          bool
	heroDownedAt        time.Time
	activeAreaTag                 string
	lastWildAreaTag               string
	activeQuestID                 string
	completedQuests               []string
	questKills                    map[string]int
	questChests                   map[string]int
	initialSpawnPos               ue5.Vec3
	spawnPos                      ue5.Vec3
	heroRot                       ue5.Rotator
	heroVel                       ue5.Vec3
	heroMoveMode                  uint8
	moveCount                     uint64
	stableWalkMoves               int
	lastMoveTS                    float32
	lastMoveBroadcast             time.Time
	levelsVisSeen                 bool
	levelsVisAt                   time.Time
	worldSpawned                  bool
	worldEntitiesSpawned          bool
	possessedAcked                bool
	transitionDismissed           bool
	inputUnlockedAfterPossess     bool
	inputUnlockedAfterTransitions bool
	diagLogs                      int
	heroDiagLogs                  int
	lastSeen                      time.Time
}

type relayGuest struct {
	addr     *net.UDPAddr
	slotConn *net.UDPConn // nil for slot 0 (reuses main socket for symmetric-NAT traversal)
	stopOnce sync.Once
	lastSeen time.Time
}

type session struct {
	broker  *Broker
	partyID string
	region  string
	mode    Mode
	conn    *net.UDPConn
	port    int
	stopCh  chan struct{}
	once    sync.Once

	// Clean-room state
	hs          *ue5.StatelessHandshake
	startedAt   time.Time
	mu          sync.Mutex
	peers       map[netip.AddrPort]*cleanPeer
	mobs        []*mobEntity
	chests      []*lootChestEntity
	npcs        []*npcEntity
	drops       []*groundDropEntity
	projectiles []*projectileEntity
	nextMobID   uint64
	nextChestID uint64
	nextNPCID   uint64
	nextDropID  uint64
	nextProjID  uint64
	questRepKey int32
	nextSlot    int
	sessionODT  string
	sessionFtr  uint32
	sessionTag  int
	hasCompat   bool

	// Listen-relay state
	hostToken string
	hostAddr  *net.UDPAddr
	guests    map[string]*relayGuest // guestAddr.String() -> guest
	primaryG  string                 // first guest uses main socket directly
}

func newCleanRoomSession(b *Broker, partyID, region string, conn *net.UDPConn, port int) *session {
	return &session{
		broker:    b,
		partyID:   partyID,
		region:    region,
		mode:      ModeCleanRoom,
		conn:      conn,
		port:      port,
		stopCh:    make(chan struct{}),
		hs:        ue5.NewStatelessHandshake(),
		startedAt: time.Now(),
		peers:     map[netip.AddrPort]*cleanPeer{},
	}
}

func newListenRelaySession(b *Broker, partyID, region string, conn *net.UDPConn, port int, token string) *session {
	return &session{
		broker:    b,
		partyID:   partyID,
		region:    region,
		mode:      ModeListenRelay,
		conn:      conn,
		port:      port,
		stopCh:    make(chan struct{}),
		hostToken: token,
		guests:    map[string]*relayGuest{},
	}
}

func (s *session) stop() {
	s.once.Do(func() {
		close(s.stopCh)
		_ = s.conn.Close()
		s.mu.Lock()
		for _, g := range s.guests {
			if g.slotConn != nil {
				_ = g.slotConn.Close()
			}
		}
		s.guests = map[string]*relayGuest{}
		s.mu.Unlock()
	})
}

func (s *session) playerCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mode == ModeCleanRoom {
		return len(s.peers)
	}
	n := len(s.guests)
	if s.hostAddr != nil {
		n++
	}
	return n
}

func (s *session) snapshot() *SessionSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := &SessionSnapshot{
		PartyID:   s.partyID,
		Mode:      s.mode,
		Port:      s.port,
		HostBound: s.hostAddr != nil,
	}
	for _, p := range s.peers {
		snap.JoinedPlayers = append(snap.JoinedPlayers, PlayerSnapshot{
			Addr:                p.addr.String(),
			PrimaryUserID:       p.primaryUserID,
			PartyUserID:         p.partyUserID,
			ActiveCharacter:     p.activeCharacter,
			Platform:            p.platform,
			NumGameplayTagNodes: p.numGameplayTagNodes,
			ODTCheck:            p.odtCheck,
			FeatureCheck:        p.featureCheck,
			NetSpeed:            p.netSpeed,
			Joined:              p.state == peerJoined,
			PosX:                p.spawnPos.X,
			PosY:                p.spawnPos.Y,
			PosZ:                p.spawnPos.Z,
			MoveCount:           p.moveCount,
		})
	}
	return snap
}

// --- Clean-Room UE 5.6 server loop ---

func (s *session) runCleanRoom() {
	defer s.broker.ReleaseParty(s.partyID)
	s.mu.Lock()
	s.initWorldMobsLocked()
	s.initWorldChestsLocked()
	s.mu.Unlock()
	go s.runWorldTicker()
	go s.runPvESimulation()
	buf := make([]byte, maxPacketSize)
	for {
		_ = s.conn.SetReadDeadline(time.Now().Add(s.broker.cfg.IdleTimeout))
		n, raddr, err := s.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			select {
			case <-s.stopCh:
				return
			default:
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				s.broker.log.Info("spicewood clean-room idle timeout", "party", s.partyID)
				return
			}
			return
		}
		pkt := make([]byte, n)
		copy(pkt, buf[:n])
		s.handleCleanRoomPacket(raddr, pkt)
	}
}

func hexPreview(b []byte) string {
	if len(b) > 48 {
		b = b[:48]
	}
	return hex.EncodeToString(b)
}

func (s *session) handleCleanRoomPacket(addr netip.AddrPort, raw []byte) {
	hsPkt, isHS, err := ue5.ParseHandshakePacket(raw)
	if isHS {
		if err != nil {
			if s.broker.cfg.Observer != nil {
				s.broker.log.Info("ue5 handshake parse error", "party", s.partyID, "peer", addr, "len", len(raw), "hex", hexPreview(raw), "err", err)
			} else {
				s.broker.log.Debug("ue5 handshake parse error", "party", s.partyID, "peer", addr, "err", err)
			}
			return
		}
		s.observe("c2s", addr.String(), raw, true, hsPkt, nil, nil, 0)
		reply, verified, err := s.hs.Handle(addr, hsPkt)
		if err != nil {
			if s.broker.cfg.Observer != nil {
				s.broker.log.Info("ue5 handshake rejected", "party", s.partyID, "peer", addr, "len", len(raw), "hex", hexPreview(raw), "err", err)
			} else {
				s.broker.log.Debug("ue5 handshake rejected", "party", s.partyID, "peer", addr, "err", err)
			}
			return
		}
		if verified {
			serverSeq, clientSeq := hsPkt.InitialSequences()
			initOut := (uint32(serverSeq) + 1) % ue5.MaxChSequence
			initIn := uint32(clientSeq) % ue5.MaxChSequence
			s.mu.Lock()
			s.peers[addr] = &cleanPeer{
				addr:          addr,
				sessionID:     hsPkt.SessionID,
				clientID:      hsPkt.ClientID,
				state:         peerHandshaked,
				outSeq:        (serverSeq - 1) & ue5.PacketSeqMask,
				inSeq:         (clientSeq - 1) & ue5.PacketSeqMask,
				initOutChSeq:  initOut,
				chOutSeq:      map[uint32]uint32{ue5.ChIndexControl: initOut},
				chInSeq:       map[uint32]uint32{ue5.ChIndexControl: initIn},
				chHasInSeq:    map[uint32]bool{},
				nextActorCh:   4, // ChIndex 0=Control, 1=Voice, 2=DataStream (static in UE 5.6); >=4=Actor
				actorChByGUID: map[uint64]uint32{},
				actorGUIDByCh: map[uint32]uint64{},
				exportedGUIDs: map[uint64]bool{},
				asm:           ue5.NewPartialAssembler(),
				netSpeed:      maxNetSpeed,
				lastSeen:      time.Now(),
			}
			s.mu.Unlock()
		}
		if len(reply) > 0 {
			_, _ = s.conn.WriteToUDPAddrPort(reply, addr)
			s.observe("s2c", addr.String(), reply, true, nil, nil, nil, 0)
		}
		return
	}
	if err != nil {
		if s.broker.cfg.Observer != nil {
			s.broker.log.Info("ue5 packet framing error", "party", s.partyID, "peer", addr, "len", len(raw), "hex", hexPreview(raw), "err", err)
		}
		return
	}

	hdr, bunches, err := ue5.ParseGamePacket(raw)
	if err != nil {
		if s.broker.cfg.Observer != nil {
			s.broker.log.Info("ue5 gameplay packet parse error", "party", s.partyID, "peer", addr, "len", len(raw), "hex", hexPreview(raw), "err", err)
		} else {
			s.broker.log.Debug("ue5 gameplay packet parse error", "party", s.partyID, "peer", addr, "err", err)
		}
		return
	}

	s.mu.Lock()
	peer := s.peers[addr]
	if peer == nil {
		s.mu.Unlock()
		return
	}
	delta := (hdr.Seq - peer.inSeq) & ue5.PacketSeqMask
	if delta > 0 && delta < 8192 {
		if delta >= 64 {
			peer.inHistory = 1
		} else {
			peer.inHistory = (peer.inHistory << uint(delta)) | 1
		}
		peer.inSeq = hdr.Seq
	} else if delta == 0 {
		peer.inHistory |= 1
	} else {
		// Out-of-order older packet within 64-packet window.
		back := (peer.inSeq - hdr.Seq) & ue5.PacketSeqMask
		if back < 64 {
			peer.inHistory |= uint64(1) << uint(back)
		}
	}
	peer.processPacketAckLocked(hdr.AckedSeq, hdr.HistoryWords, hdr.HistWords)
	peer.lastSeen = time.Now()
	s.mu.Unlock()

	var decoded []*ue5.DecodedControlMessage
	replied := false
	for _, b := range bunches {
		if b.Reliable {
			s.mu.Lock()
			if peer.chHasInSeq[b.ChIndex] {
				chDelta := (b.ChSequence - peer.chInSeq[b.ChIndex]) % ue5.MaxChSequence
				if chDelta == 0 || chDelta >= ue5.MaxChSequence/2 {
					s.mu.Unlock()
					// Duplicate reliable bunch on this channel; ack so peer stops retransmitting.
					s.sendAck(peer)
					replied = true
					continue
				}
			}
			peer.chInSeq[b.ChIndex] = b.ChSequence
			peer.chHasInSeq[b.ChIndex] = true
			s.mu.Unlock()
		}
		full, ready := peer.asm.Push(b)
		if !ready {
			s.sendAck(peer)
			replied = true
			continue
		}
		if full.ChIndex == ue5.ChIndexControl {
			if full.Close && full.DataBits == 0 {
				s.broker.log.Info("ue5 control channel closed by peer", "party", s.partyID, "peer", addr, "closeReason", full.CloseReason)
				s.sendAck(peer)
				replied = true
				continue
			}
			msg, err := ue5.DecodeControlMessage(full.Data, full.DataBits)
			if err != nil {
				if s.broker.cfg.Observer != nil {
					s.broker.log.Info("ue5 control decode error", "party", s.partyID, "peer", addr, "bits", full.DataBits, "hex", hexPreview(full.Data), "err", err)
				} else {
					s.broker.log.Debug("ue5 control decode error", "party", s.partyID, "peer", addr, "err", err)
				}
				continue
			}
			decoded = append(decoded, msg)
			s.handleControlMessage(peer, msg)
			replied = true
		} else if full.ChIndex >= 3 {
			s.handleActorBunch(peer, full)
			replied = true
		}
	}
	if !replied && len(bunches) > 0 {
		s.sendAck(peer)
	}
	s.observe("c2s", addr.String(), raw, false, nil, hdr, decoded, len(bunches))
}

func (s *session) handleControlMessage(peer *cleanPeer, msg *ue5.DecodedControlMessage) {
	switch msg.Type {
	case ue5.NMTHello:
		if msg.Hello == nil {
			return
		}
		var cb [8]byte
		_, _ = rand.Read(cb[:])
		chal := hex.EncodeToString(cb[:])
		s.mu.Lock()
		peer.challenge = chal
		peer.state = peerChallenged
		s.mu.Unlock()

		data, bits := ue5.EncodeChallenge(ue5.ChallengeMsg{Challenge: chal})
		s.sendControl(peer, data, bits, false)

	case ue5.NMTLogin:
		if msg.Login == nil {
			return
		}
		opts := ue5.ParseSpicewoodLoginURL(msg.Login.RequestURL)
		if errMsg := s.validatePreLogin(opts); errMsg != "" {
			s.broker.log.Info("spicewood prelogin rejected", "party", s.partyID, "user", opts.PrimaryUserID, "reason", errMsg)
			data, bits := ue5.EncodeFailure(ue5.FailureMsg{ErrorMsg: errMsg})
			s.sendControl(peer, data, bits, false)
			return
		}
		var loadedChar *spicewood.Character
		if s.broker.cfg.CharacterLookup != nil && opts.ActiveCharacter != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			if ch, err := s.broker.cfg.CharacterLookup(ctx, opts.ActiveCharacter); err == nil {
				loadedChar = ch
			}
			cancel()
		}
		s.mu.Lock()
		peer.primaryUserID = opts.PrimaryUserID
		peer.partyUserID = opts.PartyUserID
		peer.activeCharacter = opts.ActiveCharacter
		peer.loadedChar = loadedChar
		peer.platform = opts.Platform
		peer.numGameplayTagNodes = opts.NumGameplayTagNodes
		peer.odtCheck = opts.ODTCheck
		peer.featureCheck = opts.FeatureCheck
		peer.state = peerWelcomed
		s.mu.Unlock()

		data, bits := ue5.EncodeWelcome(ue5.WelcomeMsg{
			MapName:     s.broker.cfg.MapName,
			GameName:    s.broker.cfg.GameMode,
			RedirectURL: "",
		})
		s.sendControl(peer, data, bits, false)

	case ue5.NMTNetspeed:
		if msg.Netspeed == nil {
			return
		}
		sp := msg.Netspeed.NewNetSpeed
		if sp <= 0 || sp > maxNetSpeed {
			sp = maxNetSpeed
		}
		s.mu.Lock()
		peer.netSpeed = sp
		s.mu.Unlock()
		s.sendAck(peer)

	case ue5.NMTJoin:
		s.mu.Lock()
		peer.state = peerJoined
		uid := peer.primaryUserID
		charID := peer.activeCharacter
		s.mu.Unlock()
		s.broker.log.Info("spicewood clean-room player joined", "party", s.partyID, "user", uid, "character", charID)
		s.spawnPlayerInWorld(peer)
	}
}

func (s *session) validatePreLogin(opts ue5.SpicewoodLoginOptions) string {
	// Enforce party membership (matching ADungeonsGameMode::PreLogin at 0x5498e98).
	if s.broker.cfg.PartyLookup != nil {
		party := s.broker.cfg.PartyLookup(s.partyID)
		if party == nil {
			return "PARTY_NOT_FOUND"
		}
		matched := false
		for _, m := range party.PartyMembers {
			if (opts.PrimaryUserID != "" && (m.ProfileID == opts.PrimaryUserID || m.UserID == opts.PrimaryUserID || m.ID == opts.PrimaryUserID)) ||
				(opts.PartyUserID != "" && (m.ID == opts.PartyUserID || m.ProfileID == opts.PartyUserID)) {
				matched = true
				break
			}
		}
		if !matched {
			return "NOT_IN_PARTY"
		}
	}

	// Enforce version/table compatibility across party members (matching
	// NumGameplayTagNodes / ODTCheck / FeatureCheck at 0x549906c..0x549928c).
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hasCompat {
		s.sessionTag = opts.NumGameplayTagNodes
		s.sessionODT = opts.ODTCheck
		s.sessionFtr = opts.FeatureCheck
		s.hasCompat = true
		return ""
	}
	if s.sessionTag != 0 && opts.NumGameplayTagNodes != 0 && opts.NumGameplayTagNodes != s.sessionTag {
		return "GAMEPLAY_TAG_MISMATCH"
	}
	if s.sessionODT != "" && opts.ODTCheck != "" && opts.ODTCheck != s.sessionODT {
		return "ODT_CHECKSUM_MISMATCH"
	}
	if s.sessionFtr != 0 && opts.FeatureCheck != 0 && opts.FeatureCheck != s.sessionFtr {
		return "FEATURE_TOGGLE_MISMATCH"
	}
	return ""
}

func (s *session) sendControl(peer *cleanPeer, data []byte, dataBits int, open bool) {
	s.mu.Lock()
	chSeq := peer.nextChSeqLocked(ue5.ChIndexControl)
	s.mu.Unlock()

	b := &ue5.Bunch{
		Control:    open,
		Open:       open,
		Reliable:   true,
		ChIndex:    ue5.ChIndexControl,
		ChSequence: chSeq,
		ChName:     "Control",
		Data:       data,
		DataBits:   dataBits,
	}
	s.sendBunch(peer, b)
}

func (s *session) sendAck(peer *cleanPeer) {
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
	s.mu.Unlock()

	raw := ue5.MarshalGamePacket(ue5.PacketHeader{
		SessionID: sessID,
		ClientID:  clientID,
		Seq:       seq,
		AckedSeq:  acked,
		History:   hist,
		HistWords: 1,
	})
	_, _ = s.conn.WriteToUDPAddrPort(raw, peer.addr)
}

// --- Listen-Server UDP Relay loop ---

func (s *session) runListenRelay() {
	defer s.broker.ReleaseParty(s.partyID)
	buf := make([]byte, maxPacketSize)
	expectedBind := []byte(HostBindMagic + s.hostToken)

	for {
		_ = s.conn.SetReadDeadline(time.Now().Add(s.broker.cfg.IdleTimeout))
		n, raddr, err := s.conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-s.stopCh:
				return
			default:
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				s.broker.log.Info("spicewood listen-relay idle timeout", "party", s.partyID)
				return
			}
			return
		}
		pkt := buf[:n]

		// 1. Check host bind / keepalive packet: "OPKHOST\x00" + 32-char hex token.
		if len(pkt) == len(expectedBind) && subtle.ConstantTimeCompare(pkt, expectedBind) == 1 {
			s.mu.Lock()
			s.hostAddr = raddr
			s.mu.Unlock()
			_, _ = s.conn.WriteToUDP([]byte(HostBindAck), raddr)
			continue
		}

		s.mu.Lock()
		host := s.hostAddr
		isFromHost := host != nil && udpAddrEqual(host, raddr)
		primaryKey := s.primaryG
		var primaryGuest *relayGuest
		if primaryKey != "" {
			primaryGuest = s.guests[primaryKey]
		}
		s.mu.Unlock()

		// 2. Host -> Primary Guest (slot 0 shares main relay socket for strict NAT traversal).
		if isFromHost {
			if primaryGuest != nil {
				s.observeRaw("host->guest", primaryGuest.addr.String(), pkt)
				_, _ = s.conn.WriteToUDP(pkt, primaryGuest.addr)
			}
			continue
		}

		// 3. Guest -> Host.
		if host == nil {
			continue
		}
		guestKey := raddr.String()
		s.mu.Lock()
		g := s.guests[guestKey]
		if g == nil {
			if len(s.guests) >= maxGuests {
				s.mu.Unlock()
				continue
			}
			g = &relayGuest{addr: raddr, lastSeen: time.Now()}
			if s.primaryG == "" {
				// First guest reuses the main relay socket so even symmetric-NAT
				// hosts receive packets from the exact port they punched.
				s.primaryG = guestKey
			} else {
				// Additional guests get dedicated ephemeral relay sockets so the
				// host's stock UIpNetDriver distinguishes each guest's UIpConnection.
				sc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(s.broker.cfg.BindIP), Port: 0})
				if err != nil {
					s.mu.Unlock()
					continue
				}
				g.slotConn = sc
				go s.pumpGuestSlot(g)
			}
			s.guests[guestKey] = g
		} else {
			g.lastSeen = time.Now()
		}
		slot := g.slotConn
		s.mu.Unlock()

		s.observeRaw("guest->host", guestKey, pkt)
		if slot == nil {
			_, _ = s.conn.WriteToUDP(pkt, host)
		} else {
			_, _ = slot.WriteToUDP(pkt, host)
		}
	}
}

func (s *session) pumpGuestSlot(g *relayGuest) {
	buf := make([]byte, maxPacketSize)
	for {
		_ = g.slotConn.SetReadDeadline(time.Now().Add(s.broker.cfg.IdleTimeout))
		n, raddr, err := g.slotConn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		s.mu.Lock()
		host := s.hostAddr
		s.mu.Unlock()
		if host == nil || !udpAddrEqual(host, raddr) {
			continue
		}
		s.observeRaw("host->guest", g.addr.String(), buf[:n])
		_, _ = s.conn.WriteToUDP(buf[:n], g.addr)
	}
}

func udpAddrEqual(a, b *net.UDPAddr) bool {
	if a == nil || b == nil {
		return false
	}
	return a.Port == b.Port && bytes.Equal(a.IP.To16(), b.IP.To16())
}

func (s *session) observeRaw(dir, peer string, raw []byte) {
	if s.broker.cfg.Observer == nil {
		return
	}
	hs, isHS, _ := ue5.ParseHandshakePacket(raw)
	if isHS {
		s.observe(dir, peer, raw, true, hs, nil, nil, 0)
		return
	}
	hdr, bunches, err := ue5.ParseGamePacket(raw)
	if err != nil {
		s.observe(dir, peer, raw, false, nil, nil, nil, 0)
		return
	}
	var ctrls []*ue5.DecodedControlMessage
	for _, b := range bunches {
		if b.ChIndex == ue5.ChIndexControl && !b.Partial {
			if m, err := ue5.DecodeControlMessage(b.Data, b.DataBits); err == nil {
				ctrls = append(ctrls, m)
			}
		}
	}
	s.observe(dir, peer, raw, false, nil, hdr, ctrls, len(bunches))
}

func (s *session) observe(dir, peer string, raw []byte, isHS bool, hs *ue5.HandshakePacket, hdr *ue5.PacketHeader, ctrls []*ue5.DecodedControlMessage, bunchCount int) {
	if s.broker.cfg.Observer == nil {
		return
	}
	s.broker.cfg.Observer(PacketObservation{
		PartyID:     s.partyID,
		Mode:        s.mode,
		Direction:   dir,
		Peer:        peer,
		IsHandshake: isHS,
		Handshake:   hs,
		Header:      hdr,
		ControlMsgs: ctrls,
		BunchCount:  bunchCount,
		Bytes:       len(raw),
		At:          time.Now().UTC(),
	})
}
