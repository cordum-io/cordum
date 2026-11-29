package scheduler

import (
	"context"
	"testing"

	pb "github.com/cordum/cordum/core/protocol/pb/v1"
)

type approvedJobDriftSafety struct {
	fixedSafetyRecordChecker
}

func (s *approvedJobDriftSafety) CurrentPolicySnapshot(context.Context) string {
	return s.record.PolicySnapshot
}

func TestApprovedJobPolicyDrift(t *testing.T) {
	for _, drift := range []bool{false, true} {
		name := "unchanged_policy"
		if drift {
			name = "later_bundle_deny"
		}
		t.Run(name, func(t *testing.T) { approvedJobDriftCheck(t, drift) })
	}
}

func approvedJobDriftCheck(t *testing.T, drift bool) {
	t.Helper()
	const snapshot = "policy-base|bundles:before"
	safety := &approvedJobDriftSafety{fixedSafetyRecordChecker{record: SafetyDecisionRecord{
		Decision: SafetyRequireApproval, ApprovalRequired: true, PolicySnapshot: snapshot,
	}}}
	bus := &fakeBus{}
	store := newFakeJobStore()
	registry := newTestRegistry(t)
	registry.UpdateHeartbeat(&pb.Heartbeat{WorkerId: "w1", Pool: "default"})
	engine := NewEngine(bus, safety, registry, NewLeastLoadedStrategy(defaultRouting()), store, nil)
	req := &pb.JobRequest{JobId: "approved-drift-job", Topic: "job.default"}
	ctx := testCtx(t)
	if err := engine.handleJobRequest(req, "approval-request"); err != nil {
		t.Fatalf("request approval: %v", err)
	}
	if store.states[req.JobId] != JobStateApproval {
		t.Fatalf("approval request state=%s", store.states[req.JobId])
	}
	safety.record = SafetyDecisionRecord{Decision: SafetyAllow, PolicySnapshot: snapshot}
	if drift {
		safety.record = SafetyDecisionRecord{Decision: SafetyDeny, PolicySnapshot: "policy-base|bundles:after"}
	}
	store.approve(req.JobId)
	if err := store.SetState(ctx, req.JobId, JobStatePending); err != nil {
		t.Fatal(err)
	}
	req.Labels = map[string]string{"approval_granted": "true", "approval_snapshot": snapshot}
	if err := engine.handleJobRequest(req, "approved-submit"); err != nil {
		t.Fatalf("resubmit: %v", err)
	}
	dispatches := 0
	for _, msg := range bus.snapshotPublished() {
		if msg.packet.GetJobRequest().GetJobId() == req.JobId {
			dispatches++
		}
	}
	if drift && dispatches != 0 {
		t.Errorf("current bundle deny must prevent dispatch: published %d job requests, want none", dispatches)
	} else if !drift && dispatches != 1 {
		t.Errorf("unchanged policy: published %d job requests, want one", dispatches)
	}
}
