package safetykernel

// A policy candidate is accepted whole or not at all. When a reload brings a
// candidate whose rule cannot compile, the kernel keeps its last known-good
// policy: the same identity, no new snapshot, and the same answers.

import (
	"context"
	"testing"

	pb "github.com/cordum/cordum/core/protocol/pb/v1"
)

const candidateStable = "default_tenant: default\ndefault_decision: allow\nrules:\n  - id: candidate-stable\n    match:\n      topics: [job.candidate-other]\n    decision: deny\n"

// candidateGuard denies job.pse input that carries a release marker.
func candidateGuard(pattern string) string {
	return "input_rules:\n  - id: candidate-guard\n    severity: high\n    match:\n      topics: [job.pse]\n      content_patterns: ['" +
		pattern + "']\n    decision: deny\n    reason: release markers stay out of jobs\n"
}

func candidateProbe(t *testing.T, h *pseStore) pb.DecisionType {
	t.Helper()
	resp, err := h.srv.Check(context.Background(), &pb.PolicyCheckRequest{
		JobId: "candidate-probe", Tenant: "default", Topic: "job.pse", InputContent: []byte("ship release-marker-42"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return resp.GetDecision()
}

func TestInvalidPolicyCandidateKeepsActivePolicy(t *testing.T) {
	pseEnv(t, false)
	h := newPSEStore(t)
	h.publish(t, map[string]any{
		"candidate/stable": map[string]any{"content": candidateStable},
		"candidate/guard":  map[string]any{"content": candidateGuard(`release-marker-[0-9]+`)},
	})
	if err := h.reload(); err != nil {
		t.Fatalf("reload: %v", err)
	}
	before := h.identity(t)
	if got := candidateProbe(t, h); got != pb.DecisionType_DECISION_TYPE_DENY {
		t.Fatalf("known-good policy answers %s, want DENY", got)
	}

	// The candidate's only change: the guard's pattern no longer compiles.
	h.publish(t, map[string]any{
		"candidate/stable": map[string]any{"content": candidateStable},
		"candidate/guard":  map[string]any{"content": candidateGuard(`release-marker-([0-9]+`)},
	})
	_ = h.reload() // rejecting the candidate may or may not surface as an error

	after := h.identity(t)
	if after.snapshot != before.snapshot || after.history != before.history {
		t.Errorf("active policy replaced by an invalid candidate: snapshot %q -> %q, history %d -> %d",
			before.snapshot, after.snapshot, before.history, after.history)
	}
	if got := candidateProbe(t, h); got != pb.DecisionType_DECISION_TYPE_DENY {
		t.Errorf("guarded input answers %s after the invalid candidate, want DENY", got)
	}
}
