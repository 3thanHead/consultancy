package lead

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const id = "3165af79-de8d-48cd-af0d-3c835ed9c9a7"

func setStage(t *testing.T, baseURL string, in map[string]string) (map[string]string, error) {
	t.Helper()
	a, err := Adapter(baseURL)
	if err != nil {
		t.Fatal(err)
	}
	return a.Actions["set-stage"].Run(context.Background(), in)
}

func TestSetStage(t *testing.T) {
	var path string
	var body map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.Method + " " + r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"id":"` + id + `","stage":"declined","contact":{"name":"Ana"}}`))
	}))
	defer srv.Close()

	out, err := setStage(t, srv.URL+"/", map[string]string{"lead": id, "stage": "declined", "reason": "Too expensive"})
	if err != nil {
		t.Fatal(err)
	}
	if path != "POST /v1/leads/"+id+"/stage" || body["stage"] != "declined" || body["reason"] != "Too expensive" {
		t.Errorf("sent %s %v", path, body)
	}
	if len(out) != 2 || out["lead"] != id || out["stage"] != "declined" {
		t.Errorf("outputs = %v", out)
	}
}

func TestSetStageErrors(t *testing.T) {
	in := map[string]string{"lead": id, "stage": "hunter2", "reason": "hunter2"}
	for status, want := range map[int]string{
		400: "refused the stage or reason", 404: "no such lead", 409: "can't move", 500: "answered 500", 200: "isn't a lead",
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"hunter2"}`))
		}))
		_, err := setStage(t, srv.URL, in)
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%d: error = %v, want %q without the inputs", status, err, want)
		}
	}

	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	if _, err := setStage(t, down.URL, in); err == nil || strings.Contains(err.Error(), id) {
		t.Errorf("service down: %v, want an error without the lead's ID", err)
	}
	if _, err := setStage(t, down.URL, map[string]string{"lead": "../hunter2", "stage": "won"}); err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("bad ID: %v", err)
	}
}

func TestAdapterNeedsAURL(t *testing.T) {
	for _, u := range []string{"", "localhost:8082", "ftp://lead"} {
		if _, err := Adapter(u); err == nil {
			t.Errorf("Adapter(%q) succeeded", u)
		}
	}
}
