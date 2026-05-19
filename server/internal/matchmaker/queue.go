// Package matchmaker is the Redis-backed matchmaking queue and active-match
// registry.
package matchmaker

import (
	"context"

	"github.com/redis/go-redis/v9"
)

const queueKey = "exfil:queue"

// Queue is a FIFO matchmaking queue stored in a Redis list.
type Queue struct {
	rdb *redis.Client
}

func NewQueue(rdb *redis.Client) *Queue { return &Queue{rdb: rdb} }

// Enqueue appends a player to the back of the queue.
func (q *Queue) Enqueue(ctx context.Context, playerID string) error {
	return q.rdb.RPush(ctx, queueKey, playerID).Err()
}

// TakeMatch removes and returns `size` players if at least that many are
// queued; ok is false if there are not yet enough. It assumes a single
// matchmaker consumer — the LLEN check and the LPOP loop are separate round
// trips, so concurrent callers could interleave and short-drain the queue.
func (q *Queue) TakeMatch(ctx context.Context, size int) ([]string, bool, error) {
	n, err := q.rdb.LLen(ctx, queueKey).Result()
	if err != nil {
		return nil, false, err
	}
	if int(n) < size {
		return nil, false, nil
	}
	players := make([]string, 0, size)
	for i := 0; i < size; i++ {
		p, err := q.rdb.LPop(ctx, queueKey).Result()
		if err != nil {
			return nil, false, err
		}
		players = append(players, p)
	}
	return players, true, nil
}
