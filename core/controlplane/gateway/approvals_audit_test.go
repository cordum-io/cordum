package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/cordum/cordum/core/configsvc"
	"github.com/cordum/cordum/core/controlplane/gateway/policybundles"
	edgecore "github.com/cordum/cordum/core/edge"
	"github.com/cordum/cordum/core/infra/store"
	"github.com/cordum/cordum/core/model"
	capsdk "github.com/cordum/cordum/core/protocol/capsdk"
	wf "github.com/cordum/cordum/core/workflow"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestApproveJobAuditFailureLeavesApprovalUnchanged(t *testing.T) {
	s, _, hooked, _ := auditPersistServer(t)
	jobID := seedApprovalJob(t, s, "")
	ctx := context.Background()
	before, err := s.jobStore.GetApprovalRecord(ctx, jobID)
	require.NoError(t, err)
	requestBefore, err := s.jobStore.GetJobRequest(ctx, jobID)
	require.NoError(t, err)
	hooked.AddHook(auditPersistHook{failKey: auditPersistLogKey})
	logs := storeWriterLogs(t)
	sink := &recordingAuditSender{}
	s.auditExporter = sink

	rr := httptest.NewRecorder()
	s.handleApproveJob(rr, approvalDecisionRequest(t, jobID, "approve", `{}`, "", "alice"))

	require.Equal(t, http.StatusInternalServerError, rr.Code, rr.Body.String())
	require.Contains(t, rr.Body.String(), "approval not applied: its audit entry was not stored")
	after, err := s.jobStore.GetApprovalRecord(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	state, err := s.jobStore.GetState(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, model.JobStateApproval, state)
	requestAfter, err := s.jobStore.GetJobRequest(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, requestBefore, requestAfter)
	require.Empty(t, s.bus.(*stubBus).published)
	require.Empty(t, sink.events)
	require.Len(t, auditPersistErrors(logs, "approve"), 1)
	token, err := s.jobStore.TryAcquireLock(ctx, approvalLockPrefix+jobID, approvalLockTTL)
	require.NoError(t, err)
	require.NotEmpty(t, token, "failed approval left the lock held")
	require.NoError(t, s.jobStore.ReleaseLock(ctx, approvalLockPrefix+jobID, token))
}

func TestRepairApprovalAuditFailureReportsAppliedRepair(t *testing.T) {
	s, _, hooked, _ := auditPersistServer(t)
	jobID := seedApprovalJob(t, s, "")
	ctx := context.Background()
	request, err := s.jobStore.GetJobRequest(ctx, jobID)
	require.NoError(t, err)
	request.Labels = map[string]string{"approval_granted": "true", "approval_snapshot": "snap-test"}
	require.NoError(t, s.jobStore.SetJobRequest(ctx, request))
	require.NoError(t, s.jobStore.SetApprovalRecord(ctx, jobID, model.ApprovalRecord{ApprovedBy: "bob"}))
	hooked.AddHook(auditPersistHook{failKey: auditPersistLogKey})
	logs := storeWriterLogs(t)

	rr := httptest.NewRecorder()
	s.handleRepairApproval(rr, approvalDecisionRequest(t, jobID, "repair", `{"apply":true}`, "", "alice"))

	require.Equal(t, http.StatusInternalServerError, rr.Code, rr.Body.String())
	require.Contains(t, rr.Body.String(), "approval repair applied but its audit entry was not stored")
	state, err := s.jobStore.GetState(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, model.JobStatePending, state)
	record, err := s.jobStore.GetApprovalRecord(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, model.ApprovalStatusApproved, record.Status)
	require.Equal(t, model.ApprovalPublishPublished, record.PublishStatus)
	published := s.bus.(*stubBus).published
	require.Len(t, published, 1)
	require.Equal(t, capsdk.SubjectSubmit, published[0].subject)
	require.Len(t, auditPersistErrors(logs, "repair"), 1)
}

func TestApproveJobRefreshedSnapshotStillRequiresAudit(t *testing.T) {
	s, _, hooked, _ := auditPersistServer(t)
	jobID := seedApprovalJob(t, s, "")
	ctx := context.Background()
	request, err := s.jobStore.GetJobRequest(ctx, jobID)
	require.NoError(t, err)
	request.PrincipalId = "original-requester"
	require.NoError(t, s.jobStore.SetJobRequest(ctx, request))
	s.safetyClient.(*stubSafetyClient).setSnapshots([]string{"snap-refreshed"})
	before, err := s.jobStore.GetApprovalRecord(ctx, jobID)
	require.NoError(t, err)
	hooked.AddHook(auditPersistHook{failKey: auditPersistLogKey})
	logs := storeWriterLogs(t)
	rr := httptest.NewRecorder()
	s.handleApproveJob(rr, approvalDecisionRequest(t, jobID, "approve", `{}`, "", "alice"))

	require.Equal(t, http.StatusInternalServerError, rr.Code, rr.Body.String())
	require.Contains(t, rr.Body.String(), "approval not applied: its audit entry was not stored")
	decision, err := s.jobStore.GetSafetyDecision(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, "snap-test", decision.PolicySnapshot, "a failed approve keeps the stored safety record")
	after, err := s.jobStore.GetApprovalRecord(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	state, err := s.jobStore.GetState(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, model.JobStateApproval, state)
	requestAfter, err := s.jobStore.GetJobRequest(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, request, requestAfter)
	require.Empty(t, s.bus.(*stubBus).published)
	require.Len(t, auditPersistErrors(logs, "approve_snapshot_refreshed"), 1)
	require.Len(t, auditPersistErrors(logs, "approve"), 1)
}

func TestApproveJobAuditPersistsAndExportsOriginalFields(t *testing.T) {
	s, _, _, _ := auditPersistServer(t)
	jobID := seedApprovalJob(t, s, "")
	ctx := context.Background()
	agent, err := s.agentIdentityStore.Create(ctx, store.AgentIdentity{
		Name: "approval agent", TenantID: "default", Owner: "team", RiskTier: "high",
	})
	require.NoError(t, err)
	request, err := s.jobStore.GetJobRequest(ctx, jobID)
	require.NoError(t, err)
	request.Labels = map[string]string{"agent_id": agent.ID}
	require.NoError(t, s.jobStore.SetJobRequest(ctx, request))
	sink := &recordingAuditSender{}
	s.auditExporter = sink
	r := approvalDecisionRequest(t, jobID, "approve", `{"reason":"reviewed","note":"ready"}`, "", "alice")
	rr := httptest.NewRecorder()
	s.handleApproveJob(rr, r)
	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
	entries, err := s.loadPolicyAudit(ctx)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	entry := entries[0]
	actor, source, label := policybundles.PolicyActorIdentity(r)
	require.Equal(t, policybundles.PolicyAuditEntry{
		ID: entry.ID, CreatedAt: entry.CreatedAt, Action: "approve", ResourceType: "job",
		ResourceID: jobID, ResourceName: request.Topic, Tenant: "default", ActorID: actor, Role: "admin",
		IdentitySource: source, IdentityLabel: label, Reason: "reviewed", Message: "approve job " + jobID,
		AgentID: agent.ID, AgentName: agent.Name, AgentRiskTier: agent.RiskTier,
		Extra: map[string]string{"note": "ready"},
	}, entry)
	require.Len(t, sink.events, 1)
	require.Equal(t, policybundles.AuditEntryToSIEM(entry, s.tenant), sink.events[0])
	api := httptest.NewRecorder()
	s.handleListPolicyAudit(api, r)
	require.Equal(t, http.StatusOK, api.Code, api.Body.String())
	var response struct {
		Items []policybundles.PolicyAuditEntry `json:"items"`
	}
	require.NoError(t, json.Unmarshal(api.Body.Bytes(), &response))
	require.Equal(t, entries, response.Items)
}

func TestApproveJobResolutionFailureRecordsFailedAttempt(t *testing.T) {
	for _, failure := range []string{"conflict", "persist"} {
		t.Run(failure, func(t *testing.T) {
			s, _, hooked, _ := auditPersistServer(t)
			jobID := seedApprovalJob(t, s, "")
			status := http.StatusInternalServerError
			if failure == "conflict" {
				status = http.StatusConflict
				hooked.AddHook(auditPersistHook{getKey: auditPersistLogKey, fired: &atomic.Bool{}, afterGet: func() {
					require.NoError(t, s.jobStore.SetState(context.Background(), jobID, model.JobStateDenied))
				}})
			} else {
				s.jobStore.Client().(*redis.Client).AddHook(auditPersistHook{failKey: "job:meta:" + jobID})
			}
			rr := httptest.NewRecorder()
			s.handleApproveJob(rr, approvalDecisionRequest(t, jobID, "approve", `{}`, "", "alice"))
			require.Equal(t, status, rr.Code, rr.Body.String())
			require.Equal(t, []string{"approve_failed", "approve"}, auditPersistActions(t, s))
			require.Empty(t, s.bus.(*stubBus).published)
			record, err := s.jobStore.GetApprovalRecord(context.Background(), jobID)
			require.NoError(t, err)
			require.Empty(t, record.ApprovedBy)
		})
	}
}

func TestRejectJobApprovalAuditFailureLeavesApprovalUnchanged(t *testing.T) {
	s, _, hooked, _ := auditPersistServer(t)
	jobID := seedApprovalJob(t, s, "")
	ctx := context.Background()
	before, err := s.jobStore.GetApprovalRecord(ctx, jobID)
	require.NoError(t, err)
	requestBefore, err := s.jobStore.GetJobRequest(ctx, jobID)
	require.NoError(t, err)
	hooked.AddHook(auditPersistHook{failKey: auditPersistLogKey})
	logs := storeWriterLogs(t)
	sink := &recordingAuditSender{}
	s.auditExporter = sink
	rr := httptest.NewRecorder()
	s.handleRejectJob(rr, approvalDecisionRequest(t, jobID, "reject", `{}`, "", "alice"))

	require.Equal(t, http.StatusInternalServerError, rr.Code, rr.Body.String())
	require.Contains(t, rr.Body.String(), "rejection not applied: its audit entry was not stored")
	after, err := s.jobStore.GetApprovalRecord(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	state, err := s.jobStore.GetState(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, model.JobStateApproval, state)
	requestAfter, err := s.jobStore.GetJobRequest(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, requestBefore, requestAfter)
	require.Empty(t, s.bus.(*stubBus).published)
	require.Empty(t, sink.events)
	require.Len(t, auditPersistErrors(logs, "reject"), 1)
	token, err := s.jobStore.TryAcquireLock(ctx, approvalLockPrefix+jobID, approvalLockTTL)
	require.NoError(t, err)
	require.NotEmpty(t, token, "failed rejection left the lock held")
	require.NoError(t, s.jobStore.ReleaseLock(ctx, approvalLockPrefix+jobID, token))
}

func TestRejectJobApprovalAuditResolutionFailureRecordsFailedAttempt(t *testing.T) {
	s, _, hooked, _ := auditPersistServer(t)
	jobID := seedApprovalJob(t, s, "")
	hooked.AddHook(auditPersistHook{getKey: auditPersistLogKey, fired: &atomic.Bool{}, afterGet: func() {
		state, err := s.jobStore.GetState(context.Background(), jobID)
		require.NoError(t, err)
		if state == model.JobStateApproval {
			require.NoError(t, s.jobStore.SetState(context.Background(), jobID, model.JobStateDenied))
		}
	}})
	rr := httptest.NewRecorder()
	s.handleRejectJob(rr, approvalDecisionRequest(t, jobID, "reject", `{}`, "", "alice"))
	require.Equal(t, http.StatusConflict, rr.Code, rr.Body.String())
	require.Equal(t, []string{"reject_failed", "reject"}, auditPersistActions(t, s))
	require.Empty(t, s.bus.(*stubBus).published)
}

func TestEdgeApprovalAuditFailureLeavesApprovalUnclaimable(t *testing.T) {
	for _, action := range []string{"approve", "reject"} {
		t.Run(action, func(t *testing.T) {
			s, handler := newEdgeRouteTestServer(t)
			sink := &testAuditSender{}
			s.auditExporter = sink
			mr := miniredis.RunT(t)
			hooked := redis.NewClient(&redis.Options{Addr: mr.Addr()})
			plain := redis.NewClient(&redis.Options{Addr: mr.Addr()})
			t.Cleanup(func() { _ = hooked.Close(); _ = plain.Close() })
			hooked.AddHook(auditPersistHook{failKey: auditPersistLogKey})
			s.configSvc = configsvc.NewFromClient(hooked)
			approval := seedGatewayEdgeApproval(t, s, edgeRouteTenant, "principal-edge-a", "audit-"+action)
			send := func() *httptest.ResponseRecorder {
				r := httptest.NewRequest(http.MethodPost, "/api/v1/edge/approvals/"+approval.ApprovalRef+"/"+action, strings.NewReader(`{"reason":"reviewed"}`))
				addEdgeRouteAuthFor(r, edgeRouteReviewerAPIKey)
				r.Header.Set("X-Tenant-ID", edgeRouteTenant)
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("Idempotency-Key", "audit-"+action)
				rr := httptest.NewRecorder()
				handler.ServeHTTP(rr, r)
				return rr
			}
			rr := send()
			require.Equal(t, http.StatusInternalServerError, rr.Code, rr.Body.String())
			require.Contains(t, rr.Body.String(), "edge approval not applied: its audit entry was not stored")
			require.Contains(t, rr.Body.String(), `"code":"internal_error"`)
			after, found, err := s.edgeStore.GetApproval(context.Background(), edgeRouteTenant, approval.ApprovalRef)
			require.NoError(t, err)
			require.True(t, found)
			require.Equal(t, &approval, after)
			require.Equal(t, edgecore.ApprovalStatusPending, after.Status)
			require.Zero(t, sink.Len())
			if action == "approve" {
				require.False(t, claimEdgeApprovalAudit(t, s, approval))
			}
			s.configSvc = configsvc.NewFromClient(plain)
			rr = send()
			require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
			require.Equal(t, 1, sink.Len())
			assertEdgeApprovalAuditEntry(t, s, approval, action)
			if action == "approve" {
				require.True(t, claimEdgeApprovalAudit(t, s, approval), "same tuple must claim after audit recovery")
			}
		})
	}
}

func claimEdgeApprovalAudit(t *testing.T, s *server, approval edgecore.EdgeApproval) bool {
	t.Helper()
	claimed, ok, err := s.edgeStore.ClaimApproval(context.Background(), edgecore.ApprovalClaimRequest{
		TenantID: approval.TenantID, ApprovalRef: approval.ApprovalRef,
		SessionID: approval.SessionID, ExecutionID: approval.ExecutionID, EventID: approval.EventID,
		ActionHash: approval.ActionHash, InputHash: approval.InputHash, PolicySnapshot: approval.PolicySnapshot,
	})
	require.NoError(t, err)
	if !ok {
		require.Nil(t, claimed)
	}
	return ok
}

func assertEdgeApprovalAuditEntry(t *testing.T, s *server, approval edgecore.EdgeApproval, action string) {
	t.Helper()
	entries, err := s.loadPolicyAudit(context.Background())
	require.NoError(t, err)
	require.Len(t, entries, 1)
	entry := entries[0]
	require.Equal(t, policybundles.PolicyAuditEntry{
		ID: entry.ID, CreatedAt: entry.CreatedAt, Action: action, ResourceType: "edge_approval",
		ResourceID: approval.ApprovalRef, ResourceName: approval.RuleID, Tenant: edgeRouteTenant,
		ActorID: "principal-reviewer", Role: "admin", Reason: "reviewed",
		Extra: map[string]string{
			"action_hash": approval.ActionHash, "input_hash": approval.InputHash, "policy_snapshot": approval.PolicySnapshot,
		},
	}, entry)
}

func TestCancelRunAuditFailureStillCancels(t *testing.T) {
	s, _, hooked, _ := auditPersistServer(t)
	s.workflowEng = wf.NewEngine(s.workflowStore, s.bus)
	workflow := &wf.Workflow{ID: "audit-workflow", OrgID: "default"}
	require.NoError(t, s.workflowStore.SaveWorkflow(context.Background(), workflow))
	run := &wf.WorkflowRun{ID: "audit-cancel", WorkflowID: workflow.ID, OrgID: "default", Status: wf.RunStatusRunning}
	require.NoError(t, s.workflowStore.CreateRun(context.Background(), run))
	hooked.AddHook(auditPersistHook{failKey: auditPersistLogKey})
	logs := storeWriterLogs(t)
	r := approvalDecisionRequest(t, "", "cancel", `{}`, "", "alice")
	r.SetPathValue("run_id", run.ID)
	rr := httptest.NewRecorder()
	s.handleCancelRun(rr, r)

	require.Equal(t, http.StatusNoContent, rr.Code, rr.Body.String())
	after, err := s.workflowStore.GetRun(context.Background(), run.ID)
	require.NoError(t, err)
	require.Equal(t, wf.RunStatusCancelled, after.Status)
	require.Len(t, auditPersistErrors(logs, "cancel"), 1)
}

func TestSelfApprovalAuditFailureStillRefuses(t *testing.T) {
	s, _, hooked, _ := auditPersistServer(t)
	jobID := seedApprovalJob(t, s, "")
	r := approvalDecisionRequest(t, jobID, "approve", `{}`, "", "alice")
	identity := submitterIdentity(r)
	require.NotEmpty(t, identity)
	require.NoError(t, s.jobStore.SetSubmittedBy(context.Background(), jobID, identity))
	hooked.AddHook(auditPersistHook{failKey: auditPersistLogKey})
	logs := storeWriterLogs(t)
	rr := httptest.NewRecorder()
	s.handleApproveJob(rr, r)

	require.Equal(t, http.StatusForbidden, rr.Code, rr.Body.String())
	state, err := s.jobStore.GetState(context.Background(), jobID)
	require.NoError(t, err)
	require.Equal(t, model.JobStateApproval, state)
	record, err := s.jobStore.GetApprovalRecord(context.Background(), jobID)
	require.NoError(t, err)
	require.Empty(t, record.ApprovedBy)
	require.Empty(t, s.bus.(*stubBus).published)
	require.Len(t, auditPersistErrors(logs, "self_approval_denied"), 1)
}
