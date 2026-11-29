package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"strings"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	infraStore "github.com/cordum/cordum/core/infra/store"
	"github.com/cordum/cordum/core/infra/tracescan"
	"github.com/cordum/cordum/core/model"
	"github.com/redis/go-redis/v9"
)

// TestRetentionProofDIC06 is cited by docs/contract/deletion-proofs.md. The
// governance helper writes a decision record with its own copy of the store's
// write and TTL logic; services own the cleanup, so it is driven through
// RedisDecisionLogStore on the same client. A later append keeps the shared
// indexes alive past the record TTL. An unfiltered query removes the primary
// member, then another append after the wall-clock cutoff trims the verdict
// member. Neither cleanup names the marker's values.
// Exports: the writer reaches none; it writes only the gov:dec: keys named here.
func TestRetentionProofDIC06(t *testing.T) {
	t.Setenv(governanceDecisionTTLSeconds, "3")
	ctx := context.Background()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("marker: %v", err)
	}
	marker := t.Name() + "-" + hex.EncodeToString(b)
	trace := func(value string, present bool, families ...string) {
		t.Helper()
		hits, err := tracescan.Find(ctx, client, value)
		if err != nil {
			t.Fatalf("tracescan.Find: %v", err)
		}
		if len(families) == 0 && len(hits) != 0 {
			t.Fatalf("trace of %q remains after cleanup: %v", value, hits)
		}
		for _, family := range families {
			if got := slices.ContainsFunc(hits, func(hit string) bool { return strings.HasPrefix(hit, family) }); got != present {
				t.Fatalf("%s* trace of %q present=%v; want %v; hits=%v", family, value, got, present, hits)
			}
		}
	}
	const tenant = "tenant-dic06"
	record := governanceDecisionLogRecord{
		Tenant: tenant, JobID: marker + "-job", RuleID: marker + "-rule", AgentID: marker + "-agent",
		Topic: "job." + marker, Reason: "reason " + marker, Verdict: governanceVerdictDeny,
		Timestamp: time.Now().UTC().UnixMilli(),
	}
	runtime := &governanceRuntime{rawClient: client, decisionTTL: governanceDecisionTTL()}
	if err := runtime.appendDecisionRecord(ctx, record); err != nil {
		t.Fatalf("appendDecisionRecord: %v", err)
	}
	recordID := governanceDecisionRecordID(record)
	trace(marker, true, "gov:dec:tenant-dic06:rec:",
		"gov:dec:tenant-dic06:idx:rule:", "gov:dec:tenant-dic06:idx:agent:", "gov:dec:tenant-dic06:idx:topic:")
	families := []string{"gov:dec:tenant-dic06:rec:", "gov:dec:tenant-dic06:idx:t:",
		"gov:dec:tenant-dic06:idx:rule:", "gov:dec:tenant-dic06:idx:agent:", "gov:dec:tenant-dic06:idx:topic:",
		"gov:dec:tenant-dic06:idx:verdict:deny:"}
	trace(recordID, true, families...)
	mr.FastForward(2 * time.Second)
	trace(recordID, true, families...)
	s := infraStore.NewRedisDecisionLogStoreFromClient(client)
	later := model.DecisionLogRecord{
		Tenant: tenant, JobID: "job-later", RuleID: "rule-later", AgentID: "agent-later",
		Topic: "job.later", Verdict: model.SafetyDeny,
	}
	if err := s.AppendDecision(ctx, later); err != nil {
		t.Fatalf("later AppendDecision: %v", err)
	}
	trace(recordID, true, "gov:dec:tenant-dic06:rec:", "gov:dec:tenant-dic06:idx:t:", "gov:dec:tenant-dic06:idx:verdict:deny:")
	mr.FastForward(2 * time.Second)
	trace(recordID, false, "gov:dec:tenant-dic06:rec:", "gov:dec:tenant-dic06:idx:rule:",
		"gov:dec:tenant-dic06:idx:agent:", "gov:dec:tenant-dic06:idx:topic:")
	trace(recordID, true, "gov:dec:tenant-dic06:idx:t:", "gov:dec:tenant-dic06:idx:verdict:deny:")
	if _, err := s.QueryDecisions(ctx, model.DecisionQuery{Tenant: tenant}); err != nil {
		t.Fatalf("unfiltered QueryDecisions: %v", err)
	}
	trace(recordID, false, "gov:dec:tenant-dic06:idx:t:")
	trace(recordID, true, "gov:dec:tenant-dic06:idx:verdict:deny:")
	// The index trim cutoff reads the wall clock, not miniredis time.
	time.Sleep(time.Until(time.UnixMilli(record.Timestamp).Add(3*time.Second + 50*time.Millisecond)))
	later.JobID = "job-later-2"
	if err := s.AppendDecision(ctx, later); err != nil {
		t.Fatalf("second later AppendDecision: %v", err)
	}
	trace(marker, false)
	trace(recordID, false)
}
