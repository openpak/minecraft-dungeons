// Package dungeons1 implements the Minecraft Dungeons (Switch 01006C100EC08000,
// v1.17.0.0) LiveOps backend on api.minecraftservices.com:
// /dungeons/login/, /entitlements/nintendo, /dungeons/config/{game,seasons,tower,tower/mobgroups},
// /dungeons/seasons/ping, /dungeons/progress, /dungeons/challenges,
// /dungeons/rewards, /dungeons/rewards/claim, /trials/*, /accessibility/dungeons,
// and /terms/minecraft-dungeons.
package dungeons1

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ProgressEntry is one seasonal/challenge progress counter.
type ProgressEntry struct {
	Name  string `json:"name"`
	Score int64  `json:"score"`
}

// Store persists Minecraft Dungeons 1 LiveOps progress, claimed rewards, and
// completed daily trials. Uses Postgres schema mcd1 when pool is non-nil, or
// an in-memory map for unit tests and local dev.
type Store struct {
	pool     *pgxpool.Pool
	ownsPool bool

	mu       sync.RWMutex
	progress map[string]map[string]int64 // accountID -> name -> score
	claimed  map[string]map[string]bool  // accountID -> rewardID -> true
	trials   map[string]map[string]bool  // accountID -> trialID -> true
}

// OpenStore opens a standalone Minecraft Dungeons 1 store. When dsn is empty,
// data is kept in memory.
func OpenStore(ctx context.Context, dsn string) (*Store, error) {
	if strings.TrimSpace(dsn) == "" {
		return newMemStore(), nil
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("dungeons1 pgxpool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("dungeons1 pg ping: %w", err)
	}
	s, err := NewStoreWithPool(ctx, pool)
	if err != nil {
		pool.Close()
		return nil, err
	}
	s.ownsPool = true
	return s, nil
}

// NewStoreWithPool initializes schema mcd1 on an existing pgxpool.Pool (or
// returns an in-memory store when pool is nil).
func NewStoreWithPool(ctx context.Context, pool *pgxpool.Pool) (*Store, error) {
	s := newMemStore()
	if pool == nil {
		return s, nil
	}
	if err := migrate(ctx, pool); err != nil {
		return nil, fmt.Errorf("dungeons1 migrate: %w", err)
	}
	s.pool = pool
	return s, nil
}

func newMemStore() *Store {
	return &Store{
		progress: map[string]map[string]int64{},
		claimed:  map[string]map[string]bool{},
		trials:   map[string]map[string]bool{},
	}
}

// Close closes the pool if owned by this store.
func (s *Store) Close() {
	if s != nil && s.ownsPool && s.pool != nil {
		s.pool.Close()
	}
}

func migrate(ctx context.Context, pool *pgxpool.Pool) error {
	const ddl = `
CREATE SCHEMA IF NOT EXISTS mcd1;

CREATE TABLE IF NOT EXISTS mcd1.progress (
	account_id TEXT NOT NULL,
	name       TEXT NOT NULL,
	score      BIGINT NOT NULL DEFAULT 0,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	PRIMARY KEY (account_id, name)
);
CREATE INDEX IF NOT EXISTS idx_mcd1_progress_account ON mcd1.progress (account_id);

CREATE TABLE IF NOT EXISTS mcd1.claimed_rewards (
	account_id  TEXT NOT NULL,
	reward_id   TEXT NOT NULL,
	season_name TEXT NOT NULL DEFAULT '',
	claimed_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
	PRIMARY KEY (account_id, reward_id)
);
CREATE INDEX IF NOT EXISTS idx_mcd1_claimed_rewards_account ON mcd1.claimed_rewards (account_id);

CREATE TABLE IF NOT EXISTS mcd1.completed_trials (
	account_id   TEXT NOT NULL,
	trial_id     TEXT NOT NULL,
	completed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	PRIMARY KEY (account_id, trial_id)
);
CREATE INDEX IF NOT EXISTS idx_mcd1_completed_trials_account ON mcd1.completed_trials (account_id);
`
	_, err := pool.Exec(ctx, ddl)
	return err
}

// GetProgress returns all progress counters for accountID.
func (s *Store) GetProgress(ctx context.Context, accountID string) (map[string]int64, error) {
	out := map[string]int64{}
	if accountID == "" {
		return out, nil
	}
	if s.pool == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		for k, v := range s.progress[accountID] {
			out[k] = v
		}
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT name, score FROM mcd1.progress WHERE account_id=$1`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var score int64
		if err := rows.Scan(&name, &score); err != nil {
			return nil, err
		}
		out[name] = score
	}
	return out, rows.Err()
}

// RecordProgress applies progress updates for accountID, adding positive
// increments (or preserving high-water marks for cumulative counters), and
// returns the updated map plus total positive delta applied.
func (s *Store) RecordProgress(ctx context.Context, accountID string, entries []ProgressEntry) (map[string]int64, int64, error) {
	if accountID == "" {
		return map[string]int64{}, 0, nil
	}
	var totalDelta int64
	if s.pool == nil {
		s.mu.Lock()
		m := s.progress[accountID]
		if m == nil {
			m = map[string]int64{}
			s.progress[accountID] = m
		}
		for _, e := range entries {
			name := strings.TrimSpace(e.Name)
			if name == "" || e.Score <= 0 {
				continue
			}
			m[name] += e.Score
			totalDelta += e.Score
		}
		out := make(map[string]int64, len(m))
		for k, v := range m {
			out[k] = v
		}
		s.mu.Unlock()
		return out, totalDelta, nil
	}
	now := time.Now().UTC()
	for _, e := range entries {
		name := strings.TrimSpace(e.Name)
		if name == "" || e.Score <= 0 {
			continue
		}
		_, err := s.pool.Exec(ctx, `
			INSERT INTO mcd1.progress (account_id, name, score, updated_at)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (account_id, name) DO UPDATE
			SET score = mcd1.progress.score + EXCLUDED.score,
			    updated_at = EXCLUDED.updated_at
		`, accountID, name, e.Score, now)
		if err != nil {
			return nil, 0, err
		}
		totalDelta += e.Score
	}
	out, err := s.GetProgress(ctx, accountID)
	return out, totalDelta, err
}

// ListClaimedRewards returns the set of reward IDs already claimed by accountID.
func (s *Store) ListClaimedRewards(ctx context.Context, accountID string) (map[string]bool, error) {
	out := map[string]bool{}
	if accountID == "" {
		return out, nil
	}
	if s.pool == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		for k, v := range s.claimed[accountID] {
			if v {
				out[k] = true
			}
		}
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT reward_id FROM mcd1.claimed_rewards WHERE account_id=$1`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// ClaimReward records rewardID as claimed for accountID. Returns true if it was
// newly inserted (idempotent on duplicate claims).
func (s *Store) ClaimReward(ctx context.Context, accountID, rewardID, seasonName string) (bool, error) {
	rewardID = strings.TrimSpace(rewardID)
	if accountID == "" || rewardID == "" {
		return false, nil
	}
	if s.pool == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		m := s.claimed[accountID]
		if m == nil {
			m = map[string]bool{}
			s.claimed[accountID] = m
		}
		if m[rewardID] {
			return false, nil
		}
		m[rewardID] = true
		return true, nil
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO mcd1.claimed_rewards (account_id, reward_id, season_name, claimed_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (account_id, reward_id) DO NOTHING
	`, accountID, rewardID, strings.TrimSpace(seasonName), time.Now().UTC())
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// ListCompletedTrials returns the set of trial IDs completed by accountID.
func (s *Store) ListCompletedTrials(ctx context.Context, accountID string) (map[string]bool, error) {
	out := map[string]bool{}
	if accountID == "" {
		return out, nil
	}
	if s.pool == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		for k, v := range s.trials[accountID] {
			if v {
				out[k] = true
			}
		}
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT trial_id FROM mcd1.completed_trials WHERE account_id=$1`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// CompleteTrial records trialID as completed for accountID. Returns true if
// newly inserted.
func (s *Store) CompleteTrial(ctx context.Context, accountID, trialID string) (bool, error) {
	trialID = strings.TrimSpace(trialID)
	if accountID == "" || trialID == "" {
		return false, nil
	}
	if s.pool == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		m := s.trials[accountID]
		if m == nil {
			m = map[string]bool{}
			s.trials[accountID] = m
		}
		if m[trialID] {
			return false, nil
		}
		m[trialID] = true
		return true, nil
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO mcd1.completed_trials (account_id, trial_id, completed_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (account_id, trial_id) DO NOTHING
	`, accountID, trialID, time.Now().UTC())
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// EraseAccount removes all Minecraft Dungeons 1 LiveOps data for accountID.
func (s *Store) EraseAccount(ctx context.Context, accountID string) (int64, error) {
	if accountID == "" {
		return 0, nil
	}
	if s.pool == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		n := int64(len(s.progress[accountID]) + len(s.claimed[accountID]) + len(s.trials[accountID]))
		delete(s.progress, accountID)
		delete(s.claimed, accountID)
		delete(s.trials, accountID)
		return n, nil
	}
	var total int64
	for _, q := range []string{
		`DELETE FROM mcd1.progress WHERE account_id=$1`,
		`DELETE FROM mcd1.claimed_rewards WHERE account_id=$1`,
		`DELETE FROM mcd1.completed_trials WHERE account_id=$1`,
	} {
		tag, err := s.pool.Exec(ctx, q, accountID)
		if err != nil {
			return total, err
		}
		total += tag.RowsAffected()
	}
	return total, nil
}
