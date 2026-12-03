package httpx

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/sousair/gocore/pkg/telemetry"
)

type response struct {
	Message string `json:"message"`
}

// codedResponse is the error envelope for responses a client branches on:
// code is a stable machine identifier, message is human-readable, and fields
// maps input names to per-field validation messages.
type codedResponse struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func newCodedResponse(e *echo.Context, status int, code string, err error, fields map[string]string) error {
	return e.JSON(status, codedResponse{Code: code, Message: err.Error(), Fields: fields})
}

// NewForbiddenResponse writes 403 with {"code", "message"}.
func NewForbiddenResponse(e *echo.Context, code string, err error) error {
	return newCodedResponse(e, http.StatusForbidden, code, err, nil)
}

// NewConflictResponse writes 409 with {"code", "message"}.
func NewConflictResponse(e *echo.Context, code string, err error) error {
	return newCodedResponse(e, http.StatusConflict, code, err, nil)
}

// NewUnprocessableEntityResponse writes 422 with {"code", "message"}.
func NewUnprocessableEntityResponse(e *echo.Context, code string, err error) error {
	return newCodedResponse(e, http.StatusUnprocessableEntity, code, err, nil)
}

// NewUnprocessableEntityResponseWithFields writes 422 with {"code", "message",
// "fields"}; a nil or empty fields map is omitted from the body.
func NewUnprocessableEntityResponseWithFields(e *echo.Context, code string, err error, fields map[string]string) error {
	return newCodedResponse(e, http.StatusUnprocessableEntity, code, err, fields)
}

func NewBadRequestResponse(e *echo.Context, err error) error {
	return e.JSON(http.StatusBadRequest, response{Message: err.Error()})
}

func NewUnauthorizedResponse(e *echo.Context, err error) error {
	return e.JSON(http.StatusUnauthorized, response{Message: err.Error()})
}

// NewInternalServerErrorResponse writes 500 with a generic message and logs err
// server-side, so internal error text never reaches the client. Pass the real
// cause and do not log it again in the caller.
func NewInternalServerErrorResponse(e *echo.Context, err error) error {
	slog.ErrorContext(e.Request().Context(), "httpx.internal_server_error", telemetry.Err(err))
	return e.JSON(http.StatusInternalServerError, response{Message: "internal server error"})
}

func NewNotFoundResponse(e *echo.Context, err error) error {
	return e.JSON(http.StatusNotFound, response{Message: err.Error()})
}

func NewOKResponse(e *echo.Context, data any) error {
	return e.JSON(http.StatusOK, data)
}

func NewCreatedResponse(e *echo.Context, data any) error {
	return e.JSON(http.StatusCreated, data)
}

func NewNoContentResponse(e *echo.Context) error {
	return e.NoContent(http.StatusNoContent)
}
