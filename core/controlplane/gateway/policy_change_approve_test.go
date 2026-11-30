package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cordum/cordum/core/configsvc"
	"github.com/cordum/cordum/core/controlplane/gateway/auth"
	"github.com/cordum/cordum/core/controlplane/gateway/packs"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
	"github.com/stretchr/testify/require"
)

var (
	twoPersonAuthor   = &auth.AuthContext{Tenant: "default", PrincipalID: "policy-author", APIKey: "author-key", Role: "admin"}
	twoPersonApprover = &auth.AuthContext{Tenant: "default", PrincipalID: "policy-approver", APIKey: "approver-key", Role: "admin"}
)

// twoPersonProduction sets the production profile with the default approval
// setting, which requires a second principal.
func twoPersonProduction(t *testing.T) {
	t.Helper()
	setPackSignatureProfile(t, "production")
	t.Setenv("CORDUM_POLICY_CHANGE_APPROVAL", "")
}

// twoPersonPropose publishes as ac and returns the pending change id.
func twoPersonPropose(t *testing.T, s *server, ac *auth.AuthContext, body string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/policy/publish", strings.NewReader(body))
	req.Header.Set("X-Tenant-ID", "default")
	rec := httptest.NewRecorder()
	s.handlePublishPolicyBundles(rec, requestWithAuth(req, ac))
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	var response map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	return response["change_id"]
}

// twoPersonProposed stores one signed draft bundle and returns the id of the
// author's pending publish of it.
func twoPersonProposed(t *testing.T, s *server) string {
	t.Helper()
	storeWriterSeed(t, s, map[string]any{"secops/test": storeWriterSigned(t, policyContent, false)})
	return twoPersonPropose(t, s, twoPersonAuthor, `{}`)
}

func twoPersonApprove(s *server, id string, ac *auth.AuthContext) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/policy/changes/"+id+"/approve", nil)
	req.Header.Set("X-Tenant-ID", "default")
	req.SetPathValue("id", id)
	rec := httptest.NewRecorder()
	s.handleApprovePolicyChange(rec, requestWithAuth(req, ac))
	return rec
}

// twoPersonState is system/policy and the pending change id as stored.
func twoPersonState(t *testing.T, s *server, id string) (*configsvc.Document, map[string]any) {
	t.Helper()
	_, policy, err := s.loadPolicyBundlesWithDoc(context.Background())
	require.NoError(t, err)
	doc, err := s.configSvc.Get(context.Background(), configsvc.ScopeSystem, policyChangesID)
	require.NoError(t, err)
	record, ok := doc.Data[policyChangesKey].(map[string]any)[id].(map[string]any)
	require.True(t, ok, "change %s not stored", id)
	return policy, record
}

func TestTwoPersonSelfApprovalRefused(t *testing.T) {
	for name, ac := range map[string]*auth.AuthContext{
		"same principal":            {Tenant: "default", PrincipalID: "policy-author", Role: "admin"},
		"same key, other principal": {Tenant: "default", PrincipalID: "someone-else", APIKey: "author-key", Role: "admin"},
		"same composite identity":   twoPersonAuthor,
		"no identity":               {Tenant: "default", Role: "admin"},
	} {
		t.Run(name, func(t *testing.T) {
			twoPersonProduction(t)
			s, _, _ := newTestGateway(t)
			id := twoPersonProposed(t, s)
			before, _ := twoPersonState(t, s, id)
			rec := twoPersonApprove(s, id, ac)
			require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
			require.Contains(t, rec.Body.String(), "self_approval_denied")
			after, record := twoPersonState(t, s, id)
			require.Equal(t, before, after, "system/policy must not change")
			require.Equal(t, "pending_approval", record["status"])
			require.ElementsMatch(t, []string{"policy_change.propose", "policy_change.self_approval_denied"}, auditPersistActions(t, s))
		})
	}
}

func TestTwoPersonSecondPrincipalActivates(t *testing.T) {
	twoPersonProduction(t)
	s, _, _ := newTestGateway(t)
	id := twoPersonProposed(t, s)
	change, err := s.loadPolicyChange(context.Background(), id)
	require.NoError(t, err)
	rec := twoPersonApprove(s, id, twoPersonApprover)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "activated", body["status"])
	require.Equal(t, id, body["change_id"])
	require.NotEmpty(t, body["snapshot_before"])
	require.NotEmpty(t, body["snapshot_after"])

	bundles, _, err := s.loadPolicyBundlesWithDoc(context.Background())
	require.NoError(t, err)
	require.Equal(t, change.Bundles, bundles, "the stored bundles are the proposed map")
	_, record := twoPersonState(t, s, id)
	require.Equal(t, "activated", record["status"])
	require.Equal(t, "policy-approver", record["approved_by"])
	snapshots, _, err := s.loadPolicySnapshots(context.Background())
	require.NoError(t, err)
	require.Len(t, snapshots, 2)
	require.ElementsMatch(t, []string{body["snapshot_before"], body["snapshot_after"]}, []string{snapshots[0].ID, snapshots[1].ID})
	require.ElementsMatch(t, []string{"policy_change.propose", "policy_change.approve", "policy_change.activate"}, auditPersistActions(t, s))

	rec = twoPersonApprove(s, id, &auth.AuthContext{Tenant: "default", PrincipalID: "third", Role: "admin"})
	require.Equal(t, http.StatusConflict, rec.Code, "an activated change cannot activate again: %s", rec.Body.String())
}

// TestTwoPersonApproveRefusals covers a caller without policy.approve, an
// unknown change, and a change that is no longer pending over an unchanged base.
func TestTwoPersonApproveRefusals(t *testing.T) {
	twoPersonProduction(t)
	s, _, _ := newTestGateway(t)
	s.auth = &auth.BasicAuthProvider{} // without a provider every role check passes
	id := twoPersonProposed(t, s)
	before, _ := twoPersonState(t, s, id)
	rec := twoPersonApprove(s, id, &auth.AuthContext{Tenant: "default", PrincipalID: "viewer", Role: "viewer"})
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	after, record := twoPersonState(t, s, id)
	require.Equal(t, before, after)
	require.Equal(t, "pending_approval", record["status"])
	require.Equal(t, http.StatusNotFound, twoPersonApprove(s, "unknown", twoPersonApprover).Code)

	doc, err := s.configSvc.Get(context.Background(), configsvc.ScopeSystem, policyChangesID)
	require.NoError(t, err)
	doc.Data[policyChangesKey].(map[string]any)[id].(map[string]any)["status"] = "rejected"
	require.NoError(t, s.configSvc.Set(context.Background(), doc))
	rec = twoPersonApprove(s, id, twoPersonApprover)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "policy_change_not_pending")
	after, _ = twoPersonState(t, s, id)
	require.Equal(t, before, after)
}

// TestTwoPersonStaleBaseConflict moves system/policy before the approval reads
// it, and while the approval runs (after its first read, before activation).
func TestTwoPersonStaleBaseConflict(t *testing.T) {
	for _, during := range []bool{false, true} {
		t.Run(map[bool]string{false: "before", true: "during"}[during], func(t *testing.T) {
			twoPersonProduction(t)
			s, _, hooked, plain := auditPersistServer(t)
			id := twoPersonProposed(t, s)
			move := func() {
				store := configsvc.NewFromClient(plain)
				doc, err := store.Get(context.Background(), configsvc.ScopeSystem, packs.PolicyConfigID)
				require.NoError(t, err)
				doc.Data[packs.PolicyConfigKey] = map[string]any{}
				require.NoError(t, store.Set(context.Background(), doc))
			}
			if during {
				hooked.AddHook(auditPersistHook{getKey: auditPersistPolicyKey, fired: &atomic.Bool{}, afterGet: move})
			} else {
				move()
			}
			rec := twoPersonApprove(s, id, twoPersonApprover)
			require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
			require.Contains(t, rec.Body.String(), errorCodePolicyVersionConflict)
			policy, record := twoPersonState(t, s, id)
			require.Empty(t, policy.Data[packs.PolicyConfigKey], "nothing applied over the moved policy")
			require.Equal(t, "pending_approval", record["status"])
			require.NotContains(t, auditPersistActions(t, s), "policy_change.activate")
		})
	}
}

func TestTwoPersonApproveAuditFailureActivatesNothing(t *testing.T) {
	twoPersonProduction(t)
	s, mr, hooked, _ := auditPersistServer(t)
	id := twoPersonProposed(t, s)
	before := auditPersistKeyspace(t, mr)
	hooked.AddHook(auditPersistHook{failKey: auditPersistLogKey})
	rec := twoPersonApprove(s, id, twoPersonApprover)
	require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
	require.Equal(t, before, auditPersistKeyspace(t, mr), "neither policy, pending record nor audit may change")
}

func TestTwoPersonApprovalActivatesInKernel(t *testing.T) {
	t.Setenv("CORDUM_POLICY_CHANGE_APPROVAL", "")
	h := signedE2EStack(t, func(s *server) {
		storeWriterSeed(t, s, map[string]any{
			"change-review/current":  storeWriterSigned(t, changeReviewHold, true),
			"change-review/proposed": storeWriterSigned(t, changeReviewRelease, false),
		})
	})
	before := h.identity(t)
	require.Equal(t, pb.DecisionType_DECISION_TYPE_DENY, before.decision)

	id := twoPersonPropose(t, h.s, twoPersonAuthor, `{"bundle_ids":["change-review/proposed"]}`)
	require.Equal(t, http.StatusForbidden, twoPersonApprove(h.s, id, twoPersonAuthor).Code)
	h.requireSteady(t, before)

	rec := twoPersonApprove(h.s, id, twoPersonApprover)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	h.requireNewSnapshot(t, before, pb.DecisionType_DECISION_TYPE_ALLOW)
}
