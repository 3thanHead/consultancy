package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHealthEndpoints(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ok := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("connect to Postgres: refused") }

	h := withHealth(log, http.NotFoundHandler(), nil)
	for _, path := range []string{"/healthz", "/readyz"} {
		if rec := get(h, path); rec.Code != http.StatusOK {
			t.Errorf("no checks, %s: status = %d, want 200", path, rec.Code)
		}
	}

	if rec := get(withHealth(log, http.NotFoundHandler(), []Check{ok}), "/readyz"); rec.Code != http.StatusOK {
		t.Errorf("passing check, /readyz: status = %d, want 200", rec.Code)
	}

	h = withHealth(log, http.NotFoundHandler(), []Check{ok, down})
	rec := get(h, "/readyz")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("failing check, /readyz: status = %d, want 503", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "Postgres") {
		t.Errorf("/readyz shows the check's error: %s", rec.Body)
	}
	if rec := get(h, "/healthz"); rec.Code != http.StatusOK {
		t.Errorf("failing check, /healthz: status = %d, want 200 (it only says the process is up)", rec.Code)
	}
}
