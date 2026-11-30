package httppr

import (
	"errors"
	"github.com/labstack/echo/v4"
	env_plus "github.com/mtb-pro/server-monitoring/src/pkg/go-plus/env"
	"github.com/sirupsen/logrus"
	"net"
	"net/http"
	"strings"
	"sync"
)

var (
	once                sync.Once
	whitelistIPs        map[string]struct{}
	whitelistCIDRs      []*net.IPNet
	whitelistConfigured bool
)

// initWhitelist loads and caches whitelist from env once.
func initWhitelist() {
	once.Do(func() {
		whitelistIPs = make(map[string]struct{})
		whitelistCIDRs = make([]*net.IPNet, 0)

		raw := env_plus.EnvOrDefault("WHITELIST_IPS", "")
		if raw == "" {
			return
		}
		whitelistConfigured = true

		for _, entry := range strings.Split(raw, ",") {
			a := strings.TrimSpace(entry)
			if a == "" {
				continue
			}

			// Distinguish between single IP and CIDR
			if strings.Contains(a, "/") {
				_, ipnet, err := net.ParseCIDR(a)
				if err != nil {
					logrus.WithError(err).Warnf("invalid CIDR in whitelist: %s", a)
					continue
				}
				whitelistCIDRs = append(whitelistCIDRs, ipnet)
			} else {
				ip := net.ParseIP(a)
				if ip == nil {
					logrus.Warnf("invalid IP in whitelist: %s", a)
					continue
				}
				whitelistIPs[ip.String()] = struct{}{}
			}
		}
	})
}

// WhitelistMiddleware checks request IPs against preloaded whitelist.
func WhitelistMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {

			if !whitelistConfigured {
				return next(c) // skip if whitelist not set
			}

			ipStr := c.RealIP()
			ip := net.ParseIP(ipStr)
			if ip == nil {
				return ResponseError(c, http.StatusForbidden, errors.New("forbidden - your IP is not allowed"))
			}

			// Exact IP lookup (O(1))
			if _, ok := whitelistIPs[ip.String()]; ok {
				return next(c)
			}

			// CIDR range match (O(n) small)
			for _, n := range whitelistCIDRs {
				if n.Contains(ip) {
					return next(c)
				}
			}

			return ResponseError(c, http.StatusForbidden, errors.New("forbidden - your IP is not allowed"))
		}
	}
}
