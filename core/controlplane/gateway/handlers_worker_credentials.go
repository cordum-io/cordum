package gateway

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/cordum/cordum/core/controlplane/gateway/auth"
	"github.com/cordum/cordum/core/controlplane/gateway/policybundles"
	"github.com/cordum/cordum/core/controlplane/gateway/pools"
	"github.com/cordum/cordum/core/controlplane/workercredentials"
	"github.com/cordum/cordum/core/licensing"
)

type createWorkerCredentialRequest struct {
	WorkerID          string   `json:"worker_id"`
	AllowedPools      []string `json:"allowed_pools"`
	AllowedTopics     []string `json:"allowed_topics"`
	AgentID           string   `json:"agent_id,omitempty"`
	ProofKeyID        string   `json:"proof_key_id,omitempty"`
	ProofAlgorithm    string   `json:"proof_algorithm,omitempty"`
	ProofPublicKeyPEM string   `json:"proof_public_key_pem,omitempty"`
}

type workerCredentialResponse struct {
	WorkerID       string   `json:"worker_id"`
	TenantID       string   `json:"tenant_id,omitempty"`
	AllowedPools   []string `json:"allowed_pools,omitempty"`
	AllowedTopics  []string `json:"allowed_topics,omitempty"`
	PackID         string   `json:"pack_id,omitempty"`
	AgentID        string   `json:"agent_id,omitempty"`
	ProofKeyID     string   `json:"proof_key_id,omitempty"`
	ProofAlgorithm string   `json:"proof_algorithm,omitempty"`
	CreatedBy      string   `json:"created_by"`
	CreatedAt      string   `json:"created_at"`
	RevokedAt      string   `json:"revoked_at,omitempty"`
}

type issueWorkerCredentialResponse struct {
	workerCredentialResponse
	Token string `json:"token"`
}

const (
	maxCredentialArrayItems  = 100
	maxCredentialArrayString = 128
)

func writeWorkerCredentialAccessError(w http.ResponseWriter, status int, err error) {
	code := errorCodeWorkerCredBindingInvalid
	if errors.Is(err, ErrPoolNotFound) {
		code = errorCodePoolNotFound
	} else if errors.Is(err, ErrTopicNotFound) {
		code = errorCodeTopicNotFound
	}
	writeJSONError(w, status, code, err.Error())
}

func (s *server) workerCredentialTenant(w http.ResponseWriter, r *http.Request) (string, bool) {
	tenant, err := s.resolveTenant(r, "")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, errorCodeAuthRequestInvalid, "tenant required")
		return "", false
	}
	return tenant, true
}

func (s *server) handleListWorkerCredentials(w http.ResponseWriter, r *http.Request) {
	if !s.requirePermissionOrRole(w, r, auth.PermWorkerCredentialsRead, "admin") {
		return
	}
	if s.workerCredentialStore == nil {
		writeErrorJSON(w, http.StatusServiceUnavailable, "worker credential store unavailable")
		return
	}
	tenant, ok := s.workerCredentialTenant(w, r)
	if !ok {
		return
	}

	records, err := s.workerCredentialStore.List(r.Context(), tenant)
	if err != nil {
		writeInternalError(w, r, "list worker credentials", err)
		return
	}

	items := make([]workerCredentialResponse, 0, len(records))
	for _, record := range records {
		items = append(items, workerCredentialResponseFromRecord(record))
	}
	writeJSON(w, map[string]any{"items": items})
}

func (s *server) handleCreateWorkerCredential(w http.ResponseWriter, r *http.Request) {
	if !s.requirePermissionOrRole(w, r, auth.PermWorkerCredentialsWrite, "admin") {
		return
	}
	if s.workerCredentialStore == nil {
		writeErrorJSON(w, http.StatusServiceUnavailable, "worker credential store unavailable")
		return
	}
	tenant, ok := s.workerCredentialTenant(w, r)
	if !ok {
		return
	}

	var req createWorkerCredentialRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeJSONDecodeError(w, err, "invalid json")
		return
	}

	req.WorkerID = strings.TrimSpace(req.WorkerID)
	req.AllowedPools = trimStringSlice(req.AllowedPools)
	req.AllowedTopics = trimStringSlice(req.AllowedTopics)
	if err := validateWorkerID(req.WorkerID); err != nil {
		writeJSONError(w, http.StatusBadRequest, errorCodeWorkerCredBindingInvalid, err.Error())
		return
	}
	if err := validateStringArray("allowed_pools", req.AllowedPools, maxCredentialArrayItems, maxCredentialArrayString); err != nil {
		writeJSONError(w, http.StatusBadRequest, errorCodeWorkerCredBindingInvalid, err.Error())
		return
	}
	if err := validateStringArray("allowed_topics", req.AllowedTopics, maxCredentialArrayItems, maxCredentialArrayString); err != nil {
		writeJSONError(w, http.StatusBadRequest, errorCodeWorkerCredBindingInvalid, err.Error())
		return
	}
	req.AgentID = strings.TrimSpace(req.AgentID)
	// NOTE: the audit fix here (tenant-scoped agent_id validation, rejecting
	// cross-tenant matches with the same "nonexistent" error used for a
	// genuinely missing agent_id so the response can't be used as an
	// existence oracle) is superseded by resolveWorkerCredentialAgent below,
	// which the authenticated-handshake work (#389) introduced. It performs
	// a tenant-scoped s.agentIdentityStore.Get(ctx, tenant, agentID) — never
	// the empty-tenant bypass lookup — and validateWorkerCredentialAgent
	// additionally checks agent.TenantID == tenant and agent.Status ==
	// "active" before accepting the id. See handlers_worker_credentials_proof.go.
	if err := s.validateWorkerCredentialAccess(r, req.AllowedPools, req.AllowedTopics); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ErrPoolNotFound) || errors.Is(err, ErrTopicNotFound) {
			status = http.StatusNotFound
		}
		writeWorkerCredentialAccessError(w, status, err)
		return
	}

	existing, err := s.workerCredentialStore.Get(r.Context(), tenant, req.WorkerID)
	if err != nil {
		writeInternalError(w, r, "get worker credential", err)
		return
	}
	if err := s.resolveWorkerCredentialAgent(r.Context(), tenant, &req, existing); err != nil {
		if errors.Is(err, errWorkerCredentialAgentStoreUnavailable) {
			writeInternalError(w, r, "validate agent identity", err)
			return
		}
		writeJSONError(w, http.StatusBadRequest, errorCodeWorkerCredBindingInvalid, err.Error())
		return
	}

	createdBy := strings.TrimSpace(policybundles.PolicyActorID(r))
	if createdBy == "" {
		createdBy = "admin"
	}
	action := "create"
	if existing != nil {
		action = "rotate"
	}
	// Admission comes first; a later issuance failure does not make this a success receipt.
	if err := s.appendPolicyAudit(r.Context(), policybundles.PolicyAuditEntry{
		Action: action, ResourceType: "worker_credential", ResourceID: req.WorkerID, ResourceName: req.WorkerID,
		Tenant: tenant, ActorID: policybundles.PolicyActorID(r), Role: policybundles.PolicyRole(r),
		Message: "authorize " + action + " worker credential " + req.WorkerID,
	}); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "worker credential not issued: its audit entry was not stored")
		return
	}
	issued, err := s.workerCredentialStore.CreateWithLimit(r.Context(), workercredentials.IssueInput{
		TenantID:          tenant,
		WorkerID:          req.WorkerID,
		AllowedPools:      req.AllowedPools,
		AllowedTopics:     req.AllowedTopics,
		AgentID:           req.AgentID,
		ProofKeyID:        req.ProofKeyID,
		ProofAlgorithm:    req.ProofAlgorithm,
		ProofPublicKeyPEM: req.ProofPublicKeyPEM,
		CreatedBy:         createdBy,
	}, workercredentials.CreateLimit{
		Entitlements:     s.currentEntitlements(),
		ConnectedWorkers: s.connectedWorkerCount(),
	})
	if err != nil {
		// Refusal record for the entry above; the answer is already non-2xx.
		s.appendAuditEntryNamed(r.Context(), action+"_failed", "worker_credential", req.WorkerID, req.WorkerID, policybundles.PolicyActorID(r), policybundles.PolicyRole(r), action+" worker credential "+req.WorkerID+" failed")
		var limitErr *licensing.TierLimitError
		if errors.As(err, &limitErr) {
			writeTierLimitJSON(w, limitErr)
			return
		}
		if errors.Is(err, workercredentials.ErrCredentialNotFound) {
			writeJSONError(w, http.StatusNotFound, errorCodeWorkerCredNotFound, "worker credential not found")
			return
		}
		writeJSONError(w, http.StatusBadRequest, errorCodeWorkerCredBindingInvalid, err.Error())
		return
	}

	if s.agentIdentityStore != nil {
		if issued.Credential.AgentID != "" {
			if linkErr := s.agentIdentityStore.LinkWorker(r.Context(), issued.Credential.AgentID, req.WorkerID); linkErr != nil {
				slog.Error("link worker to agent identity failed",
					"worker_id", req.WorkerID,
					"agent_id", issued.Credential.AgentID,
					"error", linkErr,
				)
				writeInternalError(w, r, "link worker to agent identity", linkErr)
				return
			}
		} else {
			// Clear the stale link when the credential is rotated without
			// agent_id. Only the caller's tenant link is removed.
			if unlinkErr := s.agentIdentityStore.UnlinkWorker(r.Context(), tenant, req.WorkerID); unlinkErr != nil {
				slog.Error("unlink worker from agent identity failed",
					"worker_id", req.WorkerID,
					"error", unlinkErr,
				)
				writeInternalError(w, r, "unlink worker from agent identity", unlinkErr)
				return
			}
		}
	}

	s.publishConfigChanged("system", "workers")
	slog.Info("worker credential issued",
		"worker_id", req.WorkerID,
		"created_by", createdBy,
		"actor", policybundles.PolicyActorID(r),
		"role", policybundles.PolicyRole(r),
		"rotated", existing != nil,
		"allowed_pools", len(req.AllowedPools),
		"allowed_topics", len(req.AllowedTopics),
	)

	status := http.StatusCreated
	if existing != nil {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	writeJSON(w, issueWorkerCredentialResponse{
		workerCredentialResponse: workerCredentialResponseFromRecord(issued.Credential),
		Token:                    issued.Token,
	})
}

func (s *server) handleDeleteWorkerCredential(w http.ResponseWriter, r *http.Request) {
	if !s.requirePermissionOrRole(w, r, auth.PermWorkerCredentialsWrite, "admin") {
		return
	}
	if s.workerCredentialStore == nil {
		writeErrorJSON(w, http.StatusServiceUnavailable, "worker credential store unavailable")
		return
	}
	tenant, ok := s.workerCredentialTenant(w, r)
	if !ok {
		return
	}

	workerID := strings.TrimSpace(r.PathValue("worker_id"))
	if err := validateWorkerID(workerID); err != nil {
		writeJSONError(w, http.StatusBadRequest, errorCodeWorkerCredBindingInvalid, err.Error())
		return
	}

	existing, err := s.workerCredentialStore.Get(r.Context(), tenant, workerID)
	if err != nil {
		writeInternalError(w, r, "get worker credential", err)
		return
	}
	if existing == nil {
		writeJSONError(w, http.StatusNotFound, errorCodeWorkerCredNotFound, "worker credential not found")
		return
	}

	if err := s.workerCredentialStore.Revoke(r.Context(), tenant, workerID); err != nil {
		if errors.Is(err, workercredentials.ErrCredentialNotFound) {
			writeJSONError(w, http.StatusNotFound, errorCodeWorkerCredNotFound, "worker credential not found")
			return
		}
		writeInternalError(w, r, "revoke worker credential", err)
		return
	}
	if s.sessionIssuer != nil {
		if err := s.sessionIssuer.RevokeByAgent(r.Context(), tenant, workerID); err != nil {
			writeInternalError(w, r, "revoke worker session by credential", err)
			return
		}
	}

	// Clear the worker link so a revoked credential cannot inject a stale
	// agent_id. Only the caller's tenant link is removed.
	if s.agentIdentityStore != nil {
		if unlinkErr := s.agentIdentityStore.UnlinkWorker(r.Context(), tenant, workerID); unlinkErr != nil {
			slog.Error("unlink worker from agent identity on revoke failed",
				"worker_id", workerID,
				"error", unlinkErr,
			)
			writeInternalError(w, r, "unlink worker from agent identity on revoke", unlinkErr)
			return
		}
	}

	s.publishConfigChanged("system", "workers")
	slog.Warn("worker credential revoked",
		"worker_id", workerID,
		"created_by", existing.CreatedBy,
		"pack_id", existing.PackID,
		"actor", policybundles.PolicyActorID(r),
		"role", policybundles.PolicyRole(r),
	)
	// Must complete: never restore authority when evidence is unavailable.
	if err := s.appendPolicyAudit(r.Context(), policybundles.PolicyAuditEntry{
		Action: "revoke", ResourceType: "worker_credential", ResourceID: workerID, ResourceName: workerID,
		Tenant: tenant, ActorID: policybundles.PolicyActorID(r), Role: policybundles.PolicyRole(r),
		Message: "revoke worker credential " + workerID,
	}); err != nil {
		w.Header().Set("Cordum-Audit-Status", "unavailable")
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) validateWorkerCredentialAccess(r *http.Request, allowedPools, allowedTopics []string) error {
	for _, pool := range allowedPools {
		pool = strings.TrimSpace(pool)
		if err := pools.ValidatePoolName(pool); err != nil {
			return err
		}
		if err := s.ensurePoolExists(r.Context(), pool); err != nil {
			return err
		}
	}

	for _, topic := range allowedTopics {
		topic = strings.TrimSpace(topic)
		if err := pools.ValidateTopicName(topic); err != nil {
			return err
		}
		reg, registryEmpty, err := s.topicRegistrationForSubmit(r.Context(), "", topic)
		if err != nil {
			return err
		}
		if !registryEmpty && reg == nil {
			return topicNotFoundError{topic: topic}
		}
	}
	return nil
}

func validateWorkerID(workerID string) error {
	workerID = strings.TrimSpace(workerID)
	if workerID == "" {
		return fmt.Errorf("worker id required")
	}
	if strings.ContainsAny(workerID, " \t\r\n") {
		return fmt.Errorf("worker id must not contain whitespace")
	}
	return nil
}

func workerCredentialResponseFromRecord(record workercredentials.Credential) workerCredentialResponse {
	return workerCredentialResponse{
		WorkerID:       record.WorkerID,
		TenantID:       record.TenantID,
		AllowedPools:   record.AllowedPools,
		AllowedTopics:  record.AllowedTopics,
		PackID:         record.PackID,
		AgentID:        record.AgentID,
		ProofKeyID:     record.ProofKeyID,
		ProofAlgorithm: record.ProofAlgorithm,
		CreatedBy:      record.CreatedBy,
		CreatedAt:      record.CreatedAt,
		RevokedAt:      record.RevokedAt,
	}
}
