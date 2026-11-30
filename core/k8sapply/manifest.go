package k8sapply

import (
	"bufio"
	"bytes"
	"io"
	"slices"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	kyaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/yaml"
)

func readManifest(manifest []byte, limit int) ([]unstructured.Unstructured, error) {
	reader := kyaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(manifest)))
	var objects []unstructured.Unstructured
	for {
		doc, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, &Error{"malformed_manifest", "manifest"}
		}
		if len(bytes.TrimSpace(doc)) == 0 {
			continue
		}
		if len(objects) == limit {
			return nil, &Error{"too_many_objects", "manifest"}
		}
		b, err := yaml.YAMLToJSONStrict(doc)
		if err != nil {
			return nil, &Error{"malformed_manifest", "manifest"}
		}
		var obj unstructured.Unstructured
		if err := obj.UnmarshalJSON(b); err != nil || obj.Object == nil {
			return nil, &Error{"malformed_manifest", "manifest"}
		}
		objects = append(objects, obj)
	}
	if len(objects) == 0 {
		return nil, &Error{"malformed_manifest", "manifest"}
	}
	return objects, nil
}

func validateObjectSet(cfg Config, op *Operation, objects []unstructured.Unstructured) error {
	for _, obj := range objects {
		gvk := obj.GroupVersionKind()
		if slices.Contains(cfg.DeniedKinds, gvk.GroupKind()) {
			return &Error{"kind_denied", "manifest"}
		}
		k, ok := findKind(cfg, gvk)
		if !ok {
			return &Error{"kind_not_allowed", "manifest"}
		}
		if k.ClusterScoped {
			return &Error{"cluster_scoped", "manifest"}
		}
		if obj.GetNamespace() != op.Namespace {
			return &Error{"object_namespace", "manifest"}
		}
	}
	declared := make(map[[4]string]bool, len(op.Objects))
	for _, o := range op.Objects {
		key := [4]string{o.Group, o.Version, o.Kind, o.Name}
		if declared[key] {
			return &Error{"object_set_mismatch", "objects"}
		}
		declared[key] = true
	}
	for _, obj := range objects {
		gvk := obj.GroupVersionKind()
		key := [4]string{gvk.Group, gvk.Version, gvk.Kind, obj.GetName()}
		if !declared[key] {
			return &Error{"object_set_mismatch", "manifest"}
		}
		delete(declared, key)
	}
	if len(declared) != 0 {
		return &Error{"object_set_mismatch", "objects"}
	}
	return nil
}
