package safetykernel

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/cordum/cordum/core/infra/config"
	"github.com/stretchr/testify/require"
)

func TestPolicyIdentityScannerNamePrecedence(t *testing.T) {
	for _, tc := range []struct{ name, first, last, canonical string }{
		{"secret alias", "secret", "secret_leak", "secret"},
		{"injection alias", "code_injection", "injection", "injection"},
		{"case and whitespace", " IDENTITY ", "identity", "identity"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "scanners.yaml")
			t.Setenv(envOutputScannersPath, path)
			winner := fmt.Sprintf("scanners:\n  %q:\n    patterns: [{regex: BRAVO}]\n", tc.canonical)
			require.NoError(t, os.WriteFile(path, []byte(winner), 0600))
			want := scannerIdentityDecision(t, tc.canonical, "BRAVO")
			require.Equal(t, "quarantine", want.Decision)
			require.Len(t, want.Findings, 1)
			content := fmt.Sprintf("scanners:\n  %q:\n    patterns: [{regex: ALPHA}]\n  %q:\n    patterns: [{regex: BRAVO}]\n", tc.first, tc.last)
			require.NoError(t, os.WriteFile(path, []byte(content), 0600))
			for i := 0; i < 32; i++ {
				for _, probe := range []struct{ content, decision string }{{"BRAVO", "quarantine"}, {"ALPHA", "allow"}} {
					got := scannerIdentityDecision(t, tc.canonical, probe.content)
					require.Equal(t, probe.decision, got.Decision, "load %d", i)
					if probe.decision == "allow" {
						require.Empty(t, got.Findings)
					} else {
						require.Len(t, got.Findings, 1)
					}
					require.Equal(t, want.PolicySnapshot, got.PolicySnapshot, "load %d must identify only the installed winner", i)
				}
			}
		})
	}
}

func TestPolicyIdentityScannerSkipsUncompiledOverrides(t *testing.T) {
	for _, tc := range []struct{ name, base, extra, probe string }{
		{"invalid later alias", "  secret:\n    patterns: [{regex: BRAVO}]\n", "  secret_leak:\n    patterns: [{regex: '['}]\n", "BRAVO"},
		{"empty name", "  secret:\n    patterns: [{regex: BRAVO}]\n", "  ' ':\n    patterns: [{regex: ALPHA}]\n", "BRAVO"},
		{"no compiled overrides", "", "  custom:\n    patterns: [{regex: '['}]\n", "-----BEGIN PRIVATE KEY-----"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "scanners.yaml")
			t.Setenv(envOutputScannersPath, path)
			require.NoError(t, os.WriteFile(path, []byte("scanners:\n"+tc.base), 0600))
			before := scannerIdentityDecision(t, "secret", tc.probe)
			require.Equal(t, "quarantine", before.Decision)
			require.NotEmpty(t, before.Findings)
			require.NoError(t, os.WriteFile(path, []byte("scanners:\n"+tc.base+tc.extra), 0600))
			after := scannerIdentityDecision(t, "secret", tc.probe)
			require.Equal(t, before, after)
		})
	}
}

func TestPolicyIdentityScannerTracksInstalledWinner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scanners.yaml")
	t.Setenv(envOutputScannersPath, path)
	content := "scanners:\n  secret:\n    patterns: [{regex: LOSER}]\n  secret_leak:\n    patterns: [{regex: %s}]\n"
	require.NoError(t, os.WriteFile(path, []byte(fmt.Sprintf(content, "BRAVO")), 0600))
	before := scannerIdentityDecision(t, "secret", "BRAVO")
	require.Equal(t, "quarantine", before.Decision)
	require.Len(t, before.Findings, 1)
	require.NoError(t, os.WriteFile(path, []byte(fmt.Sprintf(content, "ALPHA")), 0600))
	after := scannerIdentityDecision(t, "secret", "BRAVO")
	require.NotEqual(t, before.PolicySnapshot, after.PolicySnapshot)
	require.Equal(t, "allow", after.Decision)
	require.Empty(t, after.Findings)
}

func scannerIdentityDecision(t *testing.T, name, content string) *OutputEvaluateResponse {
	t.Helper()
	scanners, digest := loadOutputScannersWithDigest()
	s := &server{scanners: scanners, scannerDigest: digest}
	policy := &config.SafetyPolicy{
		DefaultTenant: "default", DefaultDecision: "allow",
		OutputPolicy: config.OutputPolicyConfig{Enabled: true, FailMode: "closed"},
		OutputRules: []config.OutputPolicyRule{{
			ID: "scanner-identity", Decision: "quarantine",
			Match: config.OutputPolicyMatch{Topics: []string{"job.*"}, Scanners: []string{name}},
		}},
	}
	identity, err := s.policyIdentity("", policy, nil)
	require.NoError(t, err)
	require.NotEmpty(t, identity)
	require.NoError(t, s.setPolicy(context.Background(), policy, identity))
	response, err := s.EvaluateOutput(context.Background(), &OutputEvaluateRequest{
		Topic: "job.scanner-identity", Tenant: "default", OutputContent: []byte(content),
	})
	require.NoError(t, err)
	require.Equal(t, identity, response.PolicySnapshot)
	return response
}
