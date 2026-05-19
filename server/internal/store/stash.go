package store

import "context"

// LoadStash returns the item types currently in a player's persistent stash.
func (s *Store) LoadStash(ctx context.Context, playerID string) ([]int16, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT item_type FROM player_stash WHERE player_id=$1 ORDER BY id`,
		playerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []int16
	for rows.Next() {
		var it int16
		if err := rows.Scan(&it); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// AddToStash appends item types to a player's persistent stash.
func (s *Store) AddToStash(ctx context.Context, playerID string, items []int16) error {
	for _, it := range items {
		if _, err := s.pool.Exec(ctx,
			`INSERT INTO player_stash (player_id, item_type) VALUES ($1, $2)`,
			playerID, it); err != nil {
			return err
		}
	}
	return nil
}
