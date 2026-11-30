package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/cordum/cordum/core/configsvc"
	"github.com/cordum/cordum/core/controlplane/gateway/auth"
	"github.com/cordum/cordum/core/controlplane/gateway/packs"
	"github.com/cordum/cordum/core/controlplane/gateway/policybundles"
	"github.com/redis/go-redis/v9"
)

// handleApprovePolicyChange activates a pending policy change once a principal
// other than its author approves it. The approval is stored before anything
// activates, and activation applies only over the revision the change was
// proposed against, so a stale or already activated change answers 409.
func (s *server) handleApprovePolicyChange(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyApprove, []string{"admin"}, s.configSvc) {
		return
	}
	ctx, id := r.Context(), r.PathValue("id")
	change, err := s.loadPolicyChange(ctx, id)
	if err != nil {
		writeInternalError(w, r, "policy change approval", err)
		return
	}
	if change == nil {
		writeErrorJSON(w, http.StatusNotFound, "policy change not found")
		return
	}
	if change.Status != "pending_approval" {
		writeJSONError(w, http.StatusConflict, "policy_change_not_pending", "policy change is not pending approval")
		return
	}
	actor, role, approver := policybundles.PolicyActorID(r), policybundles.PolicyRole(r), submitterIdentity(r)
	if approver == "" || change.AuthorIdentity == "" || identitiesOverlap(change.AuthorIdentity, approver) {
		s.appendAuditEntryNamed(ctx, "policy_change.self_approval_denied", "policy_change", id, "", actor, role, "self-approval attempt blocked")
		writeJSONError(w, http.StatusForbidden, "self_approval_denied", "self-approval not permitted")
		return
	}
	s.activatePolicyChange(w, r, id, change)
}

// activatePolicyChange stores the approval of change id, then the change
// itself with its activation audit entry, and answers the request.
func (s *server) activatePolicyChange(w http.ResponseWriter, r *http.Request, id string, change *policyChange) {
	ctx := r.Context()
	actor, role := policybundles.PolicyActorID(r), policybundles.PolicyRole(r)
	current, doc, err := s.loadPolicyBundlesWithDoc(ctx)
	if err != nil {
		writeInternalError(w, r, "policy change approval", err)
		return
	}
	if policyRevision(doc) != change.BaseRevision {
		writeJSONError(w, http.StatusConflict, errorCodePolicyVersionConflict, "policy changed after this change was proposed")
		return
	}
	note := "policy change " + id
	before, beforeErr := buildPolicyBundleSnapshot(current, note)
	after, afterErr := buildPolicyBundleSnapshot(change.Bundles, note)
	if err := errors.Join(beforeErr, afterErr); err != nil {
		writeInternalError(w, r, "policy change approval", err)
		return
	}
	if err := s.appendNamedAuditEntry(ctx, "policy_change.approve", "policy_change", id, "", actor, role, "approved policy change"); err != nil {
		writeInternalError(w, r, "policy change approval", err)
		return
	}
	if err := s.commitPolicyWithAudit(ctx, func(doc *configsvc.Document) error {
		if doc.Revision != change.BaseRevision {
			return errPolicyChanged
		}
		if doc.Data == nil {
			doc.Data = map[string]any{}
		}
		doc.Data[packs.PolicyConfigKey] = change.Bundles
		return nil
	}, policybundles.PolicyAuditEntry{
		Action: "policy_change.activate", ResourceType: "policy_change", ResourceID: id, ActorID: actor, Role: role,
		BundleIDs: change.AuditEntry.BundleIDs, Message: change.AuditEntry.Message,
		SnapshotBefore: before.ID, SnapshotAfter: after.ID,
	}); err != nil {
		writePolicyCommitError(w, r, "policy change activation", err)
		return
	}
	s.storeCommittedPolicySnapshots(ctx, before, after)
	s.publishConfigChanged(packs.PolicyConfigScope, packs.PolicyConfigID)
	s.markPolicyChangeActivated(ctx, id, actor, submitterIdentity(r))
	writeJSON(w, map[string]string{"status": "activated", "change_id": id, "snapshot_before": before.ID, "snapshot_after": after.ID})
}

// loadPolicyChange returns the pending-change record id, or nil when there is
// none. Like proposePolicyChange, it reads an absent or null change list as
// empty and refuses any other non-map value.
func (s *server) loadPolicyChange(ctx context.Context, id string) (*policyChange, error) {
	doc, err := s.configSvc.Get(ctx, configsvc.ScopeSystem, policyChangesID)
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	raw := doc.Data[policyChangesKey]
	changes, ok := raw.(map[string]any)
	if !ok && raw != nil {
		return nil, fmt.Errorf("invalid pending policy changes")
	}
	record, found := changes[id]
	if !found {
		return nil, nil
	}
	data, err := json.Marshal(record)
	if err != nil {
		return nil, fmt.Errorf("pending policy change %s: %w", id, err)
	}
	var change policyChange
	if err := json.Unmarshal(data, &change); err != nil {
		return nil, fmt.Errorf("pending policy change %s: %w", id, err)
	}
	return &change, nil
}

// markPolicyChangeActivated records who activated change id and when. The
// policy and its audit entry are already committed, so a failure is logged.
// An unmarked record still cannot activate twice: its base revision is gone.
func (s *server) markPolicyChangeActivated(ctx context.Context, id, actor, approver string) {
	err := s.configSvc.SetWithRetry(context.WithoutCancel(ctx), configsvc.ScopeSystem, policyChangesID, policyAuditAttempts, func(doc *configsvc.Document) error {
		changes, _ := doc.Data[policyChangesKey].(map[string]any)
		record, ok := changes[id].(map[string]any)
		if !ok {
			return fmt.Errorf("pending policy change %s not found", id)
		}
		record["status"] = "activated"
		record["approved_by"] = actor
		record["approver_identity"] = approver
		record["activated_at"] = time.Now().UTC().Format(time.RFC3339)
		return nil
	})
	if err != nil {
		slog.Error("activated policy change not marked activated", "change_id", id, "error", err)
	}
}
