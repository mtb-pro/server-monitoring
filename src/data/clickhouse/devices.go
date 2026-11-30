package clickhouse

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mtb-pro/server-monitoring/domain"
)

// EnsureDevice ردیف devices را upsert می‌کند (ReplacingMergeTree با last_seen).
func (s *Store) EnsureDevice(ctx context.Context, deviceID string) error {
	if deviceID == "" {
		return fmt.Errorf("empty device_id")
	}
	now := time.Now().UTC()
	return s.conn.Exec(ctx, `
INSERT INTO devices (id, name, created_at, last_seen) VALUES (?, ?, ?, ?)`,
		deviceID, deviceID, now, now,
	)
}

// ListDevices جستجوی UI است (q روی id/name). اگر جدول خالی باشد از metrics_raw برمی‌گردد.
func (s *Store) ListDevices(ctx context.Context, search string, limit int) ([]domain.DeviceEntity, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `
SELECT id, name, created_at, last_seen
FROM devices
FINAL
`
	args := []any{}
	if search != "" {
		q += ` WHERE id ILIKE ? OR name ILIKE ?`
		pat := "%" + search + "%"
		args = append(args, pat, pat)
	}
	q += ` ORDER BY last_seen DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.conn.Query(ctx, q, args...)
	if err != nil {
		// Table may be missing on first boot before init — fall back to distinct devices from raw metrics.
		if strings.Contains(err.Error(), "devices") {
			return s.listDevicesFromMetrics(ctx, search, limit)
		}
		return nil, err
	}
	defer rows.Close()
	var out []domain.DeviceEntity
	for rows.Next() {
		var id, name string
		var created, lastSeen time.Time
		if err := rows.Scan(&id, &name, &created, &lastSeen); err != nil {
			return nil, err
		}
		out = append(out, domain.DeviceEntity{
			ID: id, Name: name, CreatedAt: created, LastSeen: lastSeen,
		})
	}
	if len(out) == 0 && search == "" {
		return s.listDevicesFromMetrics(ctx, search, limit)
	}
	return out, nil
}

func (s *Store) listDevicesFromMetrics(ctx context.Context, search string, limit int) ([]domain.DeviceEntity, error) {
	q := `SELECT device_id, max(event_time) AS last_seen FROM metrics_raw`
	args := []any{}
	if search != "" {
		q += ` WHERE device_id ILIKE ?`
		args = append(args, "%"+search+"%")
	}
	q += ` GROUP BY device_id ORDER BY last_seen DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.conn.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.DeviceEntity
	for rows.Next() {
		var id string
		var last time.Time
		if err := rows.Scan(&id, &last); err != nil {
			return nil, err
		}
		out = append(out, domain.DeviceEntity{ID: id, Name: id, LastSeen: last, CreatedAt: last})
	}
	return out, nil
}