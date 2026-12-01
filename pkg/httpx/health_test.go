package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

func TestWithHealthRoute_AllChecksPass_Returns200(t *testing.T) {
	server := echo.New()
	WithHealthRoute(server, &HealthCheck{
		Key:  "db",
		Func: func(c *echo.Context) error { return nil },
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode response body: %v", err)
	}
	if body.Status != string(HealthStatusOK) {
		t.Fatalf("expected status %q, got %q", HealthStatusOK, body.Status)
	}
}

func TestWithHealthRoute_CheckFails_Returns503(t *testing.T) {
	server := echo.New()
	WithHealthRoute(server, &HealthCheck{
		Key:  "db",
		Func: func(c *echo.Context) error { return errors.New("connection refused") },
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status %d, got %d", http.StatusServiceUnavailable, rec.Code)
	}

	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode response body: %v", err)
	}
	if body.Status != string(HealthStatusErr) {
		t.Fatalf("expected status %q, got %q", HealthStatusErr, body.Status)
	}
}

func TestWithHealthRoute_CheckFails_HidesErrorAndLogsIt(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	server := echo.New()
	WithHealthRoute(server,
		&HealthCheck{Key: "db", Func: func(c *echo.Context) error { return errors.New("dial tcp 10.0.0.5:5432: connection refused") }},
		&HealthCheck{Key: "cache", Func: func(c *echo.Context) error { return nil }},
	)

	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status %d, got %d", http.StatusServiceUnavailable, rec.Code)
	}
	if strings.Contains(rec.Body.String(), "connection refused") {
		t.Fatalf("response body leaks the check error: %s", rec.Body.String())
	}

	var body struct {
		Checks map[string]CheckStatus `json:"checks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode response body: %v", err)
	}
	if got := body.Checks["db"]; got.Status != HealthStatusErr || got.Message != "down" {
		t.Fatalf("db check = %+v, want status %q message %q", got, HealthStatusErr, "down")
	}
	if got := body.Checks["cache"]; got.Status != HealthStatusOK || got.Message != "" {
		t.Fatalf("cache check = %+v, want status %q and no message", got, HealthStatusOK)
	}

	var record map[string]any
	if err := json.Unmarshal(logs.Bytes(), &record); err != nil {
		t.Fatalf("expected one JSON log record, got %q: %v", logs.String(), err)
	}
	if record["msg"] != "httpx.health_check_failed" || record["level"] != "ERROR" ||
		record["check"] != "db" || !strings.Contains(record["error"].(string), "connection refused") {
		t.Fatalf("unexpected log record: %v", record)
	}
}
