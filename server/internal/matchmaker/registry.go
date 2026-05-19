package matchmaker

import (
	"context"

	"github.com/redis/go-redis/v9"
)

// playerMatchKey maps a player to the match they are currently in.
func playerMatchKey(playerID string) string { return "exfil:player-match:" + playerID }

// Registry maps players to the active match they belong to.
type Registry struct {
	rdb *redis.Client
}

func NewRegistry(rdb *redis.Client) *Registry { return &Registry{rdb: rdb} }

// Register records that every listed player is now in `matchID`.
func (r *Registry) Register(ctx context.Context, matchID string, players []string) error {
	for _, p := range players {
		if err := r.rdb.Set(ctx, playerMatchKey(p), matchID, 0).Err(); err != nil {
			return err
		}
	}
	return nil
}

// FindMatch returns the match a player is in, if any.
func (r *Registry) FindMatch(ctx context.Context, playerID string) (string, bool, error) {
	id, err := r.rdb.Get(ctx, playerMatchKey(playerID)).Result()
	if err == redis.Nil {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return id, true, nil
}

// Unregister removes the listed players' match assignment (match finished).
func (r *Registry) Unregister(ctx context.Context, matchID string, players []string) error {
	for _, p := range players {
		if err := r.rdb.Del(ctx, playerMatchKey(p)).Err(); err != nil {
			return err
		}
	}
	return nil
}
