// نقطهٔ ورود API: HTTP + gRPC را بالا می‌آورد، بعد با SIGINT/SIGTERM بچ را flush و کانکشن‌ها را می‌بندد.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mtb-pro/server-monitoring/di"
	"github.com/mtb-pro/server-monitoring/presentation/grpcpr"
	"github.com/mtb-pro/server-monitoring/presentation/httppr"
	envplus "github.com/mtb-pro/server-monitoring/src/pkg/go-plus/env"
	"github.com/sirupsen/logrus"
)

func main() {
	logrus.Info("starting server-monitoring")
	checkEnvs()

	_ = di.DomainMonitoringService()

	httpserver := httppr.GetInstance()
	if err := httpserver.Start(); err != nil {
		logrus.WithError(err).Panic("failed to start http server")
	}

	grpcpr.Start()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	<-sigCh

	logrus.Info("shutdown signal received")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	grpcpr.Stop()
	di.StopAll()
	if err := httpserver.Stop(ctx); err != nil {
		logrus.WithError(err).Error("http shutdown error")
	}
	logrus.Info("shutdown complete")
}

// checkEnvs بدون آدرس ClickHouse اجازهٔ استارت نمی‌دهد؛ بقیهٔ تنظیمات پیش‌فرض دارند.
func checkEnvs() {
	if envplus.EnvOrDefault("CLICKHOUSE_ADDR", "") == "" {
		logrus.Panic("CLICKHOUSE_ADDR is required")
	}
}