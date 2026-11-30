package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cordum/cordum/core/configsvc"
	"github.com/cordum/cordum/core/controlplane/gateway/auth"
	"github.com/cordum/cordum/core/controlplane/gateway/policybundles"
	"github.com/cordum/cordum/core/controlplane/scheduler"
	"github.com/cordum/cordum/core/controlplane/workercredentials"
	"github.com/cordum/cordum/core/infra/config"
	"github.com/cordum/cordum/core/infra/store"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

const adminAuditUserBody = `{"username":"audit-user","password":"Audit-Passw0rd!"}`

// adminAuditKeyStore records the secret of the last key it created.
type adminAuditKeyStore struct {
	*auth.RedisKeyStore
	raw   string
	calls int
}

func (k *adminAuditKeyStore) Create(ctx context.Context, key *auth.ManagedKey, rawSecret string) error {
	k.raw = rawSecret
	k.calls++
	return k.RedisKeyStore.Create(ctx, key, rawSecret)
}

func (k *adminAuditKeyStore) CreateChild(ctx context.Context, parentID string, key *auth.ManagedKey, rawSecret string) error {
	k.raw = rawSecret
	k.calls++
	return k.RedisKeyStore.CreateChild(ctx, parentID, key, rawSecret)
}

// adminAuditUsers gives s a Redis user store on plain.
func adminAuditUsers(t *testing.T, s *server, plain *redis.Client) *auth.RedisUserStore {
	t.Helper()
	provider := newBasicAuthForTest(t, map[string]string{
		"CORDUM_API_KEYS": `[{"key":"test-key","role":"admin","principal_id":"admin","tenant":"default"}]`,
	})
	users := auth.NewRedisUserStoreFromClient(plain)
	provider.SetUserStore(users)
	s.auth = provider
	return users
}

func adminAuditRequest(method, path, body string) *http.Request {
	return withAuth(httptest.NewRequest(method, path, strings.NewReader(body)),
		&auth.AuthContext{Tenant: "default", Role: "admin", PrincipalID: "admin"})
}

// adminAuditFail makes every policy audit append through hooked fail.
func adminAuditFail(t *testing.T, hooked *redis.Client) *storeWriterLogBuffer {
	t.Helper()
	hooked.AddHook(auditPersistHook{failKey: auditPersistLogKey})
	return storeWriterLogs(t)
}

func requireAuditNotStored(t *testing.T, rec *httptest.ResponseRecorder, logs *storeWriterLogBuffer, action, message string) {
	t.Helper()
	require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), message)
	require.Len(t, auditPersistErrors(logs, action), 1)
}

func TestAdminAudit_CreateUserAnswers500(t *testing.T) {
	s, _, hooked, plain := auditPersistServer(t)
	users := adminAuditUsers(t, s, plain)
	logs := adminAuditFail(t, hooked)
	rec := httptest.NewRecorder()
	s.handleCreateUser(rec, adminAuditRequest(http.MethodPost, "/api/v1/users", adminAuditUserBody))

	requireAuditNotStored(t, rec, logs, "create", "user created but its audit entry was not stored")
	_, err := users.GetByUsername(context.Background(), "audit-user", "default")
	require.NoError(t, err, "the user was created before its entry")
}

func TestKeyAuditAdmission(t *testing.T) {
	for _, child := range []bool{false, true} {
		for _, fail := range []bool{false, true} {
			t.Run(fmt.Sprintf("child=%t/fail=%t", child, fail), func(t *testing.T) {
				s, mr, hooked, plain := auditPersistServer(t)
				keys := &adminAuditKeyStore{RedisKeyStore: auth.NewRedisKeyStoreFromClient(plain)}
				s.keyStore = keys
				req := adminAuditRequest(http.MethodPost, "/api/v1/auth/keys", `{"name":"audit-key","scopes":["jobs:read"]}`)
				if child {
					parent := &auth.ManagedKey{Name: "parent", Tenant: "default", Scopes: []string{"jobs:read"}}
					raw, err := auth.GenerateRawKey()
					require.NoError(t, err)
					require.NoError(t, keys.RedisKeyStore.Create(context.Background(), parent, raw))
					ac := auth.FromRequest(req)
					ac.AuthSource, ac.KeyID, ac.APIKey = auth.AuthSourceAPIKey, parent.ID, raw
					ac.AllowCrossTenant = true
				}
				before := mr.Keys()
				sink := &recordingAuditSender{}
				s.auditExporter = sink
				if fail {
					adminAuditFail(t, hooked)
				}
				rec := httptest.NewRecorder()
				s.handleCreateKey(rec, req)
				if fail {
					require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
					require.Zero(t, keys.calls, "no create call, even one compensated by revoke")
					require.Equal(t, before, mr.Keys(), "no key or index created")
					require.NotContains(t, rec.Body.String(), "secret")
					require.Empty(t, sink.events)
					return
				}
				require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
				require.Equal(t, 1, keys.calls)
				key, err := keys.ValidateKey(context.Background(), keys.raw)
				require.NoError(t, err)
				entry := requireAdminEvidence(t, s, "create", "api_key", key.ID, keys.raw)
				require.Contains(t, entry.Message, "authorize create")
				require.Len(t, sink.events, 2)
			})
		}
	}
}

func TestAdminAudit_CreateUserStoresAndExportsEntry(t *testing.T) {
	s, _, _, plain := auditPersistServer(t)
	adminAuditUsers(t, s, plain)
	sink := &recordingAuditSender{}
	s.auditExporter = sink
	rec := httptest.NewRecorder()
	s.handleCreateUser(rec, adminAuditRequest(http.MethodPost, "/api/v1/users", adminAuditUserBody))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var created AuthUser
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))

	entries, err := s.loadPolicyAudit(context.Background())
	require.NoError(t, err)
	require.Len(t, entries, 1)
	entry := entries[0]
	require.Equal(t, policybundles.PolicyAuditEntry{
		ID: entry.ID, CreatedAt: entry.CreatedAt, Action: "create", ResourceType: "user",
		ResourceID: created.ID, ResourceName: "audit-user", Tenant: "default", ActorID: "admin", Role: "admin",
		Message: "create user audit-user",
	}, entry)
	require.Len(t, sink.events, 1)
	require.Equal(t, policybundles.AuditEntryToSIEM(entry, s.tenant), sink.events[0])
	api := httptest.NewRecorder()
	s.handleListPolicyAudit(api, adminAuditRequest(http.MethodGet, "/api/v1/policy/audit", ""))
	require.Equal(t, http.StatusOK, api.Code, api.Body.String())
	var response struct {
		Items []policybundles.PolicyAuditEntry `json:"items"`
	}
	require.NoError(t, json.Unmarshal(api.Body.Bytes(), &response))
	require.Equal(t, entries, response.Items)
}

func TestAdminAudit_CreatePoolAnswers500(t *testing.T) {
	s, _, hooked, _ := auditPersistServer(t)
	seedPoolConfig(t, s, map[string]any{"job.seed": "seed-pool"}, map[string]config.PoolConfig{"seed-pool": {}})
	logs := adminAuditFail(t, hooked)
	req := adminAuditRequest(http.MethodPut, "/api/v1/pools/audit-pool", `{"requires":["docker"]}`)
	req.SetPathValue("name", "audit-pool")
	rec := httptest.NewRecorder()
	s.handleCreatePool(rec, req)

	requireAuditNotStored(t, rec, logs, "create", "pool created but its audit entry was not stored")
}

func TestAdminAudit_DrainPoolStillDrains(t *testing.T) {
	s, _, hooked, _ := auditPersistServer(t)
	seedPoolConfig(t, s, map[string]any{"job.seed": "audit-pool"}, map[string]config.PoolConfig{
		"audit-pool": {Status: config.PoolStatusActive},
	})
	logs := adminAuditFail(t, hooked)
	req := adminAuditRequest(http.MethodPost, "/api/v1/pools/audit-pool/drain", `{"timeout_seconds":60}`)
	req.SetPathValue("name", "audit-pool")
	rec := httptest.NewRecorder()
	s.handleDrainPool(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Len(t, auditPersistErrors(logs, "drain"), 1)
	doc, err := s.configSvc.Get(context.Background(), configsvc.ScopeSystem, "default")
	require.NoError(t, err)
	_, poolMap, err := extractPoolsFromConfig(doc)
	require.NoError(t, err)
	require.Equal(t, config.PoolStatusDraining, poolMap["audit-pool"].EffectiveStatus())
}

func TestCredentialAuditAdmission(t *testing.T) {
	for _, rotate := range []bool{false, true} {
		for _, fail := range []bool{false, true} {
			t.Run(fmt.Sprintf("rotate=%t/fail=%t", rotate, fail), func(t *testing.T) {
				s, mr, hooked, plain := auditPersistServer(t)
				s.workerCredentialStore = workercredentials.NewService(configsvc.NewFromClient(plain))
				ctx := context.Background()
				action, status, oldToken := "create", http.StatusCreated, ""
				if rotate {
					old, err := s.workerCredentialStore.Create(ctx, workercredentials.IssueInput{TenantID: "default", WorkerID: "worker-audit", CreatedBy: "admin"})
					require.NoError(t, err)
					action, status, oldToken = "rotate", http.StatusOK, old.Token
				}
				before := auditPersistKeyspace(t, mr)
				sink, bus := &recordingAuditSender{}, &stubBus{}
				s.auditExporter, s.bus = sink, bus
				if fail {
					adminAuditFail(t, hooked)
				}
				rec := httptest.NewRecorder()
				s.handleCreateWorkerCredential(rec, adminAuditRequest(http.MethodPost, "/api/v1/workers/credentials", `{"worker_id":"worker-audit"}`))
				if fail {
					require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
					require.Equal(t, before, auditPersistKeyspace(t, mr), "record and indexes unchanged")
					require.NotContains(t, rec.Body.String(), "token")
					require.Empty(t, sink.events)
					require.Empty(t, bus.published)
					if rotate {
						_, ok, err := s.workerCredentialStore.Verify(ctx, "worker-audit", oldToken)
						require.NoError(t, err)
						require.True(t, ok, "old credential still verifies")
					}
					return
				}
				require.Equal(t, status, rec.Code, rec.Body.String())
				var issued issueWorkerCredentialResponse
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &issued))
				_, ok, err := s.workerCredentialStore.Verify(ctx, "worker-audit", issued.Token)
				require.NoError(t, err)
				require.True(t, ok)
				entry := requireAdminEvidence(t, s, action, "worker_credential", "worker-audit", issued.Token)
				require.Contains(t, entry.Message, "authorize "+action)
				require.Len(t, sink.events, 1)
			})
		}
	}
}

func requireAdminEvidence(t *testing.T, s *server, action, resource, id, secret string) policybundles.PolicyAuditEntry {
	t.Helper()
	entries, err := s.loadPolicyAudit(context.Background())
	require.NoError(t, err)
	require.Len(t, entries, 1)
	entry := entries[0]
	require.Equal(t, action, entry.Action)
	require.Equal(t, resource, entry.ResourceType)
	require.Equal(t, id, entry.ResourceID)
	require.Equal(t, "default", entry.Tenant)
	require.Equal(t, "admin", entry.ActorID)
	require.Equal(t, "admin", entry.Role)
	require.NotEmpty(t, entry.ID)
	if secret != "" {
		encoded, err := json.Marshal(entry)
		require.NoError(t, err)
		require.NotContains(t, string(encoded), secret)
	}
	return entry
}

func TestConfigAuditAdmission(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		for _, fail := range []bool{false, true} {
			t.Run(fmt.Sprintf("seeded=%t/fail=%t", seeded, fail), func(t *testing.T) {
				s, mr, hooked, plain := auditPersistServer(t)
				if seeded {
					require.NoError(t, configsvc.NewFromClient(plain).Set(context.Background(), &configsvc.Document{
						Scope: configsvc.ScopeSystem, ScopeID: "default", Data: map[string]any{"audit_probe": "before"},
					}))
				}
				before := auditPersistKeyspace(t, mr)
				sink, bus := &recordingAuditSender{}, &stubBus{}
				s.auditExporter, s.bus = sink, bus
				if fail {
					adminAuditFail(t, hooked)
				}
				rec := httptest.NewRecorder()
				s.handleSetConfig(rec, adminAuditRequest(http.MethodPost, "/api/v1/config", `{"audit_probe":"on"}`))
				if fail {
					require.Equal(t, before, auditPersistKeyspace(t, mr), "stored document including revision unchanged")
					require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
					require.Contains(t, rec.Body.String(), "config not set")
					require.Empty(t, bus.published)
					require.Empty(t, sink.events)
					return
				}
				require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
				doc, err := s.configSvc.Get(context.Background(), configsvc.ScopeSystem, "default")
				require.NoError(t, err)
				require.Equal(t, "on", doc.Data["audit_probe"])
				entry := requireAdminEvidence(t, s, "set", "config", "system/default", "")
				require.Contains(t, entry.Message, "authorize set")
				require.Len(t, sink.events, 1)
			})
		}
	}
}

func TestConfigAuditRetryPreservesEvidence(t *testing.T) {
	for _, id := range []string{"default", policybundles.PolicyAuditID} {
		t.Run(id, func(t *testing.T) {
			s, _, hooked, plain := auditPersistServer(t)
			var fired atomic.Bool
			hooked.AddHook(auditPersistHook{getKey: "cfg:system:" + id, fired: &fired, afterGet: func() {
				require.NoError(t, configsvc.NewFromClient(plain).SetWithRetry(context.Background(), configsvc.ScopeSystem, id, 3, func(doc *configsvc.Document) error {
					doc.Data["concurrent"] = "preserved"
					return nil
				}))
			}})
			rec := httptest.NewRecorder()
			s.handleSetConfig(rec, adminAuditRequest(http.MethodPost, "/api/v1/config", fmt.Sprintf(`{"scope":"system","scope_id":%q,"data":{"audit_probe":"on"}}`, id)))
			require.True(t, fired.Load())
			require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
			doc, err := s.configSvc.Get(context.Background(), configsvc.ScopeSystem, id)
			require.NoError(t, err)
			require.Equal(t, "on", doc.Data["audit_probe"])
			require.Equal(t, "preserved", doc.Data["concurrent"])
			entry := requireAdminEvidence(t, s, "set", "config", "system/"+id, "")
			require.Contains(t, entry.Message, "authorize set")
		})
	}
}

func TestConfigAuditHistoryIsManaged(t *testing.T) {
	s, _, _, _ := auditPersistServer(t)
	require.NoError(t, s.appendPolicyAudit(context.Background(), auditPersistEntry("prior")))
	rec := httptest.NewRecorder()
	s.handleSetConfig(rec, adminAuditRequest(http.MethodPost, "/api/v1/config",
		`{"scope":"system","scope_id":"policy_audit","data":{"entries":[]}}`))
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.ElementsMatch(t, []string{"prior", "config.set.rejected"}, auditPersistActions(t, s))
}

func TestConfigAuditRetryRechecksManagedField(t *testing.T) {
	s, _, hooked, plain := auditPersistServer(t)
	ctx := context.Background()
	svc := configsvc.NewFromClient(plain)
	require.NoError(t, svc.Set(ctx, &configsvc.Document{Scope: configsvc.ScopeSystem, ScopeID: "policy", Data: map[string]any{"bundles": map[string]any{}}}))
	var fired atomic.Bool
	hooked.AddHook(auditPersistHook{getKey: auditPersistPolicyKey, fired: &fired, afterGet: func() {
		require.NoError(t, svc.SetWithRetry(ctx, configsvc.ScopeSystem, "policy", 3, func(doc *configsvc.Document) error {
			doc.Data["bundles"] = map[string]any{"concurrent": true}
			return nil
		}))
	}})
	bus := &stubBus{}
	s.bus = bus
	rec := httptest.NewRecorder()
	s.handleSetConfig(rec, adminAuditRequest(http.MethodPost, "/", `{"scope":"system","scope_id":"policy","data":{"bundles":{},"audit_probe":"on"}}`))
	require.True(t, fired.Load())
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	doc, err := svc.Get(ctx, configsvc.ScopeSystem, "policy")
	require.NoError(t, err)
	require.Equal(t, map[string]any{"bundles": map[string]any{"concurrent": true}}, doc.Data)
	require.Empty(t, bus.published)
	require.ElementsMatch(t, []string{"set", "config.set.rejected"}, auditPersistActions(t, s))
}

func TestR12RevokeEvidence(t *testing.T) {
	for _, kind := range []string{"api_key", "worker_credential", "worker_session"} {
		for _, fail := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/fail=%t", kind, fail), func(t *testing.T) {
				s, _, hooked, plain := auditPersistServer(t)
				revoke, verify, id, secret := adminRevokeFixture(t, s, plain, kind)
				sink := &recordingAuditSender{}
				s.auditExporter = sink
				logs := storeWriterLogs(t)
				if fail {
					hooked.AddHook(auditPersistHook{failKey: auditPersistLogKey})
				}
				req := adminAuditRequest(http.MethodDelete, "/revoke", "")
				auth.FromRequest(req).AllowCrossTenant = true
				req.SetPathValue("id", id)
				req.SetPathValue("worker_id", id)
				rec := httptest.NewRecorder()
				revoke(rec, req)
				verify()
				status, exports := http.StatusNoContent, 0
				if kind == "api_key" {
					exports = 1
				}
				if kind == "worker_session" {
					status, exports = http.StatusOK, 2
				}
				require.Equal(t, status, rec.Code, rec.Body.String())
				require.NotContains(t, rec.Body.String(), secret)
				if fail {
					require.Equal(t, "unavailable", rec.Result().Header.Get("Cordum-Audit-Status"))
					require.Len(t, auditPersistErrors(logs, "revoke"), 1)
					require.Empty(t, auditPersistActions(t, s))
				} else {
					require.Empty(t, rec.Result().Header.Get("Cordum-Audit-Status"))
					requireAdminEvidence(t, s, "revoke", kind, id, secret)
					exports++
				}
				require.Len(t, sink.events, exports)
			})
		}
	}
}

func adminRevokeFixture(t *testing.T, s *server, plain *redis.Client, kind string) (http.HandlerFunc, func(), string, string) {
	t.Helper()
	ctx := context.Background()
	if kind == "api_key" {
		keys := auth.NewRedisKeyStoreFromClient(plain)
		s.keyStore = keys
		raw, err := auth.GenerateRawKey()
		require.NoError(t, err)
		key := &auth.ManagedKey{Name: "audit-revoke", Tenant: "default", Scopes: []string{}, CreatedAt: time.Now().UTC()}
		require.NoError(t, keys.Create(ctx, key, raw))
		return s.handleRevokeKey, func() {
			_, err := keys.ValidateKey(ctx, raw)
			require.ErrorIs(t, err, auth.ErrInvalidKey)
		}, key.ID, raw
	}
	issuer := wireSessionIssuer(t, s)
	token, _, err := issuer.Issue(ctx, "worker-audit", "default", "v1")
	require.NoError(t, err)
	verify := func() {
		_, err := issuer.Verify(ctx, token, true)
		require.ErrorIs(t, err, scheduler.ErrSessionTokenRevoked)
	}
	if kind == "worker_session" {
		return s.handleRevokeWorkerSession, verify, "worker-audit", token
	}
	issued, err := s.workerCredentialStore.Create(ctx, workercredentials.IssueInput{TenantID: "default", WorkerID: "worker-audit", CreatedBy: "admin"})
	require.NoError(t, err)
	return s.handleDeleteWorkerCredential, func() {
		verify()
		_, ok, err := s.workerCredentialStore.Verify(ctx, "worker-audit", issued.Token)
		require.NoError(t, err)
		require.False(t, ok)
	}, "worker-audit", issued.Token
}

func TestR12AdmissionIsNotSuccess(t *testing.T) {
	for _, kind := range []string{"api_key", "config"} {
		for _, canceled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/canceled=%t", kind, canceled), func(t *testing.T) {
				s, mr, hooked, plain := auditPersistServer(t)
				s.keyStore = auth.NewRedisKeyStoreFromClient(plain)
				sink, bus := &recordingAuditSender{}, &stubBus{}
				s.auditExporter, s.bus = sink, bus
				ctx, cancel := context.WithCancel(adminAuditRequest(http.MethodPost, "/", "").Context())
				defer cancel()
				if canceled {
					var fired atomic.Bool
					hooked.AddHook(auditPersistHook{getKey: auditPersistLogKey, fired: &fired, afterGet: cancel})
				} else {
					plain.AddHook(auditPersistHook{failKey: "apikey:tenant:default"})
					hooked.AddHook(auditPersistHook{failKey: "cfg:system:default"})
				}
				rec := httptest.NewRecorder()
				if kind == "api_key" {
					s.handleCreateKey(rec, adminAuditRequest(http.MethodPost, "/", `{"name":"audit-key"}`).WithContext(ctx))
				} else {
					s.handleSetConfig(rec, adminAuditRequest(http.MethodPost, "/", `{"audit_probe":"on"}`).WithContext(ctx))
				}
				require.GreaterOrEqual(t, rec.Code, 400, rec.Body.String())
				require.ElementsMatch(t, []string{auditPersistLogKey}, mr.Keys(), "only admission, never the requested mutation")
				require.NotContains(t, rec.Body.String(), "secret")
				require.Empty(t, bus.published)
				require.Len(t, sink.events, 1, "no success notification")
				require.Contains(t, sink.events[0].Reason, "authorize ")
				entries, err := s.loadPolicyAudit(context.Background())
				require.NoError(t, err)
				require.Len(t, entries, 1)
				require.Contains(t, entries[0].Message, "authorize ")
			})
		}
	}
}

func TestKeyAuditStoreUnavailable(t *testing.T) {
	s, mr, hooked, plain := auditPersistServer(t)
	keys := &adminAuditKeyStore{RedisKeyStore: auth.NewRedisKeyStoreFromClient(plain)}
	s.keyStore = keys
	require.NoError(t, hooked.Close())
	rec := httptest.NewRecorder()
	s.handleCreateKey(rec, adminAuditRequest(http.MethodPost, "/", `{"name":"audit-key"}`))
	require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
	require.Zero(t, keys.calls)
	require.Empty(t, mr.Keys())
}

func TestKeyAuditDeniedChildIsNotIssued(t *testing.T) {
	f := newEdgeScopeFixture(t)
	parent, req := managedRoleAuthenticatedMint(t, f)
	f.s.keyStore = replicaRevokeStore{RedisKeyStore: f.keys, replica: auth.NewRedisKeyStoreFromClient(replicaRedisClient(t, f)), parentID: parent.ID}
	sink := &recordingAuditSender{}
	f.s.auditExporter = sink
	rec := httptest.NewRecorder()
	f.s.handleCreateKey(rec, req)
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	assertOnlyKey(t, f, parent.ID)
	require.NotContains(t, rec.Body.String(), "secret")
	require.Len(t, sink.events, 1)
	require.Contains(t, sink.events[0].Reason, "authorize create")
	entries, err := f.s.loadPolicyAudit(context.Background())
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0].Message, "authorize create")
}

func TestConfigAuditTargetTenant(t *testing.T) {
	for _, tc := range []struct {
		name, body, header, want string
		crossTenant              bool
	}{
		{"cross-tenant caller names target", `{"scope":"team","scope_id":"team-audit","data":{"audit_probe":"on"}}`, "target", "target", true},
		{"tenant-scoped caller cannot name another", `{"scope":"system","scope_id":"audit-probe","data":{"audit_probe":"on"}}`, "other", "default", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _, _, _ := auditPersistServer(t)
			s.auth = &auth.BasicAuthProvider{}
			req := adminAuditRequest(http.MethodPost, "/", tc.body)
			req.Header.Set("X-Tenant-ID", tc.header)
			auth.FromRequest(req).AllowCrossTenant = tc.crossTenant
			rec := httptest.NewRecorder()
			s.handleSetConfig(rec, req)
			require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
			entries, err := s.loadPolicyAudit(context.Background())
			require.NoError(t, err)
			require.Len(t, entries, 1)
			require.Equal(t, tc.want, entries[0].Tenant)
		})
	}
}

func TestAdminAudit_CreateAgentAnswers500(t *testing.T) {
	s, _, hooked, _ := auditPersistServer(t)
	enableAgentIdentityEntitlement(t, s)
	logs := adminAuditFail(t, hooked)
	rec := httptest.NewRecorder()
	s.handleCreateAgent(rec, adminAuditRequest(http.MethodPost, "/api/v1/agents", `{"name":"audit-agent","owner":"team","risk_tier":"high"}`))

	requireAuditNotStored(t, rec, logs, "create", "agent identity created but its audit entry was not stored")
}

func TestAdminAudit_DeleteAgentStillRevokes(t *testing.T) {
	s, _, hooked, _ := auditPersistServer(t)
	enableAgentIdentityEntitlement(t, s)
	ctx := context.Background()
	agent, err := s.agentIdentityStore.Create(ctx, store.AgentIdentity{Name: "audit-agent", TenantID: "default", Owner: "team", RiskTier: "high"})
	require.NoError(t, err)
	logs := adminAuditFail(t, hooked)
	req := adminAuditRequest(http.MethodDelete, "/api/v1/agents/"+agent.ID, "")
	req.SetPathValue("id", agent.ID)
	rec := httptest.NewRecorder()
	s.handleDeleteAgent(rec, req)

	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	require.Len(t, auditPersistErrors(logs, "revoke"), 1)
	revoked, err := s.agentIdentityStore.Get(ctx, "default", agent.ID)
	require.NoError(t, err)
	require.Equal(t, "active", agent.Status)
	require.Equal(t, "revoked", revoked.Status)
}
