package scheduler

// An input rule that denies stays a denial when its finding scores below the
// policy's confidence floor and the rule never asked for a human: the
// scheduler never parks the job for approval, so no approval can be recorded
// and no worker ever receives it.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/cordum/cordum/core/controlplane/safetykernel"
	runtimeconfig "github.com/cordum/cordum/core/infra/config"
	infraStore "github.com/cordum/cordum/core/infra/store"
	"github.com/cordum/cordum/core/model"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
	"google.golang.org/protobuf/proto"
)

const (
	inputDenyRedisEnv  = "INPUT_DENY_KERNEL_REDIS_URL"
	inputDenyAddrEnv   = "INPUT_DENY_KERNEL_ADDR"
	inputDenyPolicyEnv = "INPUT_DENY_KERNEL_POLICY"

	inputDenyTopic       = "job.input-deny.publish"
	inputDenyReviewTopic = "job.input-deny.review"
)

// inputDenyPolicy allows by default. On inputDenyTopic a prompt carrying a
// credential is denied; on inputDenyReviewTopic it goes to a human. The secret
// scanner scores a generic credential assignment 0.9, below the 0.95 floor.
const inputDenyPolicy = `version: input-deny
default_tenant: default
default_decision: allow
require_human:
  min_confidence_for_deny: 0.95
input_rules:
  - id: input-deny-credentials
    severity: high
    match:
      topics: [job.input-deny.publish]
      scanners: [secret]
    decision: deny
    reason: credentials are not allowed in a prompt
  - id: input-review-credentials
    severity: high
    match:
      topics: [job.input-deny.review]
      scanners: [secret]
    decision: require_approval
    reason: credentials in a prompt need a reviewer
`

// inputDenyPrompt holds a generic credential assignment.
const inputDenyPrompt = `deploy with api_key = "sample-value-0001"`

// inputDenyKernelBinary is this test binary. Started with inputDenyRedisEnv set,
// its initializer runs the safety kernel instead of the tests until stdin closes.
var inputDenyKernelBinary = inputDenyRunKernel()

func inputDenyRunKernel() string {
	redisURL := os.Getenv(inputDenyRedisEnv)
	if redisURL == "" {
		binary, _ := os.Executable()
		return binary
	}
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}()
	err := safetykernel.RunWithEntitlements(&runtimeconfig.Config{
		NatsURL: "nats://127.0.0.1:1", RedisURL: redisURL,
		SafetyKernelAddr: os.Getenv(inputDenyAddrEnv), SafetyPolicyPath: os.Getenv(inputDenyPolicyEnv),
	}, nil)
	_, _ = fmt.Fprintln(os.Stderr, "safety kernel exited:", err)
	os.Exit(1)
	return ""
}

// inputDenyStartKernel runs the safety kernel on policy in its own process,
// against a fresh Redis, and returns the kernel's address and the Redis URL.
func inputDenyStartKernel(t *testing.T, policy string) (addr, redisURL string) {
	t.Helper()
	for _, key := range []string{"CORDUM_ENV", "CORDUM_PRODUCTION", "CORDUM_POLICY_STRICT",
		"SAFETY_POLICY_SIGNATURE_REQUIRED", "SAFETY_KERNEL_TLS_CERT", "SAFETY_KERNEL_TLS_KEY",
		"SAFETY_KERNEL_TLS_CA", "SAFETY_KERNEL_TLS_REQUIRED", "SAFETY_DECISION_CACHE_TTL"} {
		t.Setenv(key, "")
	}
	t.Setenv("SAFETY_KERNEL_ADMIN_ADDR", "127.0.0.1:0")
	mr := miniredis.RunT(t)
	policyPath := filepath.Join(t.TempDir(), "policy.yaml")
	if err := os.WriteFile(policyPath, []byte(policy), 0o600); err != nil {
		t.Fatalf("policy: %v", err)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve addr: %v", err)
	}
	addr = lis.Addr().String()
	_ = lis.Close()
	redisURL = "redis://" + mr.Addr()

	var out bytes.Buffer
	cmd := exec.Command(inputDenyKernelBinary)
	cmd.Env = append(os.Environ(), inputDenyRedisEnv+"="+redisURL,
		inputDenyAddrEnv+"="+addr, inputDenyPolicyEnv+"="+policyPath)
	cmd.Stdout, cmd.Stderr = &out, &out
	// The kernel exits when this pipe closes, so it never outlives the test binary.
	if _, err := cmd.StdinPipe(); err != nil {
		t.Fatalf("stdin: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start kernel: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("kernel output:\n%s", out.Bytes()[max(0, out.Len()-4096):])
		}
	})
	return addr, redisURL
}

// newInputDenyHarness is a scheduler whose safety client is the real kernel,
// running policy on the scheduler's Redis, with a worker for each topic.
func newInputDenyHarness(t *testing.T, policy string, topics ...string) *approvalHarness {
	t.Helper()
	addr, redisURL := inputDenyStartKernel(t, policy)
	client, err := NewSafetyClient(addr)
	if err != nil {
		t.Fatalf("safety client: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	for deadline := time.Now().Add(15 * time.Second); client.CurrentPolicySnapshot(context.Background()) == ""; {
		if time.Now().After(deadline) {
			t.Fatalf("safety kernel did not load a policy within 15s")
		}
		time.Sleep(100 * time.Millisecond)
	}

	js, err := infraStore.NewRedisJobStore(redisURL)
	if err != nil {
		t.Fatalf("job store: %v", err)
	}
	t.Cleanup(func() { _ = js.Close() })
	routing := PoolRouting{Topics: map[string][]string{}, Pools: map[string]PoolProfile{"default": {}}}
	for _, topic := range topics {
		routing.Topics[topic] = []string{"default"}
	}
	registry := newTestRegistry(t)
	registry.UpdateHeartbeat(&pb.Heartbeat{WorkerId: "w1", Type: "cpu", Pool: "default"})
	bus := &fakeBus{}
	engine := NewEngine(bus, client, registry, NewLeastLoadedStrategy(routing), js, nil)
	return &approvalHarness{t: t, store: js, bus: bus, registry: registry, engine: engine}
}

// inputDenySubmit submits req as the gateway stores it, then, when the
// scheduler parked it for approval, records a human approval and republishes
// the approved request as the approve handler does. It returns the decision
// the scheduler stored at submit.
func inputDenySubmit(h *approvalHarness, req *pb.JobRequest) SafetyDecisionRecord {
	h.t.Helper()
	ctx := testCtx(h.t)
	h.must("request", h.store.SetJobRequest(ctx, req))
	h.must("meta", h.store.SetJobMeta(ctx, req))
	h.must("state", h.store.SetState(ctx, req.GetJobId(), model.JobStatePending))
	h.must("submit", h.engine.handleJobRequest(proto.Clone(req).(*pb.JobRequest), "trace"))
	record, err := h.store.GetSafetyDecision(ctx, req.GetJobId())
	h.must("decision", err)
	resolved, err := h.store.ResolveApproval(ctx, infraStore.ApprovalResolutionParams{
		JobID: req.GetJobId(), Decision: model.ApprovalDecisionApprove, ResultState: model.JobStatePending,
		ApprovedBy: "alice", PolicySnapshot: record.PolicySnapshot,
		LabelUpdates: map[string]string{"approval_granted": "true", "approval_snapshot": record.PolicySnapshot},
	})
	if err == nil {
		h.must("republish", h.engine.handleJobRequest(resolved.Request, "trace"))
	}
	return record
}

func inputDenyJob(id, topic string) *pb.JobRequest {
	return &pb.JobRequest{JobId: id, Topic: topic, TenantId: "default", Labels: map[string]string{
		"_content.prompt": inputDenyPrompt,
	}}
}

func TestInputRuleDenyIsNotTurnedIntoApproval(t *testing.T) {
	h := newInputDenyHarness(t, inputDenyPolicy, inputDenyTopic, inputDenyReviewTopic)

	// A rule that asks for a human parks the job, and an approval dispatches it once.
	record := inputDenySubmit(h, inputDenyJob("input-review", inputDenyReviewTopic))
	if record.Decision != SafetyRequireApproval {
		t.Fatalf("review-rule decision = %s, want %s", record.Decision, SafetyRequireApproval)
	}
	if n := h.dispatches("input-review"); n != 1 {
		t.Fatalf("approved review-rule job dispatched %d times, want 1", n)
	}

	// A rule that denies keeps denying below the floor; an approver cannot send it.
	record = inputDenySubmit(h, inputDenyJob("input-publish", inputDenyTopic))
	if record.Decision != SafetyDeny {
		t.Errorf("decision = %s (rule %q), want %s", record.Decision, record.RuleID, SafetyDeny)
	}
	if n := h.dispatches("input-publish"); n != 0 {
		t.Errorf("denied job dispatched %d times after an approval attempt, want 0", n)
	}
	if state := h.meta("input-publish")["state"]; state != string(model.JobStateDenied) {
		t.Errorf("state = %s, want %s", state, model.JobStateDenied)
	}
}
