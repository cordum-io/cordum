package k8sapply

import (
	"errors"
	"strings"
	"testing"
)

func requireReason(t *testing.T, err error, reason string) {
	t.Helper()
	var rejected *Error
	if !errors.As(err, &rejected) || rejected.Reason != reason {
		t.Fatalf("got %v, want reason %s", err, reason)
	}
}

func TestDecodeRejects(t *testing.T) {
	for _, tc := range []struct{ name, input, reason string }{
		{"size", strings.Repeat(" ", (64<<10)+1), "too_large"},
		{"duplicate", `{"schema_version":1,"schema_version":1}`, "malformed"},
		{"nested_duplicate", `{"schema_version":1,"manifest":{"sha256":"a","sha256":"b"}}`, "malformed"},
		{"trailing", `{"schema_version":1}{}`, "malformed"},
		{"wrong_type", `{"schema_version":"1"}`, "malformed"},
		{"command", `{"schema_version":1,"command":"sh"}`, "unknown_field"},
		{"url", `{"schema_version":1,"url":"https://example.invalid"}`, "unknown_field"},
		{"case", `{"schema_version":1,"Namespace":"prod"}`, "unknown_field"},
		{"nested_case", `{"schema_version":1,"objects":[{"Name":"app"}]}`, "unknown_field"},
		{"version", `{"schema_version":2}`, "unsupported_version"},
		{"null", `null`, "unsupported_version"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, err := Decode([]byte(tc.input))
			requireReason(t, err, tc.reason)
			if op != nil {
				t.Fatal("rejected input released an operation")
			}
		})
	}
}

func TestDecodeSizeBoundary(t *testing.T) {
	b := `{"schema_version":1,"namespace":"prod"}`
	op, err := Decode([]byte(b + strings.Repeat(" ", (64<<10)-len(b))))
	if err != nil || op.Namespace != "prod" {
		t.Fatalf("boundary decode: %v, %v", op, err)
	}
}
