package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/cordum/cordum/core/configsvc"
	"github.com/cordum/cordum/core/controlplane/gateway/auth"
	"github.com/cordum/cordum/core/controlplane/gateway/packs"
	"github.com/cordum/cordum/core/controlplane/gateway/policybundles"
	"github.com/cordum/cordum/core/controlplane/safetykernel"
	"github.com/cordum/cordum/core/infra/config"
	"github.com/cordum/cordum/core/infra/timeutil"
	"github.com/cordum/cordum/core/licensing"
	"github.com/cordum/cordum/core/model"
	"github.com/cordum/cordum/core/policyshadow"
	"github.com/cordum/cordum/core/policysign"
	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/encoding/protojson"
	"gopkg.in/yaml.v3"
)

type policyBundleSimulateRequest struct {
	Request policyCheckRequest `json:"request"`
	Content string             `json:"content"`
}

func (s *server) handlePolicyBundles(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyRead, []string{"admin"}, s.configSvc) {
		return
	}
	bundles, updatedAt, err := s.loadPolicyBundles(r.Context())
	if err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	items := policybundles.BundleSummaryList(bundles)
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, map[string]any{
		"bundles":    bundles,
		"items":      items,
		"updated_at": updatedAt,
	})
}

func (s *server) handlePolicyRules(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyRead, []string{"admin"}, s.configSvc) {
		return
	}
	bundles, _, err := s.loadPolicyBundles(r.Context())
	if err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	includeDisabled := parseBool(r.URL.Query().Get("include_disabled"))
	fragmentIDs := make([]string, 0, len(bundles))
	for fragmentID := range bundles {
		fragmentIDs = append(fragmentIDs, fragmentID)
	}
	sort.Strings(fragmentIDs)

	items := make([]map[string]any, 0)
	parseErrors := make([]policybundles.PolicyRuleParseError, 0)
	for _, fragmentID := range fragmentIDs {
		rawBundle := bundles[fragmentID]
		bundle, _ := rawBundle.(map[string]any)
		if bundle != nil && !includeDisabled && !policybundles.BundleEnabled(bundle) {
			continue
		}
		content := ""
		switch v := rawBundle.(type) {
		case string:
			content = strings.TrimSpace(v)
		case map[string]any:
			content = strings.TrimSpace(policybundles.StringFromAny(v["content"]))
			if content == "" {
				content = strings.TrimSpace(policybundles.StringFromAny(v["policy"]))
			}
			if content == "" {
				content = strings.TrimSpace(policybundles.StringFromAny(v["data"]))
			}
		}
		if content == "" {
			continue
		}
		bundleMeta := bundle
		if bundleMeta == nil {
			bundleMeta = map[string]any{}
		}
		rules, err := policybundles.RulesFromPolicyContent(fragmentID, bundleMeta, content)
		if err != nil {
			parseErrors = append(parseErrors, policybundles.PolicyRuleParseError{
				FragmentID: fragmentID,
				Error:      err.Error(),
			})
			continue
		}
		items = append(items, rules...)
	}

	w.Header().Set("Content-Type", "application/json")
	resp := map[string]any{"items": items}
	if len(parseErrors) > 0 {
		resp["errors"] = parseErrors
	}
	writeJSON(w, resp)
}

func (s *server) handlePolicyOutputRules(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyRead, []string{"admin"}, s.configSvc) {
		return
	}
	bundles, _, err := s.loadPolicyBundles(r.Context())
	if err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	includeDisabled := parseBool(r.URL.Query().Get("include_disabled"))
	fragmentIDs := make([]string, 0, len(bundles))
	for fragmentID := range bundles {
		fragmentIDs = append(fragmentIDs, fragmentID)
	}
	sort.Strings(fragmentIDs)

	items := make([]map[string]any, 0)
	parseErrors := make([]policybundles.PolicyRuleParseError, 0)
	for _, fragmentID := range fragmentIDs {
		rawBundle := bundles[fragmentID]
		bundle, _ := rawBundle.(map[string]any)
		if bundle != nil && !includeDisabled && !policybundles.BundleEnabled(bundle) {
			continue
		}
		content := ""
		switch v := rawBundle.(type) {
		case string:
			content = strings.TrimSpace(v)
		case map[string]any:
			content = strings.TrimSpace(policybundles.StringFromAny(v["content"]))
			if content == "" {
				content = strings.TrimSpace(policybundles.StringFromAny(v["policy"]))
			}
			if content == "" {
				content = strings.TrimSpace(policybundles.StringFromAny(v["data"]))
			}
		}
		if content == "" {
			continue
		}
		bundleMeta := bundle
		if bundleMeta == nil {
			bundleMeta = map[string]any{}
		}
		rules, err := policybundles.OutputRulesFromPolicyContent(fragmentID, bundleMeta, content)
		if err != nil {
			parseErrors = append(parseErrors, policybundles.PolicyRuleParseError{
				FragmentID: fragmentID,
				Error:      err.Error(),
			})
			continue
		}
		items = append(items, rules...)
	}

	w.Header().Set("Content-Type", "application/json")
	resp := map[string]any{"items": items}
	if len(parseErrors) > 0 {
		resp["errors"] = parseErrors
	}
	writeJSON(w, resp)
}

func (s *server) handlePolicyOutputStats(w http.ResponseWriter, r *http.Request) {
	if !s.requirePermissionOrRole(w, r, auth.PermPolicyRead, "admin") {
		return
	}

	resp := map[string]any{
		"total_checks_24h": 0,
		"quarantined_24h":  0,
		"avg_latency_ms":   0,
		"last_check_at":    "",
	}
	if s.jobStore == nil {
		w.Header().Set("Content-Type", "application/json")
		writeJSON(w, resp)
		return
	}

	limit := int64(500)
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if parsed, err := strconv.ParseInt(raw, 10, 64); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	limit = clampListLimit(limit)
	if limit <= 0 {
		limit = 500
	}

	jobs, err := s.jobStore.ListRecentJobs(r.Context(), limit)
	if err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}

	cutoffMicros := time.Now().UTC().Add(-24 * time.Hour).UnixMicro()
	var totalChecks int64
	var quarantined int64
	var latencySumMs int64
	var latencySamples int64
	var lastCheckMicros int64

	for _, job := range jobs {
		if !s.jobTenantAllowed(r, job.Tenant) {
			continue
		}
		record, err := s.jobStore.GetOutputDecision(r.Context(), job.ID)
		if err != nil || record.Decision == "" {
			continue
		}
		checkedAt := record.CheckedAt
		if checkedAt <= 0 {
			checkedAt = job.UpdatedAt
		}
		if checkedAt <= 0 || checkedAt < cutoffMicros {
			continue
		}

		totalChecks++
		if record.Decision == model.OutputQuarantine || record.Decision == model.OutputDeny {
			quarantined++
		}
		if record.CheckDurationMs > 0 {
			latencySumMs += record.CheckDurationMs
			latencySamples++
		}
		if checkedAt > lastCheckMicros {
			lastCheckMicros = checkedAt
		}
	}

	avgLatencyMs := int64(0)
	if latencySamples > 0 {
		avgLatencyMs = latencySumMs / latencySamples
	}

	resp["total_checks_24h"] = totalChecks
	resp["quarantined_24h"] = quarantined
	resp["avg_latency_ms"] = avgLatencyMs
	resp["last_check_at"] = timestampFromMicros(lastCheckMicros)
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, resp)
}

func (s *server) handlePutPolicyOutputRule(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyWrite, []string{"admin"}, s.configSvc) {
		return
	}
	ruleID := strings.TrimSpace(r.PathValue("id"))
	if ruleID == "" {
		writeJSONError(w, http.StatusBadRequest, errorCodePolicyValidationFailed, "rule id required")
		return
	}
	var body policybundles.OutputRuleToggleRequest
	if err := decodeJSONBody(w, r, &body); err != nil {
		writeJSONDecodeError(w, err, "invalid json")
		return
	}
	if body.Enabled == nil {
		writeJSONError(w, http.StatusBadRequest, errorCodePolicyValidationFailed, "enabled is required")
		return
	}
	signer, err := resolvePolicyStoreSigner("output rule " + ruleID)
	if err != nil {
		writeJSONError(w, http.StatusServiceUnavailable, errorCodePolicySigningRequired, err.Error())
		return
	}

	bundles, doc, err := s.loadPolicyBundlesWithDoc(r.Context())
	if err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}

	now := time.Now().UTC().Format(time.RFC3339)
	updatedBundleID, auditNote := "", ""
	updated := false

	keys := make([]string, 0, len(bundles))
	for key := range bundles {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		rawBundle := bundles[key]
		content, ok := policybundles.PolicyBundleContent(rawBundle)
		if !ok || strings.TrimSpace(content) == "" {
			continue
		}
		sanitizedContent := policybundles.SanitizePolicyBundleYAML(content)
		policy, err := config.ParseSafetyPolicy([]byte(sanitizedContent))
		if err != nil || policy == nil || len(policy.OutputRules) == 0 {
			continue
		}
		foundInBundle := false
		for idx := range policy.OutputRules {
			if strings.TrimSpace(policy.OutputRules[idx].ID) != ruleID {
				continue
			}
			enabledVal := *body.Enabled
			policy.OutputRules[idx].Enabled = &enabledVal
			foundInBundle = true
			break
		}
		if !foundInBundle {
			continue
		}
		// Re-sign only content derived from stored content that verifies, so
		// this endpoint never signs content the store source would refuse.
		unverified := signer != nil && !storedPolicyContentVerifies(rawBundle, content)
		if unverified {
			// Enforce is decided as resolvePolicyStoreSigner decides it.
			if mode, modeErr := policysign.ResolveMode(); modeErr != nil || mode == policysign.ModeEnforce {
				writeJSONError(w, http.StatusConflict, errorCodePolicySigningRequired, fmt.Sprintf("policy bundle %q holding output rule %q does not verify "+
					"against its stored signature and the policy trust store; re-sign it with `cordumctl policy resign --bundle %s`, or reinstall its pack", key, ruleID, key))
				return
			}
		}
		payload, err := yaml.Marshal(policy)
		if err != nil {
			writeErrorJSON(w, http.StatusInternalServerError, "failed to encode policy bundle")
			return
		}
		bundle, _ := rawBundle.(map[string]any)
		if bundle == nil {
			bundle = map[string]any{}
		}
		bundle["content"] = string(payload)
		switch {
		case unverified:
			delete(bundle, policyBundleSignatureKey)
			slog.Warn("output rule toggle stored a policy bundle unsigned: its stored content does not verify", "bundle_id", key, "rule_id", ruleID)
			auditNote = "; stored unsigned: its stored content did not verify"
		case signer != nil:
			if err := signPolicyStoreBundle(signer, bundle); err != nil {
				writeErrorJSON(w, http.StatusInternalServerError, "failed to sign policy bundle")
				return
			}
			sig, _ := bundle[policyBundleSignatureKey].(map[string]any)
			auditNote = fmt.Sprintf("; re-signed with key_id=%v hash=%v", sig["key_id"], sig["hash"])
		default:
			delete(bundle, policyBundleSignatureKey)
			auditNote = "; stored unsigned: no usable policy signing key"
		}
		bundle["updated_at"] = now
		bundles[key] = bundle
		updatedBundleID = key
		updated = true
		break
	}

	if !updated {
		writeErrorJSON(w, http.StatusNotFound, "output rule not found")
		return
	}

	message := fmt.Sprintf("set output rule %s enabled=%t in policy bundle %s%s", ruleID, *body.Enabled, updatedBundleID, auditNote)
	if err := s.commitPolicyBundles(r.Context(), policyRevision(doc), bundles, policybundles.PolicyAuditEntry{
		Action: "edit", ResourceType: "output_rule", ResourceID: ruleID, ResourceName: updatedBundleID,
		ActorID: policybundles.PolicyActorID(r), Role: policybundles.PolicyRole(r), Message: message,
	}); err != nil {
		writePolicyCommitError(w, r, "policy operation", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, map[string]any{
		"id":         ruleID,
		"enabled":    *body.Enabled,
		"bundle_id":  updatedBundleID,
		"updated_at": now,
	})
}

// storedPolicyContentVerifies reports whether content verifies against the
// bundle's stored _signature and the policy trust store, read as the safety
// kernel's store source reads them. A trust store that does not load
// verifies nothing.
func storedPolicyContentVerifies(rawBundle any, content string) bool {
	bundle, _ := rawBundle.(map[string]any)
	sig, ok := storeSourceSignature(bundle[policyBundleSignatureKey])
	trust, err := policysign.LoadTrustStoreFromEnv()
	if !ok || err != nil {
		return false
	}
	pub, found := trust.Lookup(sig.KeyID)
	return found && policysign.Verify(pub, []byte(content), sig) == nil
}

func (s *server) handleGetPolicyBundle(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyRead, []string{"admin"}, s.configSvc) {
		return
	}
	bundleID := policybundles.BundleIDFromRequest(r)
	if bundleID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "bundle id required")
		return
	}
	bundles, _, err := s.loadPolicyBundles(r.Context())
	if err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	raw, ok := bundles[bundleID]
	if !ok {
		writeErrorJSON(w, http.StatusNotFound, "bundle not found")
		return
	}
	bundle, _ := raw.(map[string]any)
	if bundle == nil {
		writeErrorJSON(w, http.StatusNotFound, "bundle invalid")
		return
	}
	content := strings.TrimSpace(policybundles.StringFromAny(bundle["content"]))
	resp := policybundles.PolicyBundleDetail{
		ID:        bundleID,
		Content:   content,
		Enabled:   policybundles.BundleEnabled(bundle),
		Author:    strings.TrimSpace(policybundles.StringFromAny(bundle["author"])),
		Message:   strings.TrimSpace(policybundles.StringFromAny(bundle["message"])),
		CreatedAt: strings.TrimSpace(policybundles.StringFromAny(bundle["created_at"])),
		UpdatedAt: strings.TrimSpace(policybundles.StringFromAny(bundle["updated_at"])),
	}
	// Enrich with the current shadow summary (if any) so the detail API
	// surfaces what would run against live traffic. Absent shadow stays
	// nil and is omitted from the JSON body — backward-compatible for
	// existing clients that don't know the field.
	enriched := policyBundleDetailWithShadow{PolicyBundleDetail: resp}
	if s.policyShadowStore != nil {
		tenantID := strings.TrimSpace(tenantFromRequest(r))
		if tenantID != "" {
			if sp, err := s.policyShadowStore.Get(r.Context(), tenantID, bundleID); err == nil && sp != nil {
				enriched.Shadow = sp.Summary()
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, enriched)
}

// policyBundleDetailWithShadow embeds the canonical policybundles.PolicyBundleDetail
// and adds the optional Shadow summary. Keeping the field here (not on
// the shared policybundles type) avoids pulling core/policyshadow into
// the policybundles package just for a JSON tag.
type policyBundleDetailWithShadow struct {
	policybundles.PolicyBundleDetail
	Shadow *policyshadow.ShadowPolicySummary `json:"shadow,omitempty"`
}

func validatePolicyBundleCandidate(bundleID, content string) error {
	policy, err := config.ParseSafetyPolicy([]byte(policybundles.SanitizePolicyBundleYAML(content)))
	if err == nil {
		// The gateway has no scanner registry; references are checked at reload.
		err = safetykernel.ValidatePolicyCandidate(policy, nil)
	}
	if err != nil {
		return fmt.Errorf("policy bundle %q: %w", bundleID, err)
	}
	return nil
}

func (s *server) handlePutPolicyBundle(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyWrite, []string{"admin"}, s.configSvc) {
		return
	}
	bundleID := policybundles.BundleIDFromRequest(r)
	if bundleID == "" {
		writeJSONError(w, http.StatusBadRequest, errorCodePolicyValidationFailed, "bundle id required")
		return
	}
	if !strings.HasPrefix(bundleID, policybundles.PolicyStudioPrefix) {
		writeJSONError(w, http.StatusBadRequest, errorCodePolicyValidationFailed, "bundle id must start with secops/")
		return
	}
	var body policybundles.PolicyBundleUpsertRequest
	if err := decodeJSONBody(w, r, &body); err != nil {
		writeJSONDecodeError(w, err, "invalid json")
		return
	}
	content := policybundles.SanitizePolicyBundleYAML(strings.TrimSpace(body.Content))
	if content == "" {
		writeJSONError(w, http.StatusBadRequest, errorCodePolicyValidationFailed, "content required")
		return
	}
	if err := validatePolicyBundleCandidate(bundleID, content); err != nil {
		writeJSONError(w, http.StatusBadRequest, errorCodePolicyValidationFailed, err.Error())
		return
	}

	doc, err := getConfigDoc(r.Context(), s.configSvc, packs.PolicyConfigScope, packs.PolicyConfigID)
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			writeInternalError(w, r, "policy operation", err)
			return
		}
		doc = &configsvc.Document{Scope: configsvc.Scope(packs.PolicyConfigScope), ScopeID: packs.PolicyConfigID, Data: map[string]any{}}
	}
	if doc.Data == nil {
		doc.Data = map[string]any{}
	}
	rawBundles := packs.NormalizeJSON(doc.Data[packs.PolicyConfigKey])
	bundles, _ := rawBundles.(map[string]any)
	if bundles == nil {
		bundles = map[string]any{}
	}
	if _, exists := bundles[bundleID]; !exists {
		customBundleCount := 0
		for existingBundleID := range bundles {
			if strings.HasPrefix(existingBundleID, policybundles.PolicyStudioPrefix) {
				customBundleCount++
			}
		}
		if limitErr := licensing.CheckPolicyBundleLimit(int64(customBundleCount+1), s.currentEntitlements()); limitErr != nil {
			writeTierLimitJSON(w, limitErr)
			return
		}
	}
	// Sign the bundle content BEFORE persisting so the signature and the
	// content land in Redis atomically. When CORDUM_POLICY_STRICT != off
	// and no key is configured, this short-circuits with a 503 and a
	// remediation hint so the operator knows exactly what to fix.
	outcome := signPolicyBundleContent(r.Context(), []byte(content))
	if outcome.Status != 0 {
		writeJSONError(w, outcome.Status, policySigningErrorCode(outcome), outcome.Message)
		return
	}

	now := time.Now().UTC().Format(time.RFC3339)
	bundle, _ := bundles[bundleID].(map[string]any)
	if bundle == nil {
		bundle = map[string]any{}
		bundle["created_at"] = now
	}
	bundle["content"] = content
	bundle["updated_at"] = now
	if body.Author != "" {
		bundle["author"] = strings.TrimSpace(body.Author)
	}
	if body.Message != "" {
		bundle["message"] = strings.TrimSpace(body.Message)
	}
	if body.Enabled != nil {
		bundle["enabled"] = *body.Enabled
	}
	if outcome.Signature != nil {
		bundle[policyBundleSignatureKey] = outcome.Signature
	} else {
		// strict=off with no key: drop any stale signature so the bundle
		// does not carry one that no longer matches the current content.
		delete(bundle, policyBundleSignatureKey)
	}
	bundles[bundleID] = bundle
	if err := s.commitPolicyBundles(r.Context(), doc.Revision, bundles, policybundles.PolicyAuditEntry{
		Action: "edit", ResourceType: "policy", ResourceID: bundleID, ResourceName: bundleID,
		ActorID: policybundles.PolicyActorID(r), Role: policybundles.PolicyRole(r), Message: "edit policy bundle " + bundleID,
	}); err != nil {
		writePolicyCommitError(w, r, "policy operation", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	response := map[string]any{
		"id":         bundleID,
		"updated_at": now,
	}
	// Surface the signature envelope when the gateway signed the content
	// so MCP callers (core/mcp/bridge_mutating.go UpdatePolicyBundle) can
	// return signed=true + key_id without a second round trip. The map
	// shape matches signatureToMap — {algorithm, key_id, value, hash,
	// signed_bytes} — which is the same shape persisted under _signature
	// in Redis, so wire format stays symmetric between PUT response,
	// GET bundle, and kernel reload.
	if outcome.Signature != nil {
		response["signature"] = outcome.Signature
	}
	writeJSON(w, response)
}

func (s *server) handleDeletePolicyBundle(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyWrite, []string{"admin"}, s.configSvc) {
		return
	}
	bundleID := policybundles.BundleIDFromRequest(r)
	if bundleID == "" {
		writeJSONError(w, http.StatusBadRequest, errorCodePolicyValidationFailed, "bundle id required")
		return
	}

	doc, err := getConfigDoc(r.Context(), s.configSvc, packs.PolicyConfigScope, packs.PolicyConfigID)
	if err != nil {
		if errors.Is(err, redis.Nil) {
			writeErrorJSON(w, http.StatusNotFound, "bundle not found")
			return
		}
		writeInternalError(w, r, "policy operation", err)
		return
	}
	if doc.Data == nil {
		writeErrorJSON(w, http.StatusNotFound, "bundle not found")
		return
	}
	rawBundles := packs.NormalizeJSON(doc.Data[packs.PolicyConfigKey])
	bundles, _ := rawBundles.(map[string]any)
	if bundles == nil || bundles[bundleID] == nil {
		writeErrorJSON(w, http.StatusNotFound, "bundle not found")
		return
	}

	delete(bundles, bundleID)
	if err := s.commitPolicyBundles(r.Context(), doc.Revision, bundles, policybundles.PolicyAuditEntry{
		Action: "delete", ResourceType: "policy", ResourceID: bundleID, ResourceName: bundleID,
		ActorID: policybundles.PolicyActorID(r), Role: policybundles.PolicyRole(r), Message: "delete policy bundle " + bundleID,
	}); err != nil {
		writePolicyCommitError(w, r, "policy operation", err)
		return
	}

	slog.Info("policy bundle deleted", "bundle_id", bundleID, "actor", policybundles.PolicyActorID(r))
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleSimulatePolicyBundle(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyWrite, []string{"admin"}, s.configSvc) {
		return
	}
	bundleID := policybundles.BundleIDFromRequest(r)
	if bundleID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "bundle id required")
		return
	}
	var body policyBundleSimulateRequest
	if err := decodeJSONBody(w, r, &body); err != nil {
		writeJSONDecodeError(w, err, "invalid json")
		return
	}
	tenant, err := s.resolveTenant(r, body.Request.Tenant)
	if err != nil {
		writeErrorJSON(w, http.StatusForbidden, "tenant access denied")
		return
	}
	body.Request.Tenant = tenant
	body.Request.OrgId = tenant
	principalID, err := s.resolvePrincipal(r, body.Request.PrincipalId)
	if err != nil {
		writeForbidden(w, r, err)
		return
	}
	body.Request.PrincipalId = principalID
	if body.Request.Meta == nil {
		body.Request.Meta = &policyMetaRequest{}
	}
	body.Request.Meta.TenantId = tenant
	checkReq, err := buildPolicyCheckRequest(r.Context(), &body.Request, s.configSvc, s.tenant)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, errorCodePolicyValidationFailed, err.Error())
		return
	}

	bundles, _, err := s.loadPolicyBundles(r.Context())
	if err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	working := policybundles.CloneBundleMap(bundles)
	if strings.TrimSpace(body.Content) != "" {
		working[bundleID] = map[string]any{
			"content": strings.TrimSpace(body.Content),
			"enabled": true,
		}
	}
	policy, snapshot, err := policybundles.BuildPolicyFromBundles(working)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, errorCodePolicyValidationFailed, err.Error())
		return
	}
	resp := policybundles.EvaluatePolicyCheck(policy, snapshot, checkReq)
	data, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(resp)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "failed to encode response")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// #nosec -- JSON response; content-type is set to application/json.
	_, _ = w.Write(data)
}

func (s *server) handlePublishPolicyBundles(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyWrite, []string{"admin"}, s.configSvc) {
		return
	}
	var body policybundles.PolicyPublishRequest
	if err := decodeJSONBody(w, r, &body); err != nil {
		writeJSONDecodeError(w, err, "invalid json")
		return
	}
	bundles, doc, err := s.loadPolicyBundlesWithDoc(r.Context())
	if err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	if len(bundles) == 0 {
		writeJSONError(w, http.StatusBadRequest, errorCodePolicyValidationFailed, "no bundles configured")
		return
	}
	targets := policybundles.ResolvePublishTargets(bundles, body.BundleIDs)
	if len(targets) == 0 {
		writeJSONError(w, http.StatusBadRequest, errorCodePolicyValidationFailed, "no policy bundles to publish")
		return
	}
	before, beforeErr := buildPolicyBundleSnapshot(bundles, body.Note)

	now := time.Now().UTC().Format(time.RFC3339)
	for _, bundleID := range targets {
		raw := bundles[bundleID]
		bundle, _ := raw.(map[string]any)
		if bundle == nil {
			bundle = map[string]any{}
		}
		bundle["enabled"] = true
		bundle["updated_at"] = now
		if body.Author != "" {
			bundle["author"] = strings.TrimSpace(body.Author)
		}
		if body.Message != "" {
			bundle["message"] = strings.TrimSpace(body.Message)
		}
		if bundle["created_at"] == nil {
			bundle["created_at"] = now
		}
		bundles[bundleID] = bundle
	}
	if err := policybundles.ValidateBundles(bundles); err != nil {
		writeJSONError(w, http.StatusBadRequest, errorCodePolicyValidationFailed, err.Error())
		return
	}
	var problems []error
	for _, bundleID := range slices.Sorted(maps.Keys(bundles)) {
		// PolicyBundleContent uses BundleEnabled, including its default-on rule.
		if content, ok := policybundles.PolicyBundleContent(bundles[bundleID]); ok && strings.TrimSpace(content) != "" {
			problems = append(problems, validatePolicyBundleCandidate(bundleID, content))
		}
	}
	if err := errors.Join(problems...); err != nil {
		writeJSONError(w, http.StatusBadRequest, errorCodePolicyValidationFailed, err.Error())
		return
	}
	after, afterErr := buildPolicyBundleSnapshot(bundles, body.Note)
	if err := errors.Join(beforeErr, afterErr); err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	if err := s.commitPolicyBundles(r.Context(), policyRevision(doc), bundles, policybundles.PolicyAuditEntry{
		Action:         "publish",
		ResourceType:   "policy",
		ActorID:        policybundles.PolicyActorID(r),
		Role:           policybundles.PolicyRole(r),
		BundleIDs:      targets,
		Message:        strings.TrimSpace(body.Message),
		SnapshotBefore: before.ID,
		SnapshotAfter:  after.ID,
		CreatedAt:      now,
	}); err != nil {
		writePolicyCommitError(w, r, "policy operation", err)
		return
	}
	s.storeCommittedPolicySnapshots(r.Context(), before, after)
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, map[string]any{
		"snapshot_before": before.ID,
		"snapshot_after":  after.ID,
		"published":       targets,
	})
}

func (s *server) handleRollbackPolicyBundles(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyWrite, []string{"admin"}, s.configSvc) {
		return
	}
	var body policybundles.PolicyRollbackRequest
	if err := decodeJSONBody(w, r, &body); err != nil {
		writeJSONDecodeError(w, err, "invalid json")
		return
	}
	snapshotID := strings.TrimSpace(body.SnapshotID)
	if snapshotID == "" {
		writeJSONError(w, http.StatusBadRequest, errorCodePolicyValidationFailed, "snapshot_id required")
		return
	}
	bundles, doc, err := s.loadPolicyBundlesWithDoc(r.Context())
	if err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	before, beforeErr := buildPolicyBundleSnapshot(bundles, body.Note)

	snapshots, _, err := s.loadPolicySnapshots(r.Context())
	if err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	var target *policybundles.PolicyBundleSnapshot
	for _, snap := range snapshots {
		if snap.ID == snapshotID {
			target = &snap
			break
		}
	}
	if target == nil {
		writeErrorJSON(w, http.StatusNotFound, "snapshot not found")
		return
	}
	after, afterErr := buildPolicyBundleSnapshot(target.Bundles, body.Note)
	if err := errors.Join(beforeErr, afterErr); err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	if err := s.commitPolicyBundles(r.Context(), policyRevision(doc), target.Bundles, policybundles.PolicyAuditEntry{
		Action:         "rollback",
		ResourceType:   "policy",
		ActorID:        policybundles.PolicyActorID(r),
		Role:           policybundles.PolicyRole(r),
		BundleIDs:      []string{},
		Message:        strings.TrimSpace(body.Message),
		SnapshotBefore: before.ID,
		SnapshotAfter:  after.ID,
		CreatedAt:      time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		writePolicyCommitError(w, r, "policy operation", err)
		return
	}
	s.storeCommittedPolicySnapshots(r.Context(), before, after)
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, map[string]any{
		"snapshot_before": before.ID,
		"snapshot_after":  after.ID,
		"rollback_to":     snapshotID,
	})
}

func (s *server) handleListPolicyAudit(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyRead, []string{"admin"}, s.configSvc) {
		return
	}
	limit := parseAuditLimit(r.URL.Query().Get("limit"))
	ruleID := strings.TrimSpace(r.URL.Query().Get("rule_id"))
	auditType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))

	if auditType == "output" {
		items, err := s.listOutputPolicyAudit(r, ruleID, limit)
		if err != nil {
			writeInternalError(w, r, "policy operation", err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		writeJSON(w, map[string]any{"items": items})
		return
	}

	action := strings.TrimSpace(r.URL.Query().Get("action"))
	agentIDFilter := strings.TrimSpace(r.URL.Query().Get("agent_id"))
	after := strings.TrimSpace(r.URL.Query().Get("after"))
	before := strings.TrimSpace(r.URL.Query().Get("before"))
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	offset := int64(0)
	if raw := strings.TrimSpace(r.URL.Query().Get("offset")); raw != "" {
		if parsed, err := strconv.ParseInt(raw, 10, 64); err == nil && parsed > 0 {
			offset = parsed
		}
	}

	entries, err := s.loadPolicyAudit(r.Context())
	if err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	scopeTenant, scoped := s.policyAuditListScope(r)
	filtered := make([]policybundles.PolicyAuditEntry, 0, len(entries))
	for _, entry := range entries {
		if scoped && (entry.Tenant == "" || entry.Tenant != scopeTenant) {
			continue
		}
		if ruleID != "" && !strings.EqualFold(strings.TrimSpace(entry.ResourceID), ruleID) {
			continue
		}
		if auditType != "" && !strings.EqualFold(strings.TrimSpace(entry.ResourceType), auditType) {
			continue
		}
		if action != "" && !strings.EqualFold(strings.TrimSpace(entry.Action), action) {
			continue
		}
		if agentIDFilter != "" && !strings.EqualFold(strings.TrimSpace(entry.AgentID), agentIDFilter) {
			continue
		}
		if after != "" && entry.CreatedAt < after {
			continue
		}
		if before != "" && entry.CreatedAt > before {
			continue
		}
		if search != "" {
			combined := strings.ToLower(entry.Action + " " + entry.ActorID + " " + entry.ResourceType + " " + entry.ResourceID + " " + entry.Message)
			if !strings.Contains(combined, search) {
				continue
			}
		}
		filtered = append(filtered, entry)
	}
	total := int64(len(filtered))
	// Apply offset
	if offset > 0 && offset < int64(len(filtered)) {
		filtered = filtered[offset:]
	} else if offset >= int64(len(filtered)) {
		filtered = nil
	}
	// Apply limit
	if int64(len(filtered)) > limit {
		filtered = filtered[:limit]
	}
	hasMore := offset+int64(len(filtered)) < total
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, map[string]any{"items": filtered, "total": total, "has_more": hasMore, "offset": offset})
}

func parseAuditLimit(raw string) int64 {
	limit := int64(100)
	if parsed, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && parsed > 0 {
		limit = parsed
	}
	return clampListLimit(limit)
}

func (s *server) listOutputPolicyAudit(r *http.Request, ruleID string, limit int64) ([]map[string]any, error) {
	if s.jobStore == nil || limit <= 0 {
		return []map[string]any{}, nil
	}
	fetchLimit := limit * 8
	if fetchLimit < 64 {
		fetchLimit = 64
	}
	if fetchLimit > 1000 {
		fetchLimit = 1000
	}
	jobs, err := s.jobStore.ListRecentJobs(r.Context(), fetchLimit)
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, limit)
	for _, job := range jobs {
		if int64(len(items)) >= limit {
			break
		}
		if job.State != model.JobStateQuarantined {
			continue
		}
		if !s.jobTenantAllowed(r, job.Tenant) {
			continue
		}
		record, err := s.jobStore.GetOutputDecision(r.Context(), job.ID)
		if err != nil || record.Decision == "" {
			continue
		}
		matchedRule := strings.TrimSpace(record.RuleID)
		if ruleID != "" && !strings.EqualFold(matchedRule, ruleID) {
			continue
		}
		createdAt := timestampFromMicros(record.CheckedAt)
		if createdAt == "" {
			createdAt = timestampFromMicros(job.UpdatedAt)
		}
		findingRows := make([]map[string]any, 0, len(record.Findings))
		for _, finding := range record.Findings {
			row := map[string]any{
				"type":     strings.TrimSpace(finding.Type),
				"severity": strings.TrimSpace(finding.Severity),
				"detail":   strings.TrimSpace(finding.Detail),
			}
			if scanner := strings.TrimSpace(finding.Scanner); scanner != "" {
				row["scanner"] = scanner
			}
			if finding.Confidence > 0 {
				row["confidence"] = finding.Confidence
			}
			if matchedPattern := strings.TrimSpace(finding.MatchedPattern); matchedPattern != "" {
				row["matched_pattern"] = matchedPattern
			}
			if finding.Offset > 0 {
				row["offset"] = finding.Offset
			}
			if finding.Length > 0 {
				row["length"] = finding.Length
			}
			findingRows = append(findingRows, row)
		}
		entry := map[string]any{
			"id":            fmt.Sprintf("output:%s:%d", job.ID, len(items)+1),
			"action":        "output_quarantine",
			"resource_type": "output",
			"resource_id":   matchedRule,
			"resource_name": job.ID,
			"job_id":        job.ID,
			"rule_id":       matchedRule,
			"decision":      strings.ToLower(strings.TrimSpace(string(record.Decision))),
			"reason":        strings.TrimSpace(record.Reason),
			"phase":         strings.TrimSpace(record.Phase),
			"created_at":    createdAt,
			"findings":      findingRows,
		}
		if ptr := strings.TrimSpace(record.OriginalPtr); ptr != "" {
			entry["original_ptr"] = ptr
		}
		if ptr := strings.TrimSpace(record.RedactedPtr); ptr != "" {
			entry["redacted_ptr"] = ptr
		}
		items = append(items, entry)
	}
	sort.Slice(items, func(i, j int) bool {
		return policybundles.StringFromAny(items[i]["created_at"]) > policybundles.StringFromAny(items[j]["created_at"])
	})
	return items, nil
}

// timestampFromMicros forwards to timeutil.FromMicros. See task-e396a874.
func timestampFromMicros(value int64) string {
	return timeutil.FromMicros(value)
}

func (s *server) handleListPolicyBundleSnapshots(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyRead, []string{"admin"}, s.configSvc) {
		return
	}
	snapshots, _, err := s.loadPolicySnapshots(r.Context())
	if err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	items := make([]policybundles.PolicyBundleSnapshotSummary, 0, len(snapshots))
	for _, snap := range snapshots {
		items = append(items, policybundles.PolicyBundleSnapshotSummary{
			ID:        snap.ID,
			CreatedAt: snap.CreatedAt,
			Note:      snap.Note,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt > items[j].CreatedAt })
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, map[string]any{"items": items})
}

func (s *server) handleCapturePolicyBundleSnapshot(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyWrite, []string{"admin"}, s.configSvc) {
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	_ = decodeJSONBody(w, r, &body)

	bundles, _, err := s.loadPolicyBundles(r.Context())
	if err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	hash, err := packs.HashValue(bundles)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "failed to hash bundles")
		return
	}
	timestamp := time.Now().UTC().Format(time.RFC3339)
	id := timestamp + "-" + hash[:10]
	snapshot := policybundles.PolicyBundleSnapshot{
		ID:        id,
		CreatedAt: timestamp,
		Note:      strings.TrimSpace(body.Note),
		Bundles:   bundles,
	}

	// Contract class: capturing a snapshot creates a rollback target, so the
	// snapshot is saved only after its audit entry is stored.
	if err := s.appendPolicyAudit(r.Context(), policybundles.PolicyAuditEntry{
		Action: "snapshot", ResourceType: "policy", ResourceID: snapshot.ID, ResourceName: snapshot.ID,
		ActorID: policybundles.PolicyActorID(r), Role: policybundles.PolicyRole(r), Message: "capture policy snapshot " + snapshot.ID,
	}); err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	if err := s.storePolicyBundleSnapshots(r.Context(), snapshot); err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, snapshot)
}

func (s *server) handleGetPolicyBundleSnapshot(w http.ResponseWriter, r *http.Request) {
	if !s.requireStoreAndPermissionOrRole(w, r, auth.PermPolicyRead, []string{"admin"}, s.configSvc) {
		return
	}
	snapshotID := strings.TrimSpace(r.PathValue("id"))
	if snapshotID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "snapshot id required")
		return
	}
	snapshots, _, err := s.loadPolicySnapshots(r.Context())
	if err != nil {
		writeInternalError(w, r, "policy operation", err)
		return
	}
	for _, snap := range snapshots {
		if snap.ID == snapshotID {
			w.Header().Set("Content-Type", "application/json")
			writeJSON(w, snap)
			return
		}
	}
	writeErrorJSON(w, http.StatusNotFound, "snapshot not found")
}

func (s *server) loadPolicyBundles(ctx context.Context) (map[string]any, string, error) {
	doc, err := s.configSvc.Get(ctx, configsvc.Scope(packs.PolicyConfigScope), packs.PolicyConfigID)
	if err != nil {
		if errors.Is(err, redis.Nil) {
			bundles := map[string]any{}
			if addErr := s.addWorkflowPolicyOverrideBundles(ctx, bundles); addErr != nil {
				return nil, "", addErr
			}
			return bundles, "", nil
		}
		return nil, "", err
	}
	raw := packs.NormalizeJSON(doc.Data[packs.PolicyConfigKey])
	bundles, _ := raw.(map[string]any)
	if bundles == nil {
		bundles = map[string]any{}
	}
	if err := s.addWorkflowPolicyOverrideBundles(ctx, bundles); err != nil {
		return nil, "", err
	}
	updatedAt := ""
	if !doc.Updated.IsZero() {
		updatedAt = doc.Updated.UTC().Format(time.RFC3339)
	}
	return bundles, updatedAt, nil
}

func (s *server) loadPolicySnapshots(ctx context.Context) ([]policybundles.PolicyBundleSnapshot, *configsvc.Document, error) {
	doc, err := s.configSvc.Get(ctx, configsvc.Scope(policybundles.PolicySnapshotsScope), policybundles.PolicySnapshotsID)
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return []policybundles.PolicyBundleSnapshot{}, nil, nil
		}
		return nil, nil, err
	}
	raw := packs.NormalizeJSON(doc.Data[policybundles.PolicySnapshotsKey])
	if raw == nil {
		return []policybundles.PolicyBundleSnapshot{}, doc, nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, nil, err
	}
	var snapshots []policybundles.PolicyBundleSnapshot
	if err := json.Unmarshal(data, &snapshots); err != nil {
		return nil, nil, err
	}
	return snapshots, doc, nil
}

func (s *server) savePolicySnapshots(ctx context.Context, snapshots []policybundles.PolicyBundleSnapshot, doc *configsvc.Document) error {
	if doc == nil {
		doc = &configsvc.Document{Scope: configsvc.Scope(policybundles.PolicySnapshotsScope), ScopeID: policybundles.PolicySnapshotsID, Data: map[string]any{}}
	}
	if doc.Data == nil {
		doc.Data = map[string]any{}
	}
	payload, err := json.Marshal(snapshots)
	if err != nil {
		return fmt.Errorf("policy bundle save snapshots marshal: %w", err)
	}
	var data any
	if err := json.Unmarshal(payload, &data); err != nil {
		return fmt.Errorf("policy bundle save snapshots unmarshal: %w", err)
	}
	doc.Data[policybundles.PolicySnapshotsKey] = data
	return s.configSvc.Set(ctx, doc)
}

func (s *server) loadPolicyBundlesWithDoc(ctx context.Context) (map[string]any, *configsvc.Document, error) {
	doc, err := s.configSvc.Get(ctx, configsvc.Scope(packs.PolicyConfigScope), packs.PolicyConfigID)
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return map[string]any{}, nil, nil
		}
		return nil, nil, err
	}
	raw := packs.NormalizeJSON(doc.Data[packs.PolicyConfigKey])
	bundles, _ := raw.(map[string]any)
	if bundles == nil {
		bundles = map[string]any{}
	}
	return bundles, doc, nil
}

// buildPolicyBundleSnapshot returns a snapshot of a deep copy of bundles. For
// no bundles it returns the zero snapshot, whose empty ID names no snapshot.
func buildPolicyBundleSnapshot(bundles map[string]any, note string) (policybundles.PolicyBundleSnapshot, error) {
	if len(bundles) == 0 {
		return policybundles.PolicyBundleSnapshot{}, nil
	}
	hash, err := packs.HashValue(bundles)
	if err != nil {
		return policybundles.PolicyBundleSnapshot{}, err
	}
	timestamp := time.Now().UTC().Format(time.RFC3339)
	copyBundles, ok := packs.DeepCopy(bundles).(map[string]any)
	if !ok || copyBundles == nil {
		copyBundles = policybundles.CloneBundleMap(bundles)
	}
	return policybundles.PolicyBundleSnapshot{
		ID:        timestamp + "-" + hash[:10],
		CreatedAt: timestamp,
		Note:      strings.TrimSpace(note),
		Bundles:   copyBundles,
	}, nil
}

// storePolicyBundleSnapshots puts snapshots ahead of the stored ones in the
// order given, so the last is newest, and keeps 10. It skips a snapshot with
// no ID and writes nothing when none is left.
func (s *server) storePolicyBundleSnapshots(ctx context.Context, snapshots ...policybundles.PolicyBundleSnapshot) error {
	snapshots = slices.DeleteFunc(snapshots, func(snap policybundles.PolicyBundleSnapshot) bool { return snap.ID == "" })
	if len(snapshots) == 0 {
		return nil
	}
	stored, doc, err := s.loadPolicySnapshots(ctx)
	if err != nil {
		return err
	}
	slices.Reverse(snapshots)
	stored = append(snapshots, stored...)
	if len(stored) > 10 {
		stored = stored[:10]
	}
	return s.savePolicySnapshots(ctx, stored, doc)
}

// storeCommittedPolicySnapshots stores the snapshots a committed policy change
// names. The change and its audit entry are already stored, so a failure is
// logged and the request still succeeds.
func (s *server) storeCommittedPolicySnapshots(ctx context.Context, before, after policybundles.PolicyBundleSnapshot) {
	if err := s.storePolicyBundleSnapshots(ctx, before, after); err != nil {
		slog.Error("policy snapshots not stored after the policy change", "snapshot_before", before.ID, "snapshot_after", after.ID, "error", err)
	}
}

const (
	// policyAuditAttempts caps how often a policy audit write re-reads its
	// documents after a concurrent change before it gives up.
	policyAuditAttempts = 8
	// policyAuditTimeout only stops new attempts. Each Redis command is
	// bounded by the client's own dial, read and write timeouts.
	policyAuditTimeout = 10 * time.Second
)

// loadPolicyAudit merges the policy audit log and the entries committed with
// system/policy writes, newest first.
func (s *server) loadPolicyAudit(ctx context.Context) ([]policybundles.PolicyAuditEntry, error) {
	entries := []policybundles.PolicyAuditEntry{}
	for _, id := range []string{policybundles.PolicyAuditID, policybundles.PolicyWriteAuditID} {
		doc, err := s.configSvc.Get(ctx, configsvc.Scope(policybundles.PolicyAuditScope), id)
		if err != nil && !errors.Is(err, redis.Nil) {
			return nil, err
		}
		docEntries, err := policyAuditEntriesFromDoc(doc)
		if err != nil {
			return nil, err
		}
		entries = append(entries, docEntries...)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].CreatedAt > entries[j].CreatedAt })
	return entries, nil
}

// normalizePolicyAuditEntry fills an empty CreatedAt and ID. It runs once per
// entry, so every retry stores the same ID.
func normalizePolicyAuditEntry(entry policybundles.PolicyAuditEntry) policybundles.PolicyAuditEntry {
	if entry.CreatedAt == "" {
		entry.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if entry.ID == "" {
		payload := entry.Action + "|" + entry.ResourceType + "|" + entry.ResourceID + "|" + strings.Join(entry.BundleIDs, ",") + "|" + entry.CreatedAt
		sum := sha256.Sum256([]byte(payload))
		entry.ID = entry.CreatedAt + "-" + hex.EncodeToString(sum[:6])
	}
	return entry
}

// policyAuditEntriesFromDoc parses an audit document's entries list. A
// missing document or list is empty; a list that does not parse is an error.
func policyAuditEntriesFromDoc(doc *configsvc.Document) ([]policybundles.PolicyAuditEntry, error) {
	entries := []policybundles.PolicyAuditEntry{}
	if doc == nil {
		return entries, nil
	}
	raw := packs.NormalizeJSON(doc.Data[policybundles.PolicyAuditKey])
	if raw == nil {
		return entries, nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("policy audit entries: %w", err)
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("policy audit entries: %w", err)
	}
	return entries, nil
}

// policyAuditTenant returns the tenant to record on entry: the job's stored
// tenant for a job entry, otherwise the tenant of a caller without
// cross-tenant access. It returns "" when neither is known.
func (s *server) policyAuditTenant(ctx context.Context, entry policybundles.PolicyAuditEntry) string {
	if entry.ResourceType == "job" {
		if s.jobStore == nil {
			return ""
		}
		tenant, err := s.jobStore.GetTenant(ctx, entry.ResourceID)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(tenant)
	}
	if authCtx := auth.FromContext(ctx); authCtx != nil && !authCtx.AllowCrossTenant {
		return strings.TrimSpace(authCtx.Tenant)
	}
	return ""
}

// policyAuditListScope returns the tenant r's caller may list entries of and
// true, or false when auth is off or the caller has cross-tenant access. A
// caller with no auth context is scoped to "", which no entry matches.
func (s *server) policyAuditListScope(r *http.Request) (string, bool) {
	if s.auth == nil {
		return "", false
	}
	authCtx := auth.FromRequest(r)
	if authCtx == nil {
		return "", true
	}
	return strings.TrimSpace(authCtx.Tenant), !authCtx.AllowCrossTenant
}

// prependPolicyAuditEntry puts added, given in append order, first in doc's
// entries list, newest first, and keeps the newest 500. A list that does not
// parse leaves doc unchanged.
func prependPolicyAuditEntry(doc *configsvc.Document, added ...policybundles.PolicyAuditEntry) error {
	entries, err := policyAuditEntriesFromDoc(doc)
	if err != nil {
		return err
	}
	newest := slices.Clone(added)
	slices.Reverse(newest)
	entries = append(newest, entries...)
	if len(entries) > 500 {
		entries = entries[:500]
	}
	payload, err := json.Marshal(entries)
	if err != nil {
		return fmt.Errorf("policy audit marshal entries: %w", err)
	}
	var data any
	if err := json.Unmarshal(payload, &data); err != nil {
		return fmt.Errorf("policy audit unmarshal entries: %w", err)
	}
	if doc.Data == nil {
		doc.Data = map[string]any{}
	}
	doc.Data[policybundles.PolicyAuditKey] = data
	return nil
}

// storePolicyAudit stores entry in the policy audit log whatever happens to
// the request context. It retries a concurrent change to the log, refuses to
// replace an entries list it cannot parse, and logs and returns a failure.
// The returned entry is normalized and stored; no SIEM event is sent.
func (s *server) storePolicyAudit(ctx context.Context, entry policybundles.PolicyAuditEntry) (policybundles.PolicyAuditEntry, error) {
	entry = normalizePolicyAuditEntry(entry)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), policyAuditTimeout)
	defer cancel()
	if entry.Tenant == "" {
		entry.Tenant = s.policyAuditTenant(ctx, entry)
	}
	err := s.policyAudit.append(entry, func(batch []policybundles.PolicyAuditEntry) error {
		return s.configSvc.SetWithRetry(ctx, configsvc.Scope(policybundles.PolicyAuditScope), policybundles.PolicyAuditID, policyAuditAttempts,
			func(doc *configsvc.Document) error { return prependPolicyAuditEntry(doc, batch...) })
	})
	if err != nil {
		slog.Error("policy audit entry not persisted", "action", entry.Action, "resource_type", entry.ResourceType, "resource_id", entry.ResourceID, "error", err)
		return policybundles.PolicyAuditEntry{}, fmt.Errorf("policy bundle append audit: %w", err)
	}
	return entry, nil
}

// appendPolicyAudit stores entry durably before exporting it to SIEM.
func (s *server) appendPolicyAudit(ctx context.Context, entry policybundles.PolicyAuditEntry) error {
	entry, err := s.storePolicyAudit(ctx, entry)
	if err != nil {
		return err
	}
	// Fan-out to SIEM exporter (non-blocking) after persistence.
	if s.auditExporter != nil {
		s.auditExporter.Send(policybundles.AuditEntryToSIEM(entry, s.tenant))
	}

	return nil
}

// commitPolicyWithAudit stores the system/policy document produced by apply
// and entry in one Redis transaction: both are stored, or neither is. apply
// runs on a freshly read system/policy document on every attempt, so it must
// change only that document. A refusal from apply writes nothing and is
// returned unwrapped. Like appendPolicyAudit, it does not depend on the
// request context. The SIEM fan-out runs only after the commit; the caller
// publishes the config change after a nil return, as other policy writers do.
func (s *server) commitPolicyWithAudit(ctx context.Context, apply func(doc *configsvc.Document) error, entry policybundles.PolicyAuditEntry) error {
	return s.commitConfigWithPolicyAudit(ctx, configsvc.Scope(packs.PolicyConfigScope), packs.PolicyConfigID, apply, entry)
}

// commitConfigWithPolicyAudit atomically stores the target document and audit.
// The target must share the policy write-audit document's Redis Cluster slot.
func (s *server) commitConfigWithPolicyAudit(ctx context.Context, scope configsvc.Scope, id string, apply func(doc *configsvc.Document) error, entry policybundles.PolicyAuditEntry) error {
	entry = normalizePolicyAuditEntry(entry)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), policyAuditTimeout)
	defer cancel()
	if entry.Tenant == "" {
		entry.Tenant = s.policyAuditTenant(ctx, entry)
	}
	getOrNew := func(scope configsvc.Scope, id string) (*configsvc.Document, error) {
		doc, err := s.configSvc.Get(ctx, scope, id)
		if errors.Is(err, redis.Nil) {
			return &configsvc.Document{Scope: scope, ScopeID: id, Data: map[string]any{}}, nil
		}
		return doc, err
	}
	var err error
	for range policyAuditAttempts {
		policyDoc, policyErr := getOrNew(scope, id)
		auditDoc, auditErr := getOrNew(configsvc.Scope(policybundles.PolicyAuditScope), policybundles.PolicyWriteAuditID)
		if err = errors.Join(policyErr, auditErr); err != nil {
			break
		}
		if err := apply(policyDoc); err != nil {
			return err
		}
		if err = prependPolicyAuditEntry(auditDoc, entry); err != nil {
			break
		}
		if err = s.configSvc.SetAll(ctx, policyDoc, auditDoc); !errors.Is(err, configsvc.ErrRevisionConflict) {
			break
		}
	}
	if err != nil {
		slog.Error("policy write and audit entry not committed", "action", entry.Action, "resource_id", entry.ResourceID, "error", err)
		return fmt.Errorf("policy write with audit: %w", err)
	}

	// Fan-out to SIEM exporter (non-blocking) after the commit.
	if s.auditExporter != nil {
		s.auditExporter.Send(policybundles.AuditEntryToSIEM(entry, s.tenant))
	}
	return nil
}

// errPolicyChanged reports that system/policy changed after a handler read it.
var errPolicyChanged = errors.New("policy changed after it was read")

// policyRevision is the revision of doc, or 0 when there is no document.
func policyRevision(doc *configsvc.Document) int64 {
	if doc == nil {
		return 0
	}
	return doc.Revision
}

// commitPolicyBundles stores bundles as the system/policy bundle map together
// with entry through commitPolicyWithAudit. Like configsvc.Set, it refuses to
// write over a change made after the handler read system/policy at
// readRevision (0 when it found no document): that returns errPolicyChanged
// and stores nothing.
func (s *server) commitPolicyBundles(ctx context.Context, readRevision int64, bundles map[string]any, entry policybundles.PolicyAuditEntry) error {
	if policyChangeApprovalRequired() {
		current, doc, err := s.loadPolicyBundlesWithDoc(ctx)
		if err != nil {
			return err
		}
		if policyRevision(doc) != readRevision {
			return errPolicyChanged
		}
		if policyChangeSensitive(current, bundles) {
			return s.proposePolicyChange(ctx, readRevision, bundles, entry)
		}
	}
	return s.commitPolicyWithAudit(ctx, func(doc *configsvc.Document) error {
		if doc.Revision != readRevision {
			return errPolicyChanged
		}
		if doc.Data == nil {
			doc.Data = map[string]any{}
		}
		doc.Data[packs.PolicyConfigKey] = bundles
		return nil
	}, entry)
}

// writePolicyCommitError answers a pending change with 202, a conflicting
// policy write with 409, and other failures with 500.
func writePolicyCommitError(w http.ResponseWriter, r *http.Request, op string, err error) {
	var pending *policyChangePendingError
	if errors.As(err, &pending) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		writeJSON(w, map[string]string{"status": "pending_approval", "change_id": pending.ChangeID})
		return
	}
	if errors.Is(err, errPolicyChanged) {
		writeJSONError(w, http.StatusConflict, errorCodePolicyVersionConflict, "policy changed during the write; retry")
		return
	}
	writeInternalError(w, r, op, err)
}
