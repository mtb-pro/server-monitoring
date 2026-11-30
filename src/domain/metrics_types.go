package domain

import (
	"fmt"
	"math"
	"time"
)

// SensorScale is the number of decimal places stored (ClickHouse Decimal32(3)).
const SensorScale = 3

// Sensor names for API and storage.
const (
	SensorCPU        = "cpu_usage"
	SensorMemory     = "memory_usage"
	SensorDisk       = "disk_usage"
	SensorDiskBusy   = "disk_busy"
	SensorNetworkIn  = "network_in"
	SensorNetworkOut = "network_out"
	SensorFanSpeed   = "fan_speed"
)

// AllSensors هفت سنسور چالش (همه درصد ۰–۱۰۰ روی یک محور).
var AllSensors = []string{
	SensorCPU, SensorMemory, SensorDisk, SensorDiskBusy,
	SensorNetworkIn, SensorNetworkOut, SensorFanSpeed,
}

// MetricReport یک نمونهٔ ingest است: یک دستگاه، یک لحظه، هفت سنسور در همان ردیف.
type MetricReport struct {
	DeviceID   string    `json:"device_id"`
	EventID    string    `json:"event_id"`
	EventTime  time.Time `json:"event_time"`
	SchemaVer  int       `json:"schema_version"`

	CPUUsage       float32 `json:"cpu_usage"`
	MemoryUsage    float32 `json:"memory_usage"`
	DiskUsage      float32 `json:"disk_usage"`
	DiskBusy       float32 `json:"disk_busy"`
	NetworkIn      float32 `json:"network_in"`
	NetworkOut     float32 `json:"network_out"`
	FanSpeed       float32 `json:"fan_speed"`
}

// Validate شناسه/زمان اجباری و بازهٔ ۰–۱۰۰ برای هر سنسور را چک می‌کند.
func (r *MetricReport) Validate() error {
	if r.DeviceID == "" {
		return fmt.Errorf("device_id is required")
	}
	if r.EventID == "" {
		return fmt.Errorf("event_id is required")
	}
	if r.EventTime.IsZero() {
		return fmt.Errorf("event_time is required")
	}
	check := func(name string, v float32) error {
		if v < 0 || v > 100 {
			return fmt.Errorf("%s must be between 0 and 100", name)
		}
		return nil
	}
	for _, pair := range []struct {
		name string
		v    float32
	}{
		{SensorCPU, r.CPUUsage}, {SensorMemory, r.MemoryUsage}, {SensorDisk, r.DiskUsage},
		{SensorDiskBusy, r.DiskBusy}, {SensorNetworkIn, r.NetworkIn},
		{SensorNetworkOut, r.NetworkOut}, {SensorFanSpeed, r.FanSpeed},
	} {
		if err := check(pair.name, pair.v); err != nil {
			return err
		}
	}
	return nil
}

// RoundSensors مقدارها را به ۳ رقم اعشار می‌رساند تا با Decimal32(3) در ClickHouse یکی باشد.
func (r *MetricReport) RoundSensors() {
	r.CPUUsage = roundSensor(r.CPUUsage)
	r.MemoryUsage = roundSensor(r.MemoryUsage)
	r.DiskUsage = roundSensor(r.DiskUsage)
	r.DiskBusy = roundSensor(r.DiskBusy)
	r.NetworkIn = roundSensor(r.NetworkIn)
	r.NetworkOut = roundSensor(r.NetworkOut)
	r.FanSpeed = roundSensor(r.FanSpeed)
}

func roundSensor(v float32) float32 {
	p := math.Pow(10, SensorScale)
	return float32(math.Round(float64(v)*p) / p)
}

// SensorValue مقدار یک سنسور را با نام API برمی‌گرداند؛ نام ناشناخته یعنی false.
func (r *MetricReport) SensorValue(name string) (float32, bool) {
	switch name {
	case SensorCPU:
		return r.CPUUsage, true
	case SensorMemory:
		return r.MemoryUsage, true
	case SensorDisk:
		return r.DiskUsage, true
	case SensorDiskBusy:
		return r.DiskBusy, true
	case SensorNetworkIn:
		return r.NetworkIn, true
	case SensorNetworkOut:
		return r.NetworkOut, true
	case SensorFanSpeed:
		return r.FanSpeed, true
	default:
		return 0, false
	}
}

// DeviceEntity ردیف لیست UI / GET /devices است.
type DeviceEntity struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	LastSeen  time.Time `json:"last_seen_at,omitempty"`
}

// QueryResolution جدولی که API برای آن بازه می‌خواند (raw تا 1d).
type QueryResolution string

const (
	ResolutionRaw QueryResolution = "raw"
	Resolution1m  QueryResolution = "1m"
	Resolution5m  QueryResolution = "5m"
	Resolution1h  QueryResolution = "1h"
	Resolution1d  QueryResolution = "1d"
)

// SelectResolution از طول بازه جدول را انتخاب می‌کند تا نمودار ۱ ساله از metrics_1d بیاید نه raw.
func SelectResolution(from, to time.Time, maxPoints int) QueryResolution {
	if maxPoints <= 0 {
		maxPoints = 500
	}
	d := to.Sub(from)
	switch {
	case d <= 15*time.Minute:
		return ResolutionRaw
	case d <= 6*time.Hour:
		return Resolution1m
	case d <= 7*24*time.Hour:
		return Resolution5m
	case d <= 90*24*time.Hour:
		return Resolution1h
	default:
		return Resolution1d
	}
}

// MetricPoint یک نقطهٔ نمودار با کلیدهای فشرده (t/m/x/a/l/c) برای حجم JSON کمتر است.
type MetricPoint struct {
	Time  time.Time `json:"t"`
	Min   float32   `json:"m"`
	Max   float32   `json:"x"`
	Avg   float32   `json:"a"`
	Last  float32   `json:"l"`
	Count uint64    `json:"c"`
}

// MetricSeries یک سنسور یک دستگاه در پاسخ query است.
type MetricSeries struct {
	DeviceID string        `json:"d"`
	Sensor   string        `json:"n"`
	Points   []MetricPoint `json:"p"`
}