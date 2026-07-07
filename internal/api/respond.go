package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// writeJSON serialises v as JSON with the given status code. A nil body writes
// only the status line (used for 204 No Content).
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// The status/headers are already sent, so we can only log this.
		slog.Error("failed to encode JSON response", "error", err)
	}
}
