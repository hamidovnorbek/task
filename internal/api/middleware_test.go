package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStatusRecorder_CapturesStatus(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    int
	}{
		{
			name:    "implicit 200 on write",
			handler: func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) },
			want:    http.StatusOK,
		},
		{
			name:    "explicit 204",
			handler: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) },
			want:    http.StatusNoContent,
		},
		{
			name: "explicit 404 then body",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte("x"))
			},
			want: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			sr := &statusRecorder{ResponseWriter: rec, status: http.StatusOK}
			tt.handler(sr, httptest.NewRequest(http.MethodGet, "/", http.NoBody))
			if sr.status != tt.want {
				t.Errorf("recorded status = %d, want %d", sr.status, tt.want)
			}
		})
	}
}

func TestRateLimiter_BlocksAfterBurst(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 1 rps sustained, burst of 2: the first two requests pass, the third is
	// throttled before the bucket refills.
	rl := NewRateLimiter(ctx, 1, 2)
	handler := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	call := func() int {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/drivers", http.NoBody)
		r.RemoteAddr = "203.0.113.9:5555"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		return rec.Code
	}

	if got := call(); got != http.StatusOK {
		t.Fatalf("request 1 = %d, want 200", got)
	}
	if got := call(); got != http.StatusOK {
		t.Fatalf("request 2 = %d, want 200", got)
	}
	if got := call(); got != http.StatusTooManyRequests {
		t.Fatalf("request 3 = %d, want 429", got)
	}
}

func TestRateLimiter_PerIPIsolation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rl := NewRateLimiter(ctx, 1, 1)
	handler := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	call := func(ip string) int {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/drivers", http.NoBody)
		r.RemoteAddr = ip + ":5555"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		return rec.Code
	}

	// First IP exhausts its bucket...
	if got := call("198.51.100.1"); got != http.StatusOK {
		t.Fatalf("ip1 request 1 = %d, want 200", got)
	}
	if got := call("198.51.100.1"); got != http.StatusTooManyRequests {
		t.Fatalf("ip1 request 2 = %d, want 429", got)
	}
	// ...but a different IP is unaffected.
	if got := call("198.51.100.2"); got != http.StatusOK {
		t.Fatalf("ip2 request 1 = %d, want 200", got)
	}
}
