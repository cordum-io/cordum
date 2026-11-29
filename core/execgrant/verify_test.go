package execgrant

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cordum/cordum/core/policysign"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
	"google.golang.org/protobuf/proto"
)

func verifierTrust(t *testing.T) Trust {
	t.Helper()
	store := policysign.NewTrustStore()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, ed25519.SeedSize))
	if err := store.Add("grant-test", key.Public().(ed25519.PublicKey)); err != nil {
		t.Fatal(err)
	}
	return Trust{Keys: store, Issuers: map[string]string{"grant-test": "issuer"}, MaxDelegationDepth: 3}
}

func verifierForTest(t *testing.T) *Verifier {
	t.Helper()
	v, err := NewVerifier(verifierTrust(t))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func signedGrant(t *testing.T, g *pb.ExecutionGrant) *pb.SignedExecutionGrant {
	t.Helper()
	b := marshal(t, g) // Also permits deliberately invalid signed payloads.
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, ed25519.SeedSize))
	sig, err := policysign.Sign(key, "grant-test", append([]byte("CORDUM-EXECUTION-GRANT-SIGNATURE-V1\x00"), b...))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(sig.Value)
	if err != nil {
		t.Fatal(err)
	}
	return &pb.SignedExecutionGrant{Grant: b, KeyId: sig.KeyID, Algorithm: sig.Algorithm, Signature: raw}
}

func expectedGrant(g *pb.ExecutionGrant) Expected {
	return Expected{
		ExecutorID: g.Executor.ExecutorId, ExecutorKind: g.Executor.ExecutorKind,
		Capabilities: append([]string(nil), g.EnforcementProfile.RequiredCapabilities...),
		TenantID:     g.TenantId, PrincipalID: g.PrincipalId, AgentID: g.AgentId, SessionID: g.SessionId,
		PolicyDigest: bytes.Clone(g.PolicyDigest), Action: proto.Clone(g.Action).(*pb.ExecutionGrant_Action),
	}
}

func assertVerifyReason(t *testing.T, v *Verifier, b []byte, want Expected, now time.Time, reason Reason) {
	t.Helper()
	g, err := v.Verify(b, want, now)
	var denial *Error
	if g != nil || !errors.As(err, &denial) || denial.Reason != reason {
		t.Fatalf("grant=%v, err=%v; want nil grant and %s", g, err, reason)
	}
}

func TestNewVerifierRejectsInvalidTrust(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Trust)
	}{
		{"nil-store", func(c *Trust) { c.Keys = nil }},
		{"empty-store", func(c *Trust) { c.Keys = policysign.NewTrustStore() }},
		{"non-grant-key", func(c *Trust) {
			pub, _ := c.Keys.Lookup("grant-test")
			if err := c.Keys.Add("policy", pub); err != nil {
				t.Fatal(err)
			}
			c.Issuers["policy"] = "issuer"
		}},
		{"long-key", func(c *Trust) {
			pub, _ := c.Keys.Lookup("grant-test")
			if err := c.Keys.Add("grant-"+strings.Repeat("a", 60), pub); err != nil {
				t.Fatal(err)
			}
			c.Issuers["grant-"+strings.Repeat("a", 60)] = "issuer"
		}},
		{"no-issuer", func(c *Trust) { delete(c.Issuers, "grant-test") }},
		{"empty-issuer", func(c *Trust) { c.Issuers["grant-test"] = "" }},
		{"no-key", func(c *Trust) { c.Issuers["grant-absent"] = "issuer" }},
		{"negative-depth", func(c *Trust) { c.MaxDelegationDepth = -1 }},
		{"excess-depth", func(c *Trust) { c.MaxDelegationDepth = MaxDelegationLinks + 1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config := verifierTrust(t)
			tc.edit(&config)
			v, err := NewVerifier(config)
			if err == nil || v != nil {
				t.Fatalf("got %v, %v; want nil verifier and error", v, err)
			}
		})
	}
}

func TestVerifyEnvelope(t *testing.T) {
	cases := []struct {
		name   string
		reason Reason
		edit   func(*pb.SignedExecutionGrant) []byte
	}{
		{"too-large", TooLarge, func(e *pb.SignedExecutionGrant) []byte { return make([]byte, MaxEnvelopeBytes+1) }},
		{"malformed", Malformed, func(e *pb.SignedExecutionGrant) []byte { return []byte{0xff} }},
		{"unknown-field", UnknownField, func(e *pb.SignedExecutionGrant) []byte { return append(marshal(t, e), wireInt(99, 1)...) }},
		{"duplicate-field", Malformed, func(e *pb.SignedExecutionGrant) []byte { return append(marshal(t, e), wireBytes(4, e.Signature)...) }},
		{"out-of-order", Malformed, func(e *pb.SignedExecutionGrant) []byte {
			b := wireBytes(1, e.Grant)
			e.Grant = nil
			return append(marshal(t, e), b...)
		}},
		{"missing-grant", MissingField, func(e *pb.SignedExecutionGrant) []byte { e.Grant = nil; return marshal(t, e) }},
		{"missing-key", MissingField, func(e *pb.SignedExecutionGrant) []byte { e.KeyId = ""; return marshal(t, e) }},
		{"missing-algorithm", MissingField, func(e *pb.SignedExecutionGrant) []byte { e.Algorithm = ""; return marshal(t, e) }},
		{"missing-signature", MissingField, func(e *pb.SignedExecutionGrant) []byte { e.Signature = nil; return marshal(t, e) }},
		{"wrong-algorithm", BadSignature, func(e *pb.SignedExecutionGrant) []byte { e.Algorithm = "Ed25519"; return marshal(t, e) }},
		{"short-signature", BadSignature, func(e *pb.SignedExecutionGrant) []byte { e.Signature = e.Signature[:63]; return marshal(t, e) }},
		{"tampered-payload", BadSignature, func(e *pb.SignedExecutionGrant) []byte { e.Grant[0] ^= 1; return marshal(t, e) }},
		{"unknown-key", UnknownKey, func(e *pb.SignedExecutionGrant) []byte { e.KeyId = "grant-absent"; return marshal(t, e) }},
		{"uppercase-key", UnknownKey, func(e *pb.SignedExecutionGrant) []byte { e.KeyId = "GRANT-TEST"; return marshal(t, e) }},
		{"padded-key", UnknownKey, func(e *pb.SignedExecutionGrant) []byte { e.KeyId = " grant-test"; return marshal(t, e) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := minimalGrant()
			assertVerifyReason(t, verifierForTest(t), tc.edit(signedGrant(t, g)), expectedGrant(g), time.Unix(g.NotBeforeUnix, 0), tc.reason)
		})
	}
}

func TestVerifyAuthenticatedPayload(t *testing.T) {
	cases := []struct {
		name   string
		reason Reason
		edit   func(*pb.ExecutionGrant)
	}{
		{"unknown-version", UnknownVersion, func(g *pb.ExecutionGrant) { g.SchemaVersion++ }},
		{"missing-field", MissingField, func(g *pb.ExecutionGrant) { g.TenantId = "" }},
		{"unknown-issuer", UnknownKey, func(g *pb.ExecutionGrant) { g.IssuerId = "other" }},
		{"different-key-id", UnknownKey, func(g *pb.ExecutionGrant) { g.IssuerKeyId = "grant-other" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := minimalGrant()
			want := expectedGrant(g)
			tc.edit(g)
			assertVerifyReason(t, verifierForTest(t), marshal(t, signedGrant(t, g)), want, time.Unix(g.NotBeforeUnix, 0), tc.reason)
		})
	}
}

func TestVerifyWrongSigningKey(t *testing.T) {
	config := verifierTrust(t)
	other := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{8}, ed25519.SeedSize))
	if err := config.Keys.Add("grant-test", other.Public().(ed25519.PublicKey)); err != nil {
		t.Fatal(err)
	}
	v, err := NewVerifier(config)
	if err != nil {
		t.Fatal(err)
	}
	g := minimalGrant()
	assertVerifyReason(t, v, marshal(t, signedGrant(t, g)), expectedGrant(g), time.Unix(g.NotBeforeUnix, 0), BadSignature)
}

func TestVerifyValidGrant(t *testing.T) {
	g := minimalGrant()
	got, err := verifierForTest(t).Verify(marshal(t, signedGrant(t, g)), expectedGrant(g), time.Unix(g.NotBeforeUnix, 0))
	if err != nil || !proto.Equal(got, g) {
		t.Fatalf("got %v, %v; want original grant", got, err)
	}
}

func TestVerifyReasons(t *testing.T) {
	cases := []struct {
		reason Reason
		edit   func(*pb.SignedExecutionGrant, *Expected, *time.Time)
	}{
		{TooLarge, func(e *pb.SignedExecutionGrant, w *Expected, n *time.Time) { e.Grant = make([]byte, MaxEnvelopeBytes) }},
		{Malformed, func(e *pb.SignedExecutionGrant, w *Expected, n *time.Time) {
			e.ProtoReflect().SetUnknown(wireBytes(2, []byte(e.KeyId)))
		}},
		{UnknownField, func(e *pb.SignedExecutionGrant, w *Expected, n *time.Time) {
			e.ProtoReflect().SetUnknown(wireInt(99, 1))
		}},
		{UnknownVersion, func(e *pb.SignedExecutionGrant, w *Expected, n *time.Time) {
			g := minimalGrant()
			g.SchemaVersion++
			proto.Reset(e)
			proto.Merge(e, signedGrant(t, g))
		}},
		{MissingField, func(e *pb.SignedExecutionGrant, w *Expected, n *time.Time) { e.Grant = nil }},
		{InvalidField, func(e *pb.SignedExecutionGrant, w *Expected, n *time.Time) {
			g := minimalGrant()
			g.NotBeforeUnix = g.ExpiresAtUnix
			proto.Reset(e)
			proto.Merge(e, signedGrant(t, g))
		}},
		{BadSignature, func(e *pb.SignedExecutionGrant, w *Expected, n *time.Time) { e.Signature[0] ^= 1 }},
		{UnknownKey, func(e *pb.SignedExecutionGrant, w *Expected, n *time.Time) { e.KeyId = "grant-other" }},
		{Expired, func(e *pb.SignedExecutionGrant, w *Expected, n *time.Time) { *n = n.Add(time.Hour) }},
		{NotYetValid, func(e *pb.SignedExecutionGrant, w *Expected, n *time.Time) { *n = n.Add(-time.Hour) }},
		{WrongExecutor, func(e *pb.SignedExecutionGrant, w *Expected, n *time.Time) { w.ExecutorID = "other" }},
		{WrongTenant, func(e *pb.SignedExecutionGrant, w *Expected, n *time.Time) { w.TenantID = "other" }},
		{ActionMismatch, func(e *pb.SignedExecutionGrant, w *Expected, n *time.Time) { w.Action = nil }},
		{DigestMismatch, func(e *pb.SignedExecutionGrant, w *Expected, n *time.Time) { w.Action.Inputs[0].Sha256[0] ^= 1 }},
	}
	for _, tc := range cases {
		t.Run(string(tc.reason), func(t *testing.T) {
			g := minimalGrant()
			e, want, now := signedGrant(t, g), expectedGrant(g), time.Unix(g.NotBeforeUnix, 0)
			tc.edit(e, &want, &now)
			assertVerifyReason(t, verifierForTest(t), marshal(t, e), want, now, tc.reason)
		})
	}
}

func TestVerifyCrossFieldRules(t *testing.T) {
	cases := []struct {
		name   string
		reason Reason
		edit   func(*pb.ExecutionGrant)
	}{
		{"approval-ref-required", MissingField, func(g *pb.ExecutionGrant) { g.Approval.ApprovalRef = "" }},
		{"approvers-required", MissingField, func(g *pb.ExecutionGrant) { g.Approval.ApproverIds = nil }},
		{"commitment-required", MissingField, func(g *pb.ExecutionGrant) { g.Approval.ActionCommitment = nil }},
		{"ref-forbidden", InvalidField, func(g *pb.ExecutionGrant) {
			g.Approval = &pb.ExecutionGrant_Approval{State: pb.ExecutionGrant_APPROVAL_STATE_NOT_REQUIRED, ApprovalRef: "x"}
		}},
		{"approvers-forbidden", InvalidField, func(g *pb.ExecutionGrant) {
			g.Approval = &pb.ExecutionGrant_Approval{State: pb.ExecutionGrant_APPROVAL_STATE_NOT_REQUIRED, ApproverIds: []string{"x"}}
		}},
		{"commitment-forbidden", InvalidField, func(g *pb.ExecutionGrant) {
			g.Approval = &pb.ExecutionGrant_Approval{State: pb.ExecutionGrant_APPROVAL_STATE_NOT_REQUIRED, ActionCommitment: bytes.Repeat([]byte{1}, 32)}
		}},
		{"version-required", MissingField, func(g *pb.ExecutionGrant) { g.Action.Preconditions[2].ExpectedVersion = "" }},
		{"version-forbidden-exists", InvalidField, func(g *pb.ExecutionGrant) { g.Action.Preconditions[0].ExpectedVersion = "7" }},
		{"version-forbidden-absent", InvalidField, func(g *pb.ExecutionGrant) { g.Action.Preconditions[1].ExpectedVersion = "7" }},
		{"unknown-operation", ActionMismatch, func(g *pb.ExecutionGrant) { g.Action.Operation = "other" }},
		{"manifest-reference", DigestMismatch, func(g *pb.ExecutionGrant) { g.Action.GetKubernetesManifestApply().ManifestInput = "absent" }},
		{"object-namespace", ActionMismatch, func(g *pb.ExecutionGrant) { g.Action.GetKubernetesManifestApply().Objects[1].Namespace = "other" }},
		{"root-parent", InvalidField, func(g *pb.ExecutionGrant) { g.DelegationChain[0].ParentJti = "other" }},
		{"broken-link", InvalidField, func(g *pb.ExecutionGrant) { g.DelegationChain[2].ParentJti = "other" }},
		{"issued-after-start", InvalidField, func(g *pb.ExecutionGrant) { g.IssuedAtUnix++ }},
		{"empty-window", InvalidField, func(g *pb.ExecutionGrant) { g.ExpiresAtUnix = g.NotBeforeUnix }},
		{"reversed-window", InvalidField, func(g *pb.ExecutionGrant) { g.ExpiresAtUnix = g.NotBeforeUnix - 1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := fullGrant(t)
			tc.edit(g)
			assertVerifyReason(t, verifierForTest(t), marshal(t, signedGrant(t, g)), expectedGrant(g), time.Unix(g.NotBeforeUnix, 0), tc.reason)
		})
	}
}

func TestVerifyDelegationDepth(t *testing.T) {
	for _, depth := range []int{0, 2, 3, MaxDelegationLinks} {
		config := verifierTrust(t)
		config.MaxDelegationDepth = depth
		v, err := NewVerifier(config)
		if err != nil {
			t.Fatal(err)
		}
		g := fullGrant(t)
		if depth < 3 {
			assertVerifyReason(t, v, marshal(t, signedGrant(t, g)), expectedGrant(g), time.Unix(g.NotBeforeUnix, 0), InvalidField)
		} else {
			got, err := v.Verify(marshal(t, signedGrant(t, g)), expectedGrant(g), time.Unix(g.NotBeforeUnix, 0))
			if err != nil || !proto.Equal(got, g) {
				t.Fatalf("depth %d: grant=%v err=%v", depth, got, err)
			}
		}
	}
}

func TestVerifyExecutorBinding(t *testing.T) {
	g := minimalGrant()
	g.Executor.ExecutorId = "broker-a"
	b := marshal(t, signedGrant(t, g))
	want := expectedGrant(g)
	if got, err := verifierForTest(t).Verify(b, want, time.Unix(g.NotBeforeUnix, 0)); err != nil || !proto.Equal(got, g) {
		t.Fatalf("broker-a: %v, %v", got, err)
	}
	want.ExecutorID = "broker-b"
	assertVerifyReason(t, verifierForTest(t), b, want, time.Unix(g.NotBeforeUnix, 0), WrongExecutor)
	want.ExecutorID, want.ExecutorKind = "broker-a", pb.ExecutionGrant_EXECUTOR_KIND_RUNNER
	assertVerifyReason(t, verifierForTest(t), b, want, time.Unix(g.NotBeforeUnix, 0), WrongExecutor)
}

func TestVerifyExpectedContext(t *testing.T) {
	cases := []struct {
		name   string
		reason Reason
		edit   func(*Expected)
	}{
		{"capability", WrongExecutor, func(w *Expected) { w.Capabilities = []string{"other"} }},
		{"nil-capabilities", WrongExecutor, func(w *Expected) { w.Capabilities = nil }},
		{"empty-executor", WrongExecutor, func(w *Expected) { w.ExecutorID = "" }},
		{"empty-kind", WrongExecutor, func(w *Expected) { w.ExecutorKind = 0 }},
		{"empty-tenant", WrongTenant, func(w *Expected) { w.TenantID = "" }},
		{"principal", ActionMismatch, func(w *Expected) { w.PrincipalID = "" }},
		{"agent", ActionMismatch, func(w *Expected) { w.AgentID = "" }},
		{"session", ActionMismatch, func(w *Expected) { w.SessionID = "" }},
		{"policy", ActionMismatch, func(w *Expected) { w.PolicyDigest = nil }},
		{"runtime", ActionMismatch, func(w *Expected) { w.Action.Runtime.ToolVersion = "other" }},
		{"inputs-count", DigestMismatch, func(w *Expected) { w.Action.Inputs = nil }},
		{"input-metadata", DigestMismatch, func(w *Expected) { w.Action.Inputs[0].SizeBytes++ }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := minimalGrant()
			want := expectedGrant(g)
			tc.edit(&want)
			assertVerifyReason(t, verifierForTest(t), marshal(t, signedGrant(t, g)), want, time.Unix(g.NotBeforeUnix, 0), tc.reason)
		})
	}
}

func TestVerifyTimeBoundaries(t *testing.T) {
	g := minimalGrant()
	cases := []struct {
		name   string
		now    time.Time
		reason Reason
	}{
		{"before-start", time.Unix(g.NotBeforeUnix, -1), NotYetValid},
		{"at-start", time.Unix(g.NotBeforeUnix, 0), ""},
		{"before-expiry", time.Unix(g.ExpiresAtUnix, -1), ""},
		{"at-expiry", time.Unix(g.ExpiresAtUnix, 0), Expired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := marshal(t, signedGrant(t, g))
			want := expectedGrant(g)
			v := verifierForTest(t)
			if tc.reason != "" {
				assertVerifyReason(t, v, b, want, tc.now, tc.reason)
				return
			}
			got, err := v.Verify(b, want, tc.now)
			if err != nil || !proto.Equal(got, g) {
				t.Fatalf("grant=%v, err=%v", got, err)
			}
		})
	}
}

func TestVerifyActionMutation(t *testing.T) {
	cases := []struct {
		name   string
		reason Reason
		edit   func(*pb.ExecutionGrant_Action)
	}{
		{"operation", ActionMismatch, func(a *pb.ExecutionGrant_Action) { a.Operation = "other" }},
		{"parameters", ActionMismatch, func(a *pb.ExecutionGrant_Action) { a.GetKubernetesManifestApply().Objects[0].Name = "other" }},
		{"target", ActionMismatch, func(a *pb.ExecutionGrant_Action) { a.Target.Resource = "other" }},
		{"input", DigestMismatch, func(a *pb.ExecutionGrant_Action) { a.Inputs[0].Sha256[0] ^= 1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := minimalGrant()
			want := expectedGrant(g)
			e := signedGrant(t, g)
			tc.edit(g.Action)
			e.Grant = marshal(t, g)
			v, now := verifierForTest(t), time.Unix(g.NotBeforeUnix, 0)
			assertVerifyReason(t, v, marshal(t, e), want, now, BadSignature)
			assertVerifyReason(t, v, marshal(t, signedGrant(t, g)), want, now, tc.reason)
		})
	}
}

func TestVerifierTrustSnapshot(t *testing.T) {
	config := verifierTrust(t)
	v, err := NewVerifier(config)
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := config.Keys.Lookup("grant-test")
	pub[0] ^= 1
	config.Issuers["grant-test"] = "other"
	config.MaxDelegationDepth = 0
	g := fullGrant(t)
	got, err := v.Verify(marshal(t, signedGrant(t, g)), expectedGrant(g), time.Unix(g.NotBeforeUnix, 0))
	if err != nil || !proto.Equal(got, g) {
		t.Fatalf("grant=%v, err=%v", got, err)
	}
}

func TestUninitializedVerifierDenies(t *testing.T) {
	g := minimalGrant()
	for _, v := range []*Verifier{nil, {}} {
		assertVerifyReason(t, v, marshal(t, signedGrant(t, g)), expectedGrant(g), time.Unix(g.NotBeforeUnix, 0), UnknownKey)
	}
}

func TestVerifyAllRequiredCapabilities(t *testing.T) {
	g := minimalGrant()
	g.EnforcementProfile.RequiredCapabilities = []string{"closed-object-set", "immutable-inputs"}
	b, now := marshal(t, signedGrant(t, g)), time.Unix(g.NotBeforeUnix, 0)
	want := expectedGrant(g)
	want.Capabilities = []string{"extra", "immutable-inputs", "closed-object-set"}
	v := verifierForTest(t)
	if got, err := v.Verify(b, want, now); err != nil || !proto.Equal(got, g) {
		t.Fatalf("superset grant=%v, err=%v", got, err)
	}
	want.Capabilities = []string{"closed-object-set"}
	assertVerifyReason(t, v, b, want, now, WrongExecutor)
}
