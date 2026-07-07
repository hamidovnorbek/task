package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/hamidovnorbek/task/internal/service"
)

func TestMetrics_RecordsRequests(t *testing.T) {
	repo := newAPIFakeRepo()
	svc := service.NewDriverService(repo)
	h := NewHandlers(svc)
	m := NewMetrics()

	stubHealth := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	router := NewRouter(RouterDeps{
		Handlers:    h,
		Healthz:     stubHealth,
		Metrics:     m.Handler(),
		Middlewares: []func(http.Handler) http.Handler{m.Middleware},
	})

	if rec := doJSON(t, router, http.MethodPost, "/api/v1/drivers", validBody); rec.Code != http.StatusCreated {
		t.Fatalf("seed create status = %d, want 201", rec.Code)
	}

	rec := doJSON(t, router, http.MethodGet, "/metrics", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("/metrics status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()

	for _, want := range []string{
		"http_requests_total",
		`route="/api/v1/drivers"`,
		`status="201"`,
		"http_request_duration_seconds",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics output missing %q", want)
		}
	}
}
