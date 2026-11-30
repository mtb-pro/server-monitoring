package clickhouse

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mtb-pro/server-monitoring/domain"
)

// QueryParams ورودی نمودار: چند دستگاه، چند سنسور، بازه، سقف نقطه.
type QueryParams struct {
	DeviceIDs []string
	Sensors   []string
	From      time.Time
	To        time.Time
	MaxPoints int
}

// QuerySeries جدول را از SelectResolution برمی‌دارد و سری‌ها را برای UI برمی‌گرداند.
func (s *Store) QuerySeries(ctx context.Context, deviceIDs, sensors []string, from, to time.Time, maxPoints int) ([]domain.MetricSeries, error) {
	return s.querySeries(ctx, QueryParams{
		DeviceIDs: deviceIDs, Sensors: sensors, From: from, To: to, MaxPoints: maxPoints,
	})
}

func (s *Store) querySeries(ctx context.Context, p QueryParams) ([]domain.MetricSeries, error) {
	resolution := domain.SelectResolution(p.From, p.To, p.MaxPoints)
	step := bucketStep(resolution, p.From, p.To, p.MaxPoints)

	var table, timeCol string
	switch resolution {
	case domain.ResolutionRaw:
		return s.queryRaw(ctx, p, step)
	case domain.Resolution1m, domain.Resolution5m:
		table, timeCol = "metrics_1m", "bucket"
	case domain.Resolution1h:
		table, timeCol = "metrics_1h", "bucket"
	default:
		table, timeCol = "metrics_1d", "bucket"
	}

	var out []domain.MetricSeries
	for _, deviceID := range p.DeviceIDs {
		bySensor, err := s.queryAgg(ctx, table, timeCol, deviceID, p.Sensors, p.From, p.To, step)
		if err != nil {
			return nil, err
		}
		for _, sensor := range p.Sensors {
			pts := bySensor[sensor]
			if pts == nil {
				pts = []domain.MetricPoint{}
			}
			out = append(out, domain.MetricSeries{
				DeviceID: deviceID,
				Sensor:   sensor,
				Points:   pts,
			})
		}
	}
	return out, nil
}

// bucketStep فاصلهٔ گروه‌بندی را طوری می‌گذارد که از maxPoints بیشتر نشود.
func bucketStep(res domain.QueryResolution, from, to time.Time, maxPoints int) time.Duration {
	if maxPoints <= 0 {
		maxPoints = 500
	}
	span := to.Sub(from)
	if span <= 0 {
		return time.Minute
	}
	step := span / time.Duration(maxPoints)
	switch res {
	case domain.ResolutionRaw:
		if step < time.Second {
			return time.Second
		}
	case domain.Resolution1m, domain.Resolution5m:
		if step < time.Minute {
			return time.Minute
		}
	case domain.Resolution1h:
		if step < time.Hour {
			return time.Hour
		}
	case domain.Resolution1d:
		if step < 24*time.Hour {
			return 24 * time.Hour
		}
	}
	if step < time.Minute {
		return time.Minute
	}
	return step.Truncate(time.Minute)
}

// queryRaw بازهٔ کوتاه را از metrics_raw می‌خواند (TTL این جدول ۷ روز است).
func (s *Store) queryRaw(ctx context.Context, p QueryParams, step time.Duration) ([]domain.MetricSeries, error) {
	sensorCol := map[string]string{
		domain.SensorCPU: "cpu_usage", domain.SensorMemory: "memory_usage", domain.SensorDisk: "disk_usage",
		domain.SensorDiskBusy: "disk_busy", domain.SensorNetworkIn: "network_in",
		domain.SensorNetworkOut: "network_out", domain.SensorFanSpeed: "fan_speed",
	}
	stepSec := int(step.Seconds())
	if stepSec < 1 {
		stepSec = 1
	}
	var out []domain.MetricSeries
	for _, deviceID := range p.DeviceIDs {
		for _, sensor := range p.Sensors {
			col, ok := sensorCol[sensor]
			if !ok {
				continue
			}
			q := fmt.Sprintf(`
SELECT
  toDateTime(intDiv(toUInt32(event_time), %d) * %d, 'UTC') AS bucket,
  toFloat32(min(%s)) AS v_min,
  toFloat32(max(%s)) AS v_max,
  toFloat32(avg(%s)) AS v_avg,
  toFloat32(argMax(%s, event_time)) AS v_last,
  count() AS cnt
FROM metrics_raw
WHERE device_id = ? AND event_time >= ? AND event_time < ?
GROUP BY bucket
ORDER BY bucket
LIMIT ?
`, stepSec, stepSec, col, col, col, col)
			rows, err := s.conn.Query(ctx, q, deviceID, p.From, p.To, p.MaxPoints)
			if err != nil {
				return nil, err
			}
			var points []domain.MetricPoint
			for rows.Next() {
				var bucket time.Time
				var vmin, vmax, vavg, vlast float32
				var cnt uint64
				if err := rows.Scan(&bucket, &vmin, &vmax, &vavg, &vlast, &cnt); err != nil {
					rows.Close()
					return nil, err
				}
				points = append(points, domain.MetricPoint{
					Time: bucket, Min: vmin, Max: vmax, Avg: vavg, Last: vlast, Count: cnt,
				})
			}
			rows.Close()
			if points == nil {
				points = []domain.MetricPoint{}
			}
			out = append(out, domain.MetricSeries{DeviceID: deviceID, Sensor: sensor, Points: points})
		}
	}
	return out, nil
}

// queryAgg از metrics_1m / 1h / 1d می‌خواند. avg = sum(v_sum)/sum(v_count) تا ردیف‌های تکراری MV خراب نکنند.
func (s *Store) queryAgg(ctx context.Context, table, timeCol, deviceID string, sensors []string, from, to time.Time, step time.Duration) (map[string][]domain.MetricPoint, error) {
	stepSec := int(step.Seconds())
	if stepSec < 60 {
		stepSec = 60
	}
	args := make([]any, 0, 3+len(sensors))
	args = append(args, deviceID)
	for _, sensor := range sensors {
		args = append(args, sensor)
	}
	args = append(args, from, to)
	q := fmt.Sprintf(`
SELECT
  sensor,
  toStartOfInterval(%s, toIntervalSecond(%d)) AS bucket,
  toFloat32(min(v_min)) AS v_min,
  toFloat32(max(v_max)) AS v_max,
  ifNull(toFloat32(sum(toFloat64(v_sum)) / nullIf(sum(v_count), 0)), 0) AS v_avg,
  toFloat32(argMax(v_last, last_ts)) AS v_last,
  sum(v_count) AS cnt
FROM %s
WHERE device_id = ? AND sensor IN (%s) AND %s >= ? AND %s < ?
GROUP BY sensor, bucket
ORDER BY sensor, bucket
LIMIT 20000
`, timeCol, stepSec, table, inClausePlaceholders(len(sensors)), timeCol, timeCol)
	rows, err := s.conn.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]domain.MetricPoint, len(sensors))
	for rows.Next() {
		var sensor string
		var bucket time.Time
		var vmin, vmax, vavg, vlast float32
		var cnt uint64
		if err := rows.Scan(&sensor, &bucket, &vmin, &vmax, &vavg, &vlast, &cnt); err != nil {
			return nil, err
		}
		out[sensor] = append(out[sensor], domain.MetricPoint{
			Time: bucket, Min: vmin, Max: vmax, Avg: vavg, Last: vlast, Count: cnt,
		})
	}
	return out, nil
}

// PingQuery is a lightweight health probe.
func (s *Store) PingQuery(ctx context.Context) error {
	return s.conn.Exec(ctx, "SELECT 1")
}

func inClausePlaceholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimRight(strings.Repeat("?,", n), ",")
}