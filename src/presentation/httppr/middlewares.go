package httppr

import (
	"bytes"
	"errors"
	"io"

	"github.com/labstack/echo/v4"
	envplus "github.com/mtb-pro/server-monitoring/src/pkg/go-plus/env"
	"github.com/sirupsen/logrus"
)

const AccessTokenKey = "X-Access-Token"

func LogRouteRequestMiddleware() echo.MiddlewareFunc {

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {

			if envplus.EnvOrDefault("RESUT_REQUEST_LOG", "false") == "false" {
				return next(c)
			}
			req := c.Request()

			// Read and restore body safely
			var body string
			if req.Body != nil && req.ContentLength != 0 {
				data, _ := io.ReadAll(req.Body)
				body = string(data)
				req.Body = io.NopCloser(bytes.NewBuffer(data))
			}

			// Collect query params
			query := c.QueryParams().Encode()
			if query == "" {
				query = ""
			}
			if body == "" {
				body = ""
			}

			logrus.WithFields(logrus.Fields{
				"method": req.Method,
				"url":    req.URL.String(),
				"uri":    req.RequestURI,
				"query":  query,
				"body":   body,
			}).Info("Incoming HTTP Request")

			return next(c)
		}
	}
}

func CheckAccessToken(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		token := envplus.EnvOrDefault("ACCESS_TOKEN", "")
		if token == "" {
			return next(c)
		}

		reqToken := c.Request().Header.Get(AccessTokenKey)
		if reqToken == "" || reqToken != token {
			return ResponseUnauthorizedError(c, errors.New("access_token_invalid"))
		}

		return next(c)
	}
}
