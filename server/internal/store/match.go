package store

import (
	"context"
	"time"
)

// MatchResult is one player's outcome in a finished match.
type MatchResult struct {
	PlayerID       string
	Outcome        string // "extracted" or "died"
	ItemsExtracted int
}

// RecordMatch writes a finished match and its per-player results in one
// transaction, returning the new match id.
func (s *Store) RecordMatch(ctx context.Context, start, end time.Time, results []MatchResult) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var matchID int64
	err = tx.QueryRow(ctx,
		`INSERT INTO match_history (started_at, ended_at) VALUES ($1, $2) RETURNING id`,
		start, end).Scan(&matchID)
	if err != nil {
		return 0, err
	}
	for _, r := range results {
		if _, err := tx.Exec(ctx,
			`INSERT INTO match_result (match_id, player_id, outcome, items_extracted)
			 VALUES ($1, $2, $3, $4)`,
			matchID, r.PlayerID, r.Outcome, r.ItemsExtracted); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return matchID, nil
}
