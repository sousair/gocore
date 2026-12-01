package httpx

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/sousair/gocore/pkg/telemetry"
)

type HealthCheck struct {
	Key  string
	Func func(c *echo.Context) error
}

type HealthStatus string

const (
	HealthStatusOK  HealthStatus = "ok"
	HealthStatusErr HealthStatus = "error"
)

// checkDownMessage is the only text a failing check exposes; the raw error
// can carry hosts, ports or credentials, so it goes to the log instead.
const checkDownMessage = "down"

type CheckStatus struct {
	Status  HealthStatus `json:"status"`
	Message string       `json:"message,omitempty"`
}

func WithHealthRoute(server *echo.Echo, checks ...*HealthCheck) {
	server.GET("/health", func(c *echo.Context) error {
		checkMap := make(map[string]CheckStatus)
		overallStatus := HealthStatusOK

		for _, check := range checks {
			status := CheckStatus{Status: HealthStatusOK}

			if err := check.Func(c); err != nil {
				overallStatus = HealthStatusErr

				status.Status = HealthStatusErr
				status.Message = checkDownMessage
				slog.ErrorContext(c.Request().Context(), "httpx.health_check_failed",
					slog.String("check", check.Key),
					telemetry.Err(err),
				)
			}

			checkMap[check.Key] = status
		}

		res := map[string]any{
			"status": overallStatus,
			"checks": checkMap,
		}

		if overallStatus != HealthStatusOK {
			return c.JSON(http.StatusServiceUnavailable, res)
		}

		return NewOKResponse(c, res)
	})
}
