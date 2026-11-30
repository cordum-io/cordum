package gateway

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"strings"

	"github.com/cordum/cordum/core/configsvc"
	"github.com/cordum/cordum/core/controlplane/gateway/policybundles"
	"github.com/cordum/cordum/core/infra/env"
)

const policyChangesID = "policy_changes{cfg:system:policy}"
const policyChangesKey = "changes"

type policyChange struct {
	ID             string                         `json:"id"`
	Status         string                         `json:"status"`
	AuthorIdentity string                         `json:"author_identity"`
	ActorID        string                         `json:"actor_id"`
	Role           string                         `json:"role"`
	BaseRevision   int64                          `json:"base_revision"`
	Bundles        map[string]any                 `json:"bundles"`
	AuditEntry     policybundles.PolicyAuditEntry `json:"audit_entry"`
}

type policyChangePendingError struct{ ChangeID string }

func (e *policyChangePendingError) Error() string { return "policy change pending approval" }

func policyChangeApprovalRequired() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("CORDUM_POLICY_CHANGE_APPROVAL"))) {
	case "":
		return env.IsProduction()
	case "off", "false", "0", "no":
		return false
	default:
		return true
	}
}

func policyChangeSensitive(current, next map[string]any) bool {
	for _, bundles := range []map[string]any{current, next} {
		for id := range bundles {
			before, existed := current[id]
			after, exists := next[id]
			oldBundle, _ := before.(map[string]any)
			newBundle, _ := after.(map[string]any)
			if (!existed || !policybundles.BundleEnabled(oldBundle)) && (!exists || !policybundles.BundleEnabled(newBundle)) {
				continue
			}
			if !sameConfigJSON(policyChangeContent(before), policyChangeContent(after)) {
				return true
			}
		}
	}
	return false
}

func policyChangeContent(value any) any {
	bundle, ok := value.(map[string]any)
	if !ok {
		return value
	}
	bundle = maps.Clone(bundle)
	for _, key := range []string{"author", "message", "updated_at", "created_at"} {
		delete(bundle, key)
	}
	return bundle
}

func (s *server) proposePolicyChange(ctx context.Context, revision int64, bundles map[string]any, entry policybundles.PolicyAuditEntry) error {
	var randomID [16]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		return fmt.Errorf("policy change id: %w", err)
	}
	id := hex.EncodeToString(randomID[:])
	change := policyChange{
		ID: id, Status: "pending_approval", AuthorIdentity: submitterIdentityFromContext(ctx),
		ActorID: entry.ActorID, Role: entry.Role, BaseRevision: revision, Bundles: bundles, AuditEntry: entry,
	}
	entry.Action, entry.ResourceType, entry.ResourceID = "policy_change.propose", "policy_change", id
	err := s.commitConfigWithPolicyAudit(ctx, configsvc.ScopeSystem, policyChangesID, func(doc *configsvc.Document) error {
		// Absent and null both mean no pending changes: the config API's
		// managed-key guard lets a null be stored on an absent doc.
		raw := doc.Data[policyChangesKey]
		changes, ok := raw.(map[string]any)
		if !ok && raw != nil {
			return fmt.Errorf("invalid pending policy changes")
		}
		if changes == nil {
			changes = map[string]any{}
		}
		changes[id] = change
		if doc.Data == nil {
			doc.Data = map[string]any{}
		}
		doc.Data[policyChangesKey] = changes
		return nil
	}, entry)
	if err != nil {
		return err
	}
	return &policyChangePendingError{ChangeID: id}
}
