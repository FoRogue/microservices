package internal

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestCircuitTripsThenRecovers(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("retried %s", r.Method)
		}
		if r.URL.Path == "/api/me" {
			fmt.Fprint(w, `{"id":7}`)
			return
		}
		if calls.Add(1) <= 3 {
			w.WriteHeader(500)
			return
		}
		fmt.Fprint(w, `{"id":1,"name":"test","price":3}`)
	}))
	defer server.Close()
	c := NewClients(Config{CatalogURL: server.URL, AuthURL: server.URL})
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, err := c.Product(ctx, 1); !errors.Is(err, errDependency) || calls.Load() != 3 {
			t.Fatalf("calls=%d err=%v", calls.Load(), err)
		}
	}
	if _, err := c.UserID(ctx, "Bearer test"); err != nil {
		t.Fatal("catalog blocked auth")
	}
	if d := time.Until(c.catalogBreaker.until); d <= 2*time.Second || d > 3*time.Second {
		t.Fatalf("cooldown %v", d)
	}
	c.catalogBreaker.until = time.Now().Add(-time.Second)
	if _, err := c.Product(ctx, 1); err != nil || calls.Load() != 4 || c.catalogBreaker.failures != 0 {
		t.Fatal("recovery failed")
	}
}

func TestGetTimeoutAndNoRetryOn404(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			<-r.Context().Done()
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	c := NewClients(Config{CatalogURL: server.URL})
	if c.http.Timeout <= 0 || c.http.Timeout > 2*time.Second {
		t.Fatal("invalid HTTP deadline")
	}
	c.http.Timeout = 100 * time.Millisecond
	if _, err := c.Product(context.Background(), 1); !errors.Is(err, errUnknownProduct) || calls.Load() != 3 || c.catalogBreaker.failures != 0 {
		t.Fatalf("calls=%d err=%v", calls.Load(), err)
	}
	if _, err := c.Product(context.Background(), 1); !errors.Is(err, errUnknownProduct) || calls.Load() != 4 {
		t.Fatal("404 retried")
	}
}
