package httppr

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	envplus "github.com/mtb-pro/server-monitoring/src/pkg/go-plus/env"
	"github.com/sirupsen/logrus"
)

type HTTP interface {
	Start() error
	Stop(ctx context.Context) error
}

var (
	instance   HTTP         = &server{}
	httpServer net.Listener // shared listener for Stop()
)

// GetInstance سرور HTTP تکی است (از main صدا زده می‌شود).
func GetInstance() HTTP { return instance }

type server struct {
	e      *echo.Echo
	httpSrv *http.Server
}

// Start روی HTTP_ADDRESS listen می‌کند و Serve را در goroutine می‌گذارد.
func (s *server) Start() error {
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.Validator = NewCustomValidator()
	initWhitelist()
	s.e = e
	appENV := envplus.EnvOrDefault("APP_NAME", "monitoring")
	e.Use(middleware.RecoverWithConfig(middleware.RecoverConfig{
		DisableStackAll:     false,
		StackSize:           64,
		DisableErrorHandler: true,
		LogErrorFunc: func(c echo.Context, err error, stack []byte) error {
			entry := logrus.WithFields(logrus.Fields{
				"level":     "panic",
				"error":     err.Error(),
				"stack":     string(stack),
				"method":    c.Request().Method,
				"uri":       c.Request().RequestURI,
				"remote_ip": c.RealIP(),
			})

			entry.Error("Panic recovered")

			// --- Construct JSON response ---
			resp := map[string]any{
				"app_name": appENV,
				"error":    err.Error(),
				"time":     time.Now().Format("2006-01-02 15:04:05"),
			}

			// Return structured JSON to client
			if !c.Response().Committed {
				_ = c.JSON(http.StatusInternalServerError, resp)
			}

			return nil
		},
	}))

	e.Use(CheckAccessToken)

	RegisterRoutes(e)

	// --- Bind synchronously so Start() can return a real error if binding fails
	addr := envplus.EnvOrDefault("HTTP_ADDRESS", "0.0.0.0:8000")
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		// Binding failed -> bubble up
		return err
	}
	httpServer = ln

	logrus.WithField("http_started_at", addr).Info("start http-server")

	if !envplus.IsProduction() {
		e.GET("/develop/__debug/routes", func(c echo.Context) error {
			return c.JSON(200, e.Routes())
		})
	}

	s.httpSrv = &http.Server{Handler: e}
	go func() {
		if err := s.httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			var netOpError *net.OpError
			if errors.As(err, &netOpError) && netOpError.Err.Error() == "use of closed network connection" {
				return
			}
			logrus.WithError(err).Panic("failed to serve http")
		}
	}()

	return nil
}

func (s *server) Stop(ctx context.Context) error {
	if s.httpSrv != nil {
		return s.httpSrv.Shutdown(ctx)
	}
	if httpServer != nil {
		return httpServer.Close()
	}
	return nil
}
