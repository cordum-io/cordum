package k8sapply

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/cordum/cordum/core/execgrant"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

const fixtureManifest = `apiVersion: v1
kind: ConfigMap
metadata:
  name: settings
  namespace: prod
data:
  mode: safe
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: app
  namespace: prod
spec:
  replicas: 1
`

type fixture struct {
	cfg      Config
	op       *Operation
	manifest []byte
}

func validFixture() fixture {
	f := fixture{
		cfg: Config{ClusterID: "cluster-1", Environment: "production", AllowedNamespaces: []string{"prod"},
			Kinds:            []Kind{{Version: "v1", Kind: "ConfigMap", Resource: "configmaps"}, {Group: "apps", Version: "v1", Kind: "Deployment", Resource: "deployments"}},
			MaxManifestBytes: 4096, MaxObjects: 4, FieldManager: "cordum-deploy-broker"},
		op: &Operation{SchemaVersion: 1, ClusterID: "cluster-1", Namespace: "prod", FieldManager: "cordum-deploy-broker",
			Objects: []Object{{Version: "v1", Kind: "ConfigMap", Name: "settings", MustNotExist: true}, {Group: "apps", Version: "v1", Kind: "Deployment", Name: "app", ResourceVersion: "7"}}},
	}
	f.setManifest(fixtureManifest)
	return f
}

func (f *fixture) setManifest(s string) {
	f.manifest = []byte(s)
	digest := sha256.Sum256(f.manifest)
	f.op.Manifest = Manifest{SHA256: hex.EncodeToString(digest[:]), SizeBytes: uint64(len(f.manifest))}
}

func rejectionCases() []struct {
	name, reason string
	mutate       func(*fixture)
} {
	return []struct {
		name, reason string
		mutate       func(*fixture)
	}{
		{"config", "config", func(f *fixture) { f.cfg.MaxObjects = 0 }},
		{"nil", "unsupported_version", func(f *fixture) { f.op = nil }},
		{"version", "unsupported_version", func(f *fixture) { f.op.SchemaVersion = 2 }},
		{"cluster", "cluster_mismatch", func(f *fixture) { f.op.ClusterID = "other" }},
		{"namespace", "namespace_not_allowed", func(f *fixture) { f.op.Namespace = "other" }},
		{"manager", "field_manager", func(f *fixture) { f.op.FieldManager = "other" }},
		{"both_preconditions", "precondition", func(f *fixture) { f.op.Objects[0].ResourceVersion = "7" }},
		{"no_precondition", "precondition", func(f *fixture) { f.op.Objects[0].MustNotExist = false }},
		{"non_ascii_version", "precondition", func(f *fixture) { f.op.Objects[1].ResourceVersion = "\n" }},
		{"name_path", "invalid_name", func(f *fixture) { f.op.Objects[0].Name = "../escape" }},
		{"namespace_path", "invalid_name", func(f *fixture) { f.op.Namespace = "../escape"; f.cfg.AllowedNamespaces = []string{"../escape"} }},
		{"manifest_size", "manifest_too_large", func(f *fixture) { f.cfg.MaxManifestBytes = f.op.Manifest.SizeBytes - 1 }},
		{"actual_manifest_size", "manifest_too_large", func(f *fixture) { f.cfg.MaxManifestBytes = f.op.Manifest.SizeBytes - 1; f.op.Manifest.SizeBytes-- }},
		{"digest", "digest_mismatch", func(f *fixture) { f.op.Manifest.SHA256 = strings.Repeat("0", 64) }},
		{"digest_case", "digest_mismatch", func(f *fixture) { f.op.Manifest.SHA256 = strings.ToUpper(f.op.Manifest.SHA256) }},
		{"byte_length", "digest_mismatch", func(f *fixture) { f.op.Manifest.SizeBytes++ }},
		{"declared_count", "too_many_objects", func(f *fixture) { f.cfg.MaxObjects = 1 }},
		{"manifest_count", "too_many_objects", func(f *fixture) { f.cfg.MaxObjects = 2; f.setManifest(fixtureManifest + "---\n" + fixtureManifest) }},
		{"stop_at_extra_document", "too_many_objects", func(f *fixture) { f.cfg.MaxObjects = 2; f.setManifest(fixtureManifest + "---\nmetadata: [") }},
		{"malformed_yaml", "malformed_manifest", func(f *fixture) { f.setManifest("metadata: [") }},
		{"duplicate_yaml", "malformed_manifest", func(f *fixture) {
			f.setManifest(strings.Replace(fixtureManifest, "  name: app", "  name: app\n  name: other", 1))
		}},
		{"duplicate_json", "malformed_manifest", func(f *fixture) {
			f.setManifest(`{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"a","name":"b"}}`)
		}},
		{"empty_manifest", "malformed_manifest", func(f *fixture) { f.setManifest("") }},
		{"null_manifest", "malformed_manifest", func(f *fixture) { f.setManifest("null") }},
		{"denied_before_allowed", "kind_denied", func(f *fixture) { f.cfg.DeniedKinds = []schema.GroupKind{{Kind: "ConfigMap"}} }},
		{"denied_outside_allowed", "kind_denied", func(f *fixture) {
			f.cfg.DeniedKinds = []schema.GroupKind{{Kind: "ConfigMap"}}
			f.cfg.Kinds = f.cfg.Kinds[1:]
		}},
		{"kind", "kind_not_allowed", func(f *fixture) { f.cfg.Kinds = f.cfg.Kinds[1:] }},
		{"cluster_scope", "cluster_scoped", func(f *fixture) { f.cfg.Kinds[0].ClusterScoped = true }},
		{"second_namespace", "object_namespace", func(f *fixture) {
			f.setManifest(strings.Replace(fixtureManifest, "  name: app\n  namespace: prod", "  name: app\n  namespace: other", 1))
		}},
		{"missing_namespace", "object_namespace", func(f *fixture) { f.setManifest(strings.Replace(fixtureManifest, "  namespace: prod\n", "", 1)) }},
		{"namespace_case", "object_namespace", func(f *fixture) { f.setManifest(strings.Replace(fixtureManifest, "namespace:", "Namespace:", 1)) }},
		{"namespace_type", "object_namespace", func(f *fixture) {
			f.setManifest(strings.Replace(fixtureManifest, "namespace: prod", "namespace: 1", 1))
		}},
		{"set", "object_set_mismatch", func(f *fixture) { f.op.Objects[0].Name = "other" }},
		{"declared_duplicate", "object_set_mismatch", func(f *fixture) { f.op.Objects = append(f.op.Objects, f.op.Objects[0]) }},
		{"manifest_duplicate", "object_set_mismatch", func(f *fixture) { f.setManifest(fixtureManifest + "---\n" + fixtureManifest) }},
		{"empty_objects", "object_set_mismatch", func(f *fixture) { f.op.Objects = nil }},
	}
}

func TestValidateRejections(t *testing.T) {
	for _, tc := range rejectionCases() {
		t.Run(tc.name, func(t *testing.T) {
			f := validFixture()
			tc.mutate(&f)
			requireReason(t, Validate(f.cfg, f.op, f.manifest), tc.reason)
		})
	}
}

func TestValidateBoundaries(t *testing.T) {
	f := validFixture()
	f.cfg.MaxObjects = len(f.op.Objects)
	f.cfg.MaxManifestBytes = f.op.Manifest.SizeBytes
	for _, dryRun := range []bool{false, true} {
		f.op.DryRun = dryRun
		if err := Validate(f.cfg, f.op, f.manifest); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBadConfig(t *testing.T) {
	for _, mutate := range []func(*Config){
		func(c *Config) { c.ClusterID = "" }, func(c *Config) { c.Environment = "\n" },
		func(c *Config) { c.AllowedNamespaces = nil }, func(c *Config) { c.FieldManager = "other" },
		func(c *Config) { c.MaxManifestBytes = 0 }, func(c *Config) { c.MaxManifestBytes = execgrant.MaxInputSizeBytes + 1 },
		func(c *Config) { c.MaxObjects = execgrant.MaxObjects + 1 }, func(c *Config) { c.Kinds = nil },
		func(c *Config) { c.Kinds[0].Resource = "../escape" }, func(c *Config) { c.Kinds[0].Version = "v1/other" },
		func(c *Config) { c.Kinds[0].Group = "../escape" }, func(c *Config) { c.Kinds[0].Kind = "" },
		func(c *Config) { c.Kinds = append(c.Kinds, c.Kinds[0]) },
	} {
		f := validFixture()
		mutate(&f.cfg)
		requireReason(t, Validate(f.cfg, f.op, f.manifest), "config")
		action, err := CanonicalAction(f.cfg, f.op, f.manifest)
		requireReason(t, err, "config")
		if action != nil {
			t.Fatal("bad config released action")
		}
	}
}
