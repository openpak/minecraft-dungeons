package spicewood

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	emit "github.com/openpak/rewards-emit"
)

const (
	maxJSONBody = 2 << 20  // 2 MiB
	maxBlobBody = 16 << 20 // 16 MiB character save blob
)

// Handler serves the Minecraft Dungeons II (Spicewood) VEX API and WebSockets.
type Handler struct {
	Log        *slog.Logger
	Store      *Store
	Signer     *TokenSigner
	Verifier   Verifier
	WS         *WSHub
	Parties    *PartyManager
	Inventory  InventoryFetcher
	Rewards    *emit.Client
	S2SSecret  string
	PromoCodes map[string]PromoOffer
	PublicHost string // optional override (defaults to request Host)
}

func (h *Handler) log() *slog.Logger {
	if h.Log != nil {
		return h.Log
	}
	return slog.Default()
}

// IsSpicewoodRequest reports whether r should be handled by the Minecraft
// Dungeons II (Spicewood) VEX backend rather than the Minecraft Dungeons 1
// fixture stand-in.
func IsSpicewoodRequest(r *http.Request) bool {
	host := strings.ToLower(r.Host)
	if i := strings.IndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	if host == "vex.minecraftservices.com" || host == "vex-staging.minecraftservices.com" ||
		host == "s2s-vex.minecraftservices.com" || host == "s2s-vex-staging.minecraftservices.com" {
		return true
	}
	p := strings.ToLower(r.URL.Path)
	return p == "/login/playfab" ||
		strings.HasPrefix(p, "/spicewood/") ||
		strings.HasPrefix(p, "/spicewoodconfig/") ||
		strings.HasPrefix(p, "/dev/spicewood") ||
		strings.HasPrefix(p, "/websocket/") ||
		strings.HasPrefix(p, "/account/") ||
		p == "/accessibility/dungeons" ||
		p == "/terms/minecraft-dungeons" ||
		p == "/api/v2/logs"
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeSpicewoodError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{
		"errorCode":    code,
		"error":        code,
		"errorMessage": msg,
	})
}

func (h *Handler) emitMetric(accountID, metric, idemKey string) {
	if h.Rewards == nil || accountID == "" || metric == "" {
		return
	}
	h.Rewards.Event(emit.Event{
		ID:      idemKey,
		Account: accountID,
		Metric:  metric,
		Delta:   1,
		Keys:    []string{idemKey},
	})
}

func (h *Handler) baseURL(r *http.Request) (scheme, host string) {
	scheme = "https"
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		scheme = strings.ToLower(strings.TrimSpace(proto))
	} else if r.TLS == nil && (strings.HasPrefix(r.Host, "127.0.0.1") || strings.HasPrefix(r.Host, "localhost")) {
		scheme = "http"
	}
	host = h.PublicHost
	if host == "" {
		host = r.Host
	}
	if host == "" {
		host = "vex.minecraftservices.com"
	}
	return scheme, host
}

func (h *Handler) sasObject(r *http.Request, charID string) map[string]any {
	scheme, host := h.baseURL(r)
	q, exp := h.Signer.SignSAS(charID, sasTTL)
	path := "/spicewood/blobs/" + charID
	return map[string]any{
		"url":         scheme + "://" + host + path + "?" + q,
		"path":        path,
		"permissions": "rwd",
		"expiry":      exp.Format(time.RFC3339),
		"metadata":    map[string]string{},
	}
}

type cosmeticEntry struct {
	Name string `json:"name"`
	Slot string `json:"slot"`
}

func cosmeticSlotFor(tag string) string {
	switch {
	case strings.Contains(tag, ".Cape."):
		return "SW.ItemSlot.Cosmetic.Cape"
	case strings.Contains(tag, ".Pet."):
		return "SW.ItemSlot.Cosmetic.Pet"
	default:
		return "SW.ItemSlot.Skin"
	}
}

func (h *Handler) characterPayload(r *http.Request, c *Character, availCosmetics []string) map[string]any {
	cosmetics := make([]cosmeticEntry, 0, len(availCosmetics))
	for _, tag := range availCosmetics {
		cosmetics = append(cosmetics, cosmeticEntry{
			Name: tag,
			Slot: cosmeticSlotFor(tag),
		})
	}
	loadout := c.Loadout
	if loadout == nil {
		loadout = []LoadoutEntry{}
	}
	var charData any = map[string]any{}
	if len(c.CharacterData) > 0 {
		_ = json.Unmarshal(c.CharacterData, &charData)
	}
	return map[string]any{
		"id":                 c.ID,
		"characterId":        c.ID,
		"profileId":          profileIDFor(c.AccountID),
		"type":               c.Type,
		"playerType":         c.PlayerType,
		"skin":               c.Skin,
		"loadout":            loadout,
		"characterData":      charData,
		"sasUrl":             h.sasObject(r, c.ID),
		"availableCosmetics": cosmetics,
		"createdAt":          c.CreatedAt.UTC().Format(time.RFC3339),
		"updatedAt":          c.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func (h *Handler) authenticate(r *http.Request) (*Identity, error) {
	tok := r.Header.Get("Authorization")
	if tok == "" {
		tok = r.URL.Query().Get("token")
	}
	if tok == "" {
		tok = r.URL.Query().Get("awps_reconnection_token")
	}
	if tok == "" {
		return nil, errors.New("missing authorization")
	}
	return h.Signer.Verify(tok)
}

func (h *Handler) verifyS2S(r *http.Request) bool {
	if h.S2SSecret == "" {
		return false
	}
	got := r.Header.Get("x-minecraft-s2s-secret")
	if got == "" {
		got = r.Header.Get("x-s2sgateway-api-key")
	}
	if got == "" {
		got = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	return len(got) == len(h.S2SSecret) && subtle.ConstantTimeCompare([]byte(got), []byte(h.S2SSecret)) == 1
}

type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.code = code
	sr.ResponseWriter.WriteHeader(code)
}

// ServeHTTP dispatches all Minecraft Dungeons II (Spicewood) VEX endpoints.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := "/" + strings.TrimLeft(strings.TrimRight(r.URL.Path, "/"), "/")
	lower := strings.ToLower(path)

	// WebSocket upgrades need the raw ResponseWriter (http.Hijacker).
	if lower == "/websocket/client" || lower == "/websocket/server" {
		if h.Log != nil {
			h.Log.Info("spicewood ws", "method", r.Method, "host", r.Host, "path", path)
		}
		h.dispatch(w, r, path, lower)
		return
	}

	start := time.Now()
	rec := &statusRecorder{ResponseWriter: w, code: http.StatusOK}
	h.dispatch(rec, r, path, lower)
	if h.Log != nil {
		h.Log.Info("spicewood", "method", r.Method, "host", r.Host, "path", path, "status", rec.code, "ms", time.Since(start).Milliseconds())
	}
}

func (h *Handler) dispatch(w http.ResponseWriter, r *http.Request, path, lower string) {

	switch {
	// Public / non-bearer endpoints
	case lower == "/accessibility/dungeons":
		writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "features": []string{}})
		return
	case lower == "/terms/minecraft-dungeons":
		writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "version": "1.2.2.0"})
		return
	case lower == "/inbox/messages":
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 64<<10))
		writeJSON(w, http.StatusOK, map[string]any{"messages": []any{}})
		return
	case lower == "/api/v2/logs":
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 256<<10))
		w.WriteHeader(http.StatusNoContent)
		return
	case lower == "/login/playfab" || lower == "/spicewood/dev/login/playfab" || lower == "/dev/spicewoodlogin/internal/login/playfab":
		h.handleLoginPlayFab(w, r)
		return
	case lower == "/s2sauth/refresh":
		h.handleS2SRefresh(w, r)
		return
	case strings.HasPrefix(lower, "/spicewood/blobs/"):
		h.handleBlob(w, r, path[len("/spicewood/blobs/"):])
		return
	case lower == "/websocket/client":
		id, err := h.authenticate(r)
		if err != nil {
			h.log().Warn("spicewood ws auth failed", "err", err, "has_token_q", r.URL.Query().Get("token") != "", "has_reconn_q", r.URL.Query().Get("awps_reconnection_token") != "", "has_auth_hdr", r.Header.Get("Authorization") != "")
			writeSpicewoodError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid websocket token")
			return
		}
		reconnTok, _ := h.Signer.Sign(*id, tokenTTL)
		h.WS.ServeClientWS(w, r, id, reconnTok, func() {
			if h.Parties == nil {
				return
			}
			var charID string
			var loadout []LoadoutEntry
			if h.Store != nil {
				if chars, err := h.Store.ListCharacters(r.Context(), id.AccountID); err == nil {
					for _, c := range chars {
						if c.Type == "ONLINE" && c.IsPrimary {
							charID = c.ID
							loadout = c.Loadout
							break
						}
					}
					if charID == "" {
						for _, c := range chars {
							if c.Type == "ONLINE" {
								charID = c.ID
								loadout = c.Loadout
								break
							}
						}
					}
				}
			}
			h.Parties.EnsurePartyOnConnect(id, charID, loadout)
		})
		return
	case lower == "/websocket/server":
		if !h.verifyS2S(r) {
			writeSpicewoodError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid s2s secret")
			return
		}
		serverID := r.URL.Query().Get("serverId")
		if serverID == "" {
			serverID = newUUID()
		}
		h.WS.ServeServerWS(w, r, serverID)
		return
	case lower == "/websocket/server/negotiate":
		h.handleServerNegotiate(w, r)
		return
	// Online Data Tables (BOM) — readable with or without bearer
	case lower == "/spicewood/config/bom/schedule" || lower == "/spicewoodconfig/bom/schedule":
		h.handleBOMSchedule(w, r)
		return
	case strings.HasPrefix(lower, "/spicewood/config/bomid/") || strings.HasPrefix(lower, "/spicewoodconfig/config/bomid/"):
		h.handleBOMByID(w, r)
		return
	// S2S dedicated game server endpoints
	case lower == "/spicewood/multiplayerapi/gamesessions/server/init":
		h.handleServerInit(w, r)
		return
	case lower == "/spicewood/multiplayerapi/gamesessions/partymembers/allowed":
		h.handleServerAllowedMembers(w, r)
		return
	case strings.HasPrefix(lower, "/spicewood/multiplayerapi/gamesessions/partymembers/"):
		h.handleServerPartyMembers(w, r, path[len("/spicewood/multiplayerapi/gamesessions/partymembers/"):])
		return
	case strings.HasPrefix(lower, "/spicewood/gameserver/characters/id/"):
		h.handleServerCharacter(w, r, path[len("/spicewood/gameserver/characters/id/"):])
		return
	case lower == "/spicewood/server/event":
		h.handleServerEvent(w, r)
		return
	case strings.HasPrefix(lower, "/spicewood/dev/parties/") || strings.HasPrefix(lower, "/dev/spicewoodpartymanager/internal/parties/"):
		h.handleDevPartyAttach(w, r, path)
		return
	}

	// Authenticated player routes below.
	id, err := h.authenticate(r)
	if err != nil {
		writeSpicewoodError(w, http.StatusUnauthorized, "UNAUTHORIZED", "valid bearer token required")
		return
	}

	switch {
	case lower == "/account/nintendo/link", lower == "/account/playstation/link", lower == "/account/steam/link",
		lower == "/account/nintendo/unlink", lower == "/account/playstation/unlink", lower == "/account/steam/unlink":
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 64<<10))
		writeJSON(w, http.StatusOK, map[string]any{"linked": strings.HasSuffix(lower, "/link")})
	case lower == "/spicewood/entitlement/nintendo":
		h.handleNintendoEntitlements(w, r, id)
	case lower == "/spicewood/profiles/inventory":
		h.handleProfileInventory(w, r, id)
	case lower == "/spicewood/codes/claim":
		h.handleClaimCode(w, r, id)
	case lower == "/spicewood/profiles/characters/primary":
		h.handleSetPrimaryCharacter(w, r, id)
	case lower == "/spicewood/characters":
		h.handleListCharacters(w, r, id)
	case lower == "/spicewood/characters/online":
		h.handleCreateCharacter(w, r, id, "ONLINE")
	case lower == "/spicewood/characters/offline":
		h.handleCreateCharacter(w, r, id, "OFFLINE")
	case lower == "/spicewood/characters/loadout":
		h.handleUpdateLoadout(w, r, id)
	case lower == "/spicewood/characters/clone":
		h.handleCloneCharacter(w, r, id)
	case lower == "/spicewood/characters/list/unknown":
		h.handleListUnknownCharacters(w, r, id)
	case lower == "/spicewood/characters/all/hard":
		h.handleDeleteAllCharacters(w, r, id)
	case strings.HasPrefix(lower, "/spicewood/characters/id/"):
		h.handleCharacterByID(w, r, id, path[len("/spicewood/characters/id/"):])
	case lower == "/websocket/client/negotiate":
		h.handleClientNegotiate(w, r, id)
	case lower == "/spicewood/parties":
		h.handleCreateParty(w, r, id)
	case lower == "/spicewood/parties/join/code":
		h.handleJoinPartyByCode(w, r, id)
	case strings.HasPrefix(lower, "/spicewood/parties/"):
		h.handlePartySubroute(w, r, id, path[len("/spicewood/parties/"):])
	case strings.HasPrefix(lower, "/spicewood/invite/"):
		h.handleInviteSubroute(w, r, id, path[len("/spicewood/invite/"):])
	case lower == "/spicewood/matchmaking":
		h.handleMatchmaking(w, r, id)
	default:
		h.log().Info("spicewood unhandled route", "method", r.Method, "path", path)
		writeSpicewoodError(w, http.StatusNotFound, "NOT_FOUND", "endpoint not found")
	}
}

func decodeJSON(r *http.Request, dst any) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBody))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return nil
	}
	return json.Unmarshal(b, dst)
}

func (h *Handler) handleLoginPlayFab(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PlayFabToken    string `json:"playfabToken"`
		PlayFabXBLToken string `json:"playfabXblToken"`
		LinkedXToken    string `json:"linkedXtoken"`
		Platform        string `json:"platform"`
		PlatformName    string `json:"platformName"`
		PlatformToken   string `json:"platformToken"`
		Token           string `json:"token"`
		HardwareID      string `json:"hardwareId"`
		LicenseJWT      string `json:"licenseJWT"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeSpicewoodError(w, http.StatusBadRequest, "INVALID_REQUEST", "malformed login body")
		return
	}
	pfToken := firstNonEmpty(req.PlayFabToken, req.Token, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	xblToken := firstNonEmpty(req.PlayFabXBLToken, req.LinkedXToken)
	if xblToken == "" && strings.HasPrefix(r.Header.Get("Authorization"), "XBL3.0 ") {
		xblToken = r.Header.Get("Authorization")
	}

	var (
		id  *Identity
		err error
	)
	if h.Verifier != nil {
		if pfToken != "" {
			id, err = h.Verifier.VerifyPlayFabEntity(r.Context(), pfToken)
			if err != nil && h.Log != nil {
				h.Log.Warn("spicewood playfab verify failed", "err", err)
			}
		}
		if (id == nil || err != nil) && xblToken != "" {
			id, err = h.Verifier.VerifyXBL(r.Context(), xblToken)
			if err != nil && h.Log != nil {
				h.Log.Warn("spicewood xbl verify failed", "err", err)
			}
		}
	}
	if id == nil {
		writeSpicewoodError(w, http.StatusUnauthorized, "UNAUTHORIZED", "could not verify PlayFab or Xbox credentials")
		return
	}
	if req.PlatformName != "" && (id.DisplayName == "" || id.DisplayName == "Hero" || id.DisplayName == id.PlayFabID) {
		id.DisplayName = req.PlatformName
	}
	if req.Platform != "" {
		id.Platform = req.Platform
	}
	if id.ProfileID == "" {
		id.ProfileID = profileIDFor(id.AccountID)
	}
	jwtStr, err := h.Signer.Sign(*id, tokenTTL)
	if err != nil {
		writeSpicewoodError(w, http.StatusInternalServerError, "INTERNAL", "token signing failed")
		return
	}

	day := time.Now().UTC().Format("2006-01-02")
	h.emitMetric(id.AccountID, "game_sessions."+GameID, "mcd2:session:"+id.AccountID+":"+day)

	entitlements := h.resolvePremiumInventory(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{
		// Switch v1.2.2.0 (0x4193db4 + 0x52def70) uses userName as the local
		// FUniqueNetIdString("SPICEWOOD") matched against Party.ownerId and
		// PartyMember.userId, so it must carry ProfileID (same as user_hash).
		"userName":     id.ProfileID,
		"access_token": jwtStr,
		"expires_in":   int(tokenTTL.Seconds()),
		"user_hash":    id.ProfileID,
		"entitlements": entitlements,
	})
}

func (h *Handler) handleS2SRefresh(w http.ResponseWriter, r *http.Request) {
	if !h.verifyS2S(r) {
		writeSpicewoodError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid s2s secret")
		return
	}
	serverID := newUUID()
	tok, _ := h.Signer.Sign(Identity{AccountID: "s2s:" + serverID, ProfileID: serverID, DisplayName: "GameServer"}, tokenTTL)
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  tok,
		"refresh_token": tok,
		"serverId":      serverID,
	})
}

func (h *Handler) handleNintendoEntitlements(w http.ResponseWriter, r *http.Request, _ *Identity) {
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 64<<10))
	writeJSON(w, http.StatusOK, map[string]any{
		"entitlements": []map[string]any{
			{"name": "SPICEWOOD_DLC_1"},
			{"name": "SPICEWOOD_DLC_2"},
		},
	})
}

func (h *Handler) handleBOMSchedule(w http.ResponseWriter, r *http.Request) {
	// Return an empty schedule so the client cleanly uses its bundled v1.2.2.0
	// OnlineDataTables without any ODT_BOMID_MISMATCH refusal across peers.
	writeJSON(w, http.StatusOK, []any{})
}

func (h *Handler) handleBOMByID(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"configs": []any{},
	})
}

func (h *Handler) handleProfileInventory(w http.ResponseWriter, r *http.Request, id *Identity) {
	premium := h.resolvePremiumInventory(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{
		"defaultInventory": DefaultInventory,
		"premiumInventory": premium,
	})
}

func (h *Handler) handleClaimCode(w http.ResponseWriter, r *http.Request, id *Identity) {
	var req struct {
		RedeemCode string `json:"redeemCode"`
		Code       string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeSpicewoodError(w, http.StatusBadRequest, "INVALID_REQUEST", "malformed code payload")
		return
	}
	code := strings.ToUpper(strings.TrimSpace(firstNonEmpty(req.RedeemCode, req.Code)))
	if code == "" {
		writeSpicewoodError(w, http.StatusBadRequest, "INVITE_CODE_NOT_FOUND", "code is required")
		return
	}
	offer, ok := h.lookupPromoCode(code)
	if !ok {
		writeSpicewoodError(w, http.StatusNotFound, "INVITE_CODE_NOT_FOUND", "unknown reward code")
		return
	}
	created, err := h.Store.RecordClaim(r.Context(), id.AccountID, code, offer.Entitlements)
	if err != nil {
		writeSpicewoodError(w, http.StatusInternalServerError, "INTERNAL", "could not record code claim")
		return
	}
	if created {
		h.emitMetric(id.AccountID, "mcd2_codes_claimed", "mcd2:code:"+id.AccountID+":"+code)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"claimMessage": offer.Message,
		"entitlements": offer.Entitlements,
	})
}

func (h *Handler) lookupPromoCode(code string) (PromoOffer, bool) {
	if h.PromoCodes != nil {
		if offer, ok := h.PromoCodes[code]; ok {
			return offer, true
		}
	}
	offer, ok := DefaultPromoCodes[code]
	return offer, ok
}

func (h *Handler) handleListCharacters(w http.ResponseWriter, r *http.Request, id *Identity) {
	chars, err := h.Store.ListCharacters(r.Context(), id.AccountID)
	if err != nil {
		writeSpicewoodError(w, http.StatusInternalServerError, "INTERNAL", "could not list characters")
		return
	}
	cosmetics := h.allCosmeticsFor(r.Context(), id)
	out := make([]map[string]any, 0, len(chars))
	for _, c := range chars {
		out = append(out, h.characterPayload(r, c, cosmetics))
	}
	writeJSON(w, http.StatusOK, map[string]any{"characters": out})
}

func (h *Handler) handleCreateCharacter(w http.ResponseWriter, r *http.Request, id *Identity, charType string) {
	var req struct {
		ID         string          `json:"id"`
		PlayerType string          `json:"playerType"`
		Skin       string          `json:"skin"`
		Data       json.RawMessage `json:"data"`
		Loadout    []LoadoutEntry  `json:"loadout"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeSpicewoodError(w, http.StatusBadRequest, "INVALID_REQUEST", "malformed character body")
		return
	}
	c, err := h.Store.CreateCharacter(r.Context(), &Character{
		ID:            req.ID,
		AccountID:     id.AccountID,
		Type:          charType,
		PlayerType:    req.PlayerType,
		Skin:          req.Skin,
		Loadout:       req.Loadout,
		CharacterData: req.Data,
	})
	if err != nil {
		writeSpicewoodError(w, http.StatusInternalServerError, "INTERNAL", "could not create character")
		return
	}
	if charType == "OFFLINE" {
		h.emitMetric(id.AccountID, "mcd2_characters_synced", "mcd2:sync:"+id.AccountID+":"+c.ID)
	} else {
		h.emitMetric(id.AccountID, "mcd2_characters_created", "mcd2:char:"+id.AccountID+":"+c.ID)
	}
	writeJSON(w, http.StatusCreated, h.characterPayload(r, c, h.allCosmeticsFor(r.Context(), id)))
}

func (h *Handler) handleCharacterByID(w http.ResponseWriter, r *http.Request, id *Identity, charID string) {
	charID = strings.Trim(charID, "/")
	if charID == "" {
		writeSpicewoodError(w, http.StatusBadRequest, "CHARACTER_NOT_FOUND", "missing character id")
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodPost:
		c, err := h.Store.GetCharacter(r.Context(), id.AccountID, charID)
		if errors.Is(err, ErrNotFound) {
			writeSpicewoodError(w, http.StatusNotFound, "CHARACTER_NOT_FOUND", "character not found")
			return
		}
		if err != nil {
			writeSpicewoodError(w, http.StatusInternalServerError, "INTERNAL", "character lookup failed")
			return
		}
		writeJSON(w, http.StatusOK, h.characterPayload(r, c, h.allCosmeticsFor(r.Context(), id)))
	case http.MethodDelete:
		err := h.Store.DeleteCharacter(r.Context(), id.AccountID, charID)
		if errors.Is(err, ErrNotFound) {
			writeSpicewoodError(w, http.StatusNotFound, "CHARACTER_NOT_FOUND", "character not found")
			return
		}
		if err != nil {
			writeSpicewoodError(w, http.StatusInternalServerError, "INTERNAL", "delete failed")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeSpicewoodError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "unsupported method")
	}
}

func (h *Handler) handleUpdateLoadout(w http.ResponseWriter, r *http.Request, id *Identity) {
	var req struct {
		CharacterID string         `json:"characterId"`
		Loadout     []LoadoutEntry `json:"loadout"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeSpicewoodError(w, http.StatusBadRequest, "INVALID_REQUEST", "malformed loadout payload")
		return
	}
	c, err := h.Store.UpdateLoadout(r.Context(), id.AccountID, req.CharacterID, req.Loadout)
	if errors.Is(err, ErrNotFound) {
		writeSpicewoodError(w, http.StatusNotFound, "CHARACTER_NOT_FOUND", "character not found")
		return
	}
	if err != nil {
		writeSpicewoodError(w, http.StatusInternalServerError, "INTERNAL", "loadout update failed")
		return
	}
	writeJSON(w, http.StatusOK, h.characterPayload(r, c, h.allCosmeticsFor(r.Context(), id)))
}

func (h *Handler) handleSetPrimaryCharacter(w http.ResponseWriter, r *http.Request, id *Identity) {
	var req struct {
		CharacterID string `json:"characterId"`
		UserType    string `json:"userType"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeSpicewoodError(w, http.StatusBadRequest, "INVALID_REQUEST", "malformed primary payload")
		return
	}
	c, err := h.Store.SetPrimaryCharacter(r.Context(), id.AccountID, req.CharacterID)
	if errors.Is(err, ErrNotFound) {
		writeSpicewoodError(w, http.StatusNotFound, "CHARACTER_NOT_FOUND", "character not found")
		return
	}
	if err != nil {
		writeSpicewoodError(w, http.StatusInternalServerError, "INTERNAL", "primary update failed")
		return
	}
	writeJSON(w, http.StatusOK, h.characterPayload(r, c, h.allCosmeticsFor(r.Context(), id)))
}

func (h *Handler) handleCloneCharacter(w http.ResponseWriter, r *http.Request, id *Identity) {
	var req struct {
		CharacterID string `json:"characterId"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeSpicewoodError(w, http.StatusBadRequest, "INVALID_REQUEST", "malformed clone payload")
		return
	}
	src, err := h.Store.GetCharacter(r.Context(), id.AccountID, req.CharacterID)
	if errors.Is(err, ErrNotFound) {
		writeSpicewoodError(w, http.StatusNotFound, "CHARACTER_NOT_FOUND", "source character not found")
		return
	}
	if err != nil {
		writeSpicewoodError(w, http.StatusInternalServerError, "INTERNAL", "lookup failed")
		return
	}
	cloned, err := h.Store.CreateCharacter(r.Context(), &Character{
		AccountID:     id.AccountID,
		Type:          src.Type,
		PlayerType:    src.PlayerType,
		Skin:          src.Skin,
		Loadout:       src.Loadout,
		CharacterData: src.CharacterData,
	})
	if err != nil {
		writeSpicewoodError(w, http.StatusInternalServerError, "INTERNAL", "clone failed")
		return
	}
	if blob, meta, err := h.Store.GetBlob(r.Context(), src.ID); err == nil {
		_ = h.Store.PutBlob(r.Context(), cloned.ID, blob, meta)
	}
	writeJSON(w, http.StatusCreated, h.characterPayload(r, cloned, h.allCosmeticsFor(r.Context(), id)))
}

func (h *Handler) handleListUnknownCharacters(w http.ResponseWriter, r *http.Request, id *Identity) {
	var req struct {
		CharacterIDs []string `json:"characterIds"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeSpicewoodError(w, http.StatusBadRequest, "INVALID_REQUEST", "malformed unknown list payload")
		return
	}
	chars, _ := h.Store.ListCharacters(r.Context(), id.AccountID)
	known := map[string]bool{}
	for _, c := range chars {
		known[c.ID] = true
	}
	unknown := []string{}
	for _, cid := range req.CharacterIDs {
		if !known[cid] {
			unknown = append(unknown, cid)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"characterIds": unknown})
}

func (h *Handler) handleDeleteAllCharacters(w http.ResponseWriter, r *http.Request, id *Identity) {
	if _, err := h.Store.DeleteAllCharacters(r.Context(), id.AccountID); err != nil {
		writeSpicewoodError(w, http.StatusInternalServerError, "INTERNAL", "delete all failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleBlob(w http.ResponseWriter, r *http.Request, charID string) {
	charID = strings.Trim(charID, "/")
	if !h.Signer.VerifySAS(charID, r.URL.Query().Get("exp"), r.URL.Query().Get("sig")) {
		writeSpicewoodError(w, http.StatusForbidden, "FORBIDDEN", "invalid or expired SAS signature")
		return
	}
	switch r.Method {
	case http.MethodPut:
		data, err := io.ReadAll(io.LimitReader(r.Body, maxBlobBody+1))
		if err != nil {
			writeSpicewoodError(w, http.StatusBadRequest, "INVALID_REQUEST", "failed to read blob")
			return
		}
		if len(data) > maxBlobBody {
			writeSpicewoodError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "character save blob too large")
			return
		}
		meta := map[string]string{}
		for k, vals := range r.Header {
			lk := strings.ToLower(k)
			if strings.HasPrefix(lk, "x-ms-meta-") && len(vals) > 0 {
				meta[lk] = vals[0]
			}
		}
		if err := h.Store.PutBlob(r.Context(), charID, data, meta); errors.Is(err, ErrNotFound) {
			writeSpicewoodError(w, http.StatusNotFound, "CHARACTER_NOT_FOUND", "character not found")
			return
		} else if err != nil {
			writeSpicewoodError(w, http.StatusInternalServerError, "INTERNAL", "blob write failed")
			return
		}
		if c, err := h.Store.GetCharacter(r.Context(), "", charID); err == nil {
			h.emitMetric(c.AccountID, "mcd2_characters_synced", "mcd2:blob:"+c.AccountID+":"+charID+":"+time.Now().UTC().Format("2006-01-02"))
		}
		w.WriteHeader(http.StatusCreated)
	case http.MethodGet, http.MethodHead:
		data, meta, err := h.Store.GetBlob(r.Context(), charID)
		if errors.Is(err, ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err != nil {
			writeSpicewoodError(w, http.StatusInternalServerError, "INTERNAL", "blob read failed")
			return
		}
		for k, v := range meta {
			w.Header().Set(k, v)
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write(data)
		}
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *Handler) handleClientNegotiate(w http.ResponseWriter, r *http.Request, id *Identity) {
	scheme, host := h.baseURL(r)
	wsScheme := "wss"
	if scheme == "http" {
		wsScheme = "ws"
	}
	tok, _ := h.Signer.Sign(*id, tokenTTL)
	writeJSON(w, http.StatusOK, map[string]any{
		"url": wsScheme + "://" + host + "/websocket/client?token=" + tok,
	})
}

func (h *Handler) handleServerNegotiate(w http.ResponseWriter, r *http.Request) {
	if !h.verifyS2S(r) {
		writeSpicewoodError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid s2s secret")
		return
	}
	scheme, host := h.baseURL(r)
	wsScheme := "wss"
	if scheme == "http" {
		wsScheme = "ws"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"url": wsScheme + "://" + host + "/websocket/server?serverId=" + newUUID(),
	})
}

func (h *Handler) handleCreateParty(w http.ResponseWriter, r *http.Request, id *Identity) {
	var req struct {
		PartyType        string         `json:"partyType"`
		Type             string         `json:"type"`
		CrossPlayEnabled *bool          `json:"crossPlayEnabled"`
		CharacterID      string         `json:"characterId"`
		Loadout          []LoadoutEntry `json:"loadout"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeSpicewoodError(w, http.StatusBadRequest, "INVALID_REQUEST", "malformed party payload")
		return
	}
	crossPlay := true
	if req.CrossPlayEnabled != nil {
		crossPlay = *req.CrossPlayEnabled
	}
	p := h.Parties.CreateParty(id, firstNonEmpty(req.PartyType, req.Type), crossPlay, req.CharacterID, req.Loadout)
	h.emitMetric(id.AccountID, "mcd2_parties_formed", "mcd2:party:"+id.AccountID+":"+p.ID)
	writeJSON(w, http.StatusCreated, p)
}

func (h *Handler) handleJoinPartyByCode(w http.ResponseWriter, r *http.Request, id *Identity) {
	var req struct {
		Code        string         `json:"code"`
		CharacterID string         `json:"characterId"`
		Loadout     []LoadoutEntry `json:"loadout"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeSpicewoodError(w, http.StatusBadRequest, "INVALID_REQUEST", "malformed join code payload")
		return
	}
	p, errCode := h.Parties.JoinByCode(id, req.Code, req.CharacterID, req.Loadout)
	if errCode != "" {
		writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "could not join party")
		return
	}
	h.emitCoopIfMulti(p)
	writeJSON(w, http.StatusOK, p)
}

func (h *Handler) handlePartySubroute(w http.ResponseWriter, r *http.Request, id *Identity, rest string) {
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeSpicewoodError(w, http.StatusNotFound, "PARTY_NOT_FOUND", "missing party id")
		return
	}
	partyID := parts[0]
	if len(parts) == 1 {
		if r.Method == http.MethodGet {
			p := h.Parties.GetParty(partyID)
			if p == nil {
				writeSpicewoodError(w, http.StatusNotFound, "PARTY_NOT_FOUND", "party not found")
				return
			}
			writeJSON(w, http.StatusOK, p)
			return
		}
		writeSpicewoodError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "unsupported method")
		return
	}
	sub := strings.ToLower(parts[1])
	switch sub {
	case "join":
		var req struct {
			CharacterID string         `json:"characterId"`
			Loadout     []LoadoutEntry `json:"loadout"`
		}
		_ = decodeJSON(r, &req)
		p, errCode := h.Parties.JoinByID(id, partyID, req.CharacterID, req.Loadout)
		if errCode != "" {
			writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "could not join party")
			return
		}
		h.emitCoopIfMulti(p)
		writeJSON(w, http.StatusOK, p)
	case "type":
		var req struct {
			NewPartyType string `json:"newPartyType"`
			PartyType    string `json:"partyType"`
		}
		_ = decodeJSON(r, &req)
		p, errCode := h.Parties.UpdatePartyType(id, partyID, firstNonEmpty(req.NewPartyType, req.PartyType))
		if errCode != "" {
			writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "could not update party type")
			return
		}
		writeJSON(w, http.StatusOK, p)
	case "guests":
		if r.Method == http.MethodDelete && len(parts) >= 3 {
			p, errCode := h.Parties.LeaveMember(id, partyID, parts[2])
			if errCode != "" {
				writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "could not remove guest")
				return
			}
			writeJSON(w, http.StatusOK, p)
			return
		}
		var req struct {
			GuestPlatformUserID string         `json:"guestPlatformUserId"`
			CharacterID         string         `json:"characterId"`
			Loadout             []LoadoutEntry `json:"loadout"`
		}
		_ = decodeJSON(r, &req)
		p, errCode := h.Parties.AddGuest(id, partyID, req.GuestPlatformUserID, req.CharacterID, req.Loadout)
		if errCode != "" {
			writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "could not add guest")
			return
		}
		writeJSON(w, http.StatusOK, p)
	case "partymembers":
		if len(parts) == 2 && r.Method == http.MethodPut {
			var req struct {
				CharacterID string         `json:"characterId"`
				Loadout     []LoadoutEntry `json:"loadout"`
			}
			_ = decodeJSON(r, &req)
			p, errCode := h.Parties.UpdateMember(id, partyID, req.CharacterID, req.Loadout)
			if errCode != "" {
				writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "could not update member")
				return
			}
			writeJSON(w, http.StatusOK, p)
			return
		}
		if (len(parts) == 2 || len(parts) == 3) && r.Method == http.MethodDelete {
			memberID := id.ProfileID
			if len(parts) == 3 && parts[2] != "" {
				memberID = parts[2]
			}
			p, errCode := h.Parties.LeaveMember(id, partyID, memberID)
			if errCode != "" {
				writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "could not leave party")
				return
			}
			if p == nil {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			writeJSON(w, http.StatusOK, p)
			return
		}
		if len(parts) == 4 {
			memberID := parts[2]
			switch strings.ToLower(parts[3]) {
			case "kick":
				p, errCode := h.Parties.KickMember(id, partyID, memberID)
				if errCode != "" {
					writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "could not kick member")
					return
				}
				writeJSON(w, http.StatusOK, p)
				return
			case "owner":
				p, errCode := h.Parties.PromoteOwner(id, partyID, memberID)
				if errCode != "" {
					writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "could not promote owner")
					return
				}
				writeJSON(w, http.StatusOK, p)
				return
			}
		}
		writeSpicewoodError(w, http.StatusNotFound, "NOT_FOUND", "unknown partymembers route")
	case "gamesession":
		var req struct {
			Regions []string `json:"regions"`
		}
		_ = decodeJSON(r, &req)
		p, errCode := h.Parties.RequestGameSession(id, partyID, req.Regions)
		if errCode != "" {
			writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "no dedicated Minecraft Dungeons II game server attached")
			return
		}
		writeJSON(w, http.StatusOK, p)
	case "host-relay":
		switch r.Method {
		case http.MethodPost:
			var req struct {
				Region string `json:"region"`
			}
			_ = decodeJSON(r, &req)
			relay, p, errCode := h.Parties.AllocateHostRelay(id, partyID, req.Region)
			if errCode != "" {
				writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "could not allocate listen-server relay")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"relay": relay,
				"party": p,
			})
		case http.MethodDelete:
			if errCode := h.Parties.ReleaseHostRelay(id, partyID); errCode != "" {
				writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "could not release listen-server relay")
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			writeSpicewoodError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use POST or DELETE")
		}
	default:
		writeSpicewoodError(w, http.StatusNotFound, "NOT_FOUND", "unknown party route")
	}
}

func (h *Handler) handleInviteSubroute(w http.ResponseWriter, r *http.Request, _ *Identity, _ string) {
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleMatchmaking(w http.ResponseWriter, r *http.Request, id *Identity) {
	switch r.Method {
	case http.MethodPost:
		var req struct {
			Regions []string `json:"regions"`
			Intent  string   `json:"intent"`
		}
		_ = decodeJSON(r, &req)
		state, p, errCode := h.Parties.StartMatchmaking(id, req.Regions)
		if errCode != "" {
			writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "matchmaking failed")
			return
		}
		if state == "MATCHED" {
			h.emitCoopIfMulti(p)
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": state, "party": p})
	case http.MethodDelete:
		if errCode := h.Parties.CancelMatchmaking(id); errCode != "" {
			writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "cancel matchmaking failed")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeSpicewoodError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use POST or DELETE")
	}
}

func (h *Handler) emitCoopIfMulti(p *Party) {
	if p == nil {
		return
	}
	accounts := map[string]bool{}
	for _, m := range p.PartyMembers {
		if m.AccountID != "" && !m.IsGuest {
			accounts[m.AccountID] = true
		}
	}
	if len(accounts) < 2 {
		return
	}
	day := time.Now().UTC().Format("2006-01-02")
	for acct := range accounts {
		h.emitMetric(acct, "mcd2_coop_sessions", "mcd2:coop:"+acct+":"+p.ID+":"+day)
	}
}

// --- S2S Dedicated Game Server control plane ---

func (h *Handler) handleServerInit(w http.ResponseWriter, r *http.Request) {
	if !h.verifyS2S(r) {
		writeSpicewoodError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid s2s secret")
		return
	}
	var req struct {
		ServerID    string         `json:"serverId"`
		Region      string         `json:"region"`
		IPv4Address string         `json:"ipV4Address"`
		Ports       []GamePortInfo `json:"ports"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeSpicewoodError(w, http.StatusBadRequest, "INVALID_REQUEST", "malformed server init")
		return
	}
	if req.ServerID == "" {
		req.ServerID = newUUID()
	}
	h.Parties.RegisterDedicatedServer(GameSessionInfo{
		ServerID:    req.ServerID,
		Region:      req.Region,
		IPv4Address: req.IPv4Address,
		Ports:       req.Ports,
	})
	scheme, host := h.baseURL(r)
	wsScheme := "wss"
	if scheme == "http" {
		wsScheme = "ws"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"serverId": req.ServerID,
		"wssUrl":   wsScheme + "://" + host + "/websocket/server?serverId=" + req.ServerID,
	})
}

func (h *Handler) handleServerAllowedMembers(w http.ResponseWriter, r *http.Request) {
	if !h.verifyS2S(r) {
		writeSpicewoodError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid s2s secret")
		return
	}
	partyID := r.URL.Query().Get("partyId")
	p := h.Parties.GetParty(partyID)
	if p == nil {
		writeJSON(w, http.StatusOK, map[string]any{"partyMembers": []any{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"partyMembers": p.PartyMembers})
}

func (h *Handler) handleServerPartyMembers(w http.ResponseWriter, r *http.Request, partyID string) {
	if !h.verifyS2S(r) {
		writeSpicewoodError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid s2s secret")
		return
	}
	p := h.Parties.GetParty(strings.Trim(partyID, "/"))
	if p == nil {
		writeSpicewoodError(w, http.StatusNotFound, "PARTY_NOT_FOUND", "party not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"partyMembers": p.PartyMembers})
}

func (h *Handler) handleServerCharacter(w http.ResponseWriter, r *http.Request, charID string) {
	if !h.verifyS2S(r) {
		writeSpicewoodError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid s2s secret")
		return
	}
	charID = strings.Trim(charID, "/")
	c, err := h.Store.GetCharacter(r.Context(), "", charID)
	if errors.Is(err, ErrNotFound) {
		writeSpicewoodError(w, http.StatusNotFound, "CHARACTER_NOT_FOUND", "character not found")
		return
	}
	if err != nil {
		writeSpicewoodError(w, http.StatusInternalServerError, "INTERNAL", "character read failed")
		return
	}
	writeJSON(w, http.StatusOK, h.characterPayload(r, c, DefaultInventory))
}

func (h *Handler) handleServerEvent(w http.ResponseWriter, r *http.Request) {
	if !h.verifyS2S(r) {
		writeSpicewoodError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid s2s secret")
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 256<<10))
	w.WriteHeader(http.StatusAccepted)
}

func (h *Handler) handleDevPartyAttach(w http.ResponseWriter, r *http.Request, path string) {
	if !h.verifyS2S(r) {
		writeSpicewoodError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid s2s secret")
		return
	}
	// /spicewood/dev/parties/{id}/attach or /dev/spicewoodpartymanager/internal/parties/{id}/attach
	trimmed := path
	for _, pref := range []string{"/spicewood/dev/parties/", "/dev/spicewoodpartymanager/internal/parties/"} {
		if strings.HasPrefix(strings.ToLower(trimmed), pref) {
			trimmed = trimmed[len(pref):]
			break
		}
	}
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) < 2 || !strings.EqualFold(parts[1], "attach") {
		writeSpicewoodError(w, http.StatusNotFound, "NOT_FOUND", "unknown dev party route")
		return
	}
	var req GameSessionInfo
	if err := decodeJSON(r, &req); err != nil {
		writeSpicewoodError(w, http.StatusBadRequest, "INVALID_REQUEST", "malformed attach payload")
		return
	}
	p, errCode := h.Parties.AttachServer(parts[0], req)
	if errCode != "" {
		writeSpicewoodError(w, partyErrorStatus(errCode), errCode, "attach failed")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// EraseAccount removes all Spicewood state for accountID (invoked by DELETE /internal/accounts/{id}/data).
func (h *Handler) EraseAccount(ctx context.Context, accountID string) (int64, error) {
	if h.Parties != nil {
		h.Parties.EraseAccount(accountID)
	}
	if h.WS != nil {
		h.WS.CloseAccount(accountID)
	}
	if h.Store == nil {
		return 0, nil
	}
	return h.Store.EraseAccount(ctx, accountID)
}

func (h *Handler) allCosmeticsFor(ctx context.Context, id *Identity) []string {
	prem := h.resolvePremiumInventory(ctx, id)
	out := make([]string, 0, len(DefaultInventory)+len(prem))
	out = append(out, DefaultInventory...)
	out = append(out, prem...)
	sort.Strings(out)
	return out
}

func partyErrorStatus(code string) int {
	switch code {
	case "PARTY_NOT_FOUND", "INVALID_PARTY_CODE", "MEMBER_NOT_FOUND":
		return http.StatusNotFound
	case "NOT_ALLOWED", "NOT_ALLOWED_TO_JOIN", "NOT_ALLOWED_TO_REMOVE_MEMBER", "CANNOT_KICK_OWNER", "MEMBER_CANNOT_BE_OWNER":
		return http.StatusForbidden
	case "PARTY_FULL", "HAS_MATCH_MAKE_REQUEST_ALREADY":
		return http.StatusConflict
	case "COULD_NOT_START_GAME_SERVER":
		return http.StatusServiceUnavailable
	default:
		return http.StatusBadRequest
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
