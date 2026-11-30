package clickhouse

import (
	"context"
	"strconv"

	"github.com/mtb-pro/server-monitoring/domain"
)

// dec3 رشتهٔ ثابت ۳ رقم اعشار است تا درایور Decimal32(3) را درست بفرستد.
func dec3(v float32) string {
	return strconv.FormatFloat(float64(v), 'f', 3, 64)
}

// InsertReports یک INSERT بچ به metrics_raw است. MV همان ردیف‌ها را به 1m (و بعد 1h/1d) می‌برد.
// کلید یکتایی ReplacingMergeTree برابر (device_id, event_time, event_id) است؛ تکرار همان کلید در merge حذف می‌شود.
func (s *Store) InsertReports(ctx context.Context, batch []domain.MetricReport) error {
	if len(batch) == 0 {
		return nil
	}
	insertCtx, err := s.conn.PrepareBatch(ctx, `INSERT INTO metrics_raw (
		device_id, event_id, event_time, schema_ver,
		cpu_usage, memory_usage, disk_usage, disk_busy, network_in, network_out, fan_speed
	)`)
	if err != nil {
		return err
	}
	for _, r := range batch {
		if err := insertCtx.Append(
			r.DeviceID, r.EventID, r.EventTime.UTC(), uint16(r.SchemaVer),
			dec3(r.CPUUsage), dec3(r.MemoryUsage), dec3(r.DiskUsage), dec3(r.DiskBusy),
			dec3(r.NetworkIn), dec3(r.NetworkOut), dec3(r.FanSpeed),
		); err != nil {
			_ = insertCtx.Abort()
			return err
		}
	}
	return insertCtx.Send()
}