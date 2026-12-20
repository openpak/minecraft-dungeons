package dungeons1

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	emit "github.com/openpak/rewards-emit"

	"github.com/openpak/minecraft-dungeons/internal/redact"
	"github.com/openpak/minecraft-dungeons/internal/spicewood"
)

const loginTTL = 24 * time.Hour

// AccountInventory fetches owned OpenPak Rewards game_cosmetic game_ref tags
// directly by OpenPak account_id (or Switch baas_user_id fallback).
type AccountInventory struct {
	URL    string
	Key    string
	Game   string
	Client *http.Client
}

// OwnedGameRefs returns the deduplicated sorted game_ref list owned by accountID.
func (a *AccountInventory) OwnedGameRefs(ctx context.Context, accountID string) ([]string, error) {
	if a == nil || strings.TrimSpace(a.URL) == "" || strings.TrimSpace(a.Key) == "" || strings.TrimSpace(accountID) == "" {
		return nil, nil
	}
	game := a.Game
	if game == "" {
		game = GameID
	}
	q := url.Values{"game": {game}, "account": {accountID}}
	endpoint := strings.TrimRight(a.URL, "/") + "/internal/v1/adapter/inventory?" + q.Encode()
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Internal-Key", a.Key)
	cl := a.Client
	if cl == nil {
		cl = &http.Client{Timeout: 4 * time.Second}
	}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("rewards inventory status %d", resp.StatusCode)
	}
	var snap struct {
		Account string `json:"account"`
		Frozen  bool   `json:"frozen"`
		Owned   []struct {
			GameRef string `json:"game_ref"`
		} `json:"owned"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&snap); err != nil {
		return nil, err
	}
	if snap.Account == "" || snap.Frozen {
		return nil, nil
	}
	seen := map[string]bool{}
	var out []string
	for _, it := range snap.Owned {
		ref := strings.TrimSpace(it.GameRef)
		if ref != "" && !seen[ref] {
			seen[ref] = true
			out = append(out, ref)
		}
	}
	sort.Strings(out)
	return out, nil
}

// Handler serves Minecraft Dungeons 1 LiveOps endpoints on api.minecraftservices.com.
type Handler struct {
	Log          *slog.Logger
	Store        *Store
	Signer       *spicewood.TokenSigner
	Entitlements *EntitlementSigner
	Verifier     spicewood.Verifier
	Inventory    spicewood.InventoryFetcher
	Rewards      *emit.Client
	Fallback     http.Handler
	Now          func() time.Time

	idMu       sync.RWMutex
	userToAcct map[string]string
}

// AccountForUser resolves a recently logged-in XUID, PlayFab ID, or Profile ID
// to its OpenPak AccountID (used by the signaling relay for co-op Rewards events).
func (h *Handler) AccountForUser(user string) string {
	user = strings.TrimSpace(user)
	if h == nil || user == "" {
		return ""
	}
	if local, _, ok := strings.Cut(user, "@"); ok {
		user = local
	}
	h.idMu.RLock()
	defer h.idMu.RUnlock()
	return h.userToAcct[user]
}

func (h *Handler) rememberIdentity(id *spicewood.Identity) {
	if h == nil || id == nil || id.AccountID == "" {
		return
	}
	h.idMu.Lock()
	defer h.idMu.Unlock()
	if h.userToAcct == nil {
		h.userToAcct = map[string]string{}
	}
	if id.XUID != "" {
		h.userToAcct[id.XUID] = id.AccountID
	}
	if id.PlayFabID != "" {
		h.userToAcct[id.PlayFabID] = id.AccountID
	}
	if id.ProfileID != "" {
		h.userToAcct[id.ProfileID] = id.AccountID
	}
	h.userToAcct[id.AccountID] = id.AccountID
}

func (h *Handler) log() *slog.Logger {
	if h.Log != nil {
		return h.Log
	}
	return slog.Default()
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// Handles reports whether r matches a native Minecraft Dungeons 1 LiveOps route.
func Handles(r *http.Request) bool {
	p := normalizePath(r.URL.Path)
	switch {
	case p == "/dungeons/login",
		p == "/dungeons/config/game",
		p == "/dungeons/config/seasons",
		p == "/dungeons/config/tower",
		p == "/dungeons/config/tower/mobgroups",
		p == "/dungeons/seasons/ping",
		p == "/dungeons/progress",
		p == "/dungeons/challenges",
		p == "/dungeons/rewards",
		p == "/dungeons/rewards/claim",
		p == "/trials/complete",
		strings.HasPrefix(p, "/trials/open/game/"),
		strings.HasPrefix(p, "/trials/game/"),
		strings.HasPrefix(p, "/entitlements/"),
		strings.HasPrefix(p, "/dungeonsNewsInGame/"),
		strings.HasPrefix(p, "/dungeonsMapPopupInGame/"),
		p == "/accessibility/dungeons",
		p == "/terms/minecraft-dungeons":
		return true
	}
	return false
}

func normalizePath(p string) string {
	p = strings.TrimRight(p, "/")
	if p == "" {
		return "/"
	}
	return p
}

// ServeHTTP dispatches native Minecraft Dungeons 1 endpoints and falls back to
// Fallback for any unknown path.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := normalizePath(r.URL.Path)
	h.log().Info("mcd1 http", "method", r.Method, "path", r.URL.Path)
	switch {
	case p == "/dungeons/login" && r.Method == http.MethodPost:
		h.handleLogin(w, r)
	case strings.HasPrefix(p, "/entitlements/"):
		h.handleEntitlements(w, r)
	case p == "/dungeons/config/game" && r.Method == http.MethodGet:
		h.writeJSON(w, http.StatusOK, GameConfig())
	case p == "/dungeons/config/seasons" && r.Method == http.MethodGet:
		h.handleGetSeasons(w, r)
	case p == "/dungeons/seasons/ping":
		h.writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	case p == "/dungeons/config/tower" && r.Method == http.MethodGet:
		h.writeJSON(w, http.StatusOK, TowerConfig(h.now()))
	case p == "/dungeons/config/tower/mobgroups" && r.Method == http.MethodGet:
		h.writeJSON(w, http.StatusOK, TowerMobGroups(h.now()))
	case p == "/dungeons/progress" && r.Method == http.MethodGet:
		h.handleGetProgress(w, r)
	case p == "/dungeons/progress" && (r.Method == http.MethodPost || r.Method == http.MethodPut):
		h.handlePostProgress(w, r)
	case p == "/dungeons/challenges" && r.Method == http.MethodGet:
		h.writeJSON(w, http.StatusOK, Challenges(h.now()))
	case p == "/dungeons/rewards" && r.Method == http.MethodGet:
		h.handleGetRewards(w, r)
	case p == "/dungeons/rewards/claim" && r.Method == http.MethodPost:
		h.handleClaimRewards(w, r)
	case strings.HasPrefix(p, "/trials/open/game/") && r.Method == http.MethodGet:
		h.handleGetTrials(w, r, false)
	case strings.HasPrefix(p, "/trials/game/") && r.Method == http.MethodGet:
		h.handleGetTrials(w, r, true)
	case p == "/trials/complete" && r.Method == http.MethodPost:
		h.handleCompleteTrial(w, r)
	case strings.HasPrefix(p, "/dungeonsNewsInGame/") && r.Method == http.MethodGet:
		h.writeJSON(w, http.StatusOK, InGameNews())
	case strings.HasPrefix(p, "/dungeonsMapPopupInGame/") && r.Method == http.MethodGet:
		h.writeJSON(w, http.StatusOK, MapPopupNews())
	case p == "/accessibility/dungeons" && r.Method == http.MethodGet:
		h.writeJSON(w, http.StatusOK, map[string]any{"enabled": true})
	case p == "/terms/minecraft-dungeons" && r.Method == http.MethodGet:
		h.writeJSON(w, http.StatusOK, map[string]any{"version": "1.0", "accepted": true})
	default:
		if h.Fallback != nil {
			h.Fallback.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	}
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (h *Handler) writeError(w http.ResponseWriter, status int, code, msg string) {
	h.writeJSON(w, status, map[string]any{
		"error":        code,
		"errorMessage": msg,
	})
}

func (h *Handler) authenticate(r *http.Request) (*spicewood.Identity, error) {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if auth == "" {
		return nil, fmt.Errorf("missing authorization")
	}
	if strings.HasPrefix(auth, "XBL3.0 ") {
		if h.Verifier == nil {
			return nil, fmt.Errorf("xbl verifier unavailable")
		}
		return h.Verifier.VerifyXBL(r.Context(), auth)
	}
	if h.Signer == nil {
		return nil, fmt.Errorf("signer unavailable")
	}
	return h.Signer.Verify(auth)
}

func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 128<<10))
	var req struct {
		PlayFabToken  string `json:"playfabToken"`
		XToken        string `json:"xtoken"`
		LoginType     string `json:"loginType"`
		Platform      string `json:"platform"`
		Namespace     string `json:"namespace"`
		IdentityToken string `json:"identityToken"`
		GamerTag      string `json:"gamerTag"`
	}
	_ = json.Unmarshal(raw, &req)
	h.log().Info("mcd1 login", "path", r.URL.Path, "platform", req.Platform, "login_type", req.LoginType,
		"namespace", req.Namespace, "has_xtoken", req.XToken != "", "has_playfab", req.PlayFabToken != "",
		"has_identity", req.IdentityToken != "", "req", redact.Body(raw))

	if h.Verifier == nil {
		h.writeError(w, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "verifier not configured")
		return
	}
	var id *spicewood.Identity
	var err error
	tryXBL := func(tok string) {
		if id != nil || strings.TrimSpace(tok) == "" {
			return
		}
		if !strings.HasPrefix(tok, "XBL3.0 ") && strings.Contains(tok, ";") {
			tok = "XBL3.0 x=" + tok
		}
		if verified, verr := h.Verifier.VerifyXBL(r.Context(), tok); verr == nil && verified != nil {
			id = verified
		} else if verr != nil {
			err = verr
		}
	}
	tryPlayFab := func(tok string) {
		if id != nil || strings.TrimSpace(tok) == "" {
			return
		}
		if verified, verr := h.Verifier.VerifyPlayFabEntity(r.Context(), tok); verr == nil && verified != nil {
			id = verified
		} else if verr != nil {
			err = verr
		}
	}

	tryXBL(req.XToken)
	tryXBL(r.Header.Get("Authorization"))
	if strings.HasPrefix(req.IdentityToken, "XBL3.0 ") {
		tryXBL(req.IdentityToken)
	}
	tryPlayFab(req.PlayFabToken)
	tryPlayFab(req.IdentityToken)

	if id == nil {
		h.log().Warn("mcd1 login unauthorized", "err", err)
		h.writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unable to verify Xbox Live or PlayFab credentials")
		return
	}
	if id.DisplayName == "" || id.DisplayName == "Hero" {
		if gt := strings.TrimSpace(req.GamerTag); gt != "" {
			id.DisplayName = gt
		}
	}
	if req.Platform != "" {
		id.Platform = strings.ToUpper(req.Platform)
	}
	tok, err := h.Signer.Sign(*id, loginTTL)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "TOKEN_ERROR", "failed to mint token")
		return
	}
	h.rememberIdentity(id)

	if h.Rewards != nil && id.AccountID != "" {
		dayKey := h.now().Format("2006-01-02")
		evID := fmt.Sprintf("mcd1:session:%s:%s", id.AccountID, dayKey)
		h.Rewards.Event(emit.Event{
			ID:      evID,
			Account: id.AccountID,
			Metric:  "game_sessions." + GameID,
			Delta:   1,
			Keys:    []string{evID},
		})
	}

	h.log().Info("mcd1 login ok", "account_id", id.AccountID, "gamertag", id.DisplayName)
	h.writeJSON(w, http.StatusOK, map[string]any{
		"username":                    id.DisplayName,
		"access_token":                tok,
		"expires_in":                  int(loginTTL.Seconds()),
		"minimumClientLiveOpsVersion": "1.0.0",
		"dungeonsData": map[string]any{
			"accountId": id.ProfileID,
			"namespace": "DUNGEONS",
		},
	})
}

func (h *Handler) handleGetSeasons(w http.ResponseWriter, r *http.Request) {
	var ownedTags map[string]bool
	if h.Inventory != nil {
		if id, err := h.authenticate(r); err == nil && id != nil && id.AccountID != "" {
			refs, ierr := h.Inventory.OwnedGameRefs(r.Context(), id.AccountID)
			if ierr != nil {
				h.log().Warn("mcd1 seasons inventory lookup failed", "account_id", id.AccountID, "err", ierr)
			} else if len(refs) > 0 {
				ownedTags = make(map[string]bool, len(refs))
				for _, tag := range refs {
					ownedTags[tag] = true
				}
			}
		}
	}
	h.writeJSON(w, http.StatusOK, SeasonsConfigFor(h.now(), ownedTags))
}

func extractEntitlementTag(rid string) string {
	rid = strings.TrimSpace(rid)
	if idx := strings.LastIndex(rid, ":"); idx >= 0 {
		rid = rid[idx+1:]
	}
	if strings.HasPrefix(rid, "game_dungeons_") {
		return rid
	}
	return ""
}

func entitlementPlatform(path string) string {
	switch {
	case strings.Contains(path, "/nintendo"):
		return "switch"
	case strings.Contains(path, "/playstation"):
		return "playstation"
	case strings.Contains(path, "/steam"):
		return "steam"
	default:
		return "switch"
	}
}

func (h *Handler) handleEntitlements(w http.ResponseWriter, r *http.Request) {
	requestID := r.URL.Query().Get("requestId")
	if h.Entitlements == nil {
		h.log().Info("mcd1 entitlements (unsigned)", "method", r.Method, "path", r.URL.Path)
		h.writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	id, err := h.authenticate(r)
	if err != nil || id == nil {
		h.log().Warn("mcd1 entitlements unauthorized", "path", r.URL.Path, "err", err)
		h.writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	tagSet := map[string]bool{}
	if h.Inventory != nil && id.AccountID != "" {
		refs, ierr := h.Inventory.OwnedGameRefs(r.Context(), id.AccountID)
		if ierr != nil {
			h.log().Warn("mcd1 entitlements inventory lookup failed", "account_id", id.AccountID, "err", ierr)
		}
		for _, ref := range refs {
			if t := extractEntitlementTag(ref); t != "" {
				tagSet[t] = true
			}
		}
	}
	if h.Store != nil && id.AccountID != "" {
		claimed, cerr := h.Store.ListClaimedRewards(r.Context(), id.AccountID)
		if cerr != nil {
			h.log().Warn("mcd1 entitlements claimed lookup failed", "account_id", id.AccountID, "err", cerr)
		}
		for rid := range claimed {
			if t := extractEntitlementTag(rid); t != "" {
				tagSet[t] = true
			}
		}
	}
	names := make([]string, 0, len(tagSet))
	for t := range tagSet {
		names = append(names, t)
	}
	sort.Strings(names)

	platform := entitlementPlatform(r.URL.Path)
	signerID := strings.TrimSpace(id.XUID)
	if signerID == "" {
		signerID = id.DisplayName
	}
	resp, err := h.Entitlements.BuildResponse(signerID, requestID, platform, names)
	if err != nil {
		h.log().Error("mcd1 entitlements sign failed", "account_id", id.AccountID, "err", err)
		h.writeError(w, http.StatusInternalServerError, "SIGN_ERROR", "failed to sign entitlements")
		return
	}
	h.log().Info("mcd1 entitlements", "method", r.Method, "path", r.URL.Path,
		"account_id", id.AccountID, "signer_id", signerID, "has_request_id", requestID != "",
		"platform", platform, "count", len(names))
	h.writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) handleGetProgress(w http.ResponseWriter, r *http.Request) {
	id, err := h.authenticate(r)
	if err != nil {
		h.writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	m, err := h.Store.GetProgress(r.Context(), id.AccountID)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "STORE_ERROR", "failed to load progress")
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]any{"progress": mapToProgressEntries(m)})
}

func (h *Handler) handlePostProgress(w http.ResponseWriter, r *http.Request) {
	id, err := h.authenticate(r)
	if err != nil {
		h.writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 128<<10))
	var entries []ProgressEntry
	var wrapped struct {
		Progress []ProgressEntry `json:"progress"`
		Name     string          `json:"name"`
		Score    int64           `json:"score"`
	}
	if err := json.Unmarshal(raw, &wrapped); err == nil {
		if len(wrapped.Progress) > 0 {
			entries = wrapped.Progress
		} else if wrapped.Name != "" {
			entries = []ProgressEntry{{Name: wrapped.Name, Score: wrapped.Score}}
		}
	}
	if len(entries) == 0 {
		_ = json.Unmarshal(raw, &entries)
	}
	updated, delta, err := h.Store.RecordProgress(r.Context(), id.AccountID, entries)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "STORE_ERROR", "failed to save progress")
		return
	}
	if delta > 0 && h.Rewards != nil {
		// Emit adventure points delta when AP or seasonal progress advances.
		var apDelta int64
		for _, e := range entries {
			ln := strings.ToLower(e.Name)
			if e.Score > 0 && (strings.Contains(ln, "adventure") || strings.Contains(ln, "season") || ln == "ap") {
				apDelta += e.Score
			}
		}
		if apDelta > 0 {
			h.Rewards.Event(emit.Event{
				ID:      fmt.Sprintf("mcd1:ap:%s:%d", id.AccountID, h.now().UnixNano()),
				Account: id.AccountID,
				Metric:  "mcd1_adventure_points",
				Delta:   int(apDelta),
			})
		}
	}
	h.log().Info("mcd1 progress", "account_id", id.AccountID, "entries", len(entries), "delta", delta)
	h.writeJSON(w, http.StatusOK, map[string]any{"progress": mapToProgressEntries(updated)})
}

func mapToProgressEntries(m map[string]int64) []ProgressEntry {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]ProgressEntry, 0, len(keys))
	for _, k := range keys {
		out = append(out, ProgressEntry{Name: k, Score: m[k]})
	}
	return out
}

func (h *Handler) handleGetRewards(w http.ResponseWriter, r *http.Request) {
	id, err := h.authenticate(r)
	if err != nil {
		h.writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	claimed, err := h.Store.ListClaimedRewards(r.Context(), id.AccountID)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "STORE_ERROR", "failed to load rewards")
		return
	}
	progress, _ := h.Store.GetProgress(r.Context(), id.AccountID)

	type rewardWire struct {
		RewardID string `json:"rewardId"`
		Type     string `json:"type"`
		State    string `json:"state"`
		ItemID   string `json:"itemId,omitempty"`
		Value    int64  `json:"value"`
	}
	seenID := map[string]bool{}
	rewards := make([]rewardWire, 0)

	// 1. OpenPak Rewards shop cosmetics owned for minecraft-dungeons.
	ownedTags := map[string]bool{}
	if h.Inventory != nil {
		refs, ierr := h.Inventory.OwnedGameRefs(r.Context(), id.AccountID)
		if ierr != nil {
			h.log().Warn("mcd1 rewards inventory lookup failed", "account_id", id.AccountID, "err", ierr)
		}
		for _, tag := range refs {
			ownedTags[tag] = true
		}
	}

	// 2. Seasonal Adventure Hub ladder items (free + paid). Items owned in OpenPak
	// Rewards unlock immediately on their matching ladder slot as well as via AP.
	matchedTag := map[string]bool{}
	for _, s := range Seasons {
		ap := progress[s.Name]
		if ap == 0 {
			ap = progress[strings.ToLower(s.Name)]
		}
		if ap == 0 {
			ap = progress["adventurePoints"]
		}
		for _, tier := range s.Tiers {
			for _, rew := range tier.Free {
				if seenID[rew.ID] {
					continue
				}
				seenID[rew.ID] = true
				matchedTag[rew.ItemID] = true
				state := "Locked"
				if claimed[rew.ID] || claimed[rew.ItemID] {
					state = "Claimed"
				} else if ownedTags[rew.ItemID] || ap >= tier.APRequired {
					state = "Unlocked"
				}
				rewards = append(rewards, rewardWire{
					RewardID: rew.ID,
					Type:     rew.Type,
					State:    state,
					ItemID:   rew.ItemID,
					Value:    rew.Value,
				})
			}
			for _, rew := range tier.Paid {
				if seenID[rew.ID] {
					continue
				}
				seenID[rew.ID] = true
				matchedTag[rew.ItemID] = true
				state := "Locked"
				if claimed[rew.ID] || claimed[rew.ItemID] {
					state = "Claimed"
				} else if ownedTags[rew.ItemID] {
					state = "Unlocked"
				}
				rewards = append(rewards, rewardWire{
					RewardID: rew.ID,
					Type:     rew.Type,
					State:    state,
					ItemID:   rew.ItemID,
					Value:    rew.Value,
				})
			}
		}
	}

	// 3. Any OpenPak Rewards cosmetic not already matched to a seasonal tier slot
	// (e.g. Anniversary, Spooky Fall, or additional seasonal cosmetics).
	ownedSorted := make([]string, 0, len(ownedTags))
	for tag := range ownedTags {
		if !matchedTag[tag] {
			ownedSorted = append(ownedSorted, tag)
		}
	}
	sort.Strings(ownedSorted)
	for _, tag := range ownedSorted {
		rid := "openpak:" + tag
		if seenID[rid] {
			continue
		}
		seenID[rid] = true
		state := "Unlocked"
		if claimed[rid] || claimed[tag] {
			state = "Claimed"
		}
		rewards = append(rewards, rewardWire{
			RewardID: rid,
			Type:     "Cosmetic",
			State:    state,
			ItemID:   tag,
			Value:    1,
		})
	}

	h.log().Info("mcd1 rewards", "account_id", id.AccountID, "count", len(rewards))
	h.writeJSON(w, http.StatusOK, map[string]any{"rewards": rewards})
}

func (h *Handler) handleClaimRewards(w http.ResponseWriter, r *http.Request) {
	id, err := h.authenticate(r)
	if err != nil {
		h.writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 128<<10))
	type claimItem struct {
		RewardID   string `json:"rewardId"`
		ID         string `json:"id"`
		SeasonName string `json:"seasonName"`
	}
	var req struct {
		Rewards    []claimItem `json:"rewards"`
		RewardID   string      `json:"rewardId"`
		ID         string      `json:"id"`
		SeasonName string      `json:"seasonName"`
	}
	_ = json.Unmarshal(raw, &req)
	items := req.Rewards
	if len(items) == 0 {
		rid := req.RewardID
		if rid == "" {
			rid = req.ID
		}
		if rid != "" {
			items = []claimItem{{RewardID: rid, SeasonName: req.SeasonName}}
		}
	}
	type claimResult struct {
		ID       string `json:"id"`
		Succeded bool   `json:"succeded"` // intentional Mojang client spelling
		Message  string `json:"message"`
	}
	results := make([]claimResult, 0, len(items))
	allOK := true
	msg := "ok"
	for _, it := range items {
		rid := strings.TrimSpace(it.RewardID)
		if rid == "" {
			rid = strings.TrimSpace(it.ID)
		}
		if rid == "" {
			continue
		}
		newly, cerr := h.Store.ClaimReward(r.Context(), id.AccountID, rid, it.SeasonName)
		if cerr != nil {
			allOK = false
			msg = "storage error"
			results = append(results, claimResult{ID: rid, Succeded: false, Message: "storage error"})
			continue
		}
		if newly && h.Rewards != nil {
			evID := fmt.Sprintf("mcd1:claim:%s:%s", id.AccountID, rid)
			h.Rewards.Event(emit.Event{
				ID:      evID,
				Account: id.AccountID,
				Metric:  "mcd1_rewards_claimed",
				Delta:   1,
				Keys:    []string{rid},
			})
		}
		results = append(results, claimResult{ID: rid, Succeded: true, Message: "ok"})
	}
	h.log().Info("mcd1 claim rewards", "account_id", id.AccountID, "count", len(results), "succeded", allOK)
	h.writeJSON(w, http.StatusOK, map[string]any{
		"succeded": allOK,
		"message":  msg,
		"rewards":  results,
	})
}

func (h *Handler) handleGetTrials(w http.ResponseWriter, r *http.Request, requireAuth bool) {
	completed := map[string]bool{}
	id, err := h.authenticate(r)
	if err != nil {
		if requireAuth {
			h.writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
			return
		}
	} else if h.Store != nil {
		if m, serr := h.Store.ListCompletedTrials(r.Context(), id.AccountID); serr == nil {
			completed = m
		}
	}
	h.writeJSON(w, http.StatusOK, DailyTrials(h.now(), completed))
}

func (h *Handler) handleCompleteTrial(w http.ResponseWriter, r *http.Request) {
	id, err := h.authenticate(r)
	if err != nil {
		h.writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 32<<10))
	var req struct {
		TrialID string `json:"trialId"`
		ID      string `json:"id"`
	}
	_ = json.Unmarshal(raw, &req)
	tid := strings.TrimSpace(req.TrialID)
	if tid == "" {
		tid = strings.TrimSpace(req.ID)
	}
	if tid == "" {
		h.writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "missing trialId")
		return
	}
	newly, err := h.Store.CompleteTrial(r.Context(), id.AccountID, tid)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "STORE_ERROR", "failed to record trial")
		return
	}
	if newly && h.Rewards != nil {
		evID := fmt.Sprintf("mcd1:trial:%s:%s", id.AccountID, tid)
		h.Rewards.Event(emit.Event{
			ID:      evID,
			Account: id.AccountID,
			Metric:  "mcd1_trials_completed",
			Delta:   1,
			Keys:    []string{tid},
		})
	}
	h.log().Info("mcd1 trial completed", "account_id", id.AccountID, "trial_id", tid, "new", newly)
	h.writeJSON(w, http.StatusOK, map[string]any{"trialId": tid, "completed": true})
}

// EraseAccount deletes all Minecraft Dungeons 1 rows for accountID.
func (h *Handler) EraseAccount(ctx context.Context, accountID string) (int64, error) {
	if h == nil || h.Store == nil {
		return 0, nil
	}
	return h.Store.EraseAccount(ctx, accountID)
}
