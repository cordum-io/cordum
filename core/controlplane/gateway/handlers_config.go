package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/cordum/cordum/core/auth/servicetoken"
	"github.com/cordum/cordum/core/configsvc"
	"github.com/cordum/cordum/core/controlplane/gateway/auth"
	"github.com/cordum/cordum/core/controlplane/gateway/packs"
	"github.com/cordum/cordum/core/controlplane/gateway/policybundles"
	"github.com/cordum/cordum/core/infra/schema"
	"github.com/cordum/cordum/core/licensing"
	capsdk "github.com/cordum/cordum/core/protocol/capsdk"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Config handlers

var errManagedConfigKey = errors.New("config.managed_key")

func managedConfigKey(scope configsvc.Scope, scopeID string) string {
	if scope != configsvc.ScopeSystem {
		return ""
	}
	switch scopeID {
	case packs.PolicyConfigID:
		return packs.PolicyConfigKey
	case packs.PackRegistryID:
		return "installed"
	case policyChangesID:
		return policyChangesKey
	case policybundles.PolicyAuditID:
		return policybundles.PolicyAuditKey
	default:
		return ""
	}
}

// knownConfigScope reports whether scope is one the config API reads and writes.
func knownConfigScope(scope configsvc.Scope) bool {
	switch scope {
	case configsvc.ScopeSystem, configsvc.ScopeOrg, configsvc.ScopeTeam, configsvc.ScopeWorkflow, configsvc.ScopeStep:
		return true
	default:
		return false
	}
}

func sameConfigJSON(a, b any) bool {
	var canonical [2][]byte
	for i, value := range []any{a, b} {
		data, err := json.Marshal(value)
		if err != nil {
			return false
		}
		var decoded any
		if err := json.Unmarshal(data, &decoded); err != nil {
			return false
		}
		canonical[i], err = json.Marshal(decoded)
		if err != nil {
			return false
		}
	}
	return bytes.Equal(canonical[0], canonical[1])
}

func (s *server) configScopeID(r *http.Request, scope configsvc.Scope, scopeID string) (string, error) {
	switch scope {
	case configsvc.ScopeOrg:
		return s.resolveTenant(r, scopeID)
	case configsvc.ScopeTeam, configsvc.ScopeWorkflow, configsvc.ScopeStep:
		tenant, err := s.resolveTenant(r, "")
		if err != nil {
			return "", err
		}
		return configsvc.TenantScopeID(scope, tenant, scopeID), nil
	default:
		return scopeID, nil
	}
}

func (s *server) handleSetConfig(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermConfigWrite, []string{"admin"}, s.configSvc) {
		return
	}

	// Decode raw JSON to detect wrapped vs flat format.
	var raw map[string]any
	if err := decodeJSONBody(w, r, &raw); err != nil {
		writeJSONDecodeError(w, err, "invalid json")
		return
	}

	var scopeStr, scopeID string
	var data map[string]any
	var meta map[string]string

	// If body has "scope" as a string, treat as wrapped Document request (backward compat).
	if sc, ok := raw["scope"].(string); ok && sc != "" {
		if !knownConfigScope(configsvc.Scope(sc)) {
			writeJSONError(w, http.StatusBadRequest, errorCodeConfigRequestInvalid, "invalid scope")
			return
		}
		scopeStr = sc
		if sid, ok := raw["scope_id"].(string); ok {
			scopeID = sid
		}
		if d, ok := raw["data"].(map[string]any); ok {
			data = d
		}
		if m, ok := raw["meta"].(map[string]any); ok {
			meta = make(map[string]string, len(m))
			for k, v := range m {
				if vs, ok := v.(string); ok {
					meta[k] = vs
				}
			}
		}
	} else {
		// Flat config patch from dashboard — auto-wrap as system/default.
		scopeStr = string(configsvc.ScopeSystem)
		scopeID = "default"
		data = raw
	}

	scope := configsvc.Scope(scopeStr)
	scopeID, err := s.configScopeID(r, scope, scopeID)
	if err != nil {
		writeJSONError(w, http.StatusForbidden, errorCodeConfigKeyForbidden, "tenant access denied")
		return
	}
	if scope == configsvc.ScopeSystem && (scopeID == "" || scopeID == "default") {
		if _, hasBundles := data[packs.PolicyConfigKey]; hasBundles {
			writeJSONError(w, http.StatusBadRequest, errorCodeConfigKeyForbidden, "bundles must be written to system/policy scope, not system/default")
			return
		}
	}
	// Name the target tenant only when the caller may act for it; on a denial
	// storePolicyAudit attributes the caller's own tenant.
	tenant, err := s.resolveTenant(r, "")
	if err != nil {
		tenant = ""
	}
	admitted := false
	var auditErr error
	err = s.configSvc.SetWithRetry(r.Context(), scope, scopeID, 3, func(doc *configsvc.Document) error {
		// Compare against the revision being replaced, including on CAS retries.
		if key := managedConfigKey(scope, scopeID); key != "" {
			if value, present := data[key]; present && !sameConfigJSON(value, doc.Data[key]) {
				return errManagedConfigKey
			}
		}
		// A CAS retry revalidates managed fields but never repeats admission.
		if !admitted {
			auditErr = s.appendPolicyAudit(r.Context(), policybundles.PolicyAuditEntry{
				Action: "set", ResourceType: "config", ResourceID: scopeStr + "/" + scopeID, ResourceName: scopeStr,
				Tenant: tenant, ActorID: policybundles.PolicyActorID(r), Role: policybundles.PolicyRole(r),
				Message: "authorize set config " + scopeStr + "/" + scopeID,
			})
			if auditErr != nil {
				return auditErr
			}
			admitted = true
		}
		for k, v := range data {
			doc.Data[k] = v
		}
		for k, v := range meta {
			if doc.Meta == nil {
				doc.Meta = map[string]string{}
			}
			doc.Meta[k] = v
		}
		return nil
	})
	if err != nil {
		if auditErr != nil {
			writeErrorJSON(w, http.StatusInternalServerError, "config not set: its audit entry was not stored")
		} else if errors.Is(err, errManagedConfigKey) {
			msg := "system/policy bundles are written only by the policy bundle and pack APIs"
			switch scopeID {
			case packs.PackRegistryID:
				msg = "system/packs installed is written only by the pack install and uninstall APIs"
			case policybundles.PolicyAuditID:
				msg = "system/policy_audit entries are written only by the audit append API"
			case policyChangesID:
				msg = "pending policy changes are written only by the policy change API"
			}
			slog.Warn("config managed key refused", "scope", scopeStr, "scope_id", scopeID, "key", managedConfigKey(scope, scopeID), "actor", policybundles.PolicyActorID(r))
			// Refusal record: the answer is already non-2xx, so a lost entry is only logged (ERROR).
			s.appendAuditEntryNamed(r.Context(), "config.set.rejected", "config", scopeStr+"/"+scopeID, scopeStr, policybundles.PolicyActorID(r), policybundles.PolicyRole(r), msg)
			writeJSONError(w, http.StatusBadRequest, errorCodeConfigKeyForbidden, "config.managed_key: "+msg)
		} else if errors.Is(err, configsvc.ErrTenantMismatch) {
			writeJSONError(w, http.StatusForbidden, errorCodeConfigKeyForbidden, "tenant access denied")
		} else if errors.Is(err, configsvc.ErrRevisionConflict) {
			writeJSONError(w, http.StatusConflict, errorCodeConfigVersionConflict, "config update conflict — retry")
		} else {
			slog.Error("config set failed", "error", err, "scope", scopeStr, "scope_id", scopeID)
			writeJSONError(w, http.StatusBadRequest, errorCodeConfigSchemaViolation, "config update failed")
		}
		return
	}

	// Broadcast config-changed notification so all replicas reload immediately.
	s.publishConfigChanged(scopeStr, scopeID)

	if mcpConfigTouched(data) {
		s.reloadMCPConfig(r.Context())
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndRole(w, r, nil, s.configSvc) {
		return
	}
	scope := strings.TrimSpace(r.URL.Query().Get("scope"))
	if scope == "" {
		scope = string(configsvc.ScopeSystem)
	}
	// Reject unknown scopes before any data access.
	if !knownConfigScope(configsvc.Scope(scope)) {
		writeJSONError(w, http.StatusBadRequest, errorCodeConfigRequestInvalid, "invalid scope")
		return
	}
	scopeID := strings.TrimSpace(r.URL.Query().Get("scope_id"))
	if scope == string(configsvc.ScopeSystem) && scopeID == "" {
		scopeID = "default"
	}
	// System config requires admin; all other scopes require at least operator.
	if configsvc.Scope(scope) == configsvc.ScopeSystem {
		if !s.requirePermissionOrRole(w, r, auth.PermConfigRead, "admin") {
			return
		}
	} else {
		if !s.requirePermissionOrRole(w, r, auth.PermConfigRead, "admin", "operator") {
			return
		}
	}
	scopeID, err := s.configScopeID(r, configsvc.Scope(scope), scopeID)
	if err != nil {
		writeJSONError(w, http.StatusForbidden, errorCodeConfigKeyForbidden, "tenant access denied")
		return
	}
	doc, err := s.configSvc.Get(r.Context(), configsvc.Scope(scope), scopeID)
	if err != nil {
		if errors.Is(err, redis.Nil) {
			// System/default config missing on clean install — return empty config
			// so the dashboard can bootstrap without error storms.
			if scope == string(configsvc.ScopeSystem) && scopeID == "default" {
				w.Header().Set("Content-Type", "application/json")
				writeJSON(w, map[string]any{})
				return
			}
			writeJSONError(w, http.StatusNotFound, errorCodeConfigNotFound, "config not found")
			return
		}
		slog.Error("config get failed", "error", err, "scope", scope, "scope_id", scopeID) // #nosec -- values are validated and used for diagnostics.
		writeErrorJSON(w, http.StatusInternalServerError, "internal error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	// Return full Document envelope if explicitly requested (backward compat).
	if r.URL.Query().Get("envelope") == "true" {
		writeJSON(w, doc)
		return
	}
	// Default: return flat data for dashboard compatibility.
	data := doc.Data
	if data == nil {
		data = map[string]any{}
	}
	writeJSON(w, data)
}

func (s *server) handleGetEffectiveConfig(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermConfigRead, []string{"admin", "operator"}, s.configSvc) {
		return
	}
	orgID, err := s.resolveTenant(r, r.URL.Query().Get("org_id"))
	if err != nil {
		writeJSONError(w, http.StatusForbidden, errorCodeConfigKeyForbidden, "tenant access denied")
		return
	}
	teamID := r.URL.Query().Get("team_id")
	wfID := r.URL.Query().Get("workflow_id")
	stepID := r.URL.Query().Get("step_id")

	snap, err := s.configSvc.EffectiveSnapshot(r.Context(), orgID, teamID, wfID, stepID)
	if err != nil {
		slog.Error("effective config snapshot failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "internal error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if snap == nil {
		writeJSON(w, map[string]any{})
		return
	}
	writeJSON(w, snap)
}

// publishConfigChanged publishes a lightweight NATS notification after a config
// write so that all replicas (gateway, scheduler, workflow-engine) can reload
// immediately instead of waiting for the 30s poll. Fire-and-forget: a publish
// failure is logged but does not fail the config write.
func (s *server) publishConfigChanged(scope, scopeID string) {
	if s.bus == nil {
		return
	}
	packet := &pb.BusPacket{
		TraceId:         uuid.New().String(),
		SenderId:        servicetoken.IdentityGateway,
		CreatedAt:       timestamppb.Now(),
		ProtocolVersion: capsdk.DefaultProtocolVersion,
		Payload: &pb.BusPacket_Alert{
			Alert: &pb.SystemAlert{
				Level:           "INFO",
				Severity:        pb.AlertSeverity_ALERT_SEVERITY_INFO,
				Message:         "config changed",
				Component:       "api-gateway",
				SourceComponent: "api-gateway",
				Details: map[string]string{
					"scope":      scope,
					"scope_id":   scopeID,
					"changed_at": time.Now().UTC().Format(time.RFC3339),
				},
			},
		},
	}
	if !s.authorizeConfigChanged(packet) {
		return
	}
	if err := s.bus.Publish(capsdk.SubjectConfigChanged, packet); err != nil {
		slog.Warn("config change notification publish failed", "error", err)
	}
}

// Schema handlers
type schemaRegisterRequest struct {
	ID     string         `json:"id"`
	Schema map[string]any `json:"schema"`
}

func (s *server) handleRegisterSchema(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermSchemasWrite, []string{"admin"}, s.schemaRegistry) {
		return
	}
	var req schemaRegisterRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeJSONDecodeError(w, err, "invalid json")
		return
	}
	if strings.TrimSpace(req.ID) == "" {
		writeJSONError(w, http.StatusBadRequest, errorCodeConfigSchemaViolation, "schema id required")
		return
	}
	if err := schema.CheckID(req.ID); err != nil {
		writeJSONError(w, http.StatusBadRequest, errorCodeConfigSchemaViolation, "invalid schema id")
		return
	}
	data, err := json.Marshal(req.Schema)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, errorCodeConfigSchemaViolation, "invalid schema")
		return
	}
	_, err = s.schemaRegistry.Get(r.Context(), req.ID)
	schemaExists := err == nil
	if err != nil && !errors.Is(err, redis.Nil) {
		writeInternalError(w, r, "schema lookup", err)
		return
	}
	if !s.schemaRegisterScope(w, r, req.ID, schemaExists) {
		return
	}
	if !schemaExists && !s.schemaCountAllows(w, r) {
		return
	}
	if tenant, bound := s.schemaTenantScope(r); bound {
		err = s.schemaRegistry.RegisterOwned(r.Context(), req.ID, tenant, data)
	} else {
		err = s.schemaRegistry.Register(r.Context(), req.ID, data)
	}
	if err != nil {
		if errors.Is(err, schema.ErrIDNotAvailable) {
			writeJSONError(w, http.StatusForbidden, errorCodeConfigSchemaViolation, "schema id not available")
			return
		}
		writeJSONError(w, http.StatusBadRequest, errorCodeConfigSchemaViolation, err.Error())
		return
	}
	if err := s.appendNamedAuditEntry(r.Context(), "register", "schema", req.ID, req.ID, policybundles.PolicyActorID(r), policybundles.PolicyRole(r), "register schema "+req.ID); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "schema registered but its audit entry was not stored")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleListSchemas(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermSchemasRead, []string{"admin", "operator", "viewer"}, s.schemaRegistry) {
		return
	}
	limit, _ := parsePagination(r, 100)
	tenant, bound := s.schemaTenantScope(r)
	fetch := limit
	if bound {
		fetch = schemaIndexCap
	}
	ids, err := s.schemaRegistry.List(r.Context(), fetch)
	if err != nil {
		slog.Error("schema list failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "internal error")
		return
	}
	if bound {
		if ids, err = s.visibleSchemaIDs(r, ids, tenant, limit); err != nil {
			writeInternalError(w, r, "schema owner lookup", err)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, map[string]any{"schemas": ids})
}

func (s *server) handleGetSchema(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermSchemasRead, []string{"admin", "operator", "viewer"}, s.schemaRegistry) {
		return
	}
	id := r.PathValue("id")
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, errorCodeConfigSchemaViolation, "schema id required")
		return
	}
	if err := schema.CheckID(id); err != nil {
		writeJSONError(w, http.StatusBadRequest, errorCodeConfigSchemaViolation, "invalid schema id")
		return
	}
	tenant, bound := s.schemaTenantScope(r)
	if bound {
		owner, err := s.schemaRegistry.Owner(r.Context(), id)
		if err != nil {
			writeInternalError(w, r, "schema owner lookup", err)
			return
		}
		if owner != "" && owner != tenant {
			writeJSONError(w, http.StatusNotFound, errorCodeConfigSchemaNotFound, "schema not found")
			return
		}
	}
	var data []byte
	var err error
	if bound {
		data, err = s.schemaRegistry.GetOwned(r.Context(), id, tenant)
	} else {
		data, err = s.schemaRegistry.Get(r.Context(), id)
	}
	if err != nil {
		if errors.Is(err, redis.Nil) {
			writeJSONError(w, http.StatusNotFound, errorCodeConfigSchemaNotFound, "schema not found")
			return
		}
		slog.Error("schema get failed", "error", err, "id", id) // #nosec -- id is validated and used for diagnostics.
		writeErrorJSON(w, http.StatusInternalServerError, "internal error")
		return
	}
	var payload any
	if err := json.Unmarshal(data, &payload); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "failed to decode schema")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, map[string]any{"id": id, "schema": payload})
}

func (s *server) handleDeleteSchema(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermSchemasWrite, []string{"admin"}, s.schemaRegistry) {
		return
	}
	id := r.PathValue("id")
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, errorCodeConfigSchemaViolation, "schema id required")
		return
	}
	if err := schema.CheckID(id); err != nil {
		writeJSONError(w, http.StatusBadRequest, errorCodeConfigSchemaViolation, "invalid schema id")
		return
	}
	tenant, bound := s.schemaTenantScope(r)
	if bound && !s.schemaDeleteAllowed(w, r, id, tenant) {
		return
	}
	var err error
	if bound {
		err = s.schemaRegistry.DeleteOwned(r.Context(), id, tenant)
	} else {
		err = s.schemaRegistry.Delete(r.Context(), id)
	}
	if err != nil {
		if errors.Is(err, redis.Nil) {
			writeJSONError(w, http.StatusNotFound, errorCodeConfigSchemaNotFound, "schema not found")
			return
		}
		if errors.Is(err, schema.ErrIDNotAvailable) {
			writeJSONError(w, http.StatusForbidden, errorCodeConfigSchemaViolation, "schema id not available")
			return
		}
		slog.Error("schema delete failed", "error", err, "id", id) // #nosec -- id is validated and used for diagnostics.
		writeErrorJSON(w, http.StatusInternalServerError, "internal error")
		return
	}
	if err := s.appendNamedAuditEntry(r.Context(), "delete", "schema", id, id, policybundles.PolicyActorID(r), policybundles.PolicyRole(r), "delete schema "+id); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "schema deleted but its audit entry was not stored")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// schemaIndexCap matches the schema registry's index cap, so a bound list
// filters every indexed id before the request limit applies.
const schemaIndexCap = 500

// schemaTenantScope returns the caller's tenant and whether schema owner
// checks apply. Callers with cross-tenant access, and every request when auth
// is off, are not bound. A bound caller with an empty tenant owns nothing.
func (s *server) schemaTenantScope(r *http.Request) (string, bool) {
	ac := auth.FromRequest(r)
	if s.auth == nil || (ac != nil && ac.AllowCrossTenant) {
		return "", false
	}
	if ac == nil {
		return "", true
	}
	return strings.TrimSpace(ac.Tenant), true
}

// schemaRegisterScope decides a register before any write and returns false
// after writing a refusal.
func (s *server) schemaRegisterScope(w http.ResponseWriter, r *http.Request, id string, exists bool) bool {
	tenant, bound := s.schemaTenantScope(r)
	if !bound {
		return true
	}
	owner, err := s.schemaRegistry.Owner(r.Context(), id)
	if err != nil {
		writeInternalError(w, r, "schema owner lookup", err)
		return false
	}
	switch {
	case owner != "" && owner == tenant:
		return true
	case owner == "" && !exists && tenant != "":
		return true
	}
	writeJSONError(w, http.StatusForbidden, errorCodeConfigSchemaViolation, "schema id not available")
	return false
}

// schemaCountAllows writes the refusal and returns false when one more schema
// would pass the entitled schema count.
func (s *server) schemaCountAllows(w http.ResponseWriter, r *http.Request) bool {
	count, err := s.schemaCount(r.Context())
	if err != nil {
		writeInternalError(w, r, "schema count", err)
		return false
	}
	if limitErr := licensing.CheckSchemaCount(int64(count+1), s.currentEntitlements()); limitErr != nil {
		writeTierLimitJSON(w, limitErr)
		return false
	}
	return true
}

// visibleSchemaIDs keeps platform ids and the tenant's own, up to limit.
func (s *server) visibleSchemaIDs(r *http.Request, ids []string, tenant string, limit int64) ([]string, error) {
	valid := make([]string, 0, len(ids))
	for _, id := range ids {
		if schema.CheckID(id) == nil {
			valid = append(valid, id)
		}
	}
	ids = valid
	shown, err := s.schemaRegistry.VisibleTo(r.Context(), ids, tenant)
	if err != nil {
		return nil, err
	}
	visible := make([]string, 0, len(ids))
	for i, id := range ids {
		if int64(len(visible)) >= limit {
			break
		}
		if shown[i] {
			visible = append(visible, id)
		}
	}
	return visible, nil
}

// schemaDeleteAllowed refuses another tenant's id with 404, as an absent id
// answers. Every other answer comes from DeleteOwned's owner-checked step, so
// it reflects the owner and document at one moment.
func (s *server) schemaDeleteAllowed(w http.ResponseWriter, r *http.Request, id, tenant string) bool {
	owner, err := s.schemaRegistry.Owner(r.Context(), id)
	if err != nil {
		writeInternalError(w, r, "schema owner lookup", err)
		return false
	}
	if owner != "" && owner != tenant {
		writeJSONError(w, http.StatusNotFound, errorCodeConfigSchemaNotFound, "schema not found")
		return false
	}
	return true
}

// Resource lock handlers
