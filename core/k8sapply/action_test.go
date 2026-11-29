package k8sapply

import (
	"encoding/hex"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/cordum/cordum/core/execgrant"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
	"google.golang.org/protobuf/proto"
)

func TestPreconditionCountBoundary(t *testing.T) {
	for _, count := range []int{128, 129} {
		f := validFixture()
		f.cfg.MaxObjects = execgrant.MaxObjects
		f.cfg.MaxManifestBytes = execgrant.MaxInputSizeBytes
		f.op.Objects = nil
		var manifest strings.Builder
		for i := range count {
			name := fmt.Sprintf("app-%d", i)
			f.op.Objects = append(f.op.Objects, Object{Group: "apps", Version: "v1", Kind: "Deployment", Name: name, ResourceVersion: "7"})
			fmt.Fprintf(&manifest, "---\napiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: %s\n  namespace: prod\n", name)
		}
		f.setManifest(manifest.String())
		action, err := CanonicalAction(f.cfg, f.op, f.manifest)
		if count == 129 {
			requireReason(t, err, "too_many_objects")
			if action != nil {
				t.Fatal("oversized precondition list released")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		action.Runtime = &pb.ExecutionGrant_RuntimeIdentity{ToolId: "broker", ToolVersion: "1"}
		if _, err := execgrant.CanonicalBytes(grantWithAction(action)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCanonicalRejections(t *testing.T) {
	cases := rejectionCases()
	cases = append(cases, struct {
		name, reason string
		mutate       func(*fixture)
	}{
		"dry_run", "dry_run_not_grantable", func(f *fixture) { f.op.DryRun = true },
	})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := validFixture()
			tc.mutate(&f)
			action, err := CanonicalAction(f.cfg, f.op, f.manifest)
			requireReason(t, err, tc.reason)
			if action != nil {
				t.Fatal("rejection released canonical action")
			}
		})
	}
}

func TestCanonicalGolden(t *testing.T) {
	f := validFixture()
	action, err := CanonicalAction(f.cfg, f.op, f.manifest)
	if err != nil {
		t.Fatal(err)
	}
	b, err := (proto.MarshalOptions{Deterministic: true}).Marshal(action)
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(b) != actionGolden {
		t.Fatalf("action golden mismatch: %x", b)
	}
	if action.Runtime != nil {
		t.Fatal("runtime must be issuer-bound")
	}
	slices.Reverse(f.op.Objects)
	reordered, err := CanonicalAction(f.cfg, f.op, f.manifest)
	if err != nil || !proto.Equal(action, reordered) {
		t.Fatalf("order changed action: %v", err)
	}
	action.Runtime = &pb.ExecutionGrant_RuntimeIdentity{ToolId: "broker", ToolVersion: "1"}
	if _, err := execgrant.CanonicalBytes(grantWithAction(action)); err != nil {
		t.Fatal(err)
	}
}

func grantWithAction(action *pb.ExecutionGrant_Action) *pb.ExecutionGrant {
	return &pb.ExecutionGrant{SchemaVersion: 1, IssuerId: "issuer", IssuerKeyId: "grant-test",
		TenantId: "tenant", PrincipalId: "principal", AgentId: "agent", SessionId: "session", Action: action,
		PolicyDigest: make([]byte, 32), AuthorityEpoch: 1,
		Approval:           &pb.ExecutionGrant_Approval{State: pb.ExecutionGrant_APPROVAL_STATE_NOT_REQUIRED},
		EnforcementProfile: &pb.ExecutionGrant_EnforcementProfile{ProfileId: "profile", RequiredCapabilities: []string{"apply"}},
		GrantId:            make([]byte, 16), ExecutionId: "execution", IssuedAtUnix: 1, NotBeforeUnix: 1, ExpiresAtUnix: 2, MaxUses: 1,
		Executor: &pb.ExecutionGrant_Executor{ExecutorId: "broker", ExecutorKind: pb.ExecutionGrant_EXECUTOR_KIND_BROKER}}
}

func TestOperationFields(t *testing.T) {
	var paths []string
	var visit func(reflect.Type, string)
	visit = func(typ reflect.Type, prefix string) {
		for i := range typ.NumField() {
			field := typ.Field(i)
			path := prefix + field.Tag.Get("json")
			paths = append(paths, path)
			if field.Type.Kind() == reflect.Slice {
				visit(field.Type.Elem(), path+"[].")
			}
			if field.Type.Kind() == reflect.Struct {
				visit(field.Type, path+".")
			}
		}
	}
	visit(reflect.TypeFor[Operation](), "")
	want := []string{"schema_version", "cluster_id", "namespace", "manifest", "manifest.sha256", "manifest.size_bytes",
		"objects", "objects[].group", "objects[].version", "objects[].kind", "objects[].name", "objects[].must_not_exist",
		"objects[].resource_version", "field_manager", "dry_run"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("wire fields: %v", paths)
	}
}
