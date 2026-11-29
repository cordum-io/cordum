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
		}},
		{"long-key", func(c *Trust) {
			pub, _ := c.Keys.Lookup("grant-test")
			if err := c.Keys.Add("grant-"+strings.Repeat("a", 60), pub); err != nil {
				t.Fatal(err)
			}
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
