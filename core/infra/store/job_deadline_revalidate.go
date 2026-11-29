package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// DeadlineUnchanged checks the live deadline index against a swept microsecond score.
// It reads one key, so the check also works on Redis Cluster without a layout change.
func (s *RedisJobStore) DeadlineUnchanged(ctx context.Context, jobID string, deadlineMicros int64) (bool, error) {
	score, err := s.client.ZScore(ctx, deadlineIndexKey(), jobID).Result()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("job store revalidate deadline %s: %w", jobID, err)
	}
	return score == float64(deadlineMicros), nil
}
