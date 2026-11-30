package audit

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

const (
	defaultBatchSize     = 100
	defaultFlushInterval = 5 * time.Second
	defaultChanSize      = 1000
	defaultExportTimeout = 10 * time.Second
	defaultMaxRetries    = 3
	// defaultDrainTimeout gives audit exporters their own bounded drain budget.
	// Gateway defers server.Close until after its 15s HTTP/gRPC shutdown window.
	defaultDrainTimeout = 15 * time.Second
)

var auditBatchDrops = promauto.NewCounter(prometheus.CounterOpts{
	Name: "cordum_audit_batch_drops_total",
	Help: "Total audit batches permanently dropped after exhausting retries.",
})

var auditEventDrops = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "cordum_audit_events_dropped_total",
	Help: "Audit events dropped before export, by reason.",
}, []string{"reason"})

var auditExportBacklog = promauto.NewGauge(prometheus.GaugeOpts{
	Name: "cordum_audit_export_backlog",
	Help: "Audit events accepted for SIEM export and not yet exported or dropped.",
})

func auditMaxRetries() int {
	if raw := strings.TrimSpace(os.Getenv("CORDUM_AUDIT_EXPORT_MAX_RETRIES")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			return v
		}
	}
	return defaultMaxRetries
}

func auditBufferSize() int {
	if raw := strings.TrimSpace(os.Getenv("CORDUM_AUDIT_BUFFER_SIZE")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			return v
		}
	}
	return defaultChanSize
}

// BufferedExporter wraps an Exporter with async batching and retry.
type BufferedExporter struct {
	exporter Exporter
	ch       chan SIEMEvent
	done     chan struct{}
	wg       sync.WaitGroup
	batch    []SIEMEvent // Owned by loop; tests read only after Close returns.

	closeOnce sync.Once
	closeErr  error
	sendMu    sync.RWMutex
	closed    bool

	batchSize     int
	flushInterval time.Duration
	retryBackoff  time.Duration
	retentionTTL  time.Duration
	drainTimeout  time.Duration
}

// BufferOption configures a BufferedExporter.
type BufferOption func(*BufferedExporter)

// WithBatchSize sets the maximum batch size before flushing.
func WithBatchSize(n int) BufferOption {
	return func(b *BufferedExporter) { b.batchSize = n }
}

// WithFlushInterval sets the maximum time between flushes.
func WithFlushInterval(d time.Duration) BufferOption {
	return func(b *BufferedExporter) { b.flushInterval = d }
}

// WithRetryBackoff sets the initial backoff duration between export retries.
func WithRetryBackoff(d time.Duration) BufferOption {
	return func(b *BufferedExporter) { b.retryBackoff = d }
}

// WithRetentionTTL records the configured audit retention TTL associated with
// this exporter. A zero duration means no expiry / unlimited retention.
func WithRetentionTTL(d time.Duration) BufferOption {
	return func(b *BufferedExporter) { b.retentionTTL = d }
}

// WithDrainTimeout bounds how long Close spends exporting queued events.
func WithDrainTimeout(d time.Duration) BufferOption {
	return func(b *BufferedExporter) {
		if d > 0 {
			b.drainTimeout = d
		}
	}
}

// NewBufferedExporter wraps an Exporter with async batching.
func NewBufferedExporter(exp Exporter, opts ...BufferOption) *BufferedExporter {
	b := &BufferedExporter{
		exporter:      exp,
		ch:            make(chan SIEMEvent, auditBufferSize()),
		done:          make(chan struct{}),
		batchSize:     defaultBatchSize,
		flushInterval: defaultFlushInterval,
		retryBackoff:  time.Second,
		drainTimeout:  defaultDrainTimeout,
	}
	for _, o := range opts {
		o(b)
	}
	b.wg.Add(1)
	go b.loop()
	return b
}

// Send enqueues an event for export. Non-blocking; drops if buffer is full.
func (b *BufferedExporter) Send(event SIEMEvent) {
	auditExportBacklog.Inc()
	reason := ""
	b.sendMu.RLock()
	if b.closed {
		reason = "closed"
	} else {
		select {
		case b.ch <- event:
			b.sendMu.RUnlock()
			return
		default:
			reason = "buffer_full"
		}
	}
	b.sendMu.RUnlock()
	auditExportBacklog.Dec()
	b.logDroppedEvent(event, reason)
}

func (b *BufferedExporter) logDroppedEvent(event SIEMEvent, reason string) {
	select {
	case <-b.done:
		if reason == "" {
			reason = "closed"
		}
	default:
		if reason == "" {
			reason = "buffer_full"
		}
	}
	slog.Warn("audit exporter dropping event",
		"reason", reason,
		"event_type", event.EventType,
		"action", event.Action,
	)
	auditEventDrops.WithLabelValues(reason).Inc()
}

// Backend returns the underlying SIEM exporter wrapped by this buffer.
func (b *BufferedExporter) Backend() Exporter { return b.exporter }

// RetentionTTL reports the effective audit retention TTL configured for the
// exporter. A zero duration means no expiry / unlimited retention.
func (b *BufferedExporter) RetentionTTL() time.Duration {
	if b == nil {
		return 0
	}
	return b.retentionTTL
}

// Close drains remaining events and shuts down the exporter.
func (b *BufferedExporter) Close() error {
	b.closeOnce.Do(func() {
		b.sendMu.Lock()
		b.closed = true
		close(b.done)
		b.sendMu.Unlock()
		b.wg.Wait()
		if b.exporter != nil {
			b.closeErr = b.exporter.Close()
		}
	})
	return b.closeErr
}

func (b *BufferedExporter) loop() {
	defer b.wg.Done()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	b.batch = make([]SIEMEvent, 0, b.batchSize)
	ticker := time.NewTicker(b.flushInterval)
	defer ticker.Stop()

	flush := func(ctx context.Context) {
		if len(b.batch) == 0 {
			return
		}
		toSend := make([]SIEMEvent, len(b.batch))
		copy(toSend, b.batch)
		clear(b.batch)
		b.batch = b.batch[:0]
		b.exportWithRetry(ctx, toSend)
	}

	for {
		select {
		case ev, ok := <-b.ch:
			if !ok {
				flush(ctx)
				return
			}
			b.batch = append(b.batch, ev)
			if len(b.batch) >= b.batchSize {
				flush(ctx)
			}
		case <-ticker.C:
			flush(ctx)
		case <-b.done:
			b.drainQueuedEvents(&b.batch, flush)
			return
		}
	}
}

func (b *BufferedExporter) drainQueuedEvents(batch *[]SIEMEvent, flush func(context.Context)) {
	drainCtx, drainCancel := context.WithTimeout(context.Background(), b.effectiveDrainTimeout())
	defer drainCancel()

	for {
		select {
		case ev := <-b.ch:
			*batch = append(*batch, ev)
			if len(*batch) >= b.batchSize {
				flush(drainCtx)
			}
		default:
			flush(drainCtx)
			return
		}
	}
}

func (b *BufferedExporter) effectiveDrainTimeout() time.Duration {
	if b.drainTimeout > 0 {
		return b.drainTimeout
	}
	return defaultDrainTimeout
}

func (b *BufferedExporter) exportWithRetry(ctx context.Context, events []SIEMEvent) {
	defer auditExportBacklog.Sub(float64(len(events)))
	if b.exporter == nil {
		slog.Warn("audit exporter not configured, dropping batch", "events", len(events))
		auditEventDrops.WithLabelValues("no_exporter").Add(float64(len(events)))
		return
	}
	backoff := b.retryBackoff
	if backoff <= 0 {
		backoff = time.Second
	}

	retries := auditMaxRetries()
	for attempt := 0; attempt < retries; attempt++ {
		exportCtx, cancel := context.WithTimeout(ctx, defaultExportTimeout)
		err := b.exporter.Export(exportCtx, events)
		cancel()
		if err != nil {
			slog.Error("audit export failed",
				"attempt", attempt+1,
				"events", len(events),
				"error", err,
			)
			if attempt < retries-1 {
				select {
				case <-ctx.Done():
					slog.Warn("audit export cancelled during retry",
						"attempt", attempt+1,
						"events", len(events),
					)
					return
				case <-time.After(backoff):
				}
				backoff *= 2
			}
			continue
		}
		return
	}
	slog.Error("audit batch permanently dropped after retries",
		"events", len(events),
		"max_retries", retries,
	)
	auditBatchDrops.Inc()
}
