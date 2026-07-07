package api

import (
	"net/http"

	swgui "github.com/swaggest/swgui/v5emb"

	"github.com/hamidovnorbek/task/docs"
)

// SpecHandler serves the raw OpenAPI YAML (embedded into the binary).
func SpecHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		_, _ = w.Write(docs.OpenAPISpec)
	}
}

// DocsHandler serves an interactive Swagger UI at basePath. The UI assets are
// embedded (no CDN), so it works fully offline, and it loads the spec from
// /openapi.yaml.
func DocsHandler(basePath string) http.Handler {
	return swgui.New("Driver Registry API", "/openapi.yaml", basePath)
}
