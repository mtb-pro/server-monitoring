package domain

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/mtb-pro/server-monitoring/pkg/config"
)

type fakeDevices struct{}

func (fakeDevices) EnsureDevice(context.Context, string) error { return nil }
func (fakeDevices) ListDevices(context.Context, string, int) ([]DeviceEntity, error) {
	return nil, nil
}

type fakeMetrics struct {
	mu        sync.Mutex
	failLeft  int
	attempts  int
	inserted  [][]MetricReport
	insertErr error
}

func (f *fakeMetrics) InsertReports(_ context.Context, batch []MetricReport) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts++
	if f.failLeft > 0 {
		f.failLeft--
		if f.insertErr != nil {
			return f.insertErr
		}
		return errors.New("insert failed")
	}
	cp := make([]MetricReport, len(batch))
	copy(cp, batch)
	f.inserted = append(f.inserted, cp)
	return nil
}

func (f *fakeMetrics) QuerySeries(context.Context, []string, []string, time.Time, time.Time, int) ([]MetricSeries, error) {
	return nil, nil
}
func (f *fakeMetrics) PingQuery(context.Context) error { return nil }

type recLive struct {
	mu sync.Mutex
	n  int
}

func (r *recLive) Broadcast(MetricReport) {
	r.mu.Lock()
	r.n++
	r.mu.Unlock()
}

func testCfg() config.App {
	return config.App{
		BatchSize:        1,
		BatchFlushDur:    time.Hour,
		IngestMaxPending: 4,
		QueryMaxDevices:  10,
		QueryMaxSensors:  7,
		QueryMaxPoints:   100,
	}
}

func validReport(id, event string) MetricReport {
	return MetricReport{
		DeviceID: id, EventID: event, EventTime: time.Unix(1_700_000_000, 0).UTC(),
		CPUUsage: 10, MemoryUsage: 20, DiskUsage: 30, DiskBusy: 4,
		NetworkIn: 5, NetworkOut: 6, FanSpeed: 7,
	}
}

func TestFlushRequeuesOnInsertErrorThenRetries(t *testing.T) {
	m := &fakeMetrics{failLeft: 1}
	live := &recLive{}
	s := NewMonitoringService(testCfg(), fakeDevices{}, m, live)
	defer s.Stop()

	if err := s.Ingest(context.Background(), validReport("d1", "e1")); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	if m.attempts != 1 || len(m.inserted) != 0 {
		t.Fatalf("after fail: attempts=%d inserted=%d", m.attempts, len(m.inserted))
	}
	m.mu.Unlock()
	live.mu.Lock()
	if live.n != 0 {
		t.Fatalf("must not broadcast before successful insert, got %d", live.n)
	}
	live.mu.Unlock()

	if err := s.Ingest(context.Background(), validReport("d1", "e2")); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.attempts != 2 || len(m.inserted) != 1 {
		t.Fatalf("after retry: attempts=%d batches=%d", m.attempts, len(m.inserted))
	}
	if got := len(m.inserted[0]); got != 2 {
		t.Fatalf("retried batch size=%d want 2 (e1 then e2)", got)
	}
	if m.inserted[0][0].EventID != "e1" || m.inserted[0][1].EventID != "e2" {
		t.Fatalf("order %+v", m.inserted[0])
	}
	live.mu.Lock()
	defer live.mu.Unlock()
	if live.n != 2 {
		t.Fatalf("broadcast after success: got %d", live.n)
	}
}

func TestFlushDropsOverflowWhenPendingCapHit(t *testing.T) {
	m := &fakeMetrics{failLeft: 20}
	s := NewMonitoringService(testCfg(), fakeDevices{}, m, nil)
	defer s.Stop()

	for i := 0; i < 10; i++ {
		if err := s.Ingest(context.Background(), validReport("d1", "e")); err != nil {
			t.Fatal(err)
		}
	}
	m.failLeft = 0
	if err := s.Ingest(context.Background(), validReport("d1", "last")); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.inserted) != 1 {
		t.Fatalf("batches=%d", len(m.inserted))
	}
	// cap 4, then one more ingest → flush of 5
	if got := len(m.inserted[0]); got != 5 {
		t.Fatalf("flushed %d want 5 (cap 4 + new)", got)
	}
}

func TestFlushSuccessBroadcasts(t *testing.T) {
	m := &fakeMetrics{}
	live := &recLive{}
	s := NewMonitoringService(testCfg(), fakeDevices{}, m, live)
	defer s.Stop()
	if err := s.Ingest(context.Background(), validReport("d1", "e1")); err != nil {
		t.Fatal(err)
	}
	live.mu.Lock()
	defer live.mu.Unlock()
	if live.n != 1 {
		t.Fatalf("broadcast=%d", live.n)
	}
}
