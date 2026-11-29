package safetykernel

import (
	"context"
	"fmt"
	"testing"

	"github.com/cordum/cordum/core/infra/config"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
)

func TestInputRuleReviewableThresholds(t *testing.T) {
	for _, tc := range []struct {
		name, reviewable, base, threshold string
		want                              pb.DecisionType
	}{
		{"unmarked_confidence", "", "allow", "min_confidence_for_deny: 0.95", pb.DecisionType_DECISION_TYPE_DENY},
		{"reviewable_confidence", "reviewable: true", "allow", "min_confidence_for_deny: 0.95", pb.DecisionType_DECISION_TYPE_REQUIRE_HUMAN},
		{"explicit_false", "reviewable: false", "allow", "min_confidence_for_deny: 0.95", pb.DecisionType_DECISION_TYPE_DENY},
		{"policy_approval", "", "require_approval", "min_confidence_for_deny: 0.95", pb.DecisionType_DECISION_TYPE_DENY},
		{"unmarked_severity", "", "allow", "min_severity_for_deny: critical", pb.DecisionType_DECISION_TYPE_DENY},
		{"unmarked_prompt_only", "", "allow", "downgrade_when_prompt_only: true", pb.DecisionType_DECISION_TYPE_DENY},
		{"reviewable_at_floor", "reviewable: true", "allow", "min_confidence_for_deny: 0.9", pb.DecisionType_DECISION_TYPE_DENY},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy := inputRuleReviewablePolicy(t, tc.reviewable, tc.base, tc.threshold)
			srv := &server{scanners: defaultOutputScanners()}
			if err := srv.setPolicyWithInvariants(context.Background(), policy, nil, "input-reviewable", 0); err != nil {
				t.Fatal(err)
			}
			resp, err := srv.Check(context.Background(), &pb.PolicyCheckRequest{
				JobId: "input-reviewable", Topic: "job.input-reviewable", Tenant: "default",
				InputContent: []byte(`api_key = "sample-value-0001"`),
			})
			if err != nil {
				t.Fatal(err)
			}
			if resp.GetDecision() != tc.want || resp.GetRuleId() != "input-rule" {
				t.Fatalf("got %v, want %v from input-rule", resp, tc.want)
			}
			wantRef := ""
			if tc.want == pb.DecisionType_DECISION_TYPE_REQUIRE_HUMAN {
				wantRef = "input-reviewable"
			}
			if resp.GetApprovalRequired() != (wantRef != "") || resp.GetApprovalRef() != wantRef {
				t.Fatalf("approval metadata = %v, want approval_ref %q", resp, wantRef)
			}
		})
	}
}

func inputRuleReviewablePolicy(t *testing.T, reviewable, base, threshold string) *config.SafetyPolicy {
	t.Helper()
	policy, err := config.ParseSafetyPolicy([]byte(fmt.Sprintf(`
version: input-reviewable
default_tenant: default
default_decision: deny
require_human:
  %s
rules:
  - id: base
    match:
      topics: [job.input-reviewable]
    decision: %s
input_rules:
  - id: input-rule
    severity: high
    %s
    match:
      topics: [job.input-reviewable]
      scanners: [secret]
    decision: deny
`, threshold, base, reviewable)))
	if err != nil {
		t.Fatal(err)
	}
	return policy
}
