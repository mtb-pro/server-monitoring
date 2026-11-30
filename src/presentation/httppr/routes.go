package httppr

import (
	"net/http"

	"github.com/labstack/echo/v4"
	envplus "github.com/mtb-pro/server-monitoring/src/pkg/go-plus/env"
)

// RegisterRoutes مسیرهای عمومی چالش: ingest، query، devices، health، UI استاتیک، WebSocket زنده.
func RegisterRoutes(e *echo.Echo) {
	v1 := e.Group("/api/v1", LogRouteRequestMiddleware())
	h := NewHandler()

	e.GET("/time", h.GetTime)
	e.GET("/health", h.Health)
	e.GET("/ready", h.Ready)

	v1.POST("/metrics", h.PostMetrics)
	v1.GET("/devices", h.ListDevices)
	v1.GET("/metrics/query", h.QueryMetrics)
	e.GET("/ws/live", h.LiveWS)

	webDir := envplus.EnvOrDefault("STATIC_WEB_DIR", "web")
	e.Static("/ui", webDir)
}