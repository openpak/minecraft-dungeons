package dungeons1

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/spicewood"
)

type fakeVerifier struct {
	id *spicewood.Identity
}

func (f *fakeVerifier) VerifyPlayFabEntity(_ context.Context, tok string) (*spicewood.Identity, error) {
	if tok == "good-pf" {
		cp := *f.id
		return &cp, nil
	}
	return nil, errors.New("bad pf token")
}

func (f *fakeVerifier) VerifyXBL(_ context.Context, tok string) (*spicewood.Identity, error) {
	if strings.Contains(tok, "good-xbl") {
		cp := *f.id
		return &cp, nil
	}
	return nil, errors.New("bad xbl token")
}

type fakeInv struct {
	refs []string
}

func (f *fakeInv) OwnedGameRefs(_ context.Context, _ string) ([]string, error) {
	return f.refs, nil
}

func newTestHandler(t *testing.T) *Handler {
	t.Helper()
	store, err := OpenStore(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	signer, err := spicewood.OpenSigner("")
	if err != nil {
		t.Fatal(err)
	}
	return &Handler{
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		Store:  store,
		Signer: signer,
		Verifier: &fakeVerifier{id: &spicewood.Identity{
			AccountID:   "acct-mcd1-test",
			ProfileID:   "prof-mcd1-test",
			XUID:        "2535400000000001",
			DisplayName: "SwitchTest",
			Platform:    "SWITCH",
		}},
		Inventory: &fakeInv{refs: []string{
			"game_dungeons_anniversary2022_cape",
			"game_dungeons_spooky2_pet1",
			"game_dungeons_s01_premium_cape_01",
		}},
		Now: func() time.Time { return time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC) },
	}
}

func doJSON(t *testing.T, h http.Handler, method, path, auth string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, "https://api.minecraftservices.com"+path, r)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestLoginRewardsProgressTrialsAndErase(t *testing.T) {
	h := newTestHandler(t)

	// 1. Unauthorized login fails cleanly.
	rec := doJSON(t, h, http.MethodPost, "/dungeons/login/", "", map[string]any{"xtoken": "bad"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on bad login, got %d", rec.Code)
	}

	// 2. Valid XBL login returns Bearer JWT and LiveOps metadata.
	rec = doJSON(t, h, http.MethodPost, "/dungeons/login/", "", map[string]any{
		"xtoken":   "XBL3.0 x=123;good-xbl",
		"platform": "Switch",
		"gamerTag": "SwitchTest",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("login status %d: %s", rec.Code, rec.Body.String())
	}
	var loginResp struct {
		Username                    string `json:"username"`
		AccessToken                 string `json:"access_token"`
		ExpiresIn                   int    `json:"expires_in"`
		MinimumClientLiveOpsVersion string `json:"minimumClientLiveOpsVersion"`
		DungeonsData                struct {
			AccountID string `json:"accountId"`
			Namespace string `json:"namespace"`
		} `json:"dungeonsData"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &loginResp); err != nil {
		t.Fatal(err)
	}
	if loginResp.AccessToken == "" || loginResp.Username != "SwitchTest" || loginResp.MinimumClientLiveOpsVersion == "" {
		t.Fatalf("unexpected login response: %+v", loginResp)
	}
	auth := "Bearer " + loginResp.AccessToken

	// 3. Config & entitlements endpoints succeed.
	for _, ep := range []string{
		"/entitlements/nintendo",
		"/dungeons/config/game",
		"/dungeons/config/seasons",
		"/dungeons/seasons/ping",
		"/dungeons/challenges",
		"/dungeons/config/tower",
		"/dungeons/config/tower/mobgroups",
		"/dungeonsNewsInGame/Switch/en-US.json",
		"/dungeonsMapPopupInGame/Switch/en-US.json",
		"/accessibility/dungeons",
		"/terms/minecraft-dungeons",
	} {
		r := doJSON(t, h, http.MethodGet, ep, auth, nil)
		if r.Code != http.StatusOK {
			t.Fatalf("%s returned %d: %s", ep, r.Code, r.Body.String())
		}
		if ep == "/dungeons/config/game" {
			if !strings.Contains(r.Body.String(), `"version":"1"`) || !strings.Contains(r.Body.String(), `"part":0`) {
				t.Fatalf("game config wire format mismatch: %s", r.Body.String())
			}
		}
		if ep == "/dungeons/config/seasons" {
			if !strings.Contains(r.Body.String(), `"displayName":"Season1"`) || !strings.Contains(r.Body.String(), `"type":"Endless"`) {
				t.Fatalf("seasons config wire format mismatch: %s", r.Body.String())
			}
			// Owned paid cosmetic must be promoted into free track; non-seasonal owned cosmetic placed on Season 3 free track.
			var sc struct {
				Configs []struct {
					Name         string `json:"name"`
					RewardLadder []struct {
						Rewards struct {
							Free []SeasonReward `json:"free"`
							Paid []SeasonReward `json:"paid"`
						} `json:"rewards"`
					} `json:"rewardLadder"`
				} `json:"configs"`
			}
			if err := json.Unmarshal(r.Body.Bytes(), &sc); err != nil {
				t.Fatal(err)
			}
			var foundPrismFree, foundAnnivFree bool
			for _, c := range sc.Configs {
				for _, tier := range c.RewardLadder {
					for _, rw := range tier.Rewards.Free {
						if c.Name == "Season1" && rw.ItemID == "game_dungeons_s01_premium_cape_01" {
							foundPrismFree = true
						}
						if c.Name == "Season3" && rw.ID == "openpak:game_dungeons_anniversary2022_cape" {
							foundAnnivFree = true
						}
					}
					for _, rw := range tier.Rewards.Paid {
						if rw.ItemID == "game_dungeons_s01_premium_cape_01" {
							t.Fatalf("owned paid cosmetic should not remain in paid track")
						}
					}
				}
			}
			if !foundPrismFree || !foundAnnivFree {
				t.Fatalf("expected owned cosmetics on free tracks: prism=%v anniv=%v", foundPrismFree, foundAnnivFree)
			}
			total := 0
			for _, s := range Seasons {
				for _, tier := range s.Tiers {
					total += len(tier.Free) + len(tier.Paid)
				}
			}
			if total != 207 {
				t.Fatalf("expected 207 seasonal cosmetics across Seasons 1-3, got %d", total)
			}
		}
		if ep == "/dungeons/config/tower" {
			var tw struct {
				ID         string `json:"id"`
				ActiveFrom string `json:"activeFrom"`
				ActiveTo   string `json:"activeTo"`
			}
			if err := json.Unmarshal(r.Body.Bytes(), &tw); err != nil || tw.ID == "" || tw.ActiveFrom == "" || tw.ActiveTo == "" {
				t.Fatalf("tower config missing top-level metadata: %s", r.Body.String())
			}
			if !strings.Contains(r.Body.String(), `"twr_floor_bottom"`) {
				t.Fatalf("tower config missing floors: %s", r.Body.String())
			}
		}
		if ep == "/dungeons/config/tower/mobgroups" {
			var tw struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(r.Body.Bytes(), &tw); err != nil || tw.ID == "" || !strings.Contains(r.Body.String(), `"twr-mix-easy"`) {
				t.Fatalf("tower mobgroups invalid: %s", r.Body.String())
			}
		}
		if ep == "/dungeonsNewsInGame/Switch/en-US.json" && !strings.Contains(r.Body.String(), `"openpak-welcome"`) {
			t.Fatalf("in-game news missing welcome entry: %s", r.Body.String())
		}
	}

	// 4. OpenPak Rewards cosmetics show up in GET /dungeons/rewards as Unlocked.
	rec = doJSON(t, h, http.MethodGet, "/dungeons/rewards", auth, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("rewards status %d", rec.Code)
	}
	var rewResp struct {
		Rewards []struct {
			RewardID string `json:"rewardId"`
			Type     string `json:"type"`
			State    string `json:"state"`
			ItemID   string `json:"itemId"`
		} `json:"rewards"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rewResp); err != nil {
		t.Fatal(err)
	}
	foundCape := false
	for _, rw := range rewResp.Rewards {
		if rw.ItemID == "game_dungeons_anniversary2022_cape" && rw.State == "Unlocked" {
			foundCape = true
		}
	}
	if !foundCape {
		t.Fatalf("expected anniversary cape Unlocked in /dungeons/rewards, got %+v", rewResp.Rewards)
	}

	// 5. Claiming uses Mojang's exact top-level "succeded" + "message" fields and marks the item Claimed.
	rec = doJSON(t, h, http.MethodPost, "/dungeons/rewards/claim", auth, map[string]any{
		"rewards": []map[string]any{{"rewardId": "openpak:game_dungeons_anniversary2022_cape"}},
	})
	var claimResp struct {
		Succeded bool   `json:"succeded"`
		Message  string `json:"message"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &claimResp) != nil || !claimResp.Succeded || claimResp.Message == "" {
		t.Fatalf("claim failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodGet, "/dungeons/rewards", auth, nil)
	if !strings.Contains(rec.Body.String(), `"rewardId":"openpak:game_dungeons_anniversary2022_cape","type":"Cosmetic","state":"Claimed"`) {
		t.Fatalf("expected claimed state after claim, got %s", rec.Body.String())
	}

	// 6. Progress recording persists and unlocks seasonal tier 1 (500 AP).
	rec = doJSON(t, h, http.MethodPost, "/dungeons/progress", auth, map[string]any{
		"progress": []map[string]any{{"name": "Season1", "score": 600}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("post progress %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodGet, "/dungeons/rewards", auth, nil)
	if !strings.Contains(rec.Body.String(), `"rewardId":"s01:game_dungeons_s01_free_cape_01","type":"Cosmetic","state":"Unlocked"`) {
		t.Fatalf("expected s01 free cape unlocked after 600 AP, got %s", rec.Body.String())
	}

	// 7. Daily trials listing + completion.
	rec = doJSON(t, h, http.MethodGet, "/trials/open/game/dungeons/", auth, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("trials status %d", rec.Code)
	}
	var trResp struct {
		Trials []struct {
			ID        string `json:"id"`
			Completed bool   `json:"completed"`
		} `json:"trials"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &trResp); err != nil || len(trResp.Trials) != 3 {
		t.Fatalf("unexpected trials: %v %s", err, rec.Body.String())
	}
	tid := trResp.Trials[0].ID
	rec = doJSON(t, h, http.MethodPost, "/trials/complete/", auth, map[string]any{"trialId": tid})
	if rec.Code != http.StatusOK {
		t.Fatalf("complete trial %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodGet, "/trials/game/dungeons/", auth, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &trResp); err != nil || !trResp.Trials[0].Completed {
		t.Fatalf("expected trial %s completed, got %+v", tid, trResp.Trials)
	}

	// 8. Account erasure clears progress, claims, and trials.
	rows, err := h.EraseAccount(context.Background(), "acct-mcd1-test")
	if err != nil || rows != 3 {
		t.Fatalf("expected 3 erased rows, got %d err=%v", rows, err)
	}
}

func TestSignedEntitlementsNintendo(t *testing.T) {
	h := newTestHandler(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	h.Entitlements = NewEntitlementSigner(key)

	rec := doJSON(t, h, http.MethodPost, "/dungeons/login/", "", map[string]any{
		"xtoken":   "XBL3.0 x=123;good-xbl",
		"platform": "Switch",
		"gamerTag": "SwitchTest",
	})
	var loginResp struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &loginResp); err != nil {
		t.Fatal(err)
	}
	auth := "Bearer " + loginResp.AccessToken

	reqID := "550e8400-e29b-41d4-a716-446655440000"
	rec = doJSON(t, h, http.MethodPost, "/entitlements/nintendo?requestId="+reqID, auth, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("entitlements status %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Items []struct {
			Name          string `json:"name"`
			Signature     string `json:"signature"`
			GameReference string `json:"gameReference"`
		} `json:"items"`
		Signature string `json:"signature"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Items) != 3 || resp.Signature == "" {
		t.Fatalf("expected 3 signed items + outer signature, got %+v", resp)
	}

	verifyJWT := func(tok string) map[string]any {
		t.Helper()
		parts := strings.Split(tok, ".")
		if len(parts) != 3 {
			t.Fatalf("malformed jwt: %q", tok)
		}
		sig, err := base64.RawURLEncoding.DecodeString(parts[2])
		if err != nil {
			t.Fatalf("decode sig: %v", err)
		}
		digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
		if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], sig); err != nil {
			t.Fatalf("RS256 verify failed: %v", err)
		}
		plBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		var out map[string]any
		if err := json.Unmarshal(plBytes, &out); err != nil {
			t.Fatalf("unmarshal payload: %v", err)
		}
		return out
	}

	outer := verifyJWT(resp.Signature)
	if outer["signerId"] != "2535400000000001" || outer["platform"] != "switch" || outer["ridcr"] != ComputeRIDCR(reqID) {
		t.Fatalf("unexpected outer JWT claims: %+v", outer)
	}
	for _, it := range resp.Items {
		if it.GameReference != "dungeons" {
			t.Fatalf("expected gameReference=dungeons, got %q", it.GameReference)
		}
		claims := verifyJWT(it.Signature)
		if claims["signerId"] != "2535400000000001" || claims["name"] != it.Name {
			t.Fatalf("unexpected item JWT claims: %+v", claims)
		}
	}
}
