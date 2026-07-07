package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/hamidovnorbek/task/internal/models"
)

// Stable machine-readable error codes returned in the envelope.
const (
	codeValidation      = "VALIDATION_ERROR"
	codeNotFound        = "DRIVER_NOT_FOUND"
	codePhoneConflict   = "PHONE_ALREADY_EXISTS"
	codeLicenseConflict = "LICENSE_ALREADY_EXISTS"
	codePlateConflict   = "CAR_PLATE_ALREADY_EXISTS"
	codeInternal        = "INTERNAL_ERROR"
	codeRateLimited     = "RATE_LIMITED"
	codeIdempotency     = "IDEMPOTENCY_KEY_CONFLICT"
)

// errorEnvelope is the single error shape every failing endpoint returns.
type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorEnvelope{Error: errorBody{Code: code, Message: message}})
}

// writeServiceError maps a domain error coming out of the service to the right
// status code and envelope. Unknown errors are logged in full and reported to
// the client as a generic 500 — DB messages and stack traces never leak.
func writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, models.ErrDriverNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, err.Error())
	case errors.Is(err, models.ErrPhoneExists):
		writeError(w, http.StatusConflict, codePhoneConflict, err.Error())
	case errors.Is(err, models.ErrLicenseExists):
		writeError(w, http.StatusConflict, codeLicenseConflict, err.Error())
	case errors.Is(err, models.ErrPlateExists):
		writeError(w, http.StatusConflict, codePlateConflict, err.Error())
	case errors.Is(err, models.ErrIdempotencyKeyConflict):
		writeError(w, http.StatusConflict, codeIdempotency, err.Error())
	default:
		slog.ErrorContext(r.Context(), "unhandled internal error",
			"error", err, "method", r.Method, "path", r.URL.Path)
		writeError(w, http.StatusInternalServerError, codeInternal, "internal server error")
	}
}
