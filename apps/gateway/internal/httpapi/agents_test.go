package httpapi

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOnlyStaffReachTheAgents(t *testing.T) {
	h, got := staffRouter(t, "off")
	for _, req := range [][2]string{{"GET", "/api/v1/agents"}, {"POST", "/api/v1/agents/hello/runs"}} {
		if rec := send(h, req[0], req[1]); rec.Code != 403 {
			t.Errorf("%s %s = %d, want 403", req[0], req[1], rec.Code)
		}
	}
	if len(*got) != 0 {
		t.Errorf("%d requests reached the agents service", len(*got))
	}

	h, got = staffRouter(t, "local")
	if rec := send(h, "POST", "/api/v1/agents/hello/runs?stream=events"); rec.Code != 200 {
		t.Fatalf("staff run = %d %s", rec.Code, rec.Body)
	}
	if r := (*got)[0]; r.URL.Path != "/v1/agents/hello/runs" || r.URL.RawQuery != "stream=events" || r.Header.Get(StaffHeader) != "ana@example.com" {
		t.Errorf("upstream got %s?%s as %q", r.URL.Path, r.URL.RawQuery, r.Header.Get(StaffHeader))
	}
}

// A run's events reach the browser as the agents service writes them, not
// when the run ends.
func TestAgentRunsStreamThroughTheGateway(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte(`{"type":"answer","text":"Hel"}` + "\n"))
		w.(http.Flusher).Flush()
		<-release
		_, _ = w.Write([]byte(`{"type":"output","output":{}}` + "\n"))
	}))
	t.Cleanup(upstream.Close)
	auth, _ := NewStaffAuth("local", "ana@example.com", false)
	router, err := NewRouter(Upstreams{Workflows: upstream.URL, Lead: upstream.URL, Agents: upstream.URL, Intake: upstream.URL}, nil, auth, Edge{})
	if err != nil {
		t.Fatal(err)
	}
	gw := httptest.NewServer(router)
	t.Cleanup(gw.Close)

	res, err := http.Post(gw.URL+"/api/v1/agents/hello/runs?stream=events", "application/json", strings.NewReader(`{"message":"hi"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	first := make(chan string, 1)
	go func() {
		lines.Scan()
		first <- lines.Text()
	}()
	select {
	case line := <-first:
		if line != `{"type":"answer","text":"Hel"}` {
			t.Errorf("first line = %q", line)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the first event didn't arrive before the run ended")
	}
	close(release)
	if !lines.Scan() || !strings.Contains(lines.Text(), `"output"`) {
		t.Errorf("last line = %q (%v)", lines.Text(), lines.Err())
	}
}
