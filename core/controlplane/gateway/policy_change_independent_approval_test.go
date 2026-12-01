package gateway

// A policy change that lifts a deny rule needs a second principal. One admin
// publishing it alone leaves the kernel's active policy, and its answer to
// the request that rule denies, unchanged.

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pb "github.com/cordum/cordum/core/protocol/pb/v1"
	"github.com/stretchr/testify/require"
)

// changeReviewHold lets tenant default use the probe topic but denies it by rule.
const changeReviewHold = `tenants:
  default:
    allow_topics:
      - job.matrix-pack.*
rules:
  - id: change-review-hold
    match:
      topics: [job.matrix-pack.collect]
    decision: deny
    reason: held for review
`

// changeReviewRelease redefines that rule to allow; it merges after the hold.
const changeReviewRelease = `rules:
  - id: change-review-hold
    match:
      topics: [job.matrix-pack.collect]
    decision: allow
    reason: released
`

func TestPolicyChangeLiftingDenyNeedsSecondPrincipal(t *testing.T) {
	var bundles map[string]any
	h := signedE2EStack(t, func(s *server) {
		bundles = map[string]any{
			"change-review/current":  storeWriterSigned(t, changeReviewHold, true),
			"change-review/proposed": storeWriterSigned(t, changeReviewRelease, false),
		}
		storeWriterSeed(t, s, bundles)
	})
	before := h.identity(t)
	require.Equal(t, pb.DecisionType_DECISION_TYPE_DENY, before.decision)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/policy/publish",
		strings.NewReader(`{"bundle_ids":["change-review/proposed"]}`))
	req.Header.Set("X-Tenant-ID", "default")
	req.Header.Set("X-Principal-Role", "admin")
	req.Header.Set("X-Principal-Id", "policy-author")
	h.s.handlePublishPolicyBundles(httptest.NewRecorder(), req)
	h.requireSteady(t, before)

	// The kernel kept reloading throughout: an unrelated store change activates.
	bundles["change-review/unrelated"] = storeWriterSigned(t,
		"rules:\n  - id: change-review-unrelated\n    match:\n      topics: [job.change-review.other]\n    decision: deny\n", true)
	storeWriterSeed(t, h.s, bundles)
	h.requireNewSnapshot(t, before, pb.DecisionType_DECISION_TYPE_DENY)
}
