package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/cordum/cordum/core/internal/testredis"
	"github.com/redis/go-redis/v9"
)

func TestDeadlineUnchanged(t *testing.T) {
	for _, cluster := range []bool{false, true} {
		name := "single"
		if cluster {
			name = "cluster"
		}
		t.Run(name, func(t *testing.T) {
			srv := miniredis.RunT(t)
			var client redis.UniversalClient
			if cluster {
				client = testredis.NewMiniClusterClient(t, srv.Addr())
			} else {
				client = testredis.NewClient(t, srv.Addr())
			}
			checkDeadlineUnchanged(t, NewRedisJobStoreFromClient(client))
		})
	}
}

func checkDeadlineUnchanged(t *testing.T, s *RedisJobStore) {
	t.Helper()
	const swept int64 = 1_800_000_000_000_001
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		score int64
		want  bool
	}{
		{"unchanged", swept, true},
		{"extended one microsecond", swept + 1, false},
		{"shortened one microsecond", swept - 1, false},
		{"missing", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.score != 0 {
				if err := s.client.ZAdd(ctx, deadlineIndexKey(), redis.Z{Score: float64(tc.score), Member: tc.name}).Err(); err != nil {
					t.Fatal(err)
				}
			}
			if got, err := s.DeadlineUnchanged(ctx, tc.name, swept); err != nil || got != tc.want {
				t.Fatalf("DeadlineUnchanged = %v, %v; want %v, nil", got, err, tc.want)
			}
		})
	}
	t.Run("read error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(ctx)
		cancel()
		got, err := s.DeadlineUnchanged(ctx, "unchanged", swept)
		if got || !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "deadline") {
			t.Fatalf("DeadlineUnchanged = %v, %v; want false, wrapped context.Canceled", got, err)
		}
	})
}
