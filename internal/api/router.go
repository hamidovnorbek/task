package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// NewRouter assembles the HTTP routing table. healthz is injected so the router
// stays free of a database dependency and can be exercised directly in tests.
// Any middlewares are applied to every route in order.
func NewRouter(h *Handlers, healthz http.HandlerFunc, middlewares ...func(http.Handler) http.Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(middlewares...)

	r.Get("/healthz", healthz)

	// Explicit full paths keep the exact spec URLs (no trailing-slash surprises).
	r.Post("/api/v1/drivers", h.CreateDriver)
	r.Get("/api/v1/drivers", h.ListDrivers)
	r.Get("/api/v1/drivers/{id}", h.GetDriver)
	r.Patch("/api/v1/drivers/{id}", h.UpdateDriver)
	r.Delete("/api/v1/drivers/{id}", h.DeleteDriver)
	r.Patch("/api/v1/drivers/{id}/status", h.UpdateStatus)

	return r
}
