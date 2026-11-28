package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cordum/cordum/core/controlplane/gateway/packs"
	"github.com/cordum/cordum/core/controlplane/gateway/policybundles"
	"github.com/cordum/cordum/core/infra/config"
	"github.com/cordum/cordum/core/policysign"
	"github.com/stretchr/testify/require"
)

func candidateOutputContent(pattern string) string {
	return fmt.Sprintf(`output_rules:
  - id: candidate-output
    decision: quarantine
    match:
      content_patterns: [%q]
`, pattern)
}

func candidateSeedBundles(t *testing.T, s *server, bundles map[string]any) {
	t.Helper()
	doc, err := getConfigDoc(context.Background(), s.configSvc, packs.PolicyConfigScope, packs.PolicyConfigID)
	require.NoError(t, err)
	doc.Data[packs.PolicyConfigKey] = bundles
	require.NoError(t, s.configSvc.Set(context.Background(), doc))
}

func candidatePublish(t *testing.T, s *server, ids ...string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(policybundles.PolicyPublishRequest{BundleIDs: ids})
	require.NoError(t, err)
	return packMatrixRequest(s.handlePublishPolicyBundles, http.MethodPost, "/api/v1/policy/publish", body)
}

func candidateWrite(t *testing.T, s *server, path, content string) (string, func() *httptest.ResponseRecorder) {
	t.Helper()
	id := "secops/candidate"
	switch path {
	case "publish":
		candidateSeedBundles(t, s, map[string]any{
			id:                map[string]any{"content": content, "enabled": false},
			"secops/existing": map[string]any{"content": policyContent, "enabled": true},
		})
		return id, func() *httptest.ResponseRecorder { return candidatePublish(t, s, id) }
	case "bundle":
		return id, func() *httptest.ResponseRecorder { return putSignedBundle(t, s, id, content) }
	case "global":
		return globalBundleKeyOutput, func() *httptest.ResponseRecorder {
			return putPolicyGlobal(t, s, globalPolicyPutRequest{Sections: map[string]globalPolicyPutRequestSection{
				globalSectionOutputRules: {Content: content},
			}})
		}
	default:
		t.Fatalf("unknown path %q", path)
		return "", nil
	}
}

func TestPolicyCandidateWriteValidation(t *testing.T) {
	for _, path := range []string{"publish", "bundle", "global"} {
		for _, tc := range []struct {
			name, content string
			invalid       bool
		}{
			{"invalid-pattern", candidateOutputContent("["), true},
			{"unsafe-pattern", candidateOutputContent("(a+)+"), true},
			{"valid-pattern", candidateOutputContent("release-[0-9]+"), false},
			{"unknown-references", "output_rules:\n  - id: candidate-output\n    decision: quarantine\n    match:\n      scanners: [missing-scanner]\n      detectors: [missing-detector]\ninput_rules:\n  - id: candidate-input\n    decision: deny\n    match:\n      scanners: [missing-input-scanner]\n      detectors: [missing-input-detector]\n", false},
		} {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				clearTestSigningEnv(t)
				t.Setenv(policysign.EnvStrictMode, "off")
				s, _, _ := newTestGateway(t)
				require.Equal(t, http.StatusOK, putSignedBundle(t, s, "secops/existing", policyContent).Code)
				_, err := config.ParseSafetyPolicy([]byte(tc.content))
				require.NoError(t, err, "candidate must pass the existing parse check")
				id, drive := candidateWrite(t, s, path, tc.content)
				before := snapshotPackKeyspace(t, s)
				if tc.invalid {
					// A missing signing key must not mask candidate rejection.
					t.Setenv(policysign.EnvStrictMode, "enforce")
					candidateRequireRefusal(t, s, before, drive(), id, "candidate-output")
					return
				}
				rec := drive()
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				stored := loadRawBundle(t, s, id)
				require.Equal(t, policybundles.SanitizePolicyBundleYAML(tc.content), policybundles.SanitizePolicyBundleYAML(stored["content"].(string)))
				require.True(t, policybundles.BundleEnabled(stored))
				after := snapshotPackKeyspace(t, s)
				require.NotEqual(t, before["cfg:system:policy"], after["cfg:system:policy"])
				key := "cfg:system:" + policybundles.PolicyWriteAuditID
				require.NotEqual(t, before[key], after[key], "successful writes must still commit their audit")
			})
		}
	}
}

func candidateRequireRefusal(t *testing.T, s *server, before map[string]string, rec *httptest.ResponseRecorder, details ...string) {
	t.Helper()
	require.Empty(t, diffPackKeyspace(before, snapshotPackKeyspace(t, s)), "refusal must change no Redis document, revision, bundle, audit or snapshot")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	var body struct{ Code, Error string }
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, errorCodePolicyValidationFailed, body.Code)
	for _, detail := range details {
		require.Contains(t, body.Error, detail)
	}
}

func TestPolicyCandidatePublishValidatesEnabledSet(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("invalid-enabled-%t", enabled), func(t *testing.T) {
			clearTestSigningEnv(t)
			t.Setenv(policysign.EnvStrictMode, "off")
			s, _, _ := newTestGateway(t)
			require.Equal(t, http.StatusOK, putSignedBundle(t, s, "secops/existing", policyContent).Code)
			bad := map[string]any{"content": candidateOutputContent("[")}
			if !enabled {
				bad["enabled"] = false
			}
			candidateSeedBundles(t, s, map[string]any{
				"secops/bad":  bad,
				"secops/good": map[string]any{"content": policyContent, "enabled": false},
			})
			before := snapshotPackKeyspace(t, s)
			rec := candidatePublish(t, s, "secops/good")
			if enabled {
				candidateRequireRefusal(t, s, before, rec, "secops/bad", "candidate-output")
				return
			}
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.True(t, policybundles.BundleEnabled(loadRawBundle(t, s, "secops/good")))
			require.Equal(t, bad, loadRawBundle(t, s, "secops/bad"))
		})
	}
}

func TestPolicyCandidateDraftValidation(t *testing.T) {
	for _, path := range []string{"bundle", "global"} {
		t.Run(path, func(t *testing.T) {
			clearTestSigningEnv(t)
			t.Setenv(policysign.EnvStrictMode, "off")
			s, _, _ := newTestGateway(t)
			require.Equal(t, http.StatusOK, putSignedBundle(t, s, "secops/existing", policyContent).Code)
			before := snapshotPackKeyspace(t, s)
			content, id := candidateOutputContent("["), "secops/draft"
			var rec *httptest.ResponseRecorder
			if path == "bundle" {
				body, err := json.Marshal(policybundles.PolicyBundleUpsertRequest{Content: content, Enabled: new(false)})
				require.NoError(t, err)
				rec = packMatrixRequest(func(w http.ResponseWriter, r *http.Request) {
					r.SetPathValue("id", id)
					s.handlePutPolicyBundle(w, r)
				}, http.MethodPut, "/api/v1/policy/bundles/"+id, body)
			} else {
				id = globalBundleKeyOutput
				rec = putPolicyGlobal(t, s, globalPolicyPutRequest{Sections: map[string]globalPolicyPutRequestSection{
					globalSectionOutputRules: {Content: content, Enabled: new(false)},
				}})
			}
			candidateRequireRefusal(t, s, before, rec, id, "candidate-output")
		})
	}
}

func TestPolicyCandidateValidationAggregatesStableErrors(t *testing.T) {
	for _, path := range []string{"publish", "global"} {
		t.Run(path, func(t *testing.T) {
			clearTestSigningEnv(t)
			t.Setenv(policysign.EnvStrictMode, "off")
			s, _, _ := newTestGateway(t)
			require.Equal(t, http.StatusOK, putSignedBundle(t, s, "secops/existing", policyContent).Code)
			content := candidateOutputContent("[") + "input_rules:\n  - id: candidate-input\n    decision: deny\n    match:\n      content_patterns: ['(']\n"
			ids := []string{globalBundleKeyInput, globalBundleKeyOutput}
			var drive func() *httptest.ResponseRecorder
			if path == "publish" {
				candidateSeedBundles(t, s, map[string]any{
					ids[1]: map[string]any{"content": content, "enabled": false},
					ids[0]: map[string]any{"content": content, "enabled": false},
				})
				drive = func() *httptest.ResponseRecorder { return candidatePublish(t, s, ids...) }
			} else {
				drive = func() *httptest.ResponseRecorder {
					return putPolicyGlobal(t, s, globalPolicyPutRequest{Sections: map[string]globalPolicyPutRequestSection{
						globalSectionOutputRules: {Content: content}, globalSectionInputRules: {Content: content},
					}})
				}
			}
			before := snapshotPackKeyspace(t, s)
			var previous string
			for range 12 {
				rec := drive()
				candidateRequireRefusal(t, s, before, rec, ids[0], ids[1], "candidate-input", "candidate-output")
				var body struct{ Error string }
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
				require.Less(t, strings.Index(body.Error, ids[0]), strings.Index(body.Error, ids[1]))
				require.Equal(t, 2, strings.Count(body.Error, "input rule"))
				require.Equal(t, 2, strings.Count(body.Error, "output rule"))
				if previous != "" {
					require.Equal(t, previous, rec.Body.String(), "diagnostics must not depend on map iteration")
				}
				previous = rec.Body.String()
			}
		})
	}
}
