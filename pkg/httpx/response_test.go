package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

func serve(t *testing.T, handler echo.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	server := echo.New()
	server.GET("/", handler)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec
}

func TestCodedResponses(t *testing.T) {
	errDomain := errors.New("domain failure")

	tests := []struct {
		name       string
		handler    echo.HandlerFunc
		wantStatus int
		wantBody   string
	}{
		{
			name: "forbidden",
			handler: func(c *echo.Context) error {
				return NewForbiddenResponse(c, "not_owner", errDomain)
			},
			wantStatus: http.StatusForbidden,
			wantBody:   `{"code":"not_owner","message":"domain failure"}`,
		},
		{
			name: "conflict",
			handler: func(c *echo.Context) error {
				return NewConflictResponse(c, "duplicate", errDomain)
			},
			wantStatus: http.StatusConflict,
			wantBody:   `{"code":"duplicate","message":"domain failure"}`,
		},
		{
			name: "unprocessable entity",
			handler: func(c *echo.Context) error {
				return NewUnprocessableEntityResponse(c, "invalid", errDomain)
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   `{"code":"invalid","message":"domain failure"}`,
		},
		{
			name: "unprocessable entity with fields",
			handler: func(c *echo.Context) error {
				return NewUnprocessableEntityResponseWithFields(c, "invalid", errDomain,
					map[string]string{"name": "required"})
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   `{"code":"invalid","message":"domain failure","fields":{"name":"required"}}`,
		},
		{
			name: "unprocessable entity with nil fields omits fields",
			handler: func(c *echo.Context) error {
				return NewUnprocessableEntityResponseWithFields(c, "invalid", errDomain, nil)
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   `{"code":"invalid","message":"domain failure"}`,
		},
		{
			name: "uncoded helper keeps message-only body",
			handler: func(c *echo.Context) error {
				return NewBadRequestResponse(c, errDomain)
			},
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"message":"domain failure"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(t, tt.handler)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tt.wantBody {
				t.Fatalf("body = %s, want %s", got, tt.wantBody)
			}
		})
	}
}
