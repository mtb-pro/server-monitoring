// دسترسی native به ClickHouse (پورت 9000 داخل شبکهٔ Compose).
package clickhouse

import (
	"context"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/mtb-pro/server-monitoring/pkg/config"
)

// Store هم MetricsStore است هم DeviceStore.
type Store struct {
	conn driver.Conn
	cfg  config.App
}

// NewStore وصل می‌شود و ping می‌زند؛ شکست یعنی API نباید بالا بیاید.
func NewStore(cfg config.App) (*Store, error) {
	opts := &clickhouse.Options{
		Addr: []string{cfg.ClickHouseAddr},
		Auth: clickhouse.Auth{
			Database: cfg.ClickHouseDatabase,
			Username: cfg.ClickHouseUser,
			Password: cfg.ClickHousePassword,
		},
		DialTimeout:     5 * time.Second,
		MaxOpenConns:    20,
		MaxIdleConns:    10,
		ConnMaxLifetime: time.Hour,
	}
	conn, err := clickhouse.Open(opts)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := conn.Ping(ctx); err != nil {
		return nil, fmt.Errorf("clickhouse ping: %w", err)
	}
	return &Store{conn: conn, cfg: cfg}, nil
}

func (s *Store) Conn() driver.Conn { return s.conn }

func (s *Store) Close() error {
	return s.conn.Close()
}

func (s *Store) Ping(ctx context.Context) error {
	return s.conn.Ping(ctx)
}