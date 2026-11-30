package scheduler

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	agentregistry "github.com/cordum/cordum/core/infra/registry"
	"github.com/cordum/cordum/core/infra/store"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
	"github.com/redis/go-redis/v9"
)

// TestRetentionProofDIC53 is cited by docs/contract/deletion-proofs.md. The
// worker id set cordum:workers:count expires after the fixed workerCountTTL
// (2m); the worker snapshot sys:workers:snapshot, written through PutResult as
// cmd/cordum-scheduler does, expires after REDIS_DATA_TTL. The writers reach
// no export.
func TestRetentionProofDIC53(t *testing.T) {
	const dataTTL = 5 * time.Minute
	t.Setenv("REDIS_DATA_TTL", dataTTL.String())
	mr, client, marker := sessionRetentionFixture(t)
	reg := NewMemoryRegistry()
	t.Cleanup(reg.Close)
	reg.UpdateHeartbeat(&pb.Heartbeat{
		WorkerId: marker + "-worker", Pool: marker + "-pool", Region: marker,
		Labels: map[string]string{"proof": marker},
	})
	writeRetentionWorkerKeys(t, reg, client)
	both := []string{workerCountKey, agentregistry.SnapshotKey}
	// families lists which of both hold the marker; a hit elsewhere fails.
	families := func() []string {
		t.Helper()
		hits := sessionRetentionTrace(t, client, marker)
		var out []string
		for _, family := range both {
			if slices.ContainsFunc(hits, func(hit string) bool { return strings.HasPrefix(hit, family) }) {
				out = append(out, family)
			}
		}
		for _, hit := range hits {
			if !slices.ContainsFunc(both, func(family string) bool { return strings.HasPrefix(hit, family) }) {
				t.Fatalf("trace outside the named families: %v", hits)
			}
		}
		return out
	}
	steps := []struct {
		advance time.Duration
		want    []string
	}{
		{0, both},
		{workerCountTTL - time.Second, both},
		{2 * time.Second, []string{agentregistry.SnapshotKey}},
		{dataTTL - workerCountTTL - 2*time.Second, []string{agentregistry.SnapshotKey}},
		{2 * time.Second, nil},
	}
	for i, step := range steps {
		mr.FastForward(step.advance)
		if got := families(); !slices.Equal(got, step.want) {
			t.Fatalf("step %d: marker in %v; want %v", i, got, step.want)
		}
	}
}

// TestRetentionProofDIC53DepartedWorker proves registry expiry and the next
// production rewrite remove a departed worker from both shared keys while a
// live worker keeps the keys present. No Redis TTL is advanced in this proof.
func TestRetentionProofDIC53DepartedWorker(t *testing.T) {
	const ttl = time.Second
	t.Setenv("REDIS_DATA_TTL", "5m")
	_, client, marker := sessionRetentionFixture(t)
	reg := NewMemoryRegistryWithTTL(ttl)
	t.Cleanup(reg.Close)
	departed := marker + "-worker"
	live := &pb.Heartbeat{WorkerId: "live-worker", Pool: "live-pool"}
	reg.UpdateHeartbeat(&pb.Heartbeat{
		WorkerId: departed, Pool: marker + "-pool", Region: marker,
		Labels: map[string]string{"proof": marker},
	})
	reg.UpdateHeartbeat(live)
	writeRetentionWorkerKeys(t, reg, client)
	hits := sessionRetentionTrace(t, client, marker)
	for _, key := range []string{workerCountKey, agentregistry.SnapshotKey} {
		if sessionRetentionCount(hits, key) == 0 {
			t.Fatalf("marker missing before expiry from %s: %v", key, hits)
		}
	}
	time.Sleep(ttl + 10*time.Millisecond)
	reg.UpdateHeartbeat(live)
	reg.expire()
	remaining := reg.SnapshotAll()
	if remaining[departed] != nil || remaining[live.WorkerId] == nil {
		t.Fatalf("registry after expiry: %v", remaining)
	}
	writeRetentionWorkerKeys(t, reg, client)
	if hits := sessionRetentionTrace(t, client, marker); len(hits) != 0 {
		t.Fatalf("departed worker remains after rewrite: %v", hits)
	}
	for _, key := range []string{workerCountKey, agentregistry.SnapshotKey} {
		if n, err := client.Exists(context.Background(), key).Result(); err != nil || n != 1 {
			t.Fatalf("live worker key %s should remain: n=%d err=%v", key, n, err)
		}
	}
}

func writeRetentionWorkerKeys(t *testing.T, reg *MemoryRegistry, client redis.UniversalClient) {
	t.Helper()
	ctx := context.Background()
	NewEngine(nil, nil, reg, nil, nil, nil).WithCounterClient(client).persistWorkerCount(ctx)
	snapshot, err := json.Marshal(agentregistry.BuildSnapshot(reg.Snapshot(), nil))
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	if err := store.NewRedisStoreFromClient(client).PutResult(ctx, agentregistry.SnapshotKey, snapshot); err != nil {
		t.Fatalf("PutResult: %v", err)
	}
}
