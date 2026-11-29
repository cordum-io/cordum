package gateway

import (
	"context"
	"net/http"
	"testing"

	"github.com/cordum/cordum/core/controlplane/scheduler"
	"github.com/cordum/cordum/core/infra/store"
	"github.com/cordum/cordum/core/model"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
	"github.com/stretchr/testify/require"
)

func TestApprovalOverlayDriftRechecksDeny(t *testing.T) {
	s, bus, safety := newTestGateway(t)
	ctx := context.Background()
	jobID, _, _ := seedStoreReadJob(t, s, storeReadJob{})
	req, err := s.jobStore.GetJobRequest(ctx, jobID)
	require.NoError(t, err)
	req.PrincipalId = "original-requester"
	require.NoError(t, s.jobStore.SetJobRequest(ctx, req))
	record, err := s.jobStore.GetSafetyDecision(ctx, jobID)
	require.NoError(t, err)
	record.JobHash, err = scheduler.HashJobRequest(req)
	require.NoError(t, err)
	record.PolicySnapshot = "snap-test|cfg:before"
	require.NoError(t, s.jobStore.SetSafetyDecision(ctx, jobID, record))
	safety.setSnapshots([]string{"snap-test|cfg:after"})
	safety.setResponse(&pb.PolicyCheckResponse{
		Decision: pb.DecisionType_DECISION_TYPE_DENY, PolicySnapshot: "snap-test|cfg:after",
	})

	rr := serveStoreReadDecision(t, s, "approve", jobID, false)
	assertNoDecisionEffects(t, s, bus, jobID)
	assertErrorCode(t, rr, http.StatusConflict, string(model.ApprovalConflictStaleSnapshot))
	safety.mu.Lock()
	checked := safety.lastReq
	safety.mu.Unlock()
	require.NotNil(t, checked, "overlay drift must re-evaluate current policy")
	require.Equal(t, "original-requester", checked.GetPrincipalId())
}

func TestApprovalRepairPlanDetectsOverlayDrift(t *testing.T) {
	for _, drifted := range []bool{false, true} {
		name, current := "unchanged", "snap-test|cfg:before"
		want := store.ApprovalRepairNone
		if drifted {
			name, current = "overlay_changed", "snap-test|cfg:after"
			want = store.ApprovalRepairInvalidateStaleSnapshot
		}
		t.Run(name, func(t *testing.T) {
			s, bus, safety := newTestGateway(t)
			ctx := context.Background()
			jobID, _, _ := seedStoreReadJob(t, s, storeReadJob{})
			record, err := s.jobStore.GetSafetyDecision(ctx, jobID)
			require.NoError(t, err)
			record.PolicySnapshot = "snap-test|cfg:before"
			require.NoError(t, s.jobStore.SetSafetyDecision(ctx, jobID, record))
			safety.setSnapshots([]string{current})
			_, plan, err := s.approvalRepairPlan(ctx, jobID)
			require.NoError(t, err)
			require.Equal(t, want, plan.Kind)
			assertNoDecisionEffects(t, s, bus, jobID)
		})
	}
}
