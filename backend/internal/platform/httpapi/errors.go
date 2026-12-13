package httpapi

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gofiber/fiber/v3"
)

// ErrorBody is the error envelope from docs/API/API_CONTRACT_STANDARDS.md.
type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

// ErrorDetail carries a machine code and a safe message. Internal error text is never returned.
type ErrorDetail struct {
	Code          string       `json:"code"`
	Message       string       `json:"message"`
	FieldErrors   []FieldError `json:"field_errors"`
	CorrelationID string       `json:"correlation_id"`
}

// FieldError describes one invalid request field.
type FieldError struct {
	Field string `json:"field"`
	Code  string `json:"code"`
}

func statusCode(status int) (code, message string) {
	switch status {
	case http.StatusBadRequest:
		return "BAD_REQUEST", "The request could not be processed."
	case http.StatusUnauthorized:
		return "UNAUTHENTICATED", "Authentication is required."
	case http.StatusForbidden:
		return "FORBIDDEN", "You are not allowed to do this."
	case http.StatusConflict:
		return "CONFLICT", "The request conflicts with the current state."
	case http.StatusUnprocessableEntity:
		return "VALIDATION_FAILED", "The request is not valid."
	case http.StatusTooManyRequests:
		return "TOO_MANY_REQUESTS", "Too many attempts. Try again later."
	case http.StatusNotFound:
		return "NOT_FOUND", "The requested resource was not found."
	case http.StatusMethodNotAllowed:
		return "METHOD_NOT_ALLOWED", "The method is not allowed for this resource."
	case http.StatusRequestEntityTooLarge:
		return "PAYLOAD_TOO_LARGE", "The request body is too large."
	case http.StatusServiceUnavailable:
		return "NOT_READY", "The service is not ready."
	default:
		return "INTERNAL_ERROR", "An unexpected error occurred."
	}
}

// writeError sends the envelope. Unknown statuses are reported as 500 so internals never leak.
func writeError(c fiber.Ctx, status int) error {
	code, message := statusCode(status)
	if code == "INTERNAL_ERROR" {
		status = http.StatusInternalServerError
	}
	return c.Status(status).JSON(ErrorBody{Error: ErrorDetail{
		Code:          code,
		Message:       message,
		FieldErrors:   []FieldError{},
		CorrelationID: CorrelationID(c),
	}})
}

// newErrorHandler returns the Fiber error handler. The error text goes to the log with the correlation ID,
// never to the client.
func newErrorHandler(logger *slog.Logger) fiber.ErrorHandler {
	return func(c fiber.Ctx, err error) error {
		status := http.StatusInternalServerError
		var fe *fiber.Error
		if errors.As(err, &fe) {
			status = fe.Code
		}
		if status >= http.StatusInternalServerError {
			logger.Error("request failed",
				slog.String("correlation_id", CorrelationID(c)),
				slog.String("method", c.Method()),
				slog.String("error_type", fmt.Sprintf("%T", err)))
		}
		return writeError(c, status)
	}
}
