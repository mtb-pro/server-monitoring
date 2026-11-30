package httppr

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/mtb-pro/server-monitoring/domain"
)

// ingestRequest بدنهٔ POST /api/v1/metrics است. event_id و event_time اگر خالی باشند اینجا پر می‌شوند.
type ingestRequest struct {
	DeviceID  string    `json:"device_id" validate:"required"`
	EventID   string    `json:"event_id"`
	EventTime time.Time `json:"event_time"`
	SchemaVer int       `json:"schema_version"`

	CPUUsage    float32 `json:"cpu_usage"`
	MemoryUsage float32 `json:"memory_usage"`
	DiskUsage   float32 `json:"disk_usage"`
	DiskBusy    float32 `json:"disk_busy"`
	NetworkIn   float32 `json:"network_in"`
	NetworkOut  float32 `json:"network_out"`
	FanSpeed    float32 `json:"fan_speed"`
}

// PostMetrics نمونه را قبول می‌کند (202) و در بچ می‌گذارد؛ هنوز یعنی در ClickHouse نشسته.
func (h *Handler) PostMetrics(c echo.Context) error {
	var req ingestRequest
	if err := c.Bind(&req); err != nil {
		return ResponseError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(req); err != nil {
		return ResponseValidationError(c, err)
	}
	if req.EventID == "" {
		req.EventID = uuid.NewString()
	}
	if req.EventTime.IsZero() {
		req.EventTime = time.Now().UTC()
	}
	report := domain.MetricReport{
		DeviceID: req.DeviceID, EventID: req.EventID, EventTime: req.EventTime, SchemaVer: req.SchemaVer,
		CPUUsage: req.CPUUsage, MemoryUsage: req.MemoryUsage, DiskUsage: req.DiskUsage,
		DiskBusy: req.DiskBusy, NetworkIn: req.NetworkIn, NetworkOut: req.NetworkOut, FanSpeed: req.FanSpeed,
	}
	if err := h.monitoringService.Ingest(c.Request().Context(), report); err != nil {
		return ResponseError(c, http.StatusUnprocessableEntity, err)
	}
	return c.JSON(http.StatusAccepted, map[string]any{"event_id": report.EventID})
}

// ListDevices GET /api/v1/devices?q=&limit= — منبع دراپ‌داون UI.
func (h *Handler) ListDevices(c echo.Context) error {
	search := c.QueryParam("q")
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	devs, err := h.monitoringService.ListDevices(c.Request().Context(), search, limit)
	if err != nil {
		return ResponseError(c, http.StatusInternalServerError, err)
	}
	if devs == nil {
		devs = []domain.DeviceEntity{}
	}
	return c.JSON(http.StatusOK, map[string]any{"devices": devs})
}

// QueryMetrics GET /api/v1/metrics/query — پاسخ فشرده: f/t بازه، r جدول، s سری‌ها.
func (h *Handler) QueryMetrics(c echo.Context) error {
	deviceIDs := splitCSV(c.QueryParam("device_ids"))
	sensors := splitCSV(c.QueryParam("sensors"))
	from, err := parseTimeParam(c.QueryParam("from"))
	if err != nil {
		return ResponseError(c, http.StatusBadRequest, err)
	}
	to, err := parseTimeParam(c.QueryParam("to"))
	if err != nil {
		return ResponseError(c, http.StatusBadRequest, err)
	}
	maxPoints, _ := strconv.Atoi(c.QueryParam("max_points"))
	ctx := c.Request().Context()
	series, err := h.monitoringService.QueryMetrics(ctx, deviceIDs, sensors, from, to, maxPoints)
	if err != nil {
		return ResponseError(c, http.StatusBadRequest, err)
	}
	if maxPoints <= 0 {
		maxPoints = 2000
	}
	return c.JSON(http.StatusOK, map[string]any{
		"f": from,
		"t": to,
		"r": domain.SelectResolution(from, to, maxPoints),
		"s": series,
	})
}

// Health وابسته به ping ClickHouse است؛ برای healthcheck داکر هم همین است.
func (h *Handler) Health(c echo.Context) error {
	if err := h.monitoringService.Health(c.Request().Context()); err != nil {
		return c.JSON(http.StatusServiceUnavailable, map[string]any{"status": "degraded", "error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"status": "ok"})
}

func (h *Handler) Ready(c echo.Context) error {
	return h.Health(c)
}

func splitCSV(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseTimeParam RFC3339 یا unix (ثانیه/میلی‌ثانیه) را می‌پذیرد.
func parseTimeParam(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, echo.NewHTTPError(http.StatusBadRequest, "from/to required")
	}
	if ms, err := strconv.ParseInt(s, 10, 64); err == nil {
		if ms > 1e12 {
			return time.UnixMilli(ms).UTC(), nil
		}
		return time.Unix(ms, 0).UTC(), nil
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC(), nil
	}
	return time.Parse(time.RFC3339, s)
}