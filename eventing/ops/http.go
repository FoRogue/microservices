// Package ops provides common probes, metrics and JSON logging for the services.
package ops

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"
)

func ConfigureLogs(service string) {
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.MessageKey {
				a.Key = "message"
			}
			return a
		},
	})
	slog.SetDefault(slog.New(handler).With("service", service))
}

type Probe func(context.Context) error

func Register(mux *http.ServeMux, db *sql.DB, kafka Probe, metric, query string) {
	mux.HandleFunc("GET /health/live", live)
	mux.HandleFunc("GET /health/ready", ready(db.PingContext, kafka))
	mux.HandleFunc("GET /metrics", metrics(db, metric, query, kafka))
}

// live godoc
// @Summary Check process liveness
// @Tags health
// @Produce json
// @Success 200 {object} map[string]string
// @Router /health/live [get]
func live(w http.ResponseWriter, _ *http.Request) { status(w, true) }

// metrics godoc
// @Summary Read the service metric in Prometheus text format
// @Tags health
// @Produce plain
// @Success 200 {string} string
// @Failure 503 {string} string
// @Router /metrics [get]
func metrics(db *sql.DB, metric, query string, kafka Probe) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		var count int64
		if err := db.QueryRowContext(ctx, query).Scan(&count); err != nil {
			http.Error(w, "metrics unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		fmt.Fprintf(w, "# TYPE %s gauge\n%s %d\n", metric, metric, count)
		// The count query already checked PostgreSQL. A Kafka outage should
		// change readiness without hiding the business metric from Prometheus.
		fmt.Fprintf(w, "# TYPE service_ready gauge\nservice_ready %d\n", readinessGauge(ctx, kafka))
	}
}

func readinessGauge(ctx context.Context, kafka Probe) int {
	if kafka != nil && kafka(ctx) != nil {
		return 0
	}
	return 1
}

// ready godoc
// @Summary Check database readiness and Kafka availability for the catalog
// @Tags health
// @Produce json
// @Success 200 {object} map[string]string
// @Failure 503 {object} map[string]string
// @Router /health/ready [get]
func ready(database, kafka Probe) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		status(w, database(ctx) == nil && (kafka == nil || kafka(ctx) == nil))
	}
}

func status(w http.ResponseWriter, up bool) {
	w.Header().Set("Content-Type", "application/json")
	value := "UP"
	if !up {
		value = "DOWN"
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	_ = json.NewEncoder(w).Encode(map[string]string{"status": value})
}
