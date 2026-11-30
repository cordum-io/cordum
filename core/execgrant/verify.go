package execgrant

import (
	"bytes"
	"encoding/base64"
	"slices"
	"time"

	"github.com/cordum/cordum/core/policysign"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
	"google.golang.org/protobuf/proto"
)

const (
	BadSignature   Reason = "bad_signature"
	UnknownKey     Reason = "unknown_key"
	Expired        Reason = "expired"
	NotYetValid    Reason = "not_yet_valid"
	WrongExecutor  Reason = "wrong_executor"
	WrongTenant    Reason = "wrong_tenant"
	ActionMismatch Reason = "action_mismatch"
	DigestMismatch Reason = "digest_mismatch"
)

// Trust is dedicated grant trust, not policy-signing trust. Do not mutate it
// during construction; NewVerifier takes a private snapshot.
type Trust struct {
	Keys               *policysign.TrustStore
	Issuers            map[string]string
	MaxDelegationDepth int
}

// Expected is the executor's independently established context and exact action.
// Empty fields are not wildcards. Callers must not mutate it during Verify.
type Expected struct {
	ExecutorID                                string
	ExecutorKind                              pb.ExecutionGrant_ExecutorKind
	Capabilities                              []string
	TenantID, PrincipalID, AgentID, SessionID string
	PolicyDigest                              []byte
	Action                                    *pb.ExecutionGrant_Action
}

// Verifier authenticates grants against an immutable trust snapshot.
type Verifier struct {
	trust Trust
}

// NewVerifier rejects incomplete or invalid grant trust configuration.
func NewVerifier(trust Trust) (*Verifier, error) {
	if trust.MaxDelegationDepth < 0 || trust.MaxDelegationDepth > MaxDelegationLinks {
		return nil, &Error{InvalidField, "max_delegation_depth"}
	}
	if trust.Keys.Len() == 0 || trust.Keys.Len() != len(trust.Issuers) {
		return nil, &Error{UnknownKey, "trust"}
	}
	snapshot := Trust{Keys: policysign.NewTrustStore(), Issuers: make(map[string]string), MaxDelegationDepth: trust.MaxDelegationDepth}
	for _, id := range trust.Keys.IDs() {
		if len(id) > MaxKeyIDBytes || !keyID.MatchString(id) || trust.Issuers[id] == "" {
			return nil, &Error{UnknownKey, "trust"}
		}
		pub, ok := trust.Keys.Lookup(id)
		if !ok {
			return nil, &Error{UnknownKey, "trust"}
		}
		if err := snapshot.Keys.Add(id, pub); err != nil {
			return nil, &Error{UnknownKey, "trust"}
		}
		snapshot.Issuers[id] = trust.Issuers[id]
	}
	return &Verifier{trust: snapshot}, nil
}

// Verify authenticates an envelope and binds it to want at the exact instant now.
// A denial always returns a nil grant. It does not consume the grant.
func (v *Verifier) Verify(envelope []byte, want Expected, now time.Time) (*pb.ExecutionGrant, error) {
	e, err := decodeEnvelope(envelope)
	if err != nil {
		return nil, err
	}
	if err := v.authenticate(e); err != nil {
		return nil, err
	}
	g, err := Decode(e.Grant)
	if err != nil {
		return nil, err
	}
	if g.IssuerKeyId != e.KeyId || g.IssuerId != v.trust.Issuers[e.KeyId] {
		return nil, &Error{UnknownKey, "issuer_key_id"}
	}
	if err := v.checkBindings(g); err != nil {
		return nil, err
	}
	if err := checkExpected(g, want, now); err != nil {
		return nil, err
	}
	return g, nil
}

func decodeEnvelope(b []byte) (*pb.SignedExecutionGrant, error) {
	if len(b) > MaxEnvelopeBytes {
		return nil, &Error{Reason: TooLarge}
	}
	e := new(pb.SignedExecutionGrant)
	if err := proto.Unmarshal(b, e); err != nil {
		return nil, &Error{Reason: Malformed}
	}
	if err := unknownFields(e.ProtoReflect(), ""); err != nil {
		return nil, err
	}
	canonical, err := (proto.MarshalOptions{Deterministic: true}).Marshal(e)
	if err != nil || !bytes.Equal(b, canonical) {
		return nil, &Error{Reason: Malformed}
	}
	m := e.ProtoReflect()
	fields := m.Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		if !m.Has(fields.Get(i)) {
			return nil, &Error{MissingField, string(fields.Get(i).Name())}
		}
	}
	return e, nil
}

func (v *Verifier) authenticate(e *pb.SignedExecutionGrant) error {
	if e.Algorithm != policysign.AlgorithmEd25519 || len(e.Signature) != 64 {
		return &Error{BadSignature, "signature"}
	}
	if v == nil || len(e.KeyId) > MaxKeyIDBytes || !keyID.MatchString(e.KeyId) {
		return &Error{UnknownKey, "key_id"}
	}
	pub, ok := v.trust.Keys.Lookup(e.KeyId)
	if !ok || v.trust.Issuers[e.KeyId] == "" {
		return &Error{UnknownKey, "key_id"}
	}
	payload := append([]byte("CORDUM-EXECUTION-GRANT-SIGNATURE-V1\x00"), e.Grant...)
	sig := policysign.Signature{
		Algorithm: e.Algorithm, KeyID: e.KeyId, Value: base64.StdEncoding.EncodeToString(e.Signature),
		Hash: policysign.HashPayload(payload), SignedBytes: len(payload),
	}
	if err := policysign.Verify(pub, payload, sig); err != nil {
		return &Error{BadSignature, "signature"}
	}
	return nil
}

func (v *Verifier) checkBindings(g *pb.ExecutionGrant) error {
	if err := checkApproval(g.Approval); err != nil {
		return err
	}
	if err := checkActionBindings(g.Action); err != nil {
		return err
	}
	if len(g.DelegationChain) > v.trust.MaxDelegationDepth {
		return &Error{InvalidField, "delegation_chain"}
	}
	parent := ""
	for _, link := range g.DelegationChain {
		if link.ParentJti != parent {
			return &Error{InvalidField, "delegation_chain"}
		}
		parent = link.TokenJti
	}
	if g.IssuedAtUnix > g.NotBeforeUnix || g.NotBeforeUnix >= g.ExpiresAtUnix {
		return &Error{InvalidField, "not_before_unix"}
	}
	return nil
}

func checkApproval(a *pb.ExecutionGrant_Approval) error {
	approved := a.State == pb.ExecutionGrant_APPROVAL_STATE_APPROVED
	fields := []struct {
		name    string
		present bool
	}{
		{"approval.approval_ref", a.ApprovalRef != ""},
		{"approval.approver_ids", len(a.ApproverIds) != 0},
		{"approval.action_commitment", len(a.ActionCommitment) != 0},
	}
	for _, f := range fields {
		if approved && !f.present {
			return &Error{MissingField, f.name}
		}
		if !approved && f.present {
			return &Error{InvalidField, f.name}
		}
	}
	return nil
}

func checkActionBindings(a *pb.ExecutionGrant_Action) error {
	for _, p := range a.Preconditions {
		versioned := p.Kind == pb.ExecutionGrant_PRECONDITION_KIND_VERSION_EQUALS
		if versioned && p.ExpectedVersion == "" {
			return &Error{MissingField, "action.preconditions.expected_version"}
		}
		if !versioned && p.ExpectedVersion != "" {
			return &Error{InvalidField, "action.preconditions.expected_version"}
		}
	}
	params := a.GetKubernetesManifestApply()
	if a.Operation != "kubernetes.manifest.apply" || params == nil {
		return &Error{ActionMismatch, "action.operation"}
	}
	if !slices.ContainsFunc(a.Inputs, func(input *pb.ExecutionGrant_InputDigest) bool { return input.Name == params.ManifestInput }) {
		return &Error{DigestMismatch, "action.kubernetes_manifest_apply.manifest_input"}
	}
	for _, object := range params.Objects {
		if object.Namespace != a.Target.Resource {
			return &Error{ActionMismatch, "action.kubernetes_manifest_apply.objects.namespace"}
		}
	}
	return nil
}

func checkExpected(g *pb.ExecutionGrant, want Expected, now time.Time) error {
	if now.Before(time.Unix(g.NotBeforeUnix, 0)) {
		return &Error{NotYetValid, "not_before_unix"}
	}
	if !now.Before(time.Unix(g.ExpiresAtUnix, 0)) {
		return &Error{Expired, "expires_at_unix"}
	}
	if g.Executor.ExecutorId != want.ExecutorID || g.Executor.ExecutorKind != want.ExecutorKind {
		return &Error{WrongExecutor, "executor"}
	}
	for _, capability := range g.EnforcementProfile.RequiredCapabilities {
		if !slices.Contains(want.Capabilities, capability) {
			return &Error{WrongExecutor, "enforcement_profile.required_capabilities"}
		}
	}
	if g.TenantId != want.TenantID {
		return &Error{WrongTenant, "tenant_id"}
	}
	if g.PrincipalId != want.PrincipalID || g.AgentId != want.AgentID || g.SessionId != want.SessionID {
		return &Error{ActionMismatch, "identity"}
	}
	if !bytes.Equal(g.PolicyDigest, want.PolicyDigest) {
		return &Error{ActionMismatch, "policy_digest"}
	}
	if want.Action == nil {
		return &Error{ActionMismatch, "action"}
	}
	if !slices.EqualFunc(g.Action.Inputs, want.Action.Inputs, func(a, b *pb.ExecutionGrant_InputDigest) bool { return proto.Equal(a, b) }) {
		return &Error{DigestMismatch, "action.inputs"}
	}
	if !proto.Equal(g.Action, want.Action) {
		return &Error{ActionMismatch, "action"}
	}
	return nil
}
