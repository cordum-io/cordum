// Package k8sapply validates typed Kubernetes apply proposals. It executes
// nothing and does not authorize access to a cluster.
package k8sapply

import (
	"strings"

	strictjson "sigs.k8s.io/json"
)

const (
	OperationID   = "kubernetes.manifest.apply"
	SchemaVersion = 1
)

// Operation is the complete v1 proposal wire shape, not a command or request URL.
type Operation struct {
	SchemaVersion int      `json:"schema_version"`
	ClusterID     string   `json:"cluster_id"`
	Namespace     string   `json:"namespace"`
	Manifest      Manifest `json:"manifest"`
	Objects       []Object `json:"objects"`
	FieldManager  string   `json:"field_manager"`
	DryRun        bool     `json:"dry_run"`
}

type Manifest struct {
	SHA256    string `json:"sha256"`
	SizeBytes uint64 `json:"size_bytes"`
}

type Object struct {
	Group           string `json:"group"`
	Version         string `json:"version"`
	Kind            string `json:"kind"`
	Name            string `json:"name"`
	MustNotExist    bool   `json:"must_not_exist"`
	ResourceVersion string `json:"resource_version"`
}

// Error reports a stable snake_case reason and the rejected field.
type Error struct{ Reason, Field string }

func (e *Error) Error() string { return "k8s apply: " + e.Reason + ": " + e.Field }

// Decode rejects ambiguous or extended operation encodings. Validate must still
// check the operation against the connector configuration and manifest bytes.
func Decode(b []byte) (*Operation, error) {
	if len(b) > 64<<10 {
		return nil, &Error{"too_large", ""}
	}
	op := new(Operation)
	strict, err := strictjson.UnmarshalStrict(b, op, strictjson.DisallowDuplicateFields, strictjson.DisallowUnknownFields)
	if err != nil {
		return nil, &Error{"malformed", ""}
	}
	if len(strict) != 0 {
		reason := "malformed"
		if strings.HasPrefix(strict[0].Error(), "unknown field ") {
			reason = "unknown_field"
		}
		field := ""
		if e, ok := strict[0].(strictjson.FieldError); ok {
			field = e.FieldPath()
		}
		return nil, &Error{reason, field}
	}
	if op.SchemaVersion != SchemaVersion {
		return nil, &Error{"unsupported_version", "schema_version"}
	}
	return op, nil
}
