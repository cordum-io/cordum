package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	infraStore "github.com/cordum/cordum/core/infra/store"
	"github.com/cordum/cordum/core/model"
	pb "github.com/cordum/cordum/core/protocol/pb/v1"
)

type fakeReconcileStore struct {
	mu             sync.RWMutex
	states         map[string]JobState
	updated        map[string]int64
	tenants        map[string]string
	teams          map[string]string
	safety         map[string]SafetyDecisionRecord
	output         map[string]OutputSafetyRecord
	lineage        map[string]model.DelegationLineage
	dead           map[string]int64
	attempts       map[string]int
	locks          map[string]time.Time
	failureReasons map[string]string
	fail           bool
}

func newFakeReconcileStore() *fakeReconcileStore {
	return &fakeReconcileStore{
		states:         make(map[string]JobState),
		updated:        make(map[string]int64),
		tenants:        make(map[string]string),
		teams:          make(map[string]string),
		safety:         make(map[string]SafetyDecisionRecord),
		output:         make(map[string]OutputSafetyRecord),
		lineage:        make(map[string]model.DelegationLineage),
		dead:           make(map[string]int64),
		attempts:       make(map[string]int),
		locks:          make(map[string]time.Time),
		failureReasons: make(map[string]string),
	}
}

func toUnixMicros(t time.Time) int64 {
	return t.UnixNano() / int64(time.Microsecond)
}

func (s *fakeReconcileStore) SetState(_ context.Context, jobID string, state JobState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return errors.New("forced failure")
	}
	s.states[jobID] = state
	s.updated[jobID] = toUnixMicros(time.Now())
	if state == JobStateScheduled {
		s.attempts[jobID]++
	}
	return nil
}

func (s *fakeReconcileStore) SetStateWithContext(ctx context.Context, jobID string, state JobState, _ *model.StateEventContext) error {
	return s.SetState(ctx, jobID, state)
}

func (s *fakeReconcileStore) GetJobEvents(_ context.Context, _ string) ([]model.JobEvent, error) {
	return nil, nil
}

func (s *fakeReconcileStore) GetState(_ context.Context, jobID string) (JobState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.states[jobID], nil
}

func (s *fakeReconcileStore) SetResultPtr(_ context.Context, jobID, resultPtr string) error {
	return nil
}

func (s *fakeReconcileStore) GetResultPtr(_ context.Context, jobID string) (string, error) {
	return "", nil
}

func (s *fakeReconcileStore) SetDelegationLineage(_ context.Context, jobID string, lineage model.DelegationLineage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lineage[jobID] = lineage
	return nil
}

func (s *fakeReconcileStore) GetDelegationLineage(_ context.Context, jobID string) (model.DelegationLineage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lineage[jobID], nil
}

func (s *fakeReconcileStore) SetJobMeta(_ context.Context, _ *pb.JobRequest) error {
	return nil
}

func (s *fakeReconcileStore) SetDeadline(_ context.Context, jobID string, deadline time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dead[jobID] = deadline.Unix()
	return nil
}

func (s *fakeReconcileStore) ListExpiredDeadlines(_ context.Context, nowUnix int64, limit int64) ([]JobRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []JobRecord
	for id, ts := range s.dead {
		if ts <= nowUnix {
			out = append(out, JobRecord{ID: id, State: s.states[id], DeadlineUnix: ts})
			if limit > 0 && int64(len(out)) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (s *fakeReconcileStore) ListJobsByState(_ context.Context, state JobState, updatedBeforeUnix int64, limit int64) ([]JobRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 100
	}
	var out []JobRecord
	for id, st := range s.states {
		if st != state {
			continue
		}
		if ts := s.updated[id]; ts <= updatedBeforeUnix {
			out = append(out, JobRecord{ID: id, UpdatedAt: ts, State: state})
			if int64(len(out)) >= limit {
				break
			}
		}
	}
	return out, nil
}

func TestFakeReconcileStoreListJobsByStateRespectsLimit(t *testing.T) {
	store := newFakeReconcileStore()
	oldTs := toUnixMicros(time.Now().Add(-10 * time.Minute))
	newTs := toUnixMicros(time.Now())
	for i := 0; i < 105; i++ {
		id := fmt.Sprintf("eligible-%d", i)
		store.states[id] = JobStateDispatched
		store.updated[id] = oldTs
	}
	store.states["wrong-state"] = JobStateRunning
	store.updated["wrong-state"] = oldTs
	store.states["too-new"] = JobStateDispatched
	store.updated["too-new"] = newTs

	limited, err := store.ListJobsByState(context.Background(), JobStateDispatched, oldTs, 2)
	if err != nil {
		t.Fatalf("list jobs by state with explicit limit: %v", err)
	}
	if len(limited) != 2 {
		t.Fatalf("expected explicit limit to return 2 records, got %d", len(limited))
	}
	for _, rec := range limited {
		if rec.State != JobStateDispatched {
			t.Fatalf("expected DISPATCHED record, got %s", rec.State)
		}
		if rec.UpdatedAt > oldTs {
			t.Fatalf("expected record updated at or before cutoff, got %d > %d", rec.UpdatedAt, oldTs)
		}
	}

	defaultLimited, err := store.ListJobsByState(context.Background(), JobStateDispatched, oldTs, 0)
	if err != nil {
		t.Fatalf("list jobs by state with default limit: %v", err)
	}
	if len(defaultLimited) != 100 {
		t.Fatalf("expected non-positive limit to default to 100 records, got %d", len(defaultLimited))
	}
}

func TestTimeoutFailureReasonPreservesExistingStrings(t *testing.T) {
	tests := []struct {
		name    string
		state   JobState
		timeout []time.Duration
		want    string
	}{
		{
			name:  "dispatched without configured timeout",
			state: JobStateDispatched,
			want:  "timeout: DISPATCHED exceeded",
		},
		{
			name:    "dispatched with configured timeout",
			state:   JobStateDispatched,
			timeout: []time.Duration{5 * time.Minute},
			want:    "timeout: DISPATCHED >5m0s",
		},
		{
			name:    "running with configured timeout",
			state:   JobStateRunning,
			timeout: []time.Duration{30 * time.Second},
			want:    "timeout: RUNNING >30s",
		},
		{
			name:    "scheduled with configured timeout",
			state:   JobStateScheduled,
			timeout: []time.Duration{2 * time.Minute},
			want:    "timeout: SCHEDULED >2m0s",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := timeoutFailureReason(tt.state, tt.timeout...); got != tt.want {
				t.Fatalf("timeoutFailureReason() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReconcilerTimeoutsEmitBatchDiagnostic(t *testing.T) {
	store := newFakeReconcileStore()
	oldTs := toUnixMicros(time.Now().Add(-10 * time.Minute))
	for i := 0; i < 3; i++ {
		id := fmt.Sprintf("timeout-job-%d", i)
		store.states[id] = JobStateDispatched
		store.updated[id] = oldTs
	}

	var logBuf strings.Builder
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	rec := NewReconciler(store, time.Minute, time.Minute, 10*time.Millisecond)
	rec.handleTimeouts(context.Background(), JobStateDispatched, time.Now().Add(-time.Minute), 5*time.Minute)

	logOutput := logBuf.String()
	if !strings.Contains(logOutput, `msg="jobs timed out"`) {
		t.Fatalf("expected batch timeout diagnostic log, got:\n%s", logOutput)
	}
	for _, want := range []string{
		"from_state=DISPATCHED",
		"count=3",
		`reason="timeout: DISPATCHED >5m0s"`,
	} {
		if !strings.Contains(logOutput, want) {
			t.Fatalf("expected timeout diagnostic to contain %q, got:\n%s", want, logOutput)
		}
	}
}

func (s *fakeReconcileStore) CountJobsByState(_ context.Context, state JobState) (int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var count int64
	for _, st := range s.states {
		if st == state {
			count++
		}
	}
	return count, nil
}

func (s *fakeReconcileStore) AddJobToTrace(_ context.Context, traceID, jobID string) error {
	return nil
}

func (s *fakeReconcileStore) GetTraceJobs(_ context.Context, traceID string) ([]JobRecord, error) {
	return nil, nil
}

func (s *fakeReconcileStore) SetTopic(_ context.Context, jobID, topic string) error {
	return nil
}

func (s *fakeReconcileStore) GetTopic(_ context.Context, jobID string) (string, error) {
	return "", nil
}

func (s *fakeReconcileStore) SetTenant(_ context.Context, jobID, tenant string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tenants[jobID] = tenant
	return nil
}

func (s *fakeReconcileStore) GetTenant(_ context.Context, jobID string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tenants[jobID], nil
}

func (s *fakeReconcileStore) SetTeam(_ context.Context, jobID, team string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.teams[jobID] = team
	return nil
}

func (s *fakeReconcileStore) GetTeam(_ context.Context, jobID string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.teams[jobID], nil
}

func (s *fakeReconcileStore) SetSafetyDecision(_ context.Context, jobID string, record SafetyDecisionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.safety[jobID] = record
	return nil
}

func (s *fakeReconcileStore) GetSafetyDecision(_ context.Context, jobID string) (SafetyDecisionRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.safety[jobID], nil
}

func (s *fakeReconcileStore) GetAttempts(_ context.Context, jobID string) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.attempts[jobID], nil
}

func (s *fakeReconcileStore) CountActiveByTenant(_ context.Context, _ string) (int, error) {
	return 0, nil
}

func (s *fakeReconcileStore) ReserveTenantSlot(context.Context, string, string, int64) (bool, int, error) {
	return true, 0, nil
}

func (s *fakeReconcileStore) ReleaseTenantSlot(context.Context, string, string) error {
	return nil
}

func (s *fakeReconcileStore) TryAcquireLock(_ context.Context, key string, ttl time.Duration) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locks == nil {
		s.locks = make(map[string]time.Time)
	}
	if until, ok := s.locks[key]; ok && until.After(time.Now()) {
		return "", nil
	}
	s.locks[key] = time.Now().Add(ttl)
	return fmt.Sprintf("token-%s", key), nil
}

func (s *fakeReconcileStore) ReleaseLock(_ context.Context, key string, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.locks, key)
	return nil
}

func (s *fakeReconcileStore) RenewLock(_ context.Context, key, token string, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locks == nil {
		return fmt.Errorf("lock not owned")
	}
	if until, ok := s.locks[key]; ok && until.After(time.Now()) {
		s.locks[key] = time.Now().Add(ttl)
		return nil
	}
	return fmt.Errorf("lock not owned")
}

func (s *fakeReconcileStore) SetFailureReason(_ context.Context, jobID, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failureReasons[jobID] = reason
	return nil
}

func (s *fakeReconcileStore) GetFailureReason(_ context.Context, jobID string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.failureReasons[jobID], nil
}

func (s *fakeReconcileStore) SetOutputDecision(_ context.Context, jobID string, record OutputSafetyRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.output[jobID] = record
	return nil
}

func (s *fakeReconcileStore) GetOutputDecision(_ context.Context, jobID string) (OutputSafetyRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.output[jobID], nil
}

func (s *fakeReconcileStore) SetWorkerID(_ context.Context, _, _ string) error {
	return nil
}

func (s *fakeReconcileStore) BeginDispatch(_ context.Context, jobID, _, _ string) (string, int, error) {
	return "fake-dispatch-" + jobID, 1, nil
}

func (s *fakeReconcileStore) AcceptJobEvent(context.Context, string, string, int, string, string, string) (bool, error) {
	return true, nil
}

func (s *fakeReconcileStore) CancelJob(_ context.Context, jobID string) (JobState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.states[jobID]
	if terminalStates[state] {
		return state, nil
	}
	s.states[jobID] = JobStateCancelled
	return JobStateCancelled, nil
}

type approvalMetricsSpy struct {
	queueDepth map[string]int
	decisions  map[string]int
	expired    int
}

func newApprovalMetricsSpy() *approvalMetricsSpy {
	return &approvalMetricsSpy{
		queueDepth: make(map[string]int),
		decisions:  make(map[string]int),
	}
}

func (m *approvalMetricsSpy) SetApprovalQueueDepth(riskTier string, depth int) {
	m.queueDepth[riskTier] = depth
}

func (m *approvalMetricsSpy) IncApprovalExpired() {
	m.expired++
}

func (m *approvalMetricsSpy) IncApprovalDecision(decision string) {
	m.decisions[decision]++
}

func TestReconcilerTimeouts(t *testing.T) {
	store := newFakeReconcileStore()

	// Seed jobs with old timestamps to trigger timeout.
	store.states["dispatched-old"] = JobStateDispatched
	store.updated["dispatched-old"] = toUnixMicros(time.Now().Add(-5 * time.Minute))
	store.states["running-old"] = JobStateRunning
	store.updated["running-old"] = toUnixMicros(time.Now().Add(-10 * time.Minute))

	// Fresh jobs should not be touched.
	store.states["dispatched-fresh"] = JobStateDispatched
	store.updated["dispatched-fresh"] = toUnixMicros(time.Now())
	store.states["succeeded-old"] = JobStateSucceeded
	store.updated["succeeded-old"] = toUnixMicros(time.Now().Add(-15 * time.Minute))

	reconciler := NewReconciler(store, 1*time.Minute, 1*time.Minute, 10*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go reconciler.Start(ctx)

	// Poll until reconciler has processed the timeout transitions.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s1, _ := store.GetState(context.Background(), "dispatched-old")
		s2, _ := store.GetState(context.Background(), "running-old")
		if s1 == JobStateTimeout && s2 == JobStateTimeout {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()

	if state, _ := store.GetState(context.Background(), "dispatched-old"); state != JobStateTimeout {
		t.Fatalf("expected dispatched-old to be TIMEOUT, got %s", state)
	}
	if state, _ := store.GetState(context.Background(), "running-old"); state != JobStateTimeout {
		t.Fatalf("expected running-old to be TIMEOUT, got %s", state)
	}
	if state, _ := store.GetState(context.Background(), "dispatched-fresh"); state != JobStateDispatched {
		t.Fatalf("expected dispatched-fresh to remain DISPATCHED, got %s", state)
	}
	if state, _ := store.GetState(context.Background(), "succeeded-old"); state != JobStateSucceeded {
		t.Fatalf("terminal state should be unchanged, got %s", state)
	}
}

func TestReconcilerSetsFailureReasonOnTimeout(t *testing.T) {
	store := newFakeReconcileStore()

	store.states["dispatched-timeout"] = JobStateDispatched
	store.updated["dispatched-timeout"] = toUnixMicros(time.Now().Add(-5 * time.Minute))
	store.states["running-timeout"] = JobStateRunning
	store.updated["running-timeout"] = toUnixMicros(time.Now().Add(-10 * time.Minute))

	reconciler := NewReconciler(store, 1*time.Minute, 1*time.Minute, 10*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go reconciler.Start(ctx)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s1, _ := store.GetState(context.Background(), "dispatched-timeout")
		s2, _ := store.GetState(context.Background(), "running-timeout")
		if s1 == JobStateTimeout && s2 == JobStateTimeout {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()

	if state, _ := store.GetState(context.Background(), "dispatched-timeout"); state != JobStateTimeout {
		t.Fatalf("expected dispatched-timeout to be TIMEOUT, got %s", state)
	}
	if state, _ := store.GetState(context.Background(), "running-timeout"); state != JobStateTimeout {
		t.Fatalf("expected running-timeout to be TIMEOUT, got %s", state)
	}

	reason1, _ := store.GetFailureReason(context.Background(), "dispatched-timeout")
	if reason1 == "" {
		t.Fatal("expected failure reason for dispatched-timeout, got empty")
	}
	if !strings.Contains(reason1, "DISPATCHED") {
		t.Fatalf("expected reason to mention DISPATCHED, got %q", reason1)
	}

	reason2, _ := store.GetFailureReason(context.Background(), "running-timeout")
	if reason2 == "" {
		t.Fatal("expected failure reason for running-timeout, got empty")
	}
	if !strings.Contains(reason2, "RUNNING") {
		t.Fatalf("expected reason to mention RUNNING, got %q", reason2)
	}
}

func TestReconcilerSetsFailureReasonOnDeadlineExpiry(t *testing.T) {
	const deadlineExpiredReason = "timeout: deadline expired"

	store := newFakeReconcileStore()

	store.states["deadline-job"] = JobStateRunning
	store.updated["deadline-job"] = toUnixMicros(time.Now())
	store.dead["deadline-job"] = time.Now().Add(-1 * time.Minute).Unix()

	reconciler := NewReconciler(store, 1*time.Hour, 1*time.Hour, 10*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go reconciler.Start(ctx)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s, _ := store.GetState(context.Background(), "deadline-job")
		reason, _ := store.GetFailureReason(context.Background(), "deadline-job")
		if s == JobStateTimeout && reason == deadlineExpiredReason {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()

	if state, _ := store.GetState(context.Background(), "deadline-job"); state != JobStateTimeout {
		t.Fatalf("expected deadline-job to be TIMEOUT, got %s", state)
	}

	reason, _ := store.GetFailureReason(context.Background(), "deadline-job")
	if reason != deadlineExpiredReason {
		t.Fatalf("expected reason %q, got %q", deadlineExpiredReason, reason)
	}
}

type deadlineExtensionStore struct {
	*infraStore.RedisJobStore
	extendTo time.Time
	swept    []JobRecord
}

func (s *deadlineExtensionStore) ListExpiredDeadlines(ctx context.Context, nowUnix, limit int64) ([]JobRecord, error) {
	records, err := s.RedisJobStore.ListExpiredDeadlines(ctx, nowUnix, limit)
	if err != nil {
		return nil, err
	}
	s.swept = records
	for _, rec := range records {
		if err := s.SetDeadline(ctx, rec.ID, s.extendTo); err != nil {
			return nil, err
		}
	}
	return records, nil
}

func newExpiredDeadlineStore(t *testing.T, jobID string, now time.Time) *infraStore.RedisJobStore {
	t.Helper()
	js := newTenantSlotTestStore(t)
	ctx := context.Background()
	if err := js.SetState(ctx, jobID, JobStateRunning); err != nil {
		t.Fatal(err)
	}
	if err := js.SetDeadline(ctx, jobID, now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	return js
}

func TestReconcilerSkipsConcurrentlyExtendedDeadline(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	const jobID = "extended-deadline"
	js := newExpiredDeadlineStore(t, jobID, now)
	s := &deadlineExtensionStore{RedisJobStore: js, extendTo: now.Add(time.Hour)}
	rec := NewReconciler(s, time.Hour, time.Hour, time.Second)
	rec.handleDeadlineExpirations(ctx, now)
	if len(s.swept) != 1 || s.swept[0].ID != jobID || s.swept[0].DeadlineUnix != now.Add(-time.Minute).UnixMicro() {
		t.Fatalf("expected the original expired score in the sweep, got %+v", s.swept)
	}
	if state, err := js.GetState(ctx, jobID); err != nil || state != JobStateRunning {
		t.Fatalf("extended job state = %s, %v; want RUNNING, nil", state, err)
	}
	if score, err := js.Client().ZScore(ctx, "job:deadline", jobID).Result(); err != nil || score != float64(s.extendTo.UnixMicro()) {
		t.Fatalf("extended deadline score = %v, %v; want %d, nil", score, err, s.extendTo.UnixMicro())
	}
}

func TestReconcilerTimesOutUnchangedDeadline(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	const jobID = "expired-deadline"
	js := newExpiredDeadlineStore(t, jobID, now)
	rec := NewReconciler(js, time.Hour, time.Hour, time.Second)
	rec.handleDeadlineExpirations(ctx, now)
	if state, err := js.GetState(ctx, jobID); err != nil || state != JobStateTimeout {
		t.Fatalf("expired job state = %s, %v; want TIMEOUT, nil", state, err)
	}
	if reason, err := js.GetFailureReason(ctx, jobID); err != nil || reason != "timeout: deadline expired" {
		t.Fatalf("failure reason = %q, %v; want deadline expiry, nil", reason, err)
	}
	if count, err := js.Client().ZCard(ctx, "job:deadline").Result(); err != nil || count != 0 {
		t.Fatalf("terminal deadline index size = %d, %v; want 0, nil", count, err)
	}
}

type deadlineCheckErrorStore struct {
	*fakeReconcileStore
	err error
}

func (s *deadlineCheckErrorStore) DeadlineUnchanged(context.Context, string, int64) (bool, error) {
	return s.err == nil, s.err
}

func TestReconcilerRetriesDeadlineAfterRevalidationError(t *testing.T) {
	now := time.Now()
	const jobID = "deadline-read-error"
	s := &deadlineCheckErrorStore{fakeReconcileStore: newFakeReconcileStore(), err: errors.New("deadline read failed")}
	s.states[jobID] = JobStateRunning
	s.dead[jobID] = now.Add(-time.Minute).Unix()
	rec := NewReconciler(s, time.Hour, time.Hour, time.Second)
	rec.handleDeadlineExpirations(context.Background(), now)
	if s.states[jobID] != JobStateRunning || s.failureReasons[jobID] != "" {
		t.Fatalf("failed revalidation changed job: state=%s reason=%q", s.states[jobID], s.failureReasons[jobID])
	}
	s.err = nil
	rec.handleDeadlineExpirations(context.Background(), now)
	if s.states[jobID] != JobStateTimeout || s.failureReasons[jobID] != "timeout: deadline expired" {
		t.Fatalf("retry did not expire job: state=%s reason=%q", s.states[jobID], s.failureReasons[jobID])
	}
}

func TestReconcilerTracksApprovalExpiryMetricsOnTimeout(t *testing.T) {
	store := newFakeReconcileStore()
	store.states["approval-timeout"] = JobStateApproval
	store.updated["approval-timeout"] = toUnixMicros(time.Now().Add(-5 * time.Minute))
	metrics := newApprovalMetricsSpy()

	rec := NewReconciler(store, time.Minute, time.Minute, time.Second).
		WithApprovalMetrics(metrics)
	rec.handleTimeouts(context.Background(), JobStateApproval, time.Now().Add(-time.Minute))

	if state, _ := store.GetState(context.Background(), "approval-timeout"); state != JobStateTimeout {
		t.Fatalf("expected approval-timeout to be TIMEOUT, got %s", state)
	}
	if metrics.expired != 1 {
		t.Fatalf("expected expired metric increment, got %d", metrics.expired)
	}
	if metrics.decisions["expired"] != 1 {
		t.Fatalf("expected expired decision increment, got %d", metrics.decisions["expired"])
	}
	if metrics.queueDepth["all"] != 0 {
		t.Fatalf("expected queue depth 0 after expiry, got %d", metrics.queueDepth["all"])
	}
}

func TestReconcilerTracksApprovalExpiryMetricsOnDeadline(t *testing.T) {
	store := newFakeReconcileStore()
	store.states["approval-deadline"] = JobStateApproval
	store.updated["approval-deadline"] = toUnixMicros(time.Now())
	store.dead["approval-deadline"] = time.Now().Add(-time.Minute).Unix()
	metrics := newApprovalMetricsSpy()

	rec := NewReconciler(store, time.Minute, time.Minute, time.Second).
		WithApprovalMetrics(metrics)
	rec.handleDeadlineExpirations(context.Background(), time.Now())

	if state, _ := store.GetState(context.Background(), "approval-deadline"); state != JobStateTimeout {
		t.Fatalf("expected approval-deadline to be TIMEOUT, got %s", state)
	}
	if metrics.expired != 1 {
		t.Fatalf("expected expired metric increment, got %d", metrics.expired)
	}
	if metrics.decisions["expired"] != 1 {
		t.Fatalf("expected expired decision increment, got %d", metrics.decisions["expired"])
	}
	if metrics.queueDepth["all"] != 0 {
		t.Fatalf("expected queue depth 0 after deadline expiry, got %d", metrics.queueDepth["all"])
	}
}

func TestReconcilerAutoRepairsApprovedLegacyApproval(t *testing.T) {
	srv, err := miniredis.Run()
	if err != nil {
		t.Skipf("miniredis unavailable: %v", err)
	}
	store, err := infraStore.NewRedisJobStore("redis://" + srv.Addr())
	if err != nil {
		t.Fatalf("new redis job store: %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	req := &pb.JobRequest{
		JobId:    "approval-legacy-approved",
		Topic:    "job.test",
		TenantId: "default",
		Labels: map[string]string{
			"approval_granted":  "true",
			"approval_snapshot": "snap-1",
		},
	}
	if err := store.SetJobMeta(ctx, req); err != nil {
		t.Fatalf("set job meta: %v", err)
	}
	if err := store.SetJobRequest(ctx, req); err != nil {
		t.Fatalf("set job request: %v", err)
	}
	if err := store.SetState(ctx, req.GetJobId(), model.JobStateApproval); err != nil {
		t.Fatalf("set state: %v", err)
	}
	hash, err := HashJobRequest(req)
	if err != nil {
		t.Fatalf("hash request: %v", err)
	}
	if err := store.SetSafetyDecision(ctx, req.GetJobId(), model.SafetyDecisionRecord{
		Decision:         model.SafetyRequireApproval,
		ApprovalRequired: true,
		PolicySnapshot:   "snap-1",
		JobHash:          hash,
	}); err != nil {
		t.Fatalf("set safety decision: %v", err)
	}
	// Legacy approvals persisted only the approver plus the label.
	if err := store.SetApprovalRecord(ctx, req.GetJobId(), model.ApprovalRecord{ApprovedBy: "alice"}); err != nil {
		t.Fatalf("set approval record: %v", err)
	}

	reconciler := NewReconciler(store, time.Hour, time.Hour, time.Hour)
	reconciler.tick(ctx)

	state, err := store.GetState(ctx, req.GetJobId())
	if err != nil {
		t.Fatalf("get state: %v", err)
	}
	if state != model.JobStatePending {
		t.Fatalf("expected pending state, got %s", state)
	}
	record, err := store.GetApprovalRecord(ctx, req.GetJobId())
	if err != nil {
		t.Fatalf("get approval record: %v", err)
	}
	if record.Status != model.ApprovalStatusApproved {
		t.Fatalf("expected approved status, got %q", record.Status)
	}
	if record.PublishTarget != model.ApprovalPublishTargetSubmit {
		t.Fatalf("expected submit publish target, got %q", record.PublishTarget)
	}
	if record.PublishStatus != model.ApprovalPublishPending {
		t.Fatalf("expected pending publish status, got %q", record.PublishStatus)
	}
}

func TestReconcilerInvalidatesStaleApprovalRequest(t *testing.T) {
	srv, err := miniredis.Run()
	if err != nil {
		t.Skipf("miniredis unavailable: %v", err)
	}
	store, err := infraStore.NewRedisJobStore("redis://" + srv.Addr())
	if err != nil {
		t.Fatalf("new redis job store: %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	req := &pb.JobRequest{
		JobId:    "approval-stale-request",
		Topic:    "job.test",
		TenantId: "default",
	}
	hash, err := HashJobRequest(req)
	if err != nil {
		t.Fatalf("hash request: %v", err)
	}
	req.Labels = map[string]string{"priority": "high"}
	if err := store.SetJobMeta(ctx, req); err != nil {
		t.Fatalf("set job meta: %v", err)
	}
	if err := store.SetJobRequest(ctx, req); err != nil {
		t.Fatalf("set job request: %v", err)
	}
	if err := store.SetState(ctx, req.GetJobId(), model.JobStateApproval); err != nil {
		t.Fatalf("set state: %v", err)
	}
	if err := store.SetSafetyDecision(ctx, req.GetJobId(), model.SafetyDecisionRecord{
		Decision:         model.SafetyRequireApproval,
		ApprovalRequired: true,
		PolicySnapshot:   "snap-1",
		JobHash:          hash,
	}); err != nil {
		t.Fatalf("set safety decision: %v", err)
	}

	reconciler := NewReconciler(store, time.Hour, time.Hour, time.Hour)
	reconciler.tick(ctx)

	state, err := store.GetState(ctx, req.GetJobId())
	if err != nil {
		t.Fatalf("get state: %v", err)
	}
	if state != model.JobStateDenied {
		t.Fatalf("expected denied state, got %s", state)
	}
	record, err := store.GetApprovalRecord(ctx, req.GetJobId())
	if err != nil {
		t.Fatalf("get approval record: %v", err)
	}
	if record.Status != model.ApprovalStatusInvalidated {
		t.Fatalf("expected invalidated status, got %q", record.Status)
	}
	if record.PublishTarget != "" {
		t.Fatalf("expected no publish target, got %q", record.PublishTarget)
	}
}

// ---------------------------------------------------------------------------
// Benchmarks
// ---------------------------------------------------------------------------

// BenchmarkReconcilerTick benchmarks a single reconciler tick with 500 DISPATCHED
// jobs that have old timestamps, triggering the timeout path.
func BenchmarkReconcilerTick(b *testing.B) {
	silenceLogs(b)
	const jobCount = 500
	oldTs := toUnixMicros(time.Now().Add(-10 * time.Minute))

	store := newFakeReconcileStore()
	rec := NewReconciler(store, time.Minute, time.Minute, time.Second)
	ctx := context.Background()

	// Seed jobs once before reset.
	seedJobs := func() {
		store.mu.Lock()
		for k := range store.states {
			delete(store.states, k)
			delete(store.updated, k)
		}
		for i := 0; i < jobCount; i++ {
			id := fmt.Sprintf("bench-job-%d", i)
			store.states[id] = JobStateDispatched
			store.updated[id] = oldTs
		}
		store.mu.Unlock()
	}

	seedJobs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		seedJobs()
		b.StartTimer()
		rec.tick(ctx)
	}
}

func TestReconcilerStopsWhenNoProgress(t *testing.T) {
	store := newFakeReconcileStore()
	store.fail = true
	store.states["stuck"] = JobStateRunning
	store.updated["stuck"] = toUnixMicros(time.Now().Add(-10 * time.Minute))

	rec := NewReconciler(store, time.Minute, time.Minute, 10*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	done := make(chan struct{})
	go func() {
		rec.handleTimeouts(ctx, JobStateRunning, time.Now().Add(-time.Minute))
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("reconciler did not exit when no progress was made before timeout")
	}
}

// TestReconcilerSingleTickPerTTLWindow verifies that when two reconciler
// goroutines race to acquire the distributed lock, only one executes tick()
// per TTL window. After TTL expires, the second replica can acquire the lock.
func TestReconcilerSingleTickPerTTLWindow(t *testing.T) {
	store := newFakeReconcileStore()

	var tickCount atomic.Int32
	var wg sync.WaitGroup

	lockKey := "cordum:reconciler:default"
	lockTTL := 10 * time.Millisecond

	// Two goroutines race to acquire the lock and "tick".
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			token, err := store.TryAcquireLock(context.Background(), lockKey, lockTTL)
			if err != nil || token == "" {
				return
			}
			tickCount.Add(1)
			// Simulate tick work.
			time.Sleep(time.Millisecond)
			// No ReleaseLock — TTL-based hold for horizontal scaling.
		}()
	}
	wg.Wait()

	if got := tickCount.Load(); got != 1 {
		t.Fatalf("expected exactly 1 tick in TTL window, got %d", got)
	}

	// After TTL expires, the lock should be available again.
	time.Sleep(15 * time.Millisecond)
	token, err := store.TryAcquireLock(context.Background(), lockKey, lockTTL)
	if err != nil {
		t.Fatalf("lock acquisition after TTL: %v", err)
	}
	if token == "" {
		t.Fatal("expected lock to be available after TTL expiry")
	}
}

// The tick's optional sweep must reach the production store.
var _ jobIndexSweeper = (*infraStore.RedisJobStore)(nil)

type sweepRecordingStore struct {
	*fakeReconcileStore
	sweeps []time.Time
}

func (s *sweepRecordingStore) SweepExpiredJobIndexes(_ context.Context, now time.Time) (int64, error) {
	s.sweeps = append(s.sweeps, now)
	return 0, nil
}

func TestReconcilerTickSweepsExpiredJobIndexes(t *testing.T) {
	store := &sweepRecordingStore{fakeReconcileStore: newFakeReconcileStore()}
	reconciler := NewReconciler(store, time.Minute, time.Minute, time.Hour)
	before := time.Now()
	reconciler.tick(context.Background())
	after := time.Now()
	if len(store.sweeps) != 1 {
		t.Fatalf("sweeps per tick = %d; want 1", len(store.sweeps))
	}
	if now := store.sweeps[0]; now.Before(before) || now.After(after) {
		t.Fatalf("sweep now = %s; want between %s and %s", now, before, after)
	}
}
