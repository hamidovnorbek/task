package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// RouterDeps collects everything NewRouter needs. Metrics may be nil (then
// /metrics is not mounted); Middlewares are applied to the API routes only.
type RouterDeps struct {
	Handlers    *Handlers
	Healthz     http.HandlerFunc
	Metrics     http.Handler
	Middlewares []func(http.Handler) http.Handler
}

// NewRouter assembles the HTTP routing table. The observability endpoints
// (/healthz, /metrics) are deliberately mounted outside the app middleware, so
// they are not rate-limited, request-logged, or counted as API traffic.
func NewRouter(d RouterDeps) http.Handler {
	r := chi.NewRouter()

	r.Get("/healthz", d.Healthz)
	if d.Metrics != nil {
		r.Handle("/metrics", d.Metrics)
	}

	// API docs: raw spec + interactive Swagger UI (embedded assets, offline).
	r.Get("/openapi.yaml", SpecHandler())
	r.Mount("/docs", DocsHandler("/docs/"))

	r.Group(func(r chi.Router) {
		r.Use(d.Middlewares...)

		// Explicit full paths keep the exact spec URLs (no trailing-slash surprises).
		r.Post("/api/v1/drivers", d.Handlers.CreateDriver)
		r.Get("/api/v1/drivers", d.Handlers.ListDrivers)
		r.Get("/api/v1/drivers/{id}", d.Handlers.GetDriver)
		r.Patch("/api/v1/drivers/{id}", d.Handlers.UpdateDriver)
		r.Delete("/api/v1/drivers/{id}", d.Handlers.DeleteDriver)
		r.Patch("/api/v1/drivers/{id}/status", d.Handlers.UpdateStatus)
	})

	return r
}
