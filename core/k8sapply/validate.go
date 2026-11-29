package k8sapply

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"

	"github.com/cordum/cordum/core/execgrant"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
)

// Config is connector-owned policy, never part of an agent's proposal.
type Config struct {
	ClusterID, Environment string
	AllowedNamespaces      []string
	Kinds                  []Kind
	DeniedKinds            []schema.GroupKind
	MaxManifestBytes       uint64
	MaxObjects             int
	FieldManager           string
}

// Kind binds an allowed GVK to its operator-configured REST plural and scope.
type Kind struct {
	Group, Version, Kind, Resource string
	ClusterScoped                  bool
}

// Validate checks immutable bytes and object headers only. Typed object bodies,
// resourceVersion/UID consistency and generateName remain the executor's checks.
func Validate(cfg Config, op *Operation, manifest []byte) error {
	if err := validateConfig(cfg); err != nil {
		return err
	}
	if op == nil || op.SchemaVersion != SchemaVersion {
		return &Error{"unsupported_version", "schema_version"}
	}
	if op.ClusterID != cfg.ClusterID {
		return &Error{"cluster_mismatch", "cluster_id"}
	}
	if !slices.Contains(cfg.AllowedNamespaces, op.Namespace) {
		return &Error{"namespace_not_allowed", "namespace"}
	}
	if op.FieldManager != cfg.FieldManager {
		return &Error{"field_manager", "field_manager"}
	}
	if err := validateObjectFields(op); err != nil {
		return err
	}
	if op.Manifest.SizeBytes > cfg.MaxManifestBytes || uint64(len(manifest)) > cfg.MaxManifestBytes {
		return &Error{"manifest_too_large", "manifest.size_bytes"}
	}
	digest := sha256.Sum256(manifest)
	if op.Manifest.SizeBytes != uint64(len(manifest)) || op.Manifest.SHA256 != hex.EncodeToString(digest[:]) {
		return &Error{"digest_mismatch", "manifest"}
	}
	if len(op.Objects) > cfg.MaxObjects {
		return &Error{"too_many_objects", "objects"}
	}
	preconditions := len(op.Objects)
	for _, obj := range op.Objects {
		if !obj.MustNotExist {
			preconditions++
		}
	}
	if preconditions > execgrant.MaxPreconditions {
		return &Error{"too_many_objects", "preconditions"}
	}
	objects, err := readManifest(manifest, cfg.MaxObjects)
	if err != nil {
		return err
	}
	return validateObjectSet(cfg, op, objects)
}

func printable(s string) bool {
	if s == "" || len(s) > execgrant.MaxStringBytes {
		return false
	}
	for i := range len(s) {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

func validateConfig(cfg Config) error {
	if !printable(cfg.ClusterID) || !printable(cfg.Environment) || len(cfg.AllowedNamespaces) == 0 ||
		cfg.FieldManager != "cordum-deploy-broker" || cfg.MaxManifestBytes == 0 ||
		cfg.MaxManifestBytes > execgrant.MaxInputSizeBytes || cfg.MaxObjects <= 0 ||
		cfg.MaxObjects > execgrant.MaxObjects || len(cfg.Kinds) == 0 {
		return &Error{"config", ""}
	}
	seen := make(map[schema.GroupVersionKind]bool, len(cfg.Kinds))
	for _, k := range cfg.Kinds {
		gvk := schema.GroupVersionKind{Group: k.Group, Version: k.Version, Kind: k.Kind}
		if (k.Group != "" && len(validation.IsDNS1123Subdomain(k.Group)) != 0) ||
			len(validation.IsDNS1123Label(k.Version)) != 0 || len(validation.IsDNS1035Label(k.Resource)) != 0 ||
			!printable(k.Kind) || len(validation.IsCIdentifier(k.Kind)) != 0 || seen[gvk] {
			return &Error{"config", "kinds"}
		}
		seen[gvk] = true
	}
	return nil
}

func validateObjectFields(op *Operation) error {
	for _, o := range op.Objects {
		if o.MustNotExist == (o.ResourceVersion != "") || (o.ResourceVersion != "" && !printable(o.ResourceVersion)) {
			return &Error{"precondition", "objects"}
		}
	}
	if len(validation.IsDNS1123Label(op.Namespace)) != 0 {
		return &Error{"invalid_name", "namespace"}
	}
	for _, o := range op.Objects {
		if len(validation.IsDNS1123Subdomain(o.Name)) != 0 {
			return &Error{"invalid_name", "objects.name"}
		}
	}
	return nil
}

func findKind(cfg Config, gvk schema.GroupVersionKind) (Kind, bool) {
	for _, k := range cfg.Kinds {
		if k.Group == gvk.Group && k.Version == gvk.Version && k.Kind == gvk.Kind {
			return k, true
		}
	}
	return Kind{}, false
}
