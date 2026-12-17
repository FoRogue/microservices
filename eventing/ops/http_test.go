package ops

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadiness(t *testing.T) {
	ok := func(ctx context.Context) error {
		if _, bounded := ctx.Deadline(); !bounded {
			t.Error("missing deadline")
		}
		return nil
	}
	down := func(context.Context) error { return errors.New("offline") }
	for _, tc := range []struct {
		db, kafka Probe
		code      int
		status    string
	}{
		{ok, nil, 200, "UP"}, {ok, ok, 200, "UP"}, {down, nil, 503, "DOWN"}, {ok, down, 503, "DOWN"},
	} {
		w := httptest.NewRecorder()
		ready(tc.db, tc.kafka)(w, httptest.NewRequest("GET", "/health/ready", nil))
		if w.Code != tc.code || !strings.Contains(w.Body.String(), tc.status) {
			t.Errorf("%d %s", w.Code, w.Body.String())
		}
	}
}

func TestReadinessGauge(t *testing.T) {
	ctx := context.Background()
	if readinessGauge(ctx, nil) != 1 || readinessGauge(ctx, func(context.Context) error { return nil }) != 1 {
		t.Fatal("expected readiness when all configured dependencies are available")
	}
	if readinessGauge(ctx, func(context.Context) error { return errors.New("broker offline") }) != 0 {
		t.Fatal("expected zero readiness with an unavailable broker")
	}
}
