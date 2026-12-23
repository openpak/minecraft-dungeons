package spicewood

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	tokenTTL = 24 * time.Hour
	sasTTL   = 1 * time.Hour
)

// Identity is an authenticated Minecraft Dungeons II player.
type Identity struct {
	AccountID   string `json:"sub"`
	ProfileID   string `json:"pid"`
	Namespace   string `json:"ns,omitempty"`
	PlayFabID   string `json:"pfid,omitempty"`
	BaasUserID  string `json:"baas,omitempty"`
	XUID        string `json:"xuid,omitempty"`
	DisplayName string `json:"name"`
	Platform    string `json:"plat,omitempty"`
	Exp         int64  `json:"exp"`
}

// Verifier validates upstream PlayFab or Xbox Live tokens for /login/playfab.
type Verifier interface {
	VerifyPlayFabEntity(ctx context.Context, entityToken string) (*Identity, error)
	VerifyXBL(ctx context.Context, xblHeader string) (*Identity, error)
}

// HTTPVerifier calls openpak/playfab and openpak/xbl internal verify endpoints.
type HTTPVerifier struct {
	PlayFabURL string
	PlayFabKey string
	XBLURL     string
	XBLKey     string
	Client     *http.Client
}

func (v *HTTPVerifier) client() *http.Client {
	if v.Client != nil {
		return v.Client
	}
	return &http.Client{Timeout: 5 * time.Second}
}

func (v *HTTPVerifier) VerifyPlayFabEntity(ctx context.Context, entityToken string) (*Identity, error) {
	if strings.TrimSpace(v.PlayFabURL) == "" {
		return nil, errors.New("playfab verifier not configured")
	}
	body, _ := json.Marshal(map[string]string{"entity_token": entityToken})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(v.PlayFabURL, "/")+"/internal/v1/entity/verify", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if v.PlayFabKey != "" {
		req.Header.Set("X-Internal-Key", v.PlayFabKey)
	}
	resp, err := v.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("playfab verify status %d", resp.StatusCode)
	}
	var out struct {
		AccountID   string `json:"account_id"`
		PlayFabID   string `json:"playfab_id"`
		EntityID    string `json:"entity_id"`
		BaasUserID  string `json:"baas_user_id"`
		XUID        string `json:"xuid"`
		DisplayName string `json:"display_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<10)).Decode(&out); err != nil {
		return nil, err
	}
	if out.AccountID == "" {
		out.AccountID = out.PlayFabID
	}
	if out.DisplayName == "" {
		out.DisplayName = "Hero"
	}
	return &Identity{
		AccountID:   out.AccountID,
		ProfileID:   profileIDFor(out.AccountID),
		PlayFabID:   out.PlayFabID,
		BaasUserID:  out.BaasUserID,
		XUID:        out.XUID,
		DisplayName: out.DisplayName,
		Platform:    "SWITCH",
	}, nil
}

func (v *HTTPVerifier) VerifyXBL(ctx context.Context, xblHeader string) (*Identity, error) {
	if strings.TrimSpace(v.XBLURL) == "" {
		return nil, errors.New("xbl verifier not configured")
	}
	body, _ := json.Marshal(map[string]string{"xbox_token": xblHeader})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(v.XBLURL, "/")+"/internal/v1/xsts/verify", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if v.XBLKey != "" {
		req.Header.Set("X-Internal-Key", v.XBLKey)
	}
	resp, err := v.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("xbl verify status %d", resp.StatusCode)
	}
	var out struct {
		AccountID string `json:"account_id"`
		XUID      string `json:"xuid"`
		Gamertag  string `json:"gamertag"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<10)).Decode(&out); err != nil {
		return nil, err
	}
	if out.AccountID == "" {
		return nil, errors.New("xbl verify returned empty account_id")
	}
	name := out.Gamertag
	if name == "" {
		name = "Hero"
	}
	return &Identity{
		AccountID:   out.AccountID,
		ProfileID:   profileIDFor(out.AccountID),
		XUID:        out.XUID,
		DisplayName: name,
		Platform:    "SWITCH",
	}, nil
}

// profileIDFor derives a deterministic UUIDv5-shaped profile identifier from accountID.
func profileIDFor(accountID string) string {
	sum := sha256.Sum256([]byte("openpak:spicewood:profile:" + accountID))
	sum[6] = (sum[6] & 0x0f) | 0x50
	sum[8] = (sum[8] & 0x3f) | 0x80
	h := hex.EncodeToString(sum[:16])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// TokenSigner signs and verifies HS256 Spicewood Bearer JWTs and SAS blob URLs.
type TokenSigner struct {
	key []byte
}

// OpenSigner loads or creates a persistent 32-byte HMAC key under storageDir,
// or generates an ephemeral key when storageDir is empty.
func OpenSigner(storageDir string) (*TokenSigner, error) {
	if strings.TrimSpace(storageDir) != "" {
		p := filepath.Join(storageDir, "spicewood.key")
		if b, err := os.ReadFile(p); err == nil && len(b) >= 32 {
			return &TokenSigner{key: b[:32]}, nil
		}
		if err := os.MkdirAll(storageDir, 0o700); err != nil {
			return nil, err
		}
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := os.WriteFile(p, key, 0o600); err != nil {
			return nil, err
		}
		return &TokenSigner{key: key}, nil
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return &TokenSigner{key: key}, nil
}

// Sign mints a compact HS256 JWT for id.
func (s *TokenSigner) Sign(id Identity, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = tokenTTL
	}
	id.Exp = time.Now().UTC().Add(ttl).Unix()
	if id.ProfileID == "" && id.AccountID != "" {
		id.ProfileID = profileIDFor(id.AccountID)
	}
	if id.Namespace == "" {
		id.Namespace = "spicewood"
	}
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payloadBytes, err := json.Marshal(id)
	if err != nil {
		return "", err
	}
	pay := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signing := hdr + "." + pay
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(signing))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signing + "." + sig, nil
}

// Verify parses and validates an HS256 JWT.
func (s *TokenSigner) Verify(tok string) (*Identity, error) {
	tok = strings.TrimSpace(strings.TrimPrefix(tok, "Bearer "))
	tok = strings.TrimSpace(strings.TrimPrefix(tok, "bearer "))
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed token")
	}
	signing := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(signing))
	want := mac.Sum(nil)
	got, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(got, want) {
		return nil, errors.New("invalid token signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var id Identity
	if err := json.Unmarshal(raw, &id); err != nil {
		return nil, err
	}
	if id.AccountID == "" || time.Now().UTC().Unix() > id.Exp {
		return nil, errors.New("token expired")
	}
	return &id, nil
}

// SignSAS creates a signed query string (exp & sig) for /spicewood/blobs/{charID}.
func (s *TokenSigner) SignSAS(charID string, ttl time.Duration) (string, time.Time) {
	if ttl <= 0 {
		ttl = sasTTL
	}
	exp := time.Now().UTC().Add(ttl)
	expStr := strconv.FormatInt(exp.Unix(), 10)
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte("sas:" + charID + ":" + expStr))
	sig := hex.EncodeToString(mac.Sum(nil))
	q := url.Values{"exp": {expStr}, "sig": {sig}}.Encode()
	return q, exp
}

// VerifySAS validates the exp and sig query parameters for /spicewood/blobs/{charID}.
func (s *TokenSigner) VerifySAS(charID, expStr, sig string) bool {
	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().UTC().Unix() > expUnix {
		return false
	}
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte("sas:" + charID + ":" + expStr))
	want := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(strings.ToLower(sig)), []byte(want))
}
