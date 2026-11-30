package di

import (
	"github.com/mtb-pro/server-monitoring/data/clickhouse"
	"github.com/sirupsen/logrus"
)

var chStore *clickhouse.Store

// metricsStore یک اتصال native به ClickHouse می‌سازد؛ بدون آن ingest و query کار نمی‌کنند.
func metricsStore() *clickhouse.Store {
	if chStore == nil {
		cfg := AppConfig()
		s, err := clickhouse.NewStore(cfg)
		if err != nil {
			logrus.WithError(err).Panic("clickhouse connection error")
		}
		chStore = s
	}
	return chStore
}

func metricsStoreCloser() *clickhouse.Store {
	return chStore
}
