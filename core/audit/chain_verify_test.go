package audit

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/cordum/cordum/core/internal/testredis"
	"github.com/redis/go-redis/v9"
)

// The cluster chainer numbers an append past its head hint while linking to
// the last stream event, so a hint far ahead of the stream yields two valid,
// linked events with a large sequence jump between them.
func TestVerifyChain_LargeSequenceGapIsBounded(t *testing.T) {
	for _, tc := range []struct {
		name  string
		heads []int64 // head hint set before each append after the first
	}{
		{"million", []int64{1_000_000}},
		{"huge", []int64{1 << 40}},
		{"repeated_jumps", []int64{600, 1200}}, // 599 + 599 missing, past one budget
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newClusterChainFixture(t)
			f.append("acme", 1)
			for _, n := range tc.heads {
				hint := strconv.FormatInt(n, 10) + ":" + strings.Repeat("a", 64)
				if err := f.plain.Set(context.Background(), f.chainer.HeadKey("acme"), hint, 0).Err(); err != nil {
					t.Fatalf("set head hint: %v", err)
				}
				f.append("acme", 1)
			}

			res := f.verify("acme")
			missing := gapsOfType(res, GapTypeMissing)
			if res.Status != VerifyStatusCompromised {
				t.Fatalf("status = %q, want %q", res.Status, VerifyStatusCompromised)
			}
			if len(res.Gaps) != maxMissingGaps || len(missing) != maxMissingGaps || missing[0] != 2 {
				t.Fatalf("gaps = %d, missing = %d starting at %v; want exactly %d missing starting at 2", len(res.Gaps), len(missing), missing[:min(1, len(missing))], maxMissingGaps)
			}
			if res.VerifiedEvents != len(tc.heads)+1 {
				t.Fatalf("verified events = %d, want %d", res.VerifiedEvents, len(tc.heads)+1)
			}
		})
	}
}

// cancelAfterHGetHook cancels the context once an HGET returns. VerifyChain's
// last read before the walk is the HMAC activation HGET when SinceMs is zero.
type cancelAfterHGetHook struct{ cancel context.CancelFunc }

func (cancelAfterHGetHook) DialHook(next redis.DialHook) redis.DialHook { return next }

func (h cancelAfterHGetHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		err := next(ctx, cmd)
		if cmd.FullName() == "hget" {
			h.cancel()
		}
		return err
	}
}

func (cancelAfterHGetHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func TestVerifyChain_StopsWhenContextIsCancelled(t *testing.T) {
	f := newClusterChainFixture(t)
	f.append("acme", 3)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := testredis.NewClient(t, f.mr.Addr())
	client.AddHook(cancelAfterHGetHook{cancel: cancel})

	res, err := VerifyChain(ctx, client, f.chainer.StreamKey("acme"), VerifyOptions{})
	if !errors.Is(err, context.Canceled) || res != nil {
		t.Fatalf("VerifyChain = %+v, %v; want a nil result and context.Canceled", res, err)
	}
}
