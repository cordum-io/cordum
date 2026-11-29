package k8sapply

import (
	"errors"
	"strings"
	"testing"
)

// Independently encoded from the fixture's target, digest, refs and API paths.
const actionGolden = "0a196b756265726e657465732e6d616e69666573742e6170706c79121d0a09636c75737465722d31120a70726f64756374696f6e1a0470726f641a2f0a2b2f6170692f76312f6e616d657370616365732f70726f642f636f6e6669676d6170732f73657474696e677310021a310a2d2f617069732f617070732f76312f6e616d657370616365732f70726f642f6465706c6f796d656e74732f61707010011a340a2d2f617069732f617070732f76312f6e616d657370616365732f70726f642f6465706c6f796d656e74732f61707010031a013722410a086d616e696665737412106170706c69636174696f6e2f79616d6c1a20d5c93c68ac4414099c6c8380b8f4f922d601395feb1d066f0b16677c1fb29ad820c401324e0a086d616e6966657374121f120276311a09436f6e6669674d6170220470726f642a0873657474696e677312210a0461707073120276311a0a4465706c6f796d656e74220470726f642a03617070"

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
