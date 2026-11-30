package main

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var sensors = []string{
	"cpu_usage", "memory_usage", "disk_usage", "disk_busy", "network_in", "network_out", "fan_speed",
}

// seedHistoryClickHouse ردیف 1m را با JSONEachRow به ClickHouse می‌نویسد تا چند روز نمودار بدون POST تکی پر شود.
func seedHistoryClickHouse(chURL, user, password string, states []deviceState, days int) {
	if days < 1 || chURL == "" {
		return
	}
	chURL = strings.TrimRight(chURL, "/")
	now := time.Now().UTC().Truncate(time.Minute)
	start := now.Add(-time.Duration(days) * 24 * time.Hour)
	log.Printf("history seed: %d day(s) 1m → ClickHouse for up to %d devices", days, len(states))

	const batchSize = 20000
	var buf bytes.Buffer
	n := 0
	flush := func() {
		if buf.Len() == 0 {
			return
		}
		if err := chInsert(chURL, user, password, "INSERT INTO monitoring.metrics_1m FORMAT JSONEachRow", buf.Bytes()); err != nil {
			log.Printf("history seed insert: %v", err)
		}
		buf.Reset()
	}

	for i := range states {
		ds := &states[i]
		if alreadyHasHistory(chURL, user, password, ds.id) {
			log.Printf("history seed skip %s (already present)", ds.id)
			continue
		}
		if err := chExec(chURL, user, password,
			fmt.Sprintf("INSERT INTO monitoring.devices (id, name, created_at, last_seen) VALUES ('%s', '%s', now64(3), now64(3))",
				escapeCH(ds.id), escapeCH(ds.id))); err != nil {
			log.Printf("history seed device %s: %v", ds.id, err)
		}
		for t := start; t.Before(now); t = t.Add(time.Minute) {
			vals := ds.historyValues(t)
			ts := t.UTC().Format("2006-01-02 15:04:05")
			for si, sensor := range sensors {
				v := vals[si]
				fmt.Fprintf(&buf, `{"device_id":%q,"bucket":%q,"sensor":%q,"v_min":%s,"v_max":%s,"v_sum":%s,"v_count":1,"v_first":%s,"v_last":%s,"first_ts":%q,"last_ts":%q}`+"\n",
					ds.id, ts, sensor, v, v, v, v, v, ts, ts)
				n++
				if n%batchSize == 0 {
					flush()
					log.Printf("history seed rows=%d", n)
				}
			}
		}
	}
	flush()
	log.Printf("history seed done rows=%d", n)
}

func (d *deviceState) historyValues(t time.Time) [7]string {
	min := t.Unix() / 60
	return [7]string{
		fmt.Sprintf("%.3f", clamp(40+18*sinApprox(float64(min)/90)+float64(min%11)*0.05)),
		fmt.Sprintf("%.3f", clamp(50+10*sinApprox(float64(min)/180)+float64(min%7)*0.08)),
		fmt.Sprintf("%.3f", clamp(45+5*sinApprox(float64(min)/1440))),
		fmt.Sprintf("%.3f", clamp(20+15*sinApprox(float64(min)/30)+float64(min%5)*0.1)),
		fmt.Sprintf("%.3f", clamp(25+20*sinApprox(float64(min)/45))),
		fmt.Sprintf("%.3f", clamp(22+18*sinApprox(float64(min)/40))),
		fmt.Sprintf("%.3f", clamp(35+12*sinApprox(float64(min)/120))),
	}
}

func sinApprox(x float64) float64 {
	return math.Sin(x)
}

func clamp(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// alreadyHasHistory از تکرار seed روی volume موجود جلوگیری می‌کند.
func alreadyHasHistory(chURL, user, password, deviceID string) bool {
	q := fmt.Sprintf("SELECT count() FROM monitoring.metrics_1m WHERE device_id='%s' AND bucket < now() - INTERVAL 2 DAY", escapeCH(deviceID))
	body, err := chSelect(chURL, user, password, q)
	if err != nil {
		return false
	}
	var n int
	_, _ = fmt.Sscanf(strings.TrimSpace(body), "%d", &n)
	return n > 1000
}

func chInsert(chURL, user, password, query string, payload []byte) error {
	if len(payload) == 0 {
		return nil
	}
	return chPost(chURL, user, password, query, payload)
}

func chExec(chURL, user, password, query string) error {
	return chPost(chURL, user, password, query, nil)
}

func chSelect(chURL, user, password, query string) (string, error) {
	req, err := http.NewRequest(http.MethodPost, chURL+"/", strings.NewReader(query+" FORMAT TSV"))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(user, password)
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("clickhouse %d: %s", resp.StatusCode, bytes.TrimSpace(b))
	}
	return string(b), nil
}

func chPost(chURL, user, password, query string, payload []byte) error {
	u := chURL + "/"
	if query != "" {
		u = chURL + "/?query=" + url.QueryEscape(query)
	}
	var rdr io.Reader
	if len(payload) > 0 {
		rdr = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(http.MethodPost, u, rdr)
	if err != nil {
		return err
	}
	req.SetBasicAuth(user, password)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("clickhouse %d: %s", resp.StatusCode, bytes.TrimSpace(b))
	}
	return nil
}

func escapeCH(s string) string {
	return strings.ReplaceAll(s, "'", "\\'")
}
