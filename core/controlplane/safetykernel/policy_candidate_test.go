package safetykernel

import (
	"strings"
	"testing"

	"github.com/cordum/cordum/core/infra/config"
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
			require.NoError(t, ValidatePolicyCandidate(policy, nil))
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
