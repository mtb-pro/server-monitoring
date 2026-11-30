package httppr

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/mtb-pro/server-monitoring/di"
	"github.com/mtb-pro/server-monitoring/domain"
	"github.com/mtb-pro/server-monitoring/pkg/live"
)

// Handler هندلرهای HTTP را به MonitoringService و Hub زنده وصل می‌کند.
type Handler struct {
	monitoringService *domain.MonitoringService
	liveHub           *live.Hub
}

func NewHandler() *Handler {
	svc := di.DomainMonitoringService()
	return &Handler{
		monitoringService: svc,
		liveHub:           di.LiveHub(),
	}
}

func (h *Handler) GetTime(c echo.Context) error {
	now := time.Now().UTC()
	return c.JSON(http.StatusOK, map[string]any{
		"serverTime": now.UnixMilli(),
		"isoTime":    now.Format(time.RFC3339Nano),
	})
}