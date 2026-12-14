package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// Pinger is implemented by the PostgreSQL connection pool.
type Pinger interface {
	Ping(context.Context) error
}

type healthResponse struct {
	Status string `json:"status"`
}

type readinessResponse struct {
	Status     string `json:"status"`
	Dependency string `json:"dependency,omitempty"`
}

// NewHandler constructs the HTTP handler tree.
func NewHandler(db Pinger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	mux.HandleFunc("GET /readyz", readyz(db))
	return mux
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

func readyz(db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if db == nil {
			writeJSON(w, http.StatusServiceUnavailable, readinessResponse{
				Status: "not_ready", Dependency: "database",
			})
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, readinessResponse{
				Status: "not_ready", Dependency: "database",
			})
			return
		}

		writeJSON(w, http.StatusOK, readinessResponse{Status: "ready"})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
