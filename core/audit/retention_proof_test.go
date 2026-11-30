package audit

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type retentionQueueDestination struct {
	mu      sync.Mutex
	batches [][]SIEMEvent
	fail    bool
}

func (d *retentionQueueDestination) Export(_ context.Context, events []SIEMEvent) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.batches = append(d.batches, slices.Clone(events))
	if d.fail {
		return errors.New("destination unavailable")
	}
	return nil
}

func (d *retentionQueueDestination) Close() error { return nil }

func (d *retentionQueueDestination) hasBatches(count int, marker string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.batches) != count {
		return false
	}
	for _, batch := range d.batches {
		if len(batch) != 3 {
			return false
		}
		event := batch[2]
		if event.Action != marker || event.TenantID != marker || event.Reason != marker || event.Extra["marker"] != marker {
			return false
		}
	}
	return true
}

func TestRetentionProofSIEMQueue(t *testing.T) {
	t.Setenv("CORDUM_AUDIT_EXPORT_MAX_RETRIES", "3")
	t.Setenv("CORDUM_AUDIT_BUFFER_SIZE", "3")
	for _, tc := range []struct {
		name, marker string
		fail         bool
	}{
		{"successful_flush", "pr2-08-siem-flushed", false},
		{"retry_exhaustion", "pr2-08-siem-exhausted", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			destination := &retentionQueueDestination{fail: tc.fail}
			buf := NewBufferedExporter(destination, WithBatchSize(3),
				WithFlushInterval(time.Hour), WithRetryBackoff(time.Millisecond))
			t.Cleanup(func() { require.NoError(t, buf.Close()) })
			buf.Send(SIEMEvent{Action: "first"})
			buf.Send(SIEMEvent{Action: "second"})
			buf.Send(SIEMEvent{Action: tc.marker, TenantID: tc.marker,
				Reason: tc.marker, Extra: map[string]string{"marker": tc.marker}})
			calls := 1
			if tc.fail {
				calls = auditMaxRetries()
			}
			require.Eventually(t, func() bool { return destination.hasBatches(calls, tc.marker) },
				5*time.Second, time.Millisecond, "destination trace before Close")
			require.NoError(t, buf.Close())
			require.True(t, destination.hasBatches(calls, tc.marker), "destination trace after Close")
			require.Equal(t, 3, cap(buf.batch))
			require.Empty(t, buf.ch)
			for slot, event := range buf.batch[:cap(buf.batch)] {
				if strings.Contains(fmt.Sprintf("%#v", event), tc.marker) {
					t.Errorf("batch slot %d holds %q after Close", slot, tc.marker)
				}
			}
		})
	}
}
