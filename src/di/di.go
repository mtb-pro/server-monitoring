// سیم‌کشی singletonها: config، ClickHouse، سرویس دامنه، hub زنده، gRPC.
package di

import (
	"github.com/mtb-pro/server-monitoring/domain"
	"github.com/mtb-pro/server-monitoring/pkg/config"
	"github.com/mtb-pro/server-monitoring/pkg/live"
	"github.com/mtb-pro/server-monitoring/presentation/grpcpr/servers"
)

var (
	MonitoringService *domain.MonitoringService
	MonitoringServer  *servers.MonitoringServer
	appConfig         config.App
	liveHub           *live.Hub
)

// AppConfig تنظیمات را یک‌بار از محیط می‌خواند.
func AppConfig() config.App {
	if appConfig.HTTPAddress == "" {
		appConfig = config.Load()
	}
	return appConfig
}

// LiveHub همان hub WebSocket است که ingest بعد از insert به آن broadcast می‌کند.
func LiveHub() *live.Hub {
	if liveHub == nil {
		liveHub = live.NewHub()
	}
	return liveHub
}

// GrpcMonitoringServer همان سرویس دامنه را روی gRPC IngestMetric می‌گذارد.
func GrpcMonitoringServer() *servers.MonitoringServer {
	if MonitoringServer != nil {
		return MonitoringServer
	}
	MonitoringServer = servers.NewMonitoringServer(DomainMonitoringService())
	return MonitoringServer
}

// DomainMonitoringService سرویس اصلی را با Store کلیک‌هاوس می‌سازد؛ نقطهٔ ورود HTTP و gRPC.
func DomainMonitoringService() *domain.MonitoringService {
	if MonitoringService != nil {
		return MonitoringService
	}
	cfg := AppConfig()
	store := metricsStore()
	MonitoringService = domain.NewMonitoringService(cfg, store, store, LiveHub())
	return MonitoringService
}

// StopAll بچ ingest را flush و اتصال ClickHouse را می‌بندد.
func StopAll() {
	if MonitoringService != nil {
		MonitoringService.Stop()
	}
	if ch := metricsStoreCloser(); ch != nil {
		_ = ch.Close()
	}
}
