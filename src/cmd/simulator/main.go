// شبیه‌ساز دستگاه‌ها: دادهٔ زنده با HTTP و تاریخ گذشته به‌صورت bulk به ClickHouse (نه POST تکی).
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

var httpClient = &http.Client{
	Timeout: 5 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        1024,
		MaxIdleConnsPerHost: 1024,
		IdleConnTimeout:     30 * time.Second,
	},
}

// SIM_DEVICES تعداد دستگاه، SIM_RATE_SEC فاصلهٔ ارسال زنده، SIM_HISTORY_DAYS روزهای گذشته.
func main() {
	devices := envInt("SIM_DEVICES", 10)
	transport := env("SIM_TRANSPORT", "http")
	apiURL := env("SIM_API_URL", "http://127.0.0.1:18080/api/v1/metrics")
	rateSec := envInt("SIM_RATE_SEC", 1)
	historyDays := envInt("SIM_HISTORY_DAYS", 0)
	concurrency := envInt("SIM_CONCURRENCY", 256)
	if concurrency < 1 {
		concurrency = 1
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	states := make([]deviceState, devices)
	for i := range states {
		states[i] = newDeviceState(fmt.Sprintf("device-%04d", i+1), rng)
	}

	if historyDays > 0 {
		chURL := env("SIM_CH_URL", "")
		if chURL == "" {
			log.Printf("SIM_HISTORY_DAYS=%d but SIM_CH_URL is empty; skip (history is bulk ClickHouse, not HTTP-per-row)", historyDays)
		} else {
			nHist := envInt("SIM_HISTORY_DEVICES", len(states))
			if nHist < 1 {
				nHist = 1
			}
			if nHist > len(states) {
				nHist = len(states)
			}
			seedHistoryClickHouse(chURL, env("SIM_CH_USER", "default"), env("SIM_CH_PASSWORD", "clickhouse"), states[:nHist], historyDays)
		}
	}

	var sent, failed atomic.Uint64
	ctx := context.Background()
	sem := make(chan struct{}, concurrency)
	interval := time.Duration(rateSec) * time.Second
	if interval < time.Second {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	log.Printf("simulator: devices=%d concurrency=%d transport=%s url=%s", devices, concurrency, transport, apiURL)

	flushRound := func() {
		var wg sync.WaitGroup
		for i := range states {
			wg.Add(1)
			sem <- struct{}{}
			go func(ds *deviceState) {
				defer wg.Done()
				defer func() { <-sem }()
				report := ds.nextReport(time.Now().UTC())
				if err := sendHTTP(ctx, apiURL, report); err != nil {
					failed.Add(1)
					return
				}
				sent.Add(1)
			}(&states[i])
		}
		wg.Wait()
	}

	go func() {
		flushRound()
		for range ticker.C {
			flushRound()
		}
	}()

	stats := time.NewTicker(10 * time.Second)
	defer stats.Stop()
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	for {
		select {
		case <-stats.C:
			log.Printf("stats sent=%d failed=%d", sent.Load(), failed.Load())
		case <-sigCh:
			log.Printf("stats sent=%d failed=%d", sent.Load(), failed.Load())
			return
		}
	}
}

// deviceState مقدار سنسورها را بین ۰ و ۱۰۰ با گام تصادفی نگه می‌دارد تا نمودار زنده صاف نباشد.
type deviceState struct {
	id    string
	cpu   float64
	mem   float64
	disk  float64
	busy  float64
	netIn float64
	netOut float64
	fan   float64
	rng   *rand.Rand
}

func newDeviceState(id string, rng *rand.Rand) deviceState {
	return deviceState{
		id: id,
		cpu: 20 + rng.Float64()*30,
		mem: 30 + rng.Float64()*20,
		disk: 40 + rng.Float64()*10,
		busy: 5 + rng.Float64()*15,
		netIn: 10 + rng.Float64()*20,
		netOut: 10 + rng.Float64()*20,
		fan: 30 + rng.Float64()*20,
		rng: rng,
	}
}

func (d *deviceState) wander(field *float64, delta, min, max float64) {
	*field += (d.rng.Float64() - 0.5) * delta
	*field = math.Min(max, math.Max(min, *field))
}

// nextReport یک نمونهٔ زنده برای POST /api/v1/metrics می‌سازد.
func (d *deviceState) nextReport(ts time.Time) map[string]any {
	d.wander(&d.cpu, 8, 0, 100)
	d.wander(&d.mem, 4, 0, 100)
	d.wander(&d.disk, 0.2, 0, 100)
	d.wander(&d.busy, 10, 0, 100)
	d.wander(&d.netIn, 12, 0, 100)
	d.wander(&d.netOut, 12, 0, 100)
	d.wander(&d.fan, 6, 0, 100)
	return map[string]any{
		"device_id":      d.id,
		"event_id":       uuid.NewString(),
		"event_time":     ts.Format(time.RFC3339Nano),
		"schema_version": 1,
		"cpu_usage":      round(d.cpu),
		"memory_usage":   round(d.mem),
		"disk_usage":     round(d.disk),
		"disk_busy":      round(d.busy),
		"network_in":     round(d.netIn),
		"network_out":    round(d.netOut),
		"fan_speed":      round(d.fan),
	}
}

func round(v float64) float64 { return math.Round(v*1000) / 1000 }

// sendHTTP یک نمونهٔ زنده را به API می‌فرستد. کد ≥۳۰۰ یعنی failed در stats.
func sendHTTP(ctx context.Context, url string, body map[string]any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		n, _ := strconv.Atoi(v)
		return n
	}
	return def
}