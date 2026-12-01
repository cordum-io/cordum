package gateway

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cordum/cordum/core/configsvc"
	"github.com/cordum/cordum/core/controlplane/gateway/auth"
	"github.com/cordum/cordum/core/controlplane/gateway/policybundles"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func twoPersonRequest(method, path, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-Tenant-ID", "default")
	return requestWithAuth(req, &auth.AuthContext{Tenant: "default", PrincipalID: "policy-author", Role: "admin"})
}

func twoPersonPending(t *testing.T, s *server, rec *httptest.ResponseRecorder, revision int64) {
	t.Helper()
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	var response map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, "pending_approval", response["status"])
	require.Regexp(t, "^[0-9a-f]{32}$", response["change_id"])
	doc, err := s.configSvc.Get(context.Background(), configsvc.ScopeSystem, policyChangesID)
	require.NoError(t, err)
	changes, ok := doc.Data[policyChangesKey].(map[string]any)
	require.True(t, ok)
	require.Len(t, changes, 1)
	data, err := json.Marshal(changes[response["change_id"]])
	require.NoError(t, err)
	var change policyChange
	require.NoError(t, json.Unmarshal(data, &change))
	require.Equal(t, response["change_id"], change.ID)
	require.Equal(t, "pending_approval", change.Status)
	require.Equal(t, "principal:policy-author", change.AuthorIdentity)
	require.Equal(t, "policy-author", change.ActorID)
	require.Equal(t, "admin", change.Role)
	require.Equal(t, revision, change.BaseRevision)
	require.NotEmpty(t, change.Bundles)
	require.NotEmpty(t, change.AuditEntry.Action)
	entries, err := s.loadPolicyAudit(context.Background())
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, "policy_change.propose", entries[0].Action)
	require.Equal(t, "policy_change", entries[0].ResourceType)
	require.Equal(t, change.ID, entries[0].ResourceID)
}

func TestTwoPersonPublishProfiles(t *testing.T) {
	for _, tc := range []struct {
		profile, setting string
		pending          bool
	}{{"production", "", true}, {"production", "off", false}, {"development", "on", true}, {"development", "", false}, {"development", "typo", true}} {
		t.Run(tc.profile+"/"+tc.setting, func(t *testing.T) {
			setPackSignatureProfile(t, tc.profile)
			t.Setenv("CORDUM_POLICY_CHANGE_APPROVAL", tc.setting)
			s, _, _ := newTestGateway(t)
			storeWriterSeed(t, s, map[string]any{"secops/test": storeWriterSigned(t, policyContent, false)})
			_, before, err := s.loadPolicyBundlesWithDoc(context.Background())
			require.NoError(t, err)
			rec := httptest.NewRecorder()
			s.handlePublishPolicyBundles(rec, twoPersonRequest(http.MethodPost, "/api/v1/policy/publish", `{}`))
			bundles, after, err := s.loadPolicyBundlesWithDoc(context.Background())
			require.NoError(t, err)
			if tc.pending {
				twoPersonPending(t, s, rec, before.Revision)
				require.Equal(t, before, after, "proposal must not write system/policy")
			} else {
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				require.Greater(t, after.Revision, before.Revision)
				require.True(t, policybundles.BundleEnabled(bundles["secops/test"].(map[string]any)))
				_, err = s.configSvc.Get(context.Background(), configsvc.ScopeSystem, policyChangesID)
				require.ErrorIs(t, err, redis.Nil)
			}
		})
	}
}

func TestTwoPersonBundlePut(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(map[bool]string{true: "enabled", false: "disabled-draft"}[enabled], func(t *testing.T) {
			setPackSignatureProfile(t, "development")
			t.Setenv("CORDUM_POLICY_CHANGE_APPROVAL", "on")
			s, _, _ := newTestGateway(t)
			storeWriterSeed(t, s, map[string]any{"secops/existing": storeWriterSigned(t, policyContent, true)})
			_, before, err := s.loadPolicyBundlesWithDoc(context.Background())
			require.NoError(t, err)
			id := "secops/draft"
			if enabled {
				id = "secops/existing"
			}
			body, err := json.Marshal(map[string]any{"content": policyContent + "\n# edited\n", "enabled": enabled})
			require.NoError(t, err)
			req := twoPersonRequest(http.MethodPut, "/api/v1/policy/bundles/"+id, string(body))
			req.SetPathValue("id", id)
			rec := httptest.NewRecorder()
			s.handlePutPolicyBundle(rec, req)
			bundles, after, err := s.loadPolicyBundlesWithDoc(context.Background())
			require.NoError(t, err)
			if enabled {
				twoPersonPending(t, s, rec, before.Revision)
				require.Equal(t, before, after)
			} else {
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				require.Greater(t, after.Revision, before.Revision)
				require.False(t, policybundles.BundleEnabled(bundles[id].(map[string]any)))
			}
		})
	}
}

func TestTwoPersonAuditFailureStoresNothing(t *testing.T) {
	setPackSignatureProfile(t, "development")
	t.Setenv("CORDUM_POLICY_CHANGE_APPROVAL", "on")
	s, mr, hooked, _ := auditPersistServer(t)
	storeWriterSeed(t, s, map[string]any{"secops/test": storeWriterSigned(t, policyContent, false)})
	before := auditPersistKeyspace(t, mr)
	hooked.AddHook(auditPersistHook{failKey: auditPersistWriteKey})
	rec := httptest.NewRecorder()
	s.handlePublishPolicyBundles(rec, twoPersonRequest(http.MethodPost, "/api/v1/policy/publish", `{}`))
	require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
	require.Equal(t, before, auditPersistKeyspace(t, mr), "neither pending record, policy nor audit may change")
}

func TestTwoPersonGenericConfigCannotForgeChange(t *testing.T) {
	s, mr, _, _ := auditPersistServer(t)
	doc := &configsvc.Document{Scope: configsvc.ScopeSystem, ScopeID: policyChangesID,
		Data: map[string]any{policyChangesKey: map[string]any{"id": map[string]any{"author_identity": "original"}}}}
	require.NoError(t, s.configSvc.Set(context.Background(), doc))
	before := auditPersistRaw(t, mr, "cfg:system:"+policyChangesID)
	body := `{"scope":"system","scope_id":"` + policyChangesID + `","data":{"changes":{"id":{"author_identity":"forged"}}}}`
	rec := httptest.NewRecorder()
	s.handleSetConfig(rec, twoPersonRequest(http.MethodPost, "/api/v1/config", body))
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "config.managed_key")
	require.Equal(t, before, auditPersistRaw(t, mr, "cfg:system:"+policyChangesID))
}

func TestTwoPersonNullPendingChangesStillPropose(t *testing.T) {
	setPackSignatureProfile(t, "development")
	t.Setenv("CORDUM_POLICY_CHANGE_APPROVAL", "on")
	s, _, _ := newTestGateway(t)
	storeWriterSeed(t, s, map[string]any{"secops/test": storeWriterSigned(t, policyContent, false)})
	body := `{"scope":"system","scope_id":"` + policyChangesID + `","data":{"changes":null}}`
	rec := httptest.NewRecorder()
	s.handleSetConfig(rec, twoPersonRequest(http.MethodPost, "/api/v1/config", body))
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	doc, err := s.configSvc.Get(context.Background(), configsvc.ScopeSystem, policyChangesID)
	require.NoError(t, err)
	require.Contains(t, doc.Data, policyChangesKey)
	require.Nil(t, doc.Data[policyChangesKey], "the managed-key guard stores the null")
	_, before, err := s.loadPolicyBundlesWithDoc(context.Background())
	require.NoError(t, err)
	rec = httptest.NewRecorder()
	s.handlePublishPolicyBundles(rec, twoPersonRequest(http.MethodPost, "/api/v1/policy/publish", `{}`))
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	var response map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	doc, err = s.configSvc.Get(context.Background(), configsvc.ScopeSystem, policyChangesID)
	require.NoError(t, err)
	require.Contains(t, doc.Data[policyChangesKey], response["change_id"])
	_, after, err := s.loadPolicyBundlesWithDoc(context.Background())
	require.NoError(t, err)
	require.Equal(t, before, after, "proposal must not write system/policy")
}

func TestTwoPersonCorruptPendingChangesRefused(t *testing.T) {
	t.Setenv("CORDUM_POLICY_CHANGE_APPROVAL", "on")
	s, mr, _, _ := auditPersistServer(t)
	storeWriterSeed(t, s, map[string]any{})
	require.NoError(t, s.configSvc.Set(context.Background(), &configsvc.Document{
		Scope: configsvc.ScopeSystem, ScopeID: policyChangesID, Data: map[string]any{policyChangesKey: "corrupt"}}))
	before := auditPersistKeyspace(t, mr)
	err := s.commitPolicyBundles(context.Background(), 1, map[string]any{"new": map[string]any{"enabled": true}}, auditPersistEntry("put"))
	require.ErrorContains(t, err, "invalid pending policy changes")
	require.Equal(t, before, auditPersistKeyspace(t, mr), "neither pending record, policy nor audit may change")
}

func TestTwoPersonSensitivity(t *testing.T) {
	before := map[string]any{"enabled": true, "content": policyContent}
	for _, tc := range []struct {
		key       string
		value     any
		sensitive bool
	}{{"content", "rules: []", true}, {"enabled", false, true}, {"_signature", "changed", true},
		{"installed_at", "later", true}, {"author", "new", false}, {"message", "new", false},
		{"updated_at", "later", false}, {"created_at", "later", false}} {
		t.Run(tc.key, func(t *testing.T) {
			after := maps.Clone(before)
			after[tc.key] = tc.value
			require.Equal(t, tc.sensitive, policyChangeSensitive(map[string]any{"id": before}, map[string]any{"id": after}))
		})
	}
	require.True(t, policyChangeSensitive(map[string]any{"id": before}, nil), "enabled deletion")
	require.True(t, policyChangeSensitive(nil, map[string]any{"id": map[string]any{"content": policyContent}}), "default-on insertion")
	require.False(t, policyChangeSensitive(nil, map[string]any{"id": map[string]any{"enabled": false}}), "disabled insertion")
}

func TestTwoPersonProposalRetryLeavesPolicyUnchanged(t *testing.T) {
	t.Setenv("CORDUM_POLICY_CHANGE_APPROVAL", "on")
	s, mr, hooked, plain := auditPersistServer(t)
	storeWriterSeed(t, s, map[string]any{})
	before := auditPersistRaw(t, mr, auditPersistPolicyKey)
	var fired atomic.Bool
	hooked.AddHook(auditPersistHook{getKey: auditPersistWriteKey, fired: &fired, afterGet: func() {
		require.NoError(t, configsvc.NewFromClient(plain).Set(context.Background(), &configsvc.Document{
			Scope: configsvc.ScopeSystem, ScopeID: policyChangesID, Data: map[string]any{policyChangesKey: map[string]any{"other": "retained"}},
		}))
	}})
	err := s.commitPolicyBundles(context.Background(), 1, map[string]any{"new": map[string]any{"enabled": true}}, auditPersistEntry("put"))
	var pending *policyChangePendingError
	require.ErrorAs(t, err, &pending)
	require.True(t, fired.Load())
	require.Equal(t, before, auditPersistRaw(t, mr, auditPersistPolicyKey))
	doc, err := s.configSvc.Get(context.Background(), configsvc.ScopeSystem, policyChangesID)
	require.NoError(t, err)
	changes := doc.Data[policyChangesKey].(map[string]any)
	require.Len(t, changes, 2)
	require.Equal(t, "retained", changes["other"])
	require.Contains(t, changes, pending.ChangeID)
	require.Equal(t, []string{"policy_change.propose"}, auditPersistActions(t, s))
}
