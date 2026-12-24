package spicewood

import (
	"crypto/rand"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxPartyMembers = 4

// GamePortInfo describes one dedicated UE5 server UDP/TCP port.
type GamePortInfo struct {
	Name     string `json:"name"`
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
}

// GameSessionInfo is the GameServerConnectionInfo pushed on Party:ServerReady.
type GameSessionInfo struct {
	Region      string         `json:"region"`
	IPv4Address string         `json:"ipV4Address"`
	Ports       []GamePortInfo `json:"ports"`
	ServerID    string         `json:"serverId,omitempty"`
}

// ProfileNames holds platform, publisher (PlayFab), and MSA/Xbox names for a member.
type ProfileNames struct {
	PlatformName  string `json:"platformName"`
	PublisherName string `json:"publisherName"`
	MSAName       string `json:"msaName,omitempty"`
}

// MemberCharacterData summarizes a party member's active hero and loadout.
type MemberCharacterData struct {
	CharacterID string         `json:"characterId"`
	Loadout     []LoadoutEntry `json:"loadout"`
}

// PartyMember is one slot in a Spicewood party (up to 4 members including couch co-op guests).
type PartyMember struct {
	Type           string              `json:"@c"`
	ID             string              `json:"id"`
	AccountID      string              `json:"-"`
	UserID         string              `json:"userId"`
	ProfileID      string              `json:"profileId"`
	HostID         string              `json:"hostId,omitempty"`
	IsGuest        bool                `json:"-"`
	CharacterData  MemberCharacterData `json:"characterData"`
	Position       int                 `json:"position"`
	Platform       string              `json:"platform"`
	PlatformID     string              `json:"platformId"`
	PlatformUserID string              `json:"platformUserId"`
	ProfileNames   ProfileNames        `json:"profileNames"`
	Status         string              `json:"status"` // CONNECTED | JOINED | PENDING | DISCONNECTED
	OwnedDLCs      []string            `json:"ownedDlcs"`
}

// Party is one live Minecraft Dungeons II party.
type Party struct {
	ID                   string            `json:"id"`
	OwnerID              string            `json:"ownerId"`
	Type                 string            `json:"type"` // PUBLIC | PRIVATE | FRIENDS | LOCKED
	Code                 string            `json:"code"`
	GameSession          *GameSessionInfo  `json:"gameSession,omitempty"`
	PartyMembers         []*PartyMember    `json:"partyMembers"`
	Version              int               `json:"version"`
	SessionData          map[string]string `json:"sessionData"`
	CrossPlayEnabled     bool              `json:"crossPlayEnabled"`
	PlaystationSessionID string            `json:"playstationSessionId,omitempty"`
	UpdatedAt            time.Time         `json:"-"`
}

// HostRelayAllocation describes a NAT-traversing UDP relay slot allocated for
// a party owner running a local UE 5.6 ?listen host.
type HostRelayAllocation struct {
	PartyID     string    `json:"partyId"`
	Region      string    `json:"region"`
	IPv4Address string    `json:"ipV4Address"`
	Port        int       `json:"port"`
	HostToken   string    `json:"hostToken"`
	BindPrefix  string    `json:"bindPrefix"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

// GameServerAllocator is implemented by the hybrid Clean-Room + UDP Relay
// broker so PartyManager can allocate headless UE 5.6 sessions on demand and
// tear them down when a party disbands.
type GameServerAllocator interface {
	AllocateSession(party *Party, regions []string) (*GameSessionInfo, error)
	AllocateHostRelay(party *Party, region string) (*HostRelayAllocation, error)
	ReleaseParty(partyID string)
}

// PartyManager manages active parties, 6-character join codes, matchmaking
// queues, and attached dedicated UE5 game servers.
type PartyManager struct {
	ws              *WSHub
	defaultServer   *GameSessionInfo
	allocator       GameServerAllocator
	mu              sync.Mutex
	parties         map[string]*Party           // partyID -> Party
	byCode          map[string]string           // CODE -> partyID
	byAccount       map[string]string           // accountID -> partyID
	matchQueue      map[string]matchTicket      // partyID -> ticket
	attachedServers map[string]*GameSessionInfo // partyID -> server
	standbyServers  []*GameSessionInfo          // S2S-registered ready dedicated servers
}

type matchTicket struct {
	PartyID          string
	CrossPlayEnabled bool
	Regions          []string
	QueuedAt         time.Time
}

// NewPartyManager creates a PartyManager. If defaultGameServerAddr is set
// (e.g. "145.241.199.19:7777"), POST /spicewood/parties/{id}/gamesession
// allocates it immediately and emits Party:ServerReady.
func NewPartyManager(ws *WSHub, defaultGameServerAddr, defaultRegion string) *PartyManager {
	pm := &PartyManager{
		ws:              ws,
		parties:         map[string]*Party{},
		byCode:          map[string]string{},
		byAccount:       map[string]string{},
		matchQueue:      map[string]matchTicket{},
		attachedServers: map[string]*GameSessionInfo{},
	}
	if gs := parseServerAddr(defaultGameServerAddr, defaultRegion); gs != nil {
		pm.defaultServer = gs
	}
	return pm
}

func parseServerAddr(addr, region string) *GameSessionInfo {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return nil
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
		portStr = "7777"
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		port = 7777
	}
	if strings.TrimSpace(region) == "" {
		region = "WestEurope"
	}
	return &GameSessionInfo{
		Region:      region,
		IPv4Address: host,
		Ports: []GamePortInfo{{
			Name:     "GamePort",
			Port:     port,
			Protocol: "UDP",
		}},
	}
}

const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func genPartyCode() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b)
}

func cloneParty(p *Party) *Party {
	if p == nil {
		return nil
	}
	cp := *p
	if p.GameSession != nil {
		gs := *p.GameSession
		gs.Ports = append([]GamePortInfo(nil), p.GameSession.Ports...)
		cp.GameSession = &gs
	}
	cp.PartyMembers = make([]*PartyMember, len(p.PartyMembers))
	for i, m := range p.PartyMembers {
		mc := *m
		if m.CharacterData.Loadout == nil {
			mc.CharacterData.Loadout = []LoadoutEntry{}
		} else {
			mc.CharacterData.Loadout = append([]LoadoutEntry{}, m.CharacterData.Loadout...)
		}
		if m.OwnedDLCs == nil {
			mc.OwnedDLCs = []string{}
		} else {
			mc.OwnedDLCs = append([]string{}, m.OwnedDLCs...)
		}
		cp.PartyMembers[i] = &mc
	}
	cp.SessionData = make(map[string]string, len(p.SessionData))
	for k, v := range p.SessionData {
		cp.SessionData[k] = v
	}
	return &cp
}

func (pm *PartyManager) broadcastLocked(p *Party, category, eventType string, payload any, excludeAccount string) {
	if pm.ws == nil {
		return
	}
	seen := map[string]bool{}
	for _, m := range p.PartyMembers {
		if m.AccountID == "" || m.AccountID == excludeAccount || seen[m.AccountID] {
			continue
		}
		seen[m.AccountID] = true
		pm.ws.Push(m.AccountID, category, eventType, payload)
	}
}

func partyEventPayload(p *Party, updatedIDs ...string) map[string]any {
	ids := make([]string, 0, len(updatedIDs))
	for _, id := range updatedIDs {
		if id != "" {
			ids = append(ids, id)
		}
	}
	return map[string]any{
		"updatePartyMemberIds": ids,
		"party":                p,
	}
}

func makeMember(id *Identity, charID string, loadout []LoadoutEntry, pos int) *PartyMember {
	if loadout == nil {
		loadout = []LoadoutEntry{}
	}
	plat := id.Platform
	if plat == "" {
		plat = "SWITCH"
	}
	platUser := id.BaasUserID
	if platUser == "" {
		platUser = id.AccountID
	}
	return &PartyMember{
		Type:      "Player",
		ID:        id.ProfileID,
		AccountID: id.AccountID,
		UserID:    id.ProfileID,
		ProfileID: id.ProfileID,
		CharacterData: MemberCharacterData{
			CharacterID: charID,
			Loadout:     append([]LoadoutEntry{}, loadout...),
		},
		Position:       pos,
		Platform:       plat,
		PlatformID:     plat,
		PlatformUserID: platUser,
		ProfileNames: ProfileNames{
			PlatformName:  id.DisplayName,
			PublisherName: id.DisplayName,
			MSAName:       id.DisplayName,
		},
		Status:    "CONNECTED",
		OwnedDLCs: []string{"SPICEWOOD_DLC_1", "SPICEWOOD_DLC_2"},
	}
}

// CreateParty creates a new party for id (leaving any previous party first).
func (pm *PartyManager) CreateParty(id *Identity, partyType string, crossPlay bool, charID string, loadout []LoadoutEntry) *Party {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	pm.leaveLocked(id.AccountID, id.ProfileID)

	partyType = normalizePartyType(partyType)
	var code string
	for i := 0; i < 16; i++ {
		c := genPartyCode()
		if _, exists := pm.byCode[c]; !exists {
			code = c
			break
		}
	}
	p := &Party{
		ID:               newUUID(),
		OwnerID:          id.ProfileID,
		Type:             partyType,
		Code:             code,
		PartyMembers:     []*PartyMember{makeMember(id, charID, loadout, 0)},
		Version:          1,
		SessionData:      map[string]string{},
		CrossPlayEnabled: crossPlay,
		UpdatedAt:        time.Now().UTC(),
	}
	pm.parties[p.ID] = p
	pm.byCode[p.Code] = p.ID
	pm.byAccount[id.AccountID] = p.ID

	snap := cloneParty(p)
	pm.broadcastLocked(p, "Party", "PartyCreated", partyEventPayload(snap, id.ProfileID), "")
	return snap
}

// EnsurePartyOnConnect creates or rejoins a party for id when its client
// WebSocket connects and pushes Party:PartyCreated (or Party:PartyRejoined)
// so UCreatePartyState completes without an explicit POST /spicewood/parties/.
func (pm *PartyManager) EnsurePartyOnConnect(id *Identity, charID string, loadout []LoadoutEntry) *Party {
	pm.mu.Lock()
	pid := pm.byAccount[id.AccountID]
	if pid != "" {
		if p := pm.parties[pid]; p != nil {
			for _, m := range p.PartyMembers {
				if m.AccountID == id.AccountID && !m.IsGuest {
					if charID != "" {
						m.CharacterData.CharacterID = charID
					}
					if len(loadout) > 0 {
						m.CharacterData.Loadout = append([]LoadoutEntry{}, loadout...)
					}
					m.Status = "CONNECTED"
				}
			}
			// A solo player establishing a fresh client WebSocket is on the main
			// menu; clear any stale GameSession left over from an earlier run so
			// PartyCreated does not lock the client into SessionState=InProgress.
			if len(p.PartyMembers) == 1 && p.GameSession != nil {
				p.GameSession = nil
				delete(pm.attachedServers, p.ID)
			}
			snap := cloneParty(p)
			ev := "PartyRejoined"
			if len(p.PartyMembers) == 1 {
				ev = "PartyCreated"
			}
			pm.mu.Unlock()
			if pm.ws != nil {
				pm.ws.Push(id.AccountID, "Party", ev, partyEventPayload(snap, id.ProfileID))
			}
			return snap
		}
	}
	pm.mu.Unlock()
	return pm.CreateParty(id, "FRIENDS", true, charID, loadout)
}

func normalizePartyType(t string) string {
	switch strings.ToUpper(strings.TrimSpace(t)) {
	case "PUBLIC", "PRIVATE", "FRIENDS", "LOCKED":
		return strings.ToUpper(strings.TrimSpace(t))
	default:
		return "FRIENDS"
	}
}

// GetParty fetches a party by ID or returns nil.
func (pm *PartyManager) GetParty(partyID string) *Party {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return cloneParty(pm.parties[partyID])
}

// PartyForAccount returns the party an account currently belongs to, or nil.
func (pm *PartyManager) PartyForAccount(accountID string) *Party {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pid := pm.byAccount[accountID]
	if pid == "" {
		return nil
	}
	return cloneParty(pm.parties[pid])
}

// JoinByCode joins a party by its 6-character code.
func (pm *PartyManager) JoinByCode(id *Identity, code, charID string, loadout []LoadoutEntry) (*Party, string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pid := pm.byCode[strings.ToUpper(strings.TrimSpace(code))]
	if pid == "" {
		return nil, "INVALID_PARTY_CODE"
	}
	return pm.joinLocked(id, pid, charID, loadout, "PARTYCODE")
}

// JoinByID joins a party directly by party ID.
func (pm *PartyManager) JoinByID(id *Identity, partyID, charID string, loadout []LoadoutEntry) (*Party, string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return pm.joinLocked(id, partyID, charID, loadout, "INVITE")
}

func (pm *PartyManager) joinLocked(id *Identity, partyID, charID string, loadout []LoadoutEntry, method string) (*Party, string) {
	p := pm.parties[partyID]
	if p == nil {
		return nil, "PARTY_NOT_FOUND"
	}
	if p.Type == "LOCKED" {
		return nil, "NOT_ALLOWED_TO_JOIN"
	}
	for _, m := range p.PartyMembers {
		if m.AccountID == id.AccountID && !m.IsGuest {
			return cloneParty(p), ""
		}
	}
	if len(p.PartyMembers) >= maxPartyMembers {
		return nil, "PARTY_FULL"
	}

	pm.leaveLocked(id.AccountID, id.ProfileID)

	member := makeMember(id, charID, loadout, nextPartyPosition(p))
	p.PartyMembers = append(p.PartyMembers, member)
	p.Version++
	p.UpdatedAt = time.Now().UTC()
	pm.byAccount[id.AccountID] = p.ID
	delete(pm.matchQueue, p.ID)

	snap := cloneParty(p)
	if pm.ws != nil {
		pl := partyEventPayload(snap, member.ID)
		pl["joinMethod"] = method
		pm.ws.Push(id.AccountID, "Party", "SelfJoined", pl)
	}
	plOther := partyEventPayload(snap, member.ID)
	plOther["member"] = member
	plOther["joinMethod"] = method
	pm.broadcastLocked(p, "Party", "PlayerJoined", plOther, id.AccountID)
	return snap, ""
}

func nextPartyPosition(p *Party) int {
	used := map[int]bool{}
	for _, m := range p.PartyMembers {
		used[m.Position] = true
	}
	for i := 0; i < maxPartyMembers; i++ {
		if !used[i] {
			return i
		}
	}
	return len(p.PartyMembers)
}

// UpdatePartyType updates PUBLIC / PRIVATE / FRIENDS / LOCKED (owner only).
func (pm *PartyManager) UpdatePartyType(id *Identity, partyID, newType string) (*Party, string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	p := pm.parties[partyID]
	if p == nil {
		return nil, "PARTY_NOT_FOUND"
	}
	if p.OwnerID != id.ProfileID {
		return nil, "NOT_ALLOWED"
	}
	p.Type = normalizePartyType(newType)
	p.Version++
	p.UpdatedAt = time.Now().UTC()
	snap := cloneParty(p)
	pl := partyEventPayload(snap)
	pl["newPartyType"] = p.Type
	pm.broadcastLocked(p, "Party", "TypeUpdated", pl, "")
	return snap, ""
}

// UpdateMember updates the caller's characterId and loadout inside the party.
func (pm *PartyManager) UpdateMember(id *Identity, partyID, charID string, loadout []LoadoutEntry) (*Party, string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	p := pm.parties[partyID]
	if p == nil {
		return nil, "PARTY_NOT_FOUND"
	}
	for _, m := range p.PartyMembers {
		if m.AccountID == id.AccountID && !m.IsGuest {
			if charID != "" {
				m.CharacterData.CharacterID = charID
			}
			if loadout != nil {
				m.CharacterData.Loadout = append([]LoadoutEntry(nil), loadout...)
			}
			p.Version++
			p.UpdatedAt = time.Now().UTC()
			snap := cloneParty(p)
			pl := partyEventPayload(snap, m.ID)
			pl["member"] = m
			pm.broadcastLocked(p, "Party", "MemberUpdated", pl, "")
			return snap, ""
		}
	}
	return nil, "MEMBER_NOT_FOUND"
}

// AddGuest adds a local couch co-op guest under the calling host member.
func (pm *PartyManager) AddGuest(id *Identity, partyID, guestPlatformUserID, charID string, loadout []LoadoutEntry) (*Party, string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	p := pm.parties[partyID]
	if p == nil {
		return nil, "PARTY_NOT_FOUND"
	}
	if len(p.PartyMembers) >= maxPartyMembers {
		return nil, "PARTY_FULL"
	}
	gid := newUUID()
	if guestPlatformUserID == "" {
		guestPlatformUserID = gid
	}
	guest := &PartyMember{
		Type:           "Guest",
		ID:             gid,
		AccountID:      id.AccountID,
		UserID:         gid,
		ProfileID:      gid,
		HostID:         id.ProfileID,
		IsGuest:        true,
		CharacterData:  MemberCharacterData{CharacterID: charID, Loadout: append([]LoadoutEntry{}, loadout...)},
		Position:       nextPartyPosition(p),
		Platform:       "SWITCH",
		PlatformID:     "SWITCH",
		PlatformUserID: guestPlatformUserID,
		ProfileNames: ProfileNames{
			PlatformName:  id.DisplayName + " (Guest)",
			PublisherName: id.DisplayName + " (Guest)",
		},
		Status:    "CONNECTED",
		OwnedDLCs: []string{"SPICEWOOD_DLC_1", "SPICEWOOD_DLC_2"},
	}
	p.PartyMembers = append(p.PartyMembers, guest)
	p.Version++
	p.UpdatedAt = time.Now().UTC()
	snap := cloneParty(p)
	pl := partyEventPayload(snap, guest.ID)
	pl["member"] = guest
	pm.broadcastLocked(p, "Party", "GuestAdded", pl, "")
	return snap, ""
}

// LeaveMember removes a member (self or guest) from partyID.
func (pm *PartyManager) LeaveMember(id *Identity, partyID, memberID string) (*Party, string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	p := pm.parties[partyID]
	if p == nil {
		return nil, "PARTY_NOT_FOUND"
	}
	if memberID == "" {
		memberID = id.ProfileID
	}
	idx := -1
	for i, m := range p.PartyMembers {
		if m.ID == memberID || m.ProfileID == memberID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return nil, "MEMBER_NOT_FOUND"
	}
	removed := p.PartyMembers[idx]
	if removed.AccountID != id.AccountID && p.OwnerID != id.ProfileID {
		return nil, "NOT_ALLOWED_TO_REMOVE_MEMBER"
	}
	p.PartyMembers = append(p.PartyMembers[:idx], p.PartyMembers[idx+1:]...)
	if !removed.IsGuest && pm.byAccount[removed.AccountID] == p.ID {
		delete(pm.byAccount, removed.AccountID)
	}
	p.Version++
	p.UpdatedAt = time.Now().UTC()
	delete(pm.matchQueue, p.ID)

	if len(p.PartyMembers) == 0 {
		alloc := pm.allocator
		pid := p.ID
		delete(pm.parties, p.ID)
		delete(pm.byCode, p.Code)
		delete(pm.attachedServers, p.ID)
		if alloc != nil {
			go alloc.ReleaseParty(pid)
		}
		return nil, ""
	}
	ownerChanged := false
	if p.OwnerID == removed.ProfileID {
		for _, m := range p.PartyMembers {
			if !m.IsGuest {
				p.OwnerID = m.ProfileID
				ownerChanged = true
				break
			}
		}
	}
	snap := cloneParty(p)
	ev := "PlayerLeave"
	if removed.IsGuest {
		ev = "GuestLeave"
	}
	pl := partyEventPayload(snap, removed.ID)
	pl["memberId"] = removed.ID
	pm.broadcastLocked(p, "Party", ev, pl, "")
	if ownerChanged {
		plOwner := partyEventPayload(snap, p.OwnerID)
		plOwner["ownerId"] = p.OwnerID
		pm.broadcastLocked(p, "Party", "OwnerUpdated", plOwner, "")
	}
	return snap, ""
}

// KickMember kicks memberID from partyID (owner only, cannot kick owner).
func (pm *PartyManager) KickMember(id *Identity, partyID, memberID string) (*Party, string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	p := pm.parties[partyID]
	if p == nil {
		return nil, "PARTY_NOT_FOUND"
	}
	if p.OwnerID != id.ProfileID {
		return nil, "NOT_ALLOWED_TO_REMOVE_MEMBER"
	}
	if memberID == p.OwnerID {
		return nil, "CANNOT_KICK_OWNER"
	}
	idx := -1
	for i, m := range p.PartyMembers {
		if m.ID == memberID || m.ProfileID == memberID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return nil, "MEMBER_NOT_FOUND"
	}
	kicked := p.PartyMembers[idx]
	p.PartyMembers = append(p.PartyMembers[:idx], p.PartyMembers[idx+1:]...)
	if !kicked.IsGuest && pm.byAccount[kicked.AccountID] == p.ID {
		delete(pm.byAccount, kicked.AccountID)
	}
	p.Version++
	p.UpdatedAt = time.Now().UTC()
	snap := cloneParty(p)
	if pm.ws != nil && !kicked.IsGuest {
		pm.ws.Push(kicked.AccountID, "Party", "SelfKicked", map[string]any{"partyId": p.ID})
	}
	pl := partyEventPayload(snap, kicked.ID)
	pl["memberId"] = kicked.ID
	pm.broadcastLocked(p, "Party", "PlayerKicked", pl, "")
	return snap, ""
}

// PromoteOwner transfers party ownership to another non-guest member.
func (pm *PartyManager) PromoteOwner(id *Identity, partyID, memberID string) (*Party, string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	p := pm.parties[partyID]
	if p == nil {
		return nil, "PARTY_NOT_FOUND"
	}
	if p.OwnerID != id.ProfileID {
		return nil, "NOT_ALLOWED"
	}
	for _, m := range p.PartyMembers {
		if m.ID == memberID || m.ProfileID == memberID {
			if m.IsGuest {
				return nil, "MEMBER_CANNOT_BE_OWNER"
			}
			p.OwnerID = m.ProfileID
			p.Version++
			p.UpdatedAt = time.Now().UTC()
			snap := cloneParty(p)
			pl := partyEventPayload(snap, p.OwnerID)
			pl["ownerId"] = p.OwnerID
			pm.broadcastLocked(p, "Party", "OwnerUpdated", pl, "")
			return snap, ""
		}
	}
	return nil, "MEMBER_NOT_FOUND"
}

// StartMatchmaking queues the caller's party for matchmaking and merges two
// compatible queued parties immediately if one is waiting.
func (pm *PartyManager) StartMatchmaking(id *Identity, regions []string) (string, *Party, string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pid := pm.byAccount[id.AccountID]
	p := pm.parties[pid]
	if p == nil {
		return "", nil, "PARTY_NOT_FOUND"
	}
	if _, already := pm.matchQueue[p.ID]; already {
		return "", nil, "HAS_MATCH_MAKE_REQUEST_ALREADY"
	}
	pm.broadcastLocked(p, "Matchmaking", "MatchMakingStarted", map[string]any{"partyId": p.ID}, "")

	// Try to match with another queued party that fits within maxPartyMembers.
	for otherID, ticket := range pm.matchQueue {
		if otherID == p.ID {
			continue
		}
		other := pm.parties[otherID]
		if other == nil {
			delete(pm.matchQueue, otherID)
			continue
		}
		if other.CrossPlayEnabled != p.CrossPlayEnabled {
			continue
		}
		if len(other.PartyMembers)+len(p.PartyMembers) > maxPartyMembers {
			continue
		}
		// Merge p into other.
		delete(pm.matchQueue, otherID)
		for _, m := range p.PartyMembers {
			m.Position = nextPartyPosition(other)
			other.PartyMembers = append(other.PartyMembers, m)
			if !m.IsGuest {
				pm.byAccount[m.AccountID] = other.ID
			}
		}
		delete(pm.parties, p.ID)
		delete(pm.byCode, p.Code)
		other.Version++
		other.UpdatedAt = time.Now().UTC()
		snap := cloneParty(other)
		pm.broadcastLocked(other, "Matchmaking", "MatchMakingPartyCreated", map[string]any{"party": snap, "regions": ticket.Regions}, "")
		return "MATCHED", snap, ""
	}

	pm.matchQueue[p.ID] = matchTicket{
		PartyID:          p.ID,
		CrossPlayEnabled: p.CrossPlayEnabled,
		Regions:          append([]string(nil), regions...),
		QueuedAt:         time.Now().UTC(),
	}
	return "QUEUED", cloneParty(p), ""
}

// CancelMatchmaking cancels a party's active matchmaking request.
func (pm *PartyManager) CancelMatchmaking(id *Identity) string {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pid := pm.byAccount[id.AccountID]
	p := pm.parties[pid]
	if p == nil {
		return "PARTY_NOT_FOUND"
	}
	delete(pm.matchQueue, p.ID)
	pm.broadcastLocked(p, "Matchmaking", "MatchMakingCanceled", map[string]any{"partyId": p.ID}, "")
	return ""
}

// SetAllocator installs an on-demand game server / host relay allocator.
func (pm *PartyManager) SetAllocator(a GameServerAllocator) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.allocator = a
}

// AllocateHostRelay allocates a listen-server UDP relay for partyID (party
// owner only), binds it to the party, and emits Party:ServerReady so unmodded
// guest clients connect to the relay's GamePort.
func (pm *PartyManager) AllocateHostRelay(id *Identity, partyID, region string) (*HostRelayAllocation, *Party, string) {
	pm.mu.Lock()
	p := pm.parties[partyID]
	if p == nil {
		pm.mu.Unlock()
		return nil, nil, "PARTY_NOT_FOUND"
	}
	if p.OwnerID != id.ProfileID {
		pm.mu.Unlock()
		return nil, nil, "NOT_ALLOWED"
	}
	alloc := pm.allocator
	snapIn := cloneParty(p)
	pm.mu.Unlock()

	if alloc == nil {
		return nil, nil, "COULD_NOT_START_GAME_SERVER"
	}
	relay, err := alloc.AllocateHostRelay(snapIn, region)
	if err != nil {
		return nil, nil, "COULD_NOT_START_GAME_SERVER"
	}
	gs := GameSessionInfo{
		ServerID:    "relay-" + partyID,
		Region:      relay.Region,
		IPv4Address: relay.IPv4Address,
		Ports: []GamePortInfo{{
			Name:     "GamePort",
			Port:     relay.Port,
			Protocol: "UDP",
		}},
	}
	snap, errCode := pm.AttachServer(partyID, gs)
	if errCode != "" {
		alloc.ReleaseParty(partyID)
		return nil, nil, errCode
	}
	return relay, snap, ""
}

// ReleaseHostRelay detaches and closes any listen-server UDP relay for partyID
// (party owner only).
func (pm *PartyManager) ReleaseHostRelay(id *Identity, partyID string) string {
	pm.mu.Lock()
	p := pm.parties[partyID]
	if p == nil {
		pm.mu.Unlock()
		return "PARTY_NOT_FOUND"
	}
	if p.OwnerID != id.ProfileID {
		pm.mu.Unlock()
		return "NOT_ALLOWED"
	}
	alloc := pm.allocator
	p.GameSession = nil
	delete(pm.attachedServers, p.ID)
	p.Version++
	p.UpdatedAt = time.Now().UTC()
	pm.mu.Unlock()

	if alloc != nil {
		alloc.ReleaseParty(partyID)
	}
	return ""
}

// ClearGameSession detaches any expired or released game server from partyID
// so subsequent reconnects or PLAY clicks allocate a fresh session cleanly.
func (pm *PartyManager) ClearGameSession(partyID string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	delete(pm.attachedServers, partyID)
	if p := pm.parties[partyID]; p != nil && p.GameSession != nil {
		p.GameSession = nil
		p.Version++
		p.UpdatedAt = time.Now().UTC()
	}
}

// RegisterDedicatedServer registers a standby dedicated UE5 Spicewood server
// (via S2S /spicewood/multiplayerapi/gamesessions/server/init).
func (pm *PartyManager) RegisterDedicatedServer(gs GameSessionInfo) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if gs.ServerID == "" {
		gs.ServerID = newUUID()
	}
	if gs.Region == "" {
		gs.Region = "WestEurope"
	}
	if len(gs.Ports) == 0 {
		gs.Ports = []GamePortInfo{{Name: "GamePort", Port: 7777, Protocol: "UDP"}}
	}
	cp := gs
	pm.standbyServers = append(pm.standbyServers, &cp)
}

// AttachServer binds a specific dedicated UE5 server to partyID and emits Party:ServerReady.
func (pm *PartyManager) AttachServer(partyID string, gs GameSessionInfo) (*Party, string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	p := pm.parties[partyID]
	if p == nil {
		return nil, "PARTY_NOT_FOUND"
	}
	if gs.Region == "" {
		gs.Region = "WestEurope"
	}
	if len(gs.Ports) == 0 {
		gs.Ports = []GamePortInfo{{Name: "GamePort", Port: 7777, Protocol: "UDP"}}
	}
	cp := gs
	p.GameSession = &cp
	pm.attachedServers[p.ID] = &cp
	p.Version++
	p.UpdatedAt = time.Now().UTC()
	snap := cloneParty(p)
	pl := partyEventPayload(snap)
	pl["gameServer"] = snap.GameSession
	pm.broadcastLocked(p, "Party", "ServerReady", pl, "")
	return snap, ""
}

// RequestGameSession handles POST /spicewood/parties/{id}/gamesession.
// It notifies party members with GameServer:ServerRequested and, when a
// dedicated UE5 Spicewood server is attached/configured, binds it and emits
// Party:ServerReady. Otherwise it returns COULD_NOT_START_GAME_SERVER.
func (pm *PartyManager) RequestGameSession(id *Identity, partyID string, regions []string) (*Party, string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	p := pm.parties[partyID]
	if p == nil {
		// If the server restarted while the player was sitting in the lobby,
		// seamlessly recover a solo party under partyID so PLAY never fails
		// with a stale 404.
		if id == nil || id.ProfileID == "" || partyID == "" {
			return nil, "PARTY_NOT_FOUND"
		}
		if existingID, ok := pm.byAccount[id.AccountID]; ok {
			if existing := pm.parties[existingID]; existing != nil {
				delete(pm.parties, existingID)
				existing.ID = partyID
				pm.parties[partyID] = existing
				if existing.Code != "" {
					pm.byCode[existing.Code] = partyID
				}
				pm.byAccount[id.AccountID] = partyID
				p = existing
			}
		}
		if p == nil {
			var code string
			for i := 0; i < 16; i++ {
				c := genPartyCode()
				if _, exists := pm.byCode[c]; !exists {
					code = c
					break
				}
			}
			p = &Party{
				ID:               partyID,
				OwnerID:          id.ProfileID,
				Type:             "FRIENDS",
				Code:             code,
				PartyMembers:     []*PartyMember{makeMember(id, "", nil, 0)},
				Version:          1,
				SessionData:      map[string]string{},
				CrossPlayEnabled: true,
				UpdatedAt:        time.Now().UTC(),
			}
			pm.parties[p.ID] = p
			if code != "" {
				pm.byCode[code] = p.ID
			}
			pm.byAccount[id.AccountID] = p.ID
		}
	}
	pm.broadcastLocked(p, "GameServer", "ServerRequested", map[string]any{"partyId": p.ID}, "")

	var gs *GameSessionInfo
	if existing := pm.attachedServers[p.ID]; existing != nil {
		cp := *existing
		gs = &cp
	} else if len(pm.standbyServers) > 0 {
		gs = pm.standbyServers[0]
		pm.standbyServers = pm.standbyServers[1:]
	} else if pm.allocator != nil {
		snapIn := cloneParty(p)
		alloc := pm.allocator
		pm.mu.Unlock()
		allocated, err := alloc.AllocateSession(snapIn, regions)
		pm.mu.Lock()
		// Re-fetch party after releasing lock during socket allocation.
		p = pm.parties[partyID]
		if p == nil {
			pm.mu.Unlock()
			alloc.ReleaseParty(partyID)
			pm.mu.Lock()
			return nil, "PARTY_NOT_FOUND"
		}
		if err == nil && allocated != nil {
			gs = allocated
		}
	}
	if gs == nil && pm.defaultServer != nil {
		cp := *pm.defaultServer
		if len(regions) > 0 && strings.TrimSpace(regions[0]) != "" {
			cp.Region = strings.TrimSpace(regions[0])
		}
		gs = &cp
	}

	if gs == nil {
		return nil, "COULD_NOT_START_GAME_SERVER"
	}

	p.GameSession = gs
	pm.attachedServers[p.ID] = gs
	p.Version++
	p.UpdatedAt = time.Now().UTC()
	snap := cloneParty(p)
	pl := partyEventPayload(snap)
	pl["gameServer"] = snap.GameSession
	pm.broadcastLocked(p, "Party", "ServerReady", pl, "")
	return snap, ""
}

// EraseAccount removes accountID from any live party.
func (pm *PartyManager) EraseAccount(accountID string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.leaveLocked(accountID, "")
}

func (pm *PartyManager) leaveLocked(accountID, profileID string) {
	pid := pm.byAccount[accountID]
	if pid == "" {
		return
	}
	delete(pm.byAccount, accountID)
	p := pm.parties[pid]
	if p == nil {
		return
	}
	kept := p.PartyMembers[:0]
	for _, m := range p.PartyMembers {
		if m.AccountID == accountID || (profileID != "" && m.ProfileID == profileID) {
			continue
		}
		kept = append(kept, m)
	}
	p.PartyMembers = kept
	delete(pm.matchQueue, p.ID)
	if len(p.PartyMembers) == 0 {
		alloc := pm.allocator
		pid := p.ID
		delete(pm.parties, p.ID)
		delete(pm.byCode, p.Code)
		delete(pm.attachedServers, p.ID)
		if alloc != nil {
			go alloc.ReleaseParty(pid)
		}
		return
	}
	p.Version++
	p.UpdatedAt = time.Now().UTC()
	if p.OwnerID == profileID || profileID == "" {
		hasOwner := false
		for _, m := range p.PartyMembers {
			if m.ProfileID == p.OwnerID {
				hasOwner = true
				break
			}
		}
		if !hasOwner {
			for _, m := range p.PartyMembers {
				if !m.IsGuest {
					p.OwnerID = m.ProfileID
					break
				}
			}
		}
	}
}
