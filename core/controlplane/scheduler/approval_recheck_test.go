package scheduler

import (
	"errors"
	"testing"
	"time"

	"github.com/cordum/cordum/core/auth/delegation"
	"github.com/cordum/cordum/core/infra/config"
	infraStore "github.com/cordum/cordum/core/infra/store"
	"github.com/cordum/cordum/core/model"
	capsdk "github.com/cordum/cordum/core/protocol/capsdk"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func TestApprovalRecheckRequiresIdenticalPolicy(t *testing.T) {
	for _, tc := range []struct {
		name       string
		snapshot   string
		dispatches int
		state      JobState
	}{
		{"unchanged", approvalTestSnapshot, 1, JobStateRunning},
		{"overlay_changed", approvalTestSnapshot + "|cfg:changed", 0, JobStateApproval},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newApprovalHarness(t, defaultRouting())
			req := &pb.JobRequest{JobId: "approval-recheck", Topic: "job.default"}
			h.awaitApproval(req)
			approved := h.approve(req.JobId)
			h.kernel.record.PolicySnapshot = tc.snapshot
			h.kernel.record.RuleID = "fresh-rule"
			h.kernel.record.Constraints = &pb.PolicyConstraints{Budgets: &pb.BudgetConstraints{MaxRuntimeMs: 60000}}
			require.NoError(t, h.engine.handleJobRequest(approved, "trace"))
			require.Equal(t, tc.dispatches, h.dispatches(req.JobId))
			require.Equal(t, string(tc.state), h.meta(req.JobId)["state"])
			record, err := h.store.GetSafetyDecision(testCtx(t), req.JobId)
			require.NoError(t, err)
			require.Equal(t, tc.snapshot, record.PolicySnapshot)
			require.Equal(t, "fresh-rule", record.RuleID)
			require.Equal(t, int64(60000), record.Constraints.GetBudgets().GetMaxRuntimeMs())
		})
	}
}

func TestApprovalRepairKeepsOverlayRegatedJobAwaitingDecision(t *testing.T) {
	h := newApprovalHarness(t, defaultRouting())
	req := &pb.JobRequest{JobId: "approval-repair-overlay", Topic: "job.default"}
	h.awaitApproval(req)
	approved := h.approve(req.JobId)
	h.kernel.record.PolicySnapshot = approvalTestSnapshot + "|cfg:changed"
	require.NoError(t, h.engine.handleJobRequest(approved, "trace"))
	require.Equal(t, string(JobStateApproval), h.meta(req.JobId)["state"])
	before, err := h.store.GetApprovalRecord(testCtx(t), req.JobId)
	require.NoError(t, err)

	current := &approvedJobDriftSafety{fixedSafetyRecordChecker{record: h.kernel.record}}
	NewReconciler(h.store, time.Hour, time.Hour, time.Hour).
		WithSnapshotProvider(current).handleApprovalRepairs(testCtx(t), time.Now())
	require.Equal(t, string(JobStateApproval), h.meta(req.JobId)["state"])
	after, err := h.store.GetApprovalRecord(testCtx(t), req.JobId)
	require.NoError(t, err)
	require.Equal(t, before.Revision, after.Revision)

	h.sweep()
	require.Zero(t, h.dispatches(req.JobId))
	require.Equal(t, string(JobStateApproval), h.meta(req.JobId)["state"])
	after, err = h.store.GetApprovalRecord(testCtx(t), req.JobId)
	require.NoError(t, err)
	require.Equal(t, before.Revision, after.Revision)
}

func TestApprovalRecheckAfterDispatchPublishFailure(t *testing.T) {
	h := newApprovalHarness(t, defaultRouting())
	req := &pb.JobRequest{JobId: "approval-retry", Topic: "job.default"}
	h.awaitApproval(req)
	approved := h.approve(req.JobId)
	h.bus.publishErr = errors.New("bus unavailable")
	require.Error(t, h.engine.handleJobRequest(proto.Clone(approved).(*pb.JobRequest), "first"))
	first, err := h.store.GetSafetyDecision(testCtx(t), req.JobId)
	require.NoError(t, err)
	require.Equal(t, SafetyAllow, first.Decision)
	require.NotEmpty(t, first.JobHash)
	h.bus.mu.Lock()
	h.bus.publishErr, h.bus.published = nil, nil
	h.bus.mu.Unlock()
	require.NoError(t, h.engine.handleJobRequest(approved, "retry"))
	require.Equal(t, 1, h.dispatches(req.JobId))
	require.Equal(t, string(JobStateRunning), h.meta(req.JobId)["state"])
}

func TestApprovalRecheckDelegationRevocation(t *testing.T) {
	for _, revoked := range []bool{false, true} {
		name := "valid"
		if revoked {
			name = "revoked"
		}
		t.Run(name, func(t *testing.T) {
			signingKey := setSchedulerDelegationKeys(t)
			h := newApprovalHarness(t, defaultRouting())
			agents := infraStore.NewAgentIdentityStoreFromClient(h.store.Client())
			createSchedulerDelegationAgent(t, agents, "default", "agent-a", []string{"read"}, []string{"job.default"})
			createSchedulerDelegationAgent(t, agents, "default", "agent-b", []string{"read"}, []string{"job.default"})
			token, verified := issueSchedulerDelegationToken(t, h.store, agents, signingKey, "default", "agent-a", "agent-b")
			req := &pb.JobRequest{JobId: "approval-delegated", Topic: "job.default", TenantId: "default",
				Labels: map[string]string{config.LabelDelegationDepth: "1", config.LabelDelegationIssuerChain: "agent-a", config.LabelDelegationJTI: verified.JTI}}
			require.NoError(t, h.store.SetDelegationDispatchToken(testCtx(t), req.JobId, model.DelegationDispatchToken{Token: token, Audience: "agent-b"}))
			h.awaitApproval(req)
			approved := h.approve(req.JobId)
			if revoked {
				revocations := delegation.NewRedisRevocationStoreFromClient(h.store.Client())
				require.NoError(t, revocations.Revoke(testCtx(t), verified.JTI, verified.ExpiresAt))
			}
			require.NoError(t, h.engine.handleJobRequest(approved, "trace"))
			if !revoked {
				require.Equal(t, 1, h.dispatches(req.JobId))
				require.Equal(t, string(JobStateRunning), h.meta(req.JobId)["state"])
				return
			}
			require.Zero(t, h.dispatches(req.JobId))
			require.Equal(t, string(JobStateFailed), h.meta(req.JobId)["state"])
			published := h.bus.snapshotPublished()
			require.Len(t, published, 1)
			require.Equal(t, capsdk.SubjectDLQ, published[0].subject)
			require.Equal(t, delegationRevokedBeforeDispatchReasonCode, published[0].packet.GetJobResult().GetErrorCode())
		})
	}
}

func TestApprovalReconcilerInvalidatesOverlayDrift(t *testing.T) {
	h := newApprovalHarness(t, defaultRouting())
	req := &pb.JobRequest{JobId: "approval-repair-drift", Topic: "job.default"}
	h.awaitApproval(req)
	current := &approvedJobDriftSafety{fixedSafetyRecordChecker{record: SafetyDecisionRecord{
		PolicySnapshot: approvalTestSnapshot + "|cfg:changed",
	}}}
	NewReconciler(h.store, time.Hour, time.Hour, time.Hour).
		WithSnapshotProvider(current).handleApprovalRepairs(testCtx(t), time.Now())
	require.Equal(t, string(JobStateDenied), h.meta(req.JobId)["state"])
	approval, err := h.store.GetApprovalRecord(testCtx(t), req.JobId)
	require.NoError(t, err)
	require.Equal(t, model.ApprovalStatusInvalidated, approval.Status)
	require.Empty(t, approval.PublishTarget)
	require.Zero(t, h.dispatches(req.JobId))
}
