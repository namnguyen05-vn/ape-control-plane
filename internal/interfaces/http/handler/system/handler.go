// Package system exposes operational endpoints: liveness, readiness and API docs.
package system

import (
	"context"
	"net/http"
	"time"

	"ape-control-plane/api/openapi"
	"ape-control-plane/internal/interfaces/http/httpx"
)

const readinessTimeout = 2 * time.Second

// Check reports whether one dependency is usable (database, cache, ...).
type Check struct {
	Name  string
	Probe func(ctx context.Context) error
}

// Handler serves the operational endpoints.
type Handler struct {
	checks []Check
}

// New creates the handler with the readiness checks to run.
func New(checks ...Check) *Handler { return &Handler{checks: checks} }

// healthz is the liveness probe: the process is running.
func (h *Handler) healthz(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// readyz is the readiness probe: every dependency answers.
func (h *Handler) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
	defer cancel()
	results := make(map[string]string, len(h.checks))
	status := http.StatusOK
	for _, c := range h.checks {
		if err := c.Probe(ctx); err != nil {
			results[c.Name] = "unavailable"
			status = http.StatusServiceUnavailable
			continue
		}
		results[c.Name] = "ok"
	}
	httpx.JSON(w, status, map[string]any{"status": http.StatusText(status), "checks": results})
}

func (h *Handler) openAPISpec(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	_, _ = w.Write(openapi.Spec)
}

func (h *Handler) docs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(docsPage))
}

const docsPage = `<!doctype html>
<html>
  <head>
    <title>APE Control Plane API</title>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
  </head>
  <body>
    <script id="api-reference" data-url="/openapi.yaml"></script>
    <script>
      // Scalar needs an absolute server URL to send requests; the spec only says "/".
      document.getElementById("api-reference").dataset.configuration =
        JSON.stringify({ servers: [{ url: window.location.origin }] });
    </script>
    <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference@1.25.0"></script>
  </body>
</html>`
