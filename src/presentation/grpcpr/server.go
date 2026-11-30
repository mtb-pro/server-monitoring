package grpcpr

import (
	"net"

	"github.com/mtb-pro/server-monitoring/di"
	"github.com/mtb-pro/server-monitoring/presentation/grpcpr/pbs"
	envplus "github.com/mtb-pro/server-monitoring/src/pkg/go-plus/env"
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc"
)

var grpcServer *grpc.Server

// Start ingest gRPC را روی GRPC_ADDRESS گوش می‌دهد (همان MonitoringService که HTTP دارد).
func Start() {
	address := envplus.EnvOrDefault("GRPC_ADDRESS", "0.0.0.0:50051")
	listener, err := net.Listen("tcp", address)
	if err != nil {
		logrus.WithFields(logrus.Fields{
			"err": err,
		}).Panic("failed to make listener for gRPC server")
	}

	grpcServer = grpc.NewServer()

	/* register GRPC servers */
	pbs.RegisterMonitoringServiceServer(grpcServer, di.GrpcMonitoringServer())

	logrus.WithFields(logrus.Fields{
		"grpc_started_at": address,
	}).Info("gRPC server started")

	go func() {
		err = grpcServer.Serve(listener)
		if err != nil {
			logrus.WithFields(logrus.Fields{
				"err": err,
			}).Panic("failed to serve gRPC server")
		}
	}()

}

func Stop() {
	if grpcServer != nil {
		grpcServer.GracefulStop()
	}
}
