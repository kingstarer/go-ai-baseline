package iot

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"go-ai-baseline/internal/thingmodel"
)

const (
	historyQueueLimit   = 4096
	historyWriteTimeout = 5 * time.Second
	historyMaxFailures  = 3
	historyCircuitOpen  = 30 * time.Second
	historyLogWindow    = 60 * time.Second
)

type historyKey struct {
	TenantID       int64
	Did            int64
	ModuleInstance string
	Identifier     string
}

// historyWriter 在业务事务提交后异步写入时序库：有界队列、失败重试一次、连续失败熔断、
// 日志限流。历史写入失败不影响上报；mode=2 以上次成功写入时间做节流（进程内缓存）。
type historyWriter struct {
	ts     TimeseriesStore
	logger *slog.Logger

	mu          sync.Mutex
	cond        *sync.Cond
	queue       []TelemetryHistoryRow
	busy        bool
	closed      bool
	done        chan struct{}
	lastWritten map[historyKey]time.Time

	failures      int
	openUntil     time.Time
	logWindow     time.Time
	logSuppressed int
}

func newHistoryWriter(ts TimeseriesStore, logger *slog.Logger) *historyWriter {
	if logger == nil {
		logger = slog.Default()
	}
	w := &historyWriter{
		ts:          ts,
		logger:      logger,
		done:        make(chan struct{}),
		lastWritten: map[historyKey]time.Time{},
	}
	w.cond = sync.NewCond(&w.mu)
	go w.run()
	return w
}

func (w *historyWriter) enqueue(rows []TelemetryHistoryRow) {
	if w == nil || len(rows) == 0 {
		return
	}
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	if len(w.queue)+len(rows) > historyQueueLimit {
		now := time.Now()
		suppressed, shouldLog := w.takeLogLocked(now)
		w.mu.Unlock()
		if shouldLog {
			w.logDropped("telemetry history queue full; dropping batch", rows, nil, suppressed)
		}
		return
	}
	w.queue = append(w.queue, rows...)
	w.cond.Signal()
	w.mu.Unlock()
}

func (w *historyWriter) run() {
	defer close(w.done)
	for {
		w.mu.Lock()
		for len(w.queue) == 0 && !w.closed {
			w.cond.Wait()
		}
		if len(w.queue) == 0 && w.closed {
			w.mu.Unlock()
			return
		}
		batch := w.queue
		w.queue = nil
		w.busy = true
		w.mu.Unlock()

		w.writeBatch(batch)

		w.mu.Lock()
		w.busy = false
		w.cond.Broadcast()
		w.mu.Unlock()
	}
}

func (w *historyWriter) writeBatch(batch []TelemetryHistoryRow) {
	now := time.Now()
	w.mu.Lock()
	if now.Before(w.openUntil) {
		suppressed, shouldLog := w.takeLogLocked(now)
		w.mu.Unlock()
		if shouldLog {
			w.logDropped("telemetry history circuit open; dropping batch", batch, nil, suppressed)
		}
		return
	}
	last := make(map[historyKey]time.Time, len(w.lastWritten))
	for k, v := range w.lastWritten {
		last[k] = v
	}
	w.mu.Unlock()

	rows := make([]TelemetryHistoryRow, 0, len(batch))
	for _, row := range batch {
		switch row.History.Mode {
		case thingmodel.HistoryModeOnChange:
			rows = append(rows, row)
		case thingmodel.HistoryModeInterval:
			key := historyKey{TenantID: row.TenantID, Did: row.Did, ModuleInstance: row.ModuleInstance, Identifier: row.Identifier}
			if prev, ok := last[key]; ok {
				// observed_at 倒退不写；未满节流间隔不写。
				if !row.ObservedAt.After(prev) || row.ObservedAt.Sub(prev) < row.History.Interval {
					continue
				}
			}
			last[key] = row.ObservedAt
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return
	}

	err := w.appendWithRetry(rows)
	if err != nil {
		w.mu.Lock()
		w.failures++
		if w.failures >= historyMaxFailures {
			w.openUntil = time.Now().Add(historyCircuitOpen)
			w.failures = 0
		}
		suppressed, shouldLog := w.takeLogLocked(time.Now())
		w.mu.Unlock()
		if shouldLog {
			w.logDropped("telemetry history write failed; batch dropped", rows, err, suppressed)
		}
		return
	}

	w.mu.Lock()
	w.failures = 0
	w.openUntil = time.Time{}
	for _, row := range rows {
		if row.History.Mode != thingmodel.HistoryModeInterval {
			continue
		}
		key := historyKey{TenantID: row.TenantID, Did: row.Did, ModuleInstance: row.ModuleInstance, Identifier: row.Identifier}
		if prev, ok := w.lastWritten[key]; !ok || row.ObservedAt.After(prev) {
			w.lastWritten[key] = row.ObservedAt
		}
	}
	w.mu.Unlock()
}

type historyGap struct {
	TenantID int64
	DID      int64
	From     time.Time
	To       time.Time
	Rows     int
}

func (w *historyWriter) logDropped(message string, rows []TelemetryHistoryRow, err error, suppressed int) {
	byDevice := make(map[[2]int64]int)
	gaps := []historyGap{}
	for _, row := range rows {
		key := [2]int64{row.TenantID, row.Did}
		idx, ok := byDevice[key]
		if !ok {
			byDevice[key] = len(gaps)
			gaps = append(gaps, historyGap{TenantID: row.TenantID, DID: row.Did, From: row.ObservedAt, To: row.ObservedAt, Rows: 1})
			continue
		}
		gap := &gaps[idx]
		gap.Rows++
		if row.ObservedAt.Before(gap.From) {
			gap.From = row.ObservedAt
		}
		if row.ObservedAt.After(gap.To) {
			gap.To = row.ObservedAt
		}
	}
	w.logger.Error(message, "err", err, "gaps", gaps, "suppressed", suppressed)
}

func (w *historyWriter) appendWithRetry(rows []TelemetryHistoryRow) error {
	err := w.appendOnce(rows)
	if err == nil {
		return nil
	}
	return w.appendOnce(rows)
}

func (w *historyWriter) appendOnce(rows []TelemetryHistoryRow) error {
	ctx, cancel := context.WithTimeout(context.Background(), historyWriteTimeout)
	defer cancel()
	return w.ts.AppendHistory(ctx, rows)
}

func (w *historyWriter) takeLogLocked(now time.Time) (suppressed int, shouldLog bool) {
	if w.logWindow.IsZero() || now.Sub(w.logWindow) >= historyLogWindow {
		suppressed = w.logSuppressed
		w.logWindow = now
		w.logSuppressed = 0
		return suppressed, true
	}
	w.logSuppressed++
	return 0, false
}

// Flush 等待队列清空且当前批次写完；测试与优雅退出用。
func (w *historyWriter) Flush(ctx context.Context) error {
	if w == nil {
		return nil
	}
	done := make(chan struct{})
	go func() {
		w.mu.Lock()
		for len(w.queue) > 0 || w.busy {
			w.cond.Wait()
		}
		w.mu.Unlock()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close 停止接收新行并排空队列，等待后台 worker 退出。
func (w *historyWriter) Close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		w.cond.Broadcast()
	}
	w.mu.Unlock()
	<-w.done
}
