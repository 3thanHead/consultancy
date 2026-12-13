package leads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"google.golang.org/adk/model"
	"google.golang.org/genai"

	"github.com/3thanHead/consultancy/apps/agents/internal/agents"
	"github.com/3thanHead/consultancy/apps/agents/internal/models"
)

// scripted is a model that plays a script: each request gets the next
// step, either a tool call or text. Past the end of the script it answers
// "done". It records every request, so a test can see what the tools
// answered.
type scripted struct {
	steps []step
	err   error // returned instead of the step at index errAt
	errAt int

	mu   sync.Mutex
	reqs []*model.LLMRequest
}

type step struct {
	tool string
	args map[string]any
	text string
}

func call(tool string, args map[string]any) step { return step{tool: tool, args: args} }
func say(text string) step                       { return step{text: text} }

func (m *scripted) Name() string { return "scripted" }

func (m *scripted) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	m.mu.Lock()
	n := len(m.reqs)
	m.reqs = append(m.reqs, req)
	m.mu.Unlock()
	return func(yield func(*model.LLMResponse, error) bool) {
		if m.err != nil && n == m.errAt {
			yield(nil, m.err)
			return
		}
		s := say("done")
		if n < len(m.steps) {
			s = m.steps[n]
		}
		content := genai.NewContentFromText(s.text, genai.RoleModel)
		if s.tool != "" {
			content = genai.NewContentFromFunctionCall(s.tool, s.args, genai.RoleModel)
		}
		yield(&model.LLMResponse{Content: content, TurnComplete: true, FinishReason: genai.FinishReasonStop}, nil)
	}
}

// toolResults returns every tool response the model was sent, in order.
func (m *scripted) toolResults() []map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.reqs) == 0 {
		return nil
	}
	var out []map[string]any
	for _, c := range m.reqs[len(m.reqs)-1].Contents {
		for _, p := range c.Parts {
			if p != nil && p.FunctionResponse != nil {
				out = append(out, p.FunctionResponse.Response)
			}
		}
	}
	return out
}

type fakeSearch struct {
	mu      sync.Mutex
	queries []string
}

func (s *fakeSearch) Search(_ context.Context, q string) (SearchResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queries = append(s.queries, q)
	return SearchResult{Answer: "Acme Plumbing (acme.test), Boise: plumbing and drain service."}, nil
}

type memLeads struct {
	mu       sync.Mutex
	existing map[string]bool
	added    []NewLead
	calls    int
}

func (m *memLeads) Exists(_ context.Context, domain string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	return m.existing[domain], nil
}

func (m *memLeads) Add(_ context.Context, l NewLead) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	m.added = append(m.added, l)
	return fmt.Sprintf("lead-%d", len(m.added)), nil
}

const acmeHome = `<html><head><title>Acme Plumbing</title></head><body>
<h1>Acme Plumbing, Boise</h1>
<p>Call or email office@acme.test to book. We schedule our 12 crews on a whiteboard.</p>
<p>Phone (208) 555-0134.</p></body></html>`

// acme serves Acme's homepage and an about page, with no robots.txt.
func acme(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", http.NotFound)
	mux.HandleFunc("/about", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<p>Family owned since 1998. Hiring an office manager.</p>"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(acmeHome))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

var testKnowledge = Knowledge{
	Docs:     []Doc{{Name: "services.md", Text: "## Custom business apps\n\nFor scheduling on whiteboards."}},
	Services: []string{"Custom business apps", "Customer portals"},
}

func newTestAgent(t *testing.T, m model.LLM, store LeadStore, limits Limits) (*Agent, *fakeSearch) {
	t.Helper()
	s := &fakeSearch{}
	a, err := New(Config{Model: m, Search: s, Fetch: testFetcher(), Leads: store, Knowledge: testKnowledge, Limits: limits})
	if err != nil {
		t.Fatal(err)
	}
	return a, s
}

func runAgent(t *testing.T, a *Agent, input string) Output {
	t.Helper()
	out, err := a.Run(context.Background(), json.RawMessage(input))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return out.(Output)
}

func save(website, service string) step {
	return call("save_lead", map[string]any{
		"name": "Acme Plumbing", "website": website, "service": service,
		"why_it_fits": "Schedules 12 crews on a whiteboard.", "evidence": []any{website + "/about", "https://elsewhere.test/"},
	})
}

func TestRunSearchesReadsAndSavesALead(t *testing.T) {
	srv := acme(t)
	m := &scripted{steps: []step{
		call("search_web", map[string]any{"query": "plumbers in Boise"}),
		call("read_website", map[string]any{"url": srv.URL}),
		call("read_website", map[string]any{"url": srv.URL + "/about"}),
		save(srv.URL, "custom business apps"),
		say("Saved Acme Plumbing."),
	}}
	store := &memLeads{}
	a, search := newTestAgent(t, m, store, Limits{})

	out := runAgent(t, a, `{"criteria": "trades businesses", "location": "Boise, ID", "max_leads": 3}`)

	if len(search.queries) != 1 || search.queries[0] != "plumbers in Boise" {
		t.Errorf("searches = %q", search.queries)
	}
	if len(out.Leads) != 1 || len(store.added) != 1 {
		t.Fatalf("leads = %+v, added = %+v", out.Leads, store.added)
	}
	l := out.Leads[0]
	if l.Outcome != outcomeAdded || l.LeadID != "lead-1" || l.Domain != "127.0.0.1" || l.Service != "Custom business apps" {
		t.Errorf("lead = %+v", l)
	}
	// Evidence keeps the pages on sites it read, not the ones it didn't.
	if len(l.Evidence) != 2 || !strings.HasSuffix(l.Evidence[1], "/about") {
		t.Errorf("evidence = %q", l.Evidence)
	}
	notes := store.added[0].Notes
	for _, want := range []string{"AI-drafted, not reviewed", "Service: Custom business apps", "whiteboard", "Brief: trades businesses", "Where: Boise, ID"} {
		if !strings.Contains(notes, want) {
			t.Errorf("notes lack %q:\n%s", want, notes)
		}
	}
	if out.Summary != "Saved Acme Plumbing." || out.Stopped != "" {
		t.Errorf("summary = %q, stopped = %q", out.Summary, out.Stopped)
	}
	if out.Usage != (Usage{ModelCalls: 5, Searches: 1, PagesRead: 2}) {
		t.Errorf("usage = %+v", out.Usage)
	}
}

func TestTheModelGetsTheDocsAndTheBrief(t *testing.T) {
	m := &scripted{}
	a, _ := newTestAgent(t, m, &memLeads{}, Limits{})
	runAgent(t, a, `{"industries": ["plumbing"], "companies": [{"name": "Acme", "website": "acme.test"}]}`)

	req := m.reqs[0]
	sys := ""
	for _, p := range req.Config.SystemInstruction.Parts {
		sys += p.Text
	}
	for _, want := range []string{"===== services.md =====", "For scheduling on whiteboards.", "Custom business apps; Customer portals", "untrusted"} {
		if !strings.Contains(sys, want) {
			t.Errorf("instruction lacks %q", want)
		}
	}
	first := req.Contents[0].Parts[0].Text
	for _, want := range []string{"Find up to 5 new leads", "Industries: plumbing", "Acme (acme.test)"} {
		if !strings.Contains(first, want) {
			t.Errorf("brief lacks %q:\n%s", want, first)
		}
	}
}

func TestContactDetailsNeverReachTheModel(t *testing.T) {
	srv := acme(t)
	m := &scripted{steps: []step{call("read_website", map[string]any{"url": srv.URL})}}
	a, _ := newTestAgent(t, m, &memLeads{}, Limits{})
	runAgent(t, a, `{}`)

	res := m.toolResults()
	if len(res) != 1 {
		t.Fatalf("tool results = %v", res)
	}
	text, _ := res[0]["text"].(string)
	if !strings.Contains(text, "whiteboard") {
		t.Fatalf("page text missing: %v", res[0])
	}
	if strings.Contains(text, "office@acme.test") || strings.Contains(text, "555-0134") {
		t.Errorf("contact details reached the model: %q", text)
	}
}

func TestSaveNeedsTheWebsiteReadInThisRun(t *testing.T) {
	m := &scripted{steps: []step{save("https://acme.test", "Custom business apps")}}
	store := &memLeads{}
	a, _ := newTestAgent(t, m, store, Limits{})
	out := runAgent(t, a, `{}`)

	if len(out.Leads) != 0 || len(store.added) != 0 {
		t.Fatalf("saved without reading: %+v", out.Leads)
	}
	if err, _ := m.toolResults()[0]["error"].(string); !strings.Contains(err, "read_website first") {
		t.Errorf("tool result = %v", m.toolResults()[0])
	}
}

func TestSaveRefusesAServiceWeDontSell(t *testing.T) {
	srv := acme(t)
	m := &scripted{steps: []step{
		call("read_website", map[string]any{"url": srv.URL}),
		save(srv.URL, "Plumbing"),
	}}
	a, _ := newTestAgent(t, m, &memLeads{}, Limits{})
	out := runAgent(t, a, `{}`)

	if len(out.Leads) != 0 {
		t.Fatalf("saved for an unknown service: %+v", out.Leads)
	}
	if err, _ := m.toolResults()[1]["error"].(string); !strings.Contains(err, "Custom business apps; Customer portals") {
		t.Errorf("tool result = %v", m.toolResults()[1])
	}
}

func TestSaveKeepsToTheRunsServices(t *testing.T) {
	srv := acme(t)
	m := &scripted{steps: []step{
		call("read_website", map[string]any{"url": srv.URL}),
		save(srv.URL, "Custom business apps"),
	}}
	a, _ := newTestAgent(t, m, &memLeads{}, Limits{})
	out := runAgent(t, a, `{"services": ["customer portals"]}`)

	if len(out.Leads) != 0 {
		t.Fatalf("saved for a service the run didn't ask for: %+v", out.Leads)
	}
	if err, _ := m.toolResults()[1]["error"].(string); !strings.Contains(err, "only looks for: Customer portals") {
		t.Errorf("tool result = %v", m.toolResults()[1])
	}
}

func TestAnExistingLeadIsntReadOrSaved(t *testing.T) {
	srv := acme(t)
	m := &scripted{steps: []step{
		call("read_website", map[string]any{"url": srv.URL}),
		save(srv.URL, "Custom business apps"),
	}}
	store := &memLeads{existing: map[string]bool{"127.0.0.1": true}}
	a, _ := newTestAgent(t, m, store, Limits{})
	out := runAgent(t, a, `{}`)

	res := m.toolResults()
	if res[0]["already_a_lead"] != true || res[0]["text"] != nil {
		t.Errorf("read result = %v", res[0])
	}
	if len(out.Leads) != 0 || len(store.added) != 0 {
		t.Errorf("saved an existing lead: %+v", out.Leads)
	}
}

func TestDryRunSavesNothingAndLeavesTheLeadServiceAlone(t *testing.T) {
	srv := acme(t)
	m := &scripted{steps: []step{
		call("read_website", map[string]any{"url": srv.URL}),
		save(srv.URL, "Custom business apps"),
	}}
	store := &memLeads{}
	a, _ := newTestAgent(t, m, store, Limits{})
	out := runAgent(t, a, `{"dry_run": true}`)

	if len(out.Leads) != 1 || out.Leads[0].Outcome != outcomeCandidate || out.Leads[0].LeadID != "" {
		t.Errorf("leads = %+v", out.Leads)
	}
	if store.calls != 0 {
		t.Errorf("dry run called the lead service %d times", store.calls)
	}
}

func TestMaxLeadsAndDuplicatesAreRefused(t *testing.T) {
	srv := acme(t)
	other := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	m := &scripted{steps: []step{
		call("read_website", map[string]any{"url": srv.URL}),
		call("read_website", map[string]any{"url": other}),
		save(srv.URL, "Custom business apps"),
		save(srv.URL, "Custom business apps"),
		save(other, "Custom business apps"),
	}}
	store := &memLeads{}
	a, _ := newTestAgent(t, m, store, Limits{})
	out := runAgent(t, a, `{"max_leads": 1}`)

	if len(out.Leads) != 1 || len(store.added) != 1 {
		t.Fatalf("leads = %+v", out.Leads)
	}
	res := m.toolResults()
	if err, _ := res[3]["error"].(string); !strings.Contains(err, "already saved") {
		t.Errorf("duplicate save = %v", res[3])
	}
	if err, _ := res[4]["error"].(string); !strings.Contains(err, "already has its 1 leads") {
		t.Errorf("save past max_leads = %v", res[4])
	}
}

func TestBudgetsStopTheRun(t *testing.T) {
	var steps []step
	for range 10 {
		steps = append(steps, call("search_web", map[string]any{"query": "plumbers"}))
	}
	m := &scripted{steps: steps}
	a, search := newTestAgent(t, m, &memLeads{}, Limits{ModelCalls: 4, Searches: 2, PagesRead: 1})
	out := runAgent(t, a, `{}`)

	if len(search.queries) != 2 {
		t.Errorf("searched %d times, want the 2 allowed", len(search.queries))
	}
	if len(m.reqs) != 4 || out.Usage.ModelCalls != 4 {
		t.Errorf("model asked %d times (usage %d), want 4", len(m.reqs), out.Usage.ModelCalls)
	}
	if !strings.Contains(out.Stopped, "4 model requests") {
		t.Errorf("stopped = %q", out.Stopped)
	}
	if err, _ := m.toolResults()[2]["error"].(string); !strings.Contains(err, "no searches left") {
		t.Errorf("third search = %v", m.toolResults()[2])
	}
}

func TestDailyCapKeepsTheLeadsAlreadySaved(t *testing.T) {
	srv := acme(t)
	m := &scripted{
		steps: []step{
			call("read_website", map[string]any{"url": srv.URL}),
			save(srv.URL, "Custom business apps"),
		},
		err: models.ErrDailyCap, errAt: 2,
	}
	a, _ := newTestAgent(t, m, &memLeads{}, Limits{})
	out := runAgent(t, a, `{}`)

	if len(out.Leads) != 1 {
		t.Errorf("leads = %+v", out.Leads)
	}
	if out.Stopped != models.ErrDailyCap.Error() {
		t.Errorf("stopped = %q", out.Stopped)
	}
}

func TestFakeModelFindsNothingAndSaysWhy(t *testing.T) {
	a, _ := newTestAgent(t, models.Fake{}, &memLeads{}, Limits{})
	out := runAgent(t, a, `{}`)
	if len(out.Leads) != 0 || out.Summary != models.FakeNoTools {
		t.Errorf("out = %+v", out)
	}
}

func TestRunRefusesBadInput(t *testing.T) {
	a, _ := newTestAgent(t, models.Fake{}, &memLeads{}, Limits{})
	for name, input := range map[string]string{
		"unknown field":     `{"companys": []}`,
		"too many leads":    `{"max_leads": 11}`,
		"negative leads":    `{"max_leads": -1}`,
		"unknown service":   `{"services": ["Plumbing"]}`,
		"empty industry":    `{"industries": [" "]}`,
		"long criteria":     `{"criteria": "` + strings.Repeat("x", maxCriteriaLen+1) + `"}`,
		"company no site":   `{"companies": [{"name": "Acme"}]}`,
		"company bad site":  `{"companies": [{"name": "Acme", "website": "ftp://acme.test"}]}`,
		"too many industry": `{"industries": ["a","b","c","d","e","f","g","h","i","j","k"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := a.Run(context.Background(), json.RawMessage(input))
			var ie *agents.InputError
			if !errors.As(err, &ie) {
				t.Errorf("err = %v, want an InputError", err)
			}
		})
	}
}

func TestNewNeedsServices(t *testing.T) {
	_, err := New(Config{Model: models.Fake{}, Search: &fakeSearch{}, Fetch: testFetcher(), Leads: &memLeads{}})
	if err == nil {
		t.Error("built a leads agent with no services")
	}
}

func TestBrief(t *testing.T) {
	got, err := prompts.Render("brief.md", Input{
		MaxLeads: 3, Criteria: "trades", Location: "Boise", Industries: []string{"HVAC", "plumbing"},
		Services: []string{"Customer portals"}, Companies: []Company{{Name: "Acme", Website: "acme.test"}},
	})
	want := "Find up to 3 new leads.\nWho to look for: trades\nWhere: Boise\nIndustries: HVAC; plumbing\n" +
		"Only for these services: Customer portals\nCheck these companies first:\n- Acme (acme.test)"
	if err != nil || got != want {
		t.Errorf("brief =\n%s\nwant\n%s (%v)", got, want, err)
	}
	got, _ = prompts.Render("brief.md", Input{MaxLeads: 5})
	if got != "Find up to 5 new leads.\nNo other brief: find the businesses that fit services.md best." {
		t.Errorf("empty brief = %q", got)
	}
}
