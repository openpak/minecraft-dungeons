// Package spicewood implements the Minecraft Dungeons II (Switch 0100A7C01B792000,
// v1.2.2.0, codename Spicewood) VEX backend on vex.minecraftservices.com:
// PlayFab/XBL login exchange, Nintendo entitlements, Online Data Tables (BOM),
// Rewards-backed cosmetics inventory and promo code redemption, cloud hero
// character management with signed SAS save blob storage, party/matchmaking/invite
// management, Azure Web PubSub Reliable JSON WebSocket push, and S2S dedicated
// game server control plane hooks.
package spicewood

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned when a character or blob does not exist.
var ErrNotFound = errors.New("spicewood: not found")

// LoadoutEntry is one equipped item/cosmetic slot on a Spicewood character.
type LoadoutEntry struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// Character is one persisted Spicewood hero belonging to an OpenPak account.
type Character struct {
	ID            string            `json:"id"`
	AccountID     string            `json:"-"`
	Type          string            `json:"type"`       // ONLINE | OFFLINE
	PlayerType    string            `json:"playerType"` // PLAYER | GUEST
	Skin          string            `json:"skin,omitempty"`
	Loadout       []LoadoutEntry    `json:"loadout"`
	CharacterData json.RawMessage   `json:"characterData,omitempty"`
	BlobMeta      map[string]string `json:"-"`
	IsPrimary     bool              `json:"-"`
	CreatedAt     time.Time         `json:"createdAt"`
	UpdatedAt     time.Time         `json:"updatedAt"`
}

// Store persists Spicewood characters, save blobs, and claimed promo codes.
// When pool is non-nil it uses PostgreSQL (schema spicewood); otherwise it uses
// an in-memory map (suitable for unit tests and local dev).
type Store struct {
	pool       *pgxpool.Pool
	storageDir string

	mu    sync.RWMutex
	chars map[string]*Character       // charID -> Character
	blobs map[string][]byte           // charID -> raw save bytes (in-memory fallback when storageDir=="")
	codes map[string]map[string][]string // accountID -> code -> entitlements
}

// OpenStore opens a Spicewood store. If dsn is non-empty, PostgreSQL schema
// spicewood is initialized; otherwise data lives in memory. If storageDir is
// non-empty, character save blobs are written atomically under storageDir/blobs.
func OpenStore(ctx context.Context, dsn, storageDir string) (*Store, error) {
	s := &Store{
		storageDir: strings.TrimSpace(storageDir),
		chars:      map[string]*Character{},
		blobs:      map[string][]byte{},
		codes:      map[string]map[string][]string{},
	}
	if s.storageDir != "" {
		if err := os.MkdirAll(filepath.Join(s.storageDir, "blobs"), 0o700); err != nil {
			return nil, fmt.Errorf("spicewood storage dir: %w", err)
		}
	}
	if strings.TrimSpace(dsn) == "" {
		return s, nil
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("spicewood pgxpool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("spicewood pg ping: %w", err)
	}
	if err := migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("spicewood migrate: %w", err)
	}
	s.pool = pool
	return s, nil
}

// Close closes any backing PostgreSQL pool.
func (s *Store) Close() {
	if s != nil && s.pool != nil {
		s.pool.Close()
	}
}

// Pool returns the underlying PostgreSQL pool, or nil when running in-memory.
func (s *Store) Pool() *pgxpool.Pool {
	if s == nil {
		return nil
	}
	return s.pool
}

func migrate(ctx context.Context, pool *pgxpool.Pool) error {
	const ddl = `
CREATE SCHEMA IF NOT EXISTS spicewood;

CREATE TABLE IF NOT EXISTS spicewood.characters (
	id             TEXT PRIMARY KEY,
	account_id     TEXT NOT NULL,
	character_type TEXT NOT NULL DEFAULT 'ONLINE',
	player_type    TEXT NOT NULL DEFAULT 'PLAYER',
	skin           TEXT NOT NULL DEFAULT 'SW.Skin.Valorie',
	loadout        JSONB NOT NULL DEFAULT '[]'::jsonb,
	character_data JSONB NOT NULL DEFAULT '{}'::jsonb,
	blob_meta      JSONB NOT NULL DEFAULT '{}'::jsonb,
	is_primary     BOOLEAN NOT NULL DEFAULT FALSE,
	created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_spicewood_characters_account ON spicewood.characters (account_id);

CREATE TABLE IF NOT EXISTS spicewood.claimed_codes (
	account_id   TEXT NOT NULL,
	code         TEXT NOT NULL,
	entitlements JSONB NOT NULL DEFAULT '[]'::jsonb,
	claimed_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
	PRIMARY KEY (account_id, code)
);
`
	_, err := pool.Exec(ctx, ddl)
	return err
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

func cloneChar(c *Character) *Character {
	if c == nil {
		return nil
	}
	cp := *c
	if c.Loadout != nil {
		cp.Loadout = append([]LoadoutEntry(nil), c.Loadout...)
	} else {
		cp.Loadout = []LoadoutEntry{}
	}
	if len(c.CharacterData) > 0 {
		cp.CharacterData = append(json.RawMessage(nil), c.CharacterData...)
	}
	if c.BlobMeta != nil {
		cp.BlobMeta = make(map[string]string, len(c.BlobMeta))
		for k, v := range c.BlobMeta {
			cp.BlobMeta[k] = v
		}
	}
	return &cp
}

// CreateCharacter inserts a new character for accountID.
func (s *Store) CreateCharacter(ctx context.Context, c *Character) (*Character, error) {
	if c.ID == "" {
		c.ID = newUUID()
	}
	if c.Type == "" {
		c.Type = "ONLINE"
	}
	if c.PlayerType == "" {
		c.PlayerType = "PLAYER"
	}
	if c.Skin == "" {
		c.Skin = "SW.Skin.Valorie"
	}
	if c.Loadout == nil {
		c.Loadout = []LoadoutEntry{{Type: "SW.ItemSlot.Skin", Value: c.Skin}}
	}
	if len(c.CharacterData) == 0 {
		c.CharacterData = json.RawMessage(`{}`)
	}
	if c.BlobMeta == nil {
		c.BlobMeta = map[string]string{}
	}
	now := time.Now().UTC()
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	c.UpdatedAt = now

	if s.pool == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		hasAny := false
		for _, existing := range s.chars {
			if existing.AccountID == c.AccountID {
				hasAny = true
				break
			}
		}
		if !hasAny {
			c.IsPrimary = true
		}
		s.chars[c.ID] = cloneChar(c)
		return cloneChar(c), nil
	}

	loadoutJSON, _ := json.Marshal(c.Loadout)
	metaJSON, _ := json.Marshal(c.BlobMeta)
	var existingCount int
	_ = s.pool.QueryRow(ctx, `SELECT count(*) FROM spicewood.characters WHERE account_id = $1`, c.AccountID).Scan(&existingCount)
	if existingCount == 0 {
		c.IsPrimary = true
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO spicewood.characters
			(id, account_id, character_type, player_type, skin, loadout, character_data, blob_meta, is_primary, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (id) DO UPDATE SET
			character_type = EXCLUDED.character_type,
			player_type    = EXCLUDED.player_type,
			skin           = EXCLUDED.skin,
			loadout        = EXCLUDED.loadout,
			character_data = EXCLUDED.character_data,
			updated_at     = EXCLUDED.updated_at
		WHERE spicewood.characters.account_id = EXCLUDED.account_id
	`, c.ID, c.AccountID, c.Type, c.PlayerType, c.Skin, loadoutJSON, []byte(c.CharacterData), metaJSON, c.IsPrimary, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return cloneChar(c), nil
}

// ListCharacters returns all characters owned by accountID sorted by primary then creation time.
func (s *Store) ListCharacters(ctx context.Context, accountID string) ([]*Character, error) {
	if s.pool == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		var out []*Character
		for _, c := range s.chars {
			if c.AccountID == accountID {
				out = append(out, cloneChar(c))
			}
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].IsPrimary != out[j].IsPrimary {
				return out[i].IsPrimary
			}
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		})
		return out, nil
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, account_id, character_type, player_type, skin, loadout, character_data, blob_meta, is_primary, created_at, updated_at
		FROM spicewood.characters
		WHERE account_id = $1
		ORDER BY is_primary DESC, created_at ASC
	`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Character
	for rows.Next() {
		c, err := scanChar(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanChar(r rowScanner) (*Character, error) {
	var c Character
	var loadoutBytes, dataBytes, metaBytes []byte
	if err := r.Scan(&c.ID, &c.AccountID, &c.Type, &c.PlayerType, &c.Skin, &loadoutBytes, &dataBytes, &metaBytes, &c.IsPrimary, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	if len(loadoutBytes) > 0 {
		_ = json.Unmarshal(loadoutBytes, &c.Loadout)
	}
	if c.Loadout == nil {
		c.Loadout = []LoadoutEntry{}
	}
	if len(dataBytes) > 0 {
		c.CharacterData = json.RawMessage(dataBytes)
	}
	c.BlobMeta = map[string]string{}
	if len(metaBytes) > 0 {
		_ = json.Unmarshal(metaBytes, &c.BlobMeta)
	}
	return &c, nil
}

// GetCharacter fetches a character by ID. If accountID is non-empty, enforces ownership.
func (s *Store) GetCharacter(ctx context.Context, accountID, charID string) (*Character, error) {
	if s.pool == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		c, ok := s.chars[charID]
		if !ok || (accountID != "" && c.AccountID != accountID) {
			return nil, ErrNotFound
		}
		return cloneChar(c), nil
	}

	var row pgx.Row
	if accountID != "" {
		row = s.pool.QueryRow(ctx, `
			SELECT id, account_id, character_type, player_type, skin, loadout, character_data, blob_meta, is_primary, created_at, updated_at
			FROM spicewood.characters WHERE id = $1 AND account_id = $2`, charID, accountID)
	} else {
		row = s.pool.QueryRow(ctx, `
			SELECT id, account_id, character_type, player_type, skin, loadout, character_data, blob_meta, is_primary, created_at, updated_at
			FROM spicewood.characters WHERE id = $1`, charID)
	}
	c, err := scanChar(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// UpdateLoadout replaces a character's equipped loadout.
func (s *Store) UpdateLoadout(ctx context.Context, accountID, charID string, loadout []LoadoutEntry) (*Character, error) {
	if loadout == nil {
		loadout = []LoadoutEntry{}
	}
	skin := ""
	for _, entry := range loadout {
		if strings.EqualFold(entry.Type, "SW.ItemSlot.Skin") || strings.EqualFold(entry.Type, "skin") {
			skin = entry.Value
		}
	}
	now := time.Now().UTC()
	if s.pool == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		c, ok := s.chars[charID]
		if !ok || (accountID != "" && c.AccountID != accountID) {
			return nil, ErrNotFound
		}
		c.Loadout = append([]LoadoutEntry(nil), loadout...)
		if skin != "" {
			c.Skin = skin
		}
		c.UpdatedAt = now
		return cloneChar(c), nil
	}

	loadoutJSON, _ := json.Marshal(loadout)
	tag, err := s.pool.Exec(ctx, `
		UPDATE spicewood.characters
		SET loadout = $1, skin = CASE WHEN $2 <> '' THEN $2 ELSE skin END, updated_at = $3
		WHERE id = $4 AND ($5 = '' OR account_id = $5)
	`, loadoutJSON, skin, now, charID, accountID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetCharacter(ctx, accountID, charID)
}

// SaveCharacterData updates the JSONB character_data column for charID
// (used by the clean-room game server to persist inventory, currencies,
// XP/level, and quest progress across sessions).
func (s *Store) SaveCharacterData(ctx context.Context, charID string, data json.RawMessage) error {
	if charID == "" {
		return ErrNotFound
	}
	if len(data) == 0 {
		data = json.RawMessage(`{}`)
	}
	now := time.Now().UTC()
	if s.pool == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		c, ok := s.chars[charID]
		if !ok {
			return ErrNotFound
		}
		c.CharacterData = append(json.RawMessage(nil), data...)
		c.UpdatedAt = now
		return nil
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE spicewood.characters
		SET character_data = $1, updated_at = $2
		WHERE id = $3
	`, []byte(data), now, charID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// LatestCharacterWithOpenpakState returns the most recently updated character
// for accountID that carries persisted openpakState inside character_data.
// This ensures seamless inventory/currency/level persistence even when the
// Switch client creates a fresh online character ID after a cold reboot.
func (s *Store) LatestCharacterWithOpenpakState(ctx context.Context, accountID string) (*Character, error) {
	if accountID == "" {
		return nil, ErrNotFound
	}
	if s.pool == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		var best *Character
		for _, c := range s.chars {
			if c.AccountID != accountID || len(c.CharacterData) == 0 {
				continue
			}
			var root map[string]json.RawMessage
			if json.Unmarshal(c.CharacterData, &root) != nil || len(root["openpakState"]) == 0 {
				continue
			}
			if best == nil || c.UpdatedAt.After(best.UpdatedAt) {
				cp := *c
				best = &cp
			}
		}
		if best == nil {
			return nil, ErrNotFound
		}
		return best, nil
	}
	var c Character
	var rawLoadout, rawData []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, account_id, character_type, player_type, skin, is_primary, loadout, character_data, created_at, updated_at
		FROM spicewood.characters
		WHERE account_id = $1 AND character_data ? 'openpakState'
		ORDER BY
			COALESCE(character_data->'openpakState'->>'updatedAt', '') DESC,
			COALESCE((character_data->'openpakState'->>'level')::int, 0) DESC,
			COALESCE((character_data->'openpakState'->>'xp')::double precision, 0) DESC,
			updated_at DESC
		LIMIT 1
	`, accountID).Scan(
		&c.ID, &c.AccountID, &c.Type, &c.PlayerType, &c.Skin, &c.IsPrimary,
		&rawLoadout, &rawData, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, ErrNotFound
	}
	if len(rawLoadout) > 0 {
		_ = json.Unmarshal(rawLoadout, &c.Loadout)
	}
	if len(rawData) > 0 {
		c.CharacterData = json.RawMessage(rawData)
	}
	return &c, nil
}

// SetPrimaryCharacter marks charID as the primary character for accountID.
func (s *Store) SetPrimaryCharacter(ctx context.Context, accountID, charID string) (*Character, error) {
	if s.pool == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		target, ok := s.chars[charID]
		if !ok || target.AccountID != accountID {
			return nil, ErrNotFound
		}
		for _, c := range s.chars {
			if c.AccountID == accountID {
				c.IsPrimary = c.ID == charID
			}
		}
		target.UpdatedAt = time.Now().UTC()
		return cloneChar(target), nil
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM spicewood.characters WHERE id=$1 AND account_id=$2)`, charID, accountID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrNotFound
	}
	if _, err := tx.Exec(ctx, `UPDATE spicewood.characters SET is_primary = (id = $1), updated_at = CASE WHEN id = $1 THEN now() ELSE updated_at END WHERE account_id = $2`, charID, accountID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetCharacter(ctx, accountID, charID)
}

// DeleteCharacter deletes a single character and its save blob.
func (s *Store) DeleteCharacter(ctx context.Context, accountID, charID string) error {
	if s.pool == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		c, ok := s.chars[charID]
		if !ok || c.AccountID != accountID {
			return ErrNotFound
		}
		delete(s.chars, charID)
		delete(s.blobs, charID)
		s.removeBlobFile(charID)
		return nil
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM spicewood.characters WHERE id=$1 AND account_id=$2`, charID, accountID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	s.removeBlobFile(charID)
	return nil
}

// DeleteAllCharacters deletes all characters owned by accountID.
func (s *Store) DeleteAllCharacters(ctx context.Context, accountID string) (int64, error) {
	chars, err := s.ListCharacters(ctx, accountID)
	if err != nil {
		return 0, err
	}
	for _, c := range chars {
		s.removeBlobFile(c.ID)
	}
	if s.pool == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		var n int64
		for id, c := range s.chars {
			if c.AccountID == accountID {
				delete(s.chars, id)
				delete(s.blobs, id)
				n++
			}
		}
		return n, nil
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM spicewood.characters WHERE account_id=$1`, accountID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// PutBlob writes a character's binary save blob and x-ms-meta-* headers atomically.
func (s *Store) PutBlob(ctx context.Context, charID string, data []byte, meta map[string]string) error {
	if _, err := s.GetCharacter(ctx, "", charID); err != nil {
		return err
	}
	if s.storageDir != "" {
		dst := s.blobPath(charID)
		tmp := dst + ".tmp." + newUUID()
		if err := os.WriteFile(tmp, data, 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmp, dst); err != nil {
			_ = os.Remove(tmp)
			return err
		}
	} else {
		s.mu.Lock()
		s.blobs[charID] = append([]byte(nil), data...)
		s.mu.Unlock()
	}

	now := time.Now().UTC()
	if s.pool == nil {
		s.mu.Lock()
		if c, ok := s.chars[charID]; ok {
			if meta != nil {
				c.BlobMeta = make(map[string]string, len(meta))
				for k, v := range meta {
					c.BlobMeta[k] = v
				}
			}
			c.UpdatedAt = now
		}
		s.mu.Unlock()
		return nil
	}
	metaJSON, _ := json.Marshal(meta)
	_, err := s.pool.Exec(ctx, `UPDATE spicewood.characters SET blob_meta=$1, updated_at=$2 WHERE id=$3`, metaJSON, now, charID)
	return err
}

// GetBlob reads a character's binary save blob and metadata.
func (s *Store) GetBlob(ctx context.Context, charID string) ([]byte, map[string]string, error) {
	c, err := s.GetCharacter(ctx, "", charID)
	if err != nil {
		return nil, nil, err
	}
	if s.storageDir != "" {
		b, err := os.ReadFile(s.blobPath(charID))
		if errors.Is(err, os.ErrNotExist) {
			return nil, c.BlobMeta, ErrNotFound
		}
		return b, c.BlobMeta, err
	}
	s.mu.RLock()
	b, ok := s.blobs[charID]
	s.mu.RUnlock()
	if !ok {
		return nil, c.BlobMeta, ErrNotFound
	}
	return append([]byte(nil), b...), c.BlobMeta, nil
}

func (s *Store) blobPath(charID string) string {
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, charID)
	return filepath.Join(s.storageDir, "blobs", safe+".bin")
}

func (s *Store) removeBlobFile(charID string) {
	if s.storageDir != "" {
		_ = os.Remove(s.blobPath(charID))
	}
}

// RecordClaim persists a redeemed promo code for accountID. Returns created=false if already claimed.
func (s *Store) RecordClaim(ctx context.Context, accountID, code string, entitlements []string) (bool, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if s.pool == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.codes[accountID] == nil {
			s.codes[accountID] = map[string][]string{}
		}
		if _, exists := s.codes[accountID][code]; exists {
			return false, nil
		}
		s.codes[accountID][code] = append([]string(nil), entitlements...)
		return true, nil
	}
	entJSON, _ := json.Marshal(entitlements)
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO spicewood.claimed_codes (account_id, code, entitlements)
		VALUES ($1, $2, $3)
		ON CONFLICT (account_id, code) DO NOTHING
	`, accountID, code, entJSON)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// ListClaimedEntitlements returns all gameplay tags granted via promo codes to accountID.
func (s *Store) ListClaimedEntitlements(ctx context.Context, accountID string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	add := func(list []string) {
		for _, tag := range list {
			if tag != "" && !seen[tag] {
				seen[tag] = true
				out = append(out, tag)
			}
		}
	}
	if s.pool == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		for _, list := range s.codes[accountID] {
			add(list)
		}
		sort.Strings(out)
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT entitlements FROM spicewood.claimed_codes WHERE account_id=$1`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var list []string
		_ = json.Unmarshal(raw, &list)
		add(list)
	}
	sort.Strings(out)
	return out, rows.Err()
}

// EraseAccount deletes all characters, save blobs, and claimed code rows for accountID.
func (s *Store) EraseAccount(ctx context.Context, accountID string) (int64, error) {
	if accountID == "" {
		return 0, nil
	}
	charsDeleted, err := s.DeleteAllCharacters(ctx, accountID)
	if err != nil {
		return charsDeleted, err
	}
	if s.pool == nil {
		s.mu.Lock()
		n := int64(len(s.codes[accountID]))
		delete(s.codes, accountID)
		s.mu.Unlock()
		return charsDeleted + n, nil
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM spicewood.claimed_codes WHERE account_id=$1`, accountID)
	if err != nil {
		return charsDeleted, err
	}
	return charsDeleted + tag.RowsAffected(), nil
}
