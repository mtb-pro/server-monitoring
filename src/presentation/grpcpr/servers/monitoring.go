package servers

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/mtb-pro/server-monitoring/domain"
	"github.com/mtb-pro/server-monitoring/presentation/grpcpr/pbs"
)

type MonitoringServer struct {
	service *domain.MonitoringService
	pbs.UnimplementedMonitoringServiceServer
}

func NewMonitoringServer(srv *domain.MonitoringService) *MonitoringServer {
	return &MonitoringServer{service: srv}
}

// IngestMetric معادل gRPC برای POST /metrics است.
func (s *MonitoringServer) IngestMetric(ctx context.Context, req *pbs.MetricReport) (*pbs.IngestResponse, error) {
	eventID := req.GetEventId()
	if eventID == "" {
		eventID = uuid.NewString()
	}
	report := domain.MetricReport{
		DeviceID:    req.GetDeviceId(),
		EventID:     eventID,
		EventTime:   time.UnixMilli(req.GetEventTimeMs()).UTC(),
		SchemaVer:   int(req.GetSchemaVersion()),
		CPUUsage:    req.GetCpuUsage(),
		MemoryUsage: req.GetMemoryUsage(),
		DiskUsage:   req.GetDiskUsage(),
		DiskBusy:    req.GetDiskBusy(),
		NetworkIn:   req.GetNetworkIn(),
		NetworkOut:  req.GetNetworkOut(),
		FanSpeed:    req.GetFanSpeed(),
	}
	if report.EventTime.IsZero() {
		report.EventTime = time.Now().UTC()
	}
	if err := s.service.Ingest(ctx, report); err != nil {
		return &pbs.IngestResponse{EventId: eventID, Accepted: false}, err
	}
	return &pbs.IngestResponse{EventId: eventID, Accepted: true}, nil
}