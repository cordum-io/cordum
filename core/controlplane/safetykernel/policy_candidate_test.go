package safetykernel

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cordum/cordum/core/audit"
	"github.com/cordum/cordum/core/infra/config"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
)

func TestValidatePolicyCandidate(t *testing.T) {
	cases := []struct {
		name, decision, pattern, scanner, detector string
		scope                                      *config.ScopeConfig
		want                                       string
	}{
		{name: "decision", decision: "typo", want: "invalid decision"},
		{name: "complexity", pattern: "(a+)+", want: "(a+)+"},
		{name: "syntax", pattern: "[", want: "["},
		{name: "scanner", scanner: "missing-scanner", want: "missing-scanner"},
		{name: "detector", detector: "missing-detector", want: "missing-detector"},
		{name: "scope", scope: &config.ScopeConfig{}, want: "scope"},
	}
	for _, kind := range []string{"input", "output"} {
		for _, tc := range cases {
			if kind == "output" && tc.scope != nil {
				continue
			}
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				decision := tc.decision
				if decision == "" {
					decision = "deny"
				}
				policy := candidateRule(kind, decision, []string{tc.pattern}, []string{tc.scanner}, []string{tc.detector}, tc.scope)
				for _, registry := range []map[string]OutputScanner{defaultOutputScanners(), nil} {
					err := ValidatePolicyCandidate(policy, registry)
					if registry == nil && (tc.scanner != "" || tc.detector != "") {
						require.NoError(t, err)
						continue
					}
					require.ErrorContains(t, err, kind+" rule")
					require.ErrorContains(t, err, "candidate-"+kind)
					require.ErrorContains(t, err, tc.want)
				}
			})
		}
	}
}

func TestPolicyCandidateReloadRejectsWithoutSideEffects(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		want          []string
	}{
		{"pattern", candidateGuard("["), []string{"candidate-guard"}},
		{"malformed", "default_decision: maybe\ninput_rules: not-a-list\n", []string{"candidate/guard", "/default_decision", "/input_rules"}},
		{"unknown-properties", "alpha: true\nbeta: false\n\"quote'and,comma\": true\n", []string{"candidate/guard", "additionalProperties 'alpha', 'beta', 'quote\\'and,comma' not allowed"}},
		{"syntax", "input_rules: [\n", []string{"candidate/guard", "yaml:"}},
	} {
		t.Run(tc.name, func(t *testing.T) { checkCandidateReloadRejection(t, tc.content, tc.want) })
	}
}

func checkCandidateReloadRejection(t *testing.T, invalid string, want []string) {
	t.Helper()
	pseEnv(t, false)
	h := newPSEStore(t)
	h.srv.tagDeriverRegistry = NewTagDeriverRegistry()
	sender := &capturingSender{}
	h.srv.policyAuditSender = sender
	identityTopics(t, h, "initial-tag")
	good := map[string]any{"candidate/stable": candidateStable, "candidate/guard": candidateGuard(`release-marker-[0-9]+`)}
	h.publish(t, good)
	require.NoError(t, h.reload())
	require.Equal(t, pb.DecisionType_DECISION_TYPE_DENY, candidateProbe(t, h))
	before, digest, version := h.identity(t), h.srv.tagDeriverDigest, h.srv.policyVersion.Load()
	count := testutil.ToFloat64(policyCandidateRejectedTotal)
	identityTopics(t, h, "changed-tag")
	bad := map[string]any{"candidate/stable": candidateStable, "candidate/guard": invalid}
	h.publish(t, bad)
	for range 64 {
		err := h.reload()
		require.ErrorIs(t, err, errInvalidPolicyCandidate)
		require.Equal(t, before, h.identity(t))
		require.Equal(t, digest, h.srv.tagDeriverDigest)
		require.Equal(t, version, h.srv.policyVersion.Load())
		require.Equal(t, pb.DecisionType_DECISION_TYPE_DENY, candidateProbe(t, h))
		tags, ok := h.srv.tagDeriverRegistry.Derive("job.identity", map[string]string{"mcp.tool": "probe"}, nil)
		require.True(t, ok)
		require.Equal(t, []string{"cinitial-tag"}, tags)
	}
	require.Equal(t, count+1, testutil.ToFloat64(policyCandidateRejectedTotal))
	events := sender.snapshot()
	require.Len(t, events, 1)
	require.Equal(t, audit.EventPolicyChange, events[0].EventType)
	require.Equal(t, "rejected", events[0].Decision)
	require.Equal(t, before.snapshot, events[0].PolicyVersion)
	for _, detail := range want {
		require.Contains(t, events[0].Reason, detail)
	}
	checkCandidateRecovery(t, h, good, bad, sender, count)
}

func checkCandidateRecovery(t *testing.T, h *pseStore, good, bad map[string]any, sender *capturingSender, count float64) {
	t.Helper()
	// Returning to the unchanged active candidate clears rejection deduplication.
	identityTopics(t, h, "initial-tag")
	h.publish(t, good)
	require.NoError(t, h.reload())
	h.publish(t, bad)
	require.ErrorIs(t, h.reload(), errInvalidPolicyCandidate)
	require.Equal(t, count+2, testutil.ToFloat64(policyCandidateRejectedTotal))
	require.Len(t, sender.snapshot(), 2)
	// A valid changed candidate applies the new derivers and identity together.
	identityTopics(t, h, "accepted-tag")
	h.publish(t, good)
	before := h.identity(t)
	require.NoError(t, h.reload())
	require.NotEqual(t, before.snapshot, h.identity(t).snapshot)
	tags, ok := h.srv.tagDeriverRegistry.Derive("job.identity", map[string]string{"mcp.tool": "probe"}, nil)
	require.True(t, ok)
	require.Equal(t, []string{"caccepted-tag"}, tags)
}

func TestPolicyCandidateLoadFailureDoesNotCountAsRejection(t *testing.T) {
	pseEnv(t, false)
	h := newPSEStore(t)
	sender := &capturingSender{}
	h.srv.policyAuditSender = sender
	h.publish(t, map[string]any{"policy": candidateStable})
	require.NoError(t, h.reload())
	before := h.identity(t)
	count := testutil.ToFloat64(policyCandidateRejectedTotal)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := h.srv.reloadPolicy(ctx, h.loader, "poll")
	require.Error(t, err)
	require.NotErrorIs(t, err, errInvalidPolicyCandidate)
	require.Equal(t, before, h.identity(t))
	require.Equal(t, count, testutil.ToFloat64(policyCandidateRejectedTotal))
	require.Empty(t, sender.snapshot())
}

func TestPolicyCandidateInvalidFileStopsStartup(t *testing.T) {
	pseEnv(t, false)
	t.Setenv("SAFETY_POLICY_CONFIG_DISABLE", "1")
	t.Setenv("CORDUM_OTEL_ENDPOINT", "")
	policyPath := filepath.Join(t.TempDir(), "policy.yaml")
	require.NoError(t, os.WriteFile(policyPath, []byte(candidateGuard("[")), 0600))
	probe, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, probe.Close()) })
	addr := probe.Addr().String()
	// The occupied service address bounds the pre-fix run without starting a
	// kernel. Outbound NATS/Redis attempts remain observable in the accept queue.
	err = RunWithEntitlements(&config.Config{
		SafetyPolicyPath: policyPath, SafetyKernelAddr: addr,
		NatsURL: "nats://" + addr, RedisURL: "redis://" + addr,
	}, nil)
	require.NoError(t, probe.SetDeadline(time.Now().Add(25*time.Millisecond)))
	conn, acceptErr := probe.Accept()
	if conn != nil {
		require.NoError(t, conn.Close())
		t.Error("invalid candidate opened an outbound connection")
	} else {
		var timeout net.Error
		require.ErrorAs(t, acceptErr, &timeout)
		require.True(t, timeout.Timeout())
	}
	require.ErrorContains(t, err, "candidate-guard")
}

func candidateRule(kind, decision string, patterns, scanners, detectors []string, scope *config.ScopeConfig) *config.SafetyPolicy {
	if kind == "input" {
		return &config.SafetyPolicy{InputRules: []config.InputPolicyRule{{
			ID: "candidate-input", Decision: decision, Match: config.InputPolicyMatch{
				ContentPatterns: patterns, Scanners: scanners, Detectors: detectors, Scope: scope,
			},
		}}}
	}
	return &config.SafetyPolicy{OutputRules: []config.OutputPolicyRule{{
		ID: "candidate-output", Decision: decision, Match: config.OutputPolicyMatch{
			ContentPatterns: patterns, Scanners: scanners, Detectors: detectors,
		},
	}}}
}

func TestValidatePolicyCandidateAggregatesProblems(t *testing.T) {
	policy := candidateRule("input", "typo", []string{"[", "(a+)+", "valid"}, []string{"missing-input"}, nil, &config.ScopeConfig{})
	policy.OutputRules = candidateRule("output", "typo", []string{"["}, nil, []string{"missing-output"}, nil).OutputRules
	err := ValidatePolicyCandidate(policy, defaultOutputScanners())
	require.Error(t, err)
	require.Equal(t, 8, len(strings.Split(err.Error(), "\n")), err.Error())
	for _, want := range []string{"candidate-input", "candidate-output", "invalid decision", "scope", "missing-input", "missing-output", "[", "(a+)+"} {
		require.ErrorContains(t, err, want)
	}
	// Validation errors must be stable across repeated polls of the same candidate.
	require.EqualError(t, ValidatePolicyCandidate(policy, defaultOutputScanners()), err.Error())
}

func TestValidatePolicyCandidateValidAndSkippedRules(t *testing.T) {
	for _, kind := range []string{"input", "output"} {
		t.Run(kind, func(t *testing.T) {
			policy := candidateRule(kind, " DENY ", []string{" ", "marker-[0-9]+"}, []string{"secret_leak"}, []string{"code_injection"}, nil)
			require.NoError(t, ValidatePolicyCandidate(policy, defaultOutputScanners()))
			count := testutil.ToFloat64(scannerUnknownTotal)
			require.NoError(t, ValidatePolicyCandidate(policy, nil))
			require.Equal(t, count, testutil.ToFloat64(scannerUnknownTotal), "nil registry must skip reference diagnostics")
			policy = candidateRule(kind, "deny", []string{" "}, nil, nil, nil)
			require.NoError(t, ValidatePolicyCandidate(policy, defaultOutputScanners()))
			policy = candidateRule(kind, "typo", []string{"["}, []string{"missing"}, nil, &config.ScopeConfig{})
			if kind == "input" {
				policy.InputRules[0].Enabled = boolPtr(false)
			} else {
				policy.OutputRules[0].Enabled = boolPtr(false)
			}
			require.NoError(t, ValidatePolicyCandidate(policy, defaultOutputScanners()))
		})
	}
	require.NoError(t, ValidatePolicyCandidate(nil, nil))
	// Unlike nil, an explicitly empty registry must reject requested scanners.
	policy := candidateRule("input", "deny", nil, []string{"secret"}, nil, nil)
	require.ErrorContains(t, ValidatePolicyCandidate(policy, map[string]OutputScanner{}), "secret")
	require.ErrorContains(t, ValidatePolicyCandidate(policy, map[string]OutputScanner{"secret": nil}), "secret")
}
