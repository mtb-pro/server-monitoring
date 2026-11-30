package domain

import (
	"fmt"
	"testing"
	"time"
)

func TestMetricReportValidate(t *testing.T) {
	r := MetricReport{
		DeviceID: "d1", EventID: "e1", EventTime: time.Now(),
		CPUUsage: 50, MemoryUsage: 50, DiskUsage: 50, DiskBusy: 50,
		NetworkIn: 50, NetworkOut: 50, FanSpeed: 50,
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	r.CPUUsage = 101
	if err := r.Validate(); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestRoundSensorsThreeDecimals(t *testing.T) {
	if got := fmt.Sprintf("%.3f", roundSensor(12.3456)); got != "12.346" {
		t.Fatalf("cpu: got %s", got)
	}
	if got := fmt.Sprintf("%.3f", roundSensor(0.0014)); got != "0.001" {
		t.Fatalf("disk: got %s", got)
	}
}

func TestSelectResolutionTiers(t *testing.T) {
	to := time.Now()
	cases := []struct {
		span time.Duration
		want QueryResolution
	}{
		{10 * time.Minute, ResolutionRaw},
		{2 * time.Hour, Resolution1m},
		{2 * 24 * time.Hour, Resolution5m},
		{30 * 24 * time.Hour, Resolution1h},
		{365 * 24 * time.Hour, Resolution1d},
	}
	for _, tc := range cases {
		got := SelectResolution(to.Add(-tc.span), to, 400)
		if got != tc.want {
			t.Fatalf("span %s: want %s, got %s", tc.span, tc.want, got)
		}
	}
}