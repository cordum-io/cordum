package k8sapply

import (
	"cmp"
	"encoding/hex"
	"slices"
	"strings"

	pb "github.com/cordum/cordum/core/protocol/pb/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// CanonicalAction returns the validated grant parameters, with runtime left for
// the issuer to bind. Dry runs cannot be represented by the v1 grant schema.
func CanonicalAction(cfg Config, op *Operation, manifest []byte) (*pb.ExecutionGrant_Action, error) {
	if err := Validate(cfg, op, manifest); err != nil {
		return nil, err
	}
	if op.DryRun {
		return nil, &Error{"dry_run_not_grantable", "dry_run"}
	}
	digest, err := hex.DecodeString(op.Manifest.SHA256)
	if err != nil {
		return nil, &Error{"digest_mismatch", "manifest.sha256"}
	}
	apply := &pb.ExecutionGrant_KubernetesManifestApply{ManifestInput: "manifest"}
	action := &pb.ExecutionGrant_Action{
		Operation:  OperationID,
		Target:     &pb.ExecutionGrant_Target{Account: op.ClusterID, Environment: cfg.Environment, Resource: op.Namespace},
		Inputs:     []*pb.ExecutionGrant_InputDigest{{Name: "manifest", MediaType: "application/yaml", Sha256: digest, SizeBytes: op.Manifest.SizeBytes}},
		Parameters: &pb.ExecutionGrant_Action_KubernetesManifestApply{KubernetesManifestApply: apply},
	}
	for _, obj := range op.Objects {
		k, ok := findKind(cfg, schema.GroupVersionKind{Group: obj.Group, Version: obj.Version, Kind: obj.Kind})
		if !ok {
			return nil, &Error{"kind_not_allowed", "objects"}
		}
		apply.Objects = append(apply.Objects, &pb.ExecutionGrant_KubernetesObjectRef{
			ApiGroup: obj.Group, ApiVersion: obj.Version, Kind: obj.Kind, Namespace: op.Namespace, Name: obj.Name})
		action.Preconditions = append(action.Preconditions, objectPreconditions(op.Namespace, obj, k)...)
	}
	slices.SortFunc(apply.Objects, func(a, b *pb.ExecutionGrant_KubernetesObjectRef) int {
		return strings.Compare(objectKey(a), objectKey(b))
	})
	slices.SortFunc(action.Preconditions, func(a, b *pb.ExecutionGrant_Precondition) int {
		if order := strings.Compare(a.Resource, b.Resource); order != 0 {
			return order
		}
		return cmp.Compare(a.Kind, b.Kind)
	})
	return action, nil
}

func objectKey(o *pb.ExecutionGrant_KubernetesObjectRef) string {
	return strings.Join([]string{o.ApiGroup, o.ApiVersion, o.Kind, o.Namespace, o.Name}, "\x00")
}

func objectPreconditions(namespace string, obj Object, kind Kind) []*pb.ExecutionGrant_Precondition {
	path := "/api/" + obj.Version
	if obj.Group != "" {
		path = "/apis/" + obj.Group + "/" + obj.Version
	}
	path += "/namespaces/" + namespace + "/" + kind.Resource + "/" + obj.Name
	if obj.MustNotExist {
		return []*pb.ExecutionGrant_Precondition{{Resource: path, Kind: pb.ExecutionGrant_PRECONDITION_KIND_MUST_NOT_EXIST}}
	}
	return []*pb.ExecutionGrant_Precondition{
		{Resource: path, Kind: pb.ExecutionGrant_PRECONDITION_KIND_MUST_EXIST},
		{Resource: path, Kind: pb.ExecutionGrant_PRECONDITION_KIND_VERSION_EQUALS, ExpectedVersion: obj.ResourceVersion},
	}
}
