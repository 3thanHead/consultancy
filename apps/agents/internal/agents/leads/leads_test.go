package leads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/adk/model"
	"google.golang.org/genai"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
	"github.com/3thanHead/consultancy/apps/agents/internal/knowledge"
	"github.com/3thanHead/consultancy/apps/agents/internal/lead"
	"github.com/3thanHead/consultancy/apps/agents/internal/llm"
	"github.com/3thanHead/consultancy/apps/agents/internal/search"
	"github.com/3thanHead/consultancy/apps/agents/internal/webpage"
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

var testKnowledge = knowledge.Base{
	Docs:     []knowledge.Doc{{Name: "services.md", Text: "## Custom business apps\n\nFor scheduling on whiteboards."}},
	Services: []string{"Custom business apps", "Customer portals"},
}

func testFetcher() *webpage.Fetcher {
	return webpage.NewFetcher(webpage.FetcherConfig{UserAgent: "ConsultancyBot/0.1", Timeout: 2 * time.Second, AllowPrivate: true})
}

func newTestAgent(t *testing.T, m model.LLM, store lead.Store, limits Limits) (*Agent, *search.Static) {
	t.Helper()
	s := &search.Static{Result: search.Result{Answer: "Acme Plumbing (acme.test), Boise: plumbing and drain service."}}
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
		"quote": "We schedule our 12 crews on a whiteboard", "against_brief": "none",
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
	store := lead.NewMemoryStore()
	a, search := newTestAgent(t, m, store, Limits{})

	out := runAgent(t, a, `{"criteria": "trades businesses", "location": "Boise, ID", "max_leads": 3}`)

	if len(search.Queries()) != 1 || search.Queries()[0] != "plumbers in Boise" {
		t.Errorf("searches = %q", search.Queries())
	}
	if len(out.Leads) != 1 || len(store.Added()) != 1 {
		t.Fatalf("leads = %+v, added = %+v", out.Leads, store.Added())
	}
	l := out.Leads[0]
	if l.Outcome != outcomeAdded || l.LeadID != "lead-1" || l.Domain != "127.0.0.1" || l.Service != "Custom business apps" {
		t.Errorf("lead = %+v", l)
	}
	// Evidence keeps the pages on sites it read, not the ones it didn't.
	if len(l.Evidence) != 2 || !strings.HasSuffix(l.Evidence[1], "/about") {
		t.Errorf("evidence = %q", l.Evidence)
	}
	notes := store.Added()[0].Notes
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
	a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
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

func TestADirectoryIsntReadAndCostsNoPage(t *testing.T) {
	m := &scripted{steps: []step{call("read_website", map[string]any{"url": "https://www.yelp.com/biz/acme-plumbing-boise"})}}
	a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
	out := runAgent(t, a, `{}`)

	res := m.toolResults()
	if len(res) != 1 {
		t.Fatalf("tool results = %v", res)
	}
	if msg, _ := res[0]["error"].(string); !strings.Contains(msg, "yelp.com is a directory") || !strings.Contains(msg, "company a search found") {
		t.Errorf("error = %v", res[0])
	}
	if out.Usage.PagesRead != 0 {
		t.Errorf("pages read = %d, want 0", out.Usage.PagesRead)
	}
}

func TestContactDetailsNeverReachTheModel(t *testing.T) {
	srv := acme(t)
	m := &scripted{steps: []step{call("read_website", map[string]any{"url": srv.URL})}}
	a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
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
	store := lead.NewMemoryStore()
	a, _ := newTestAgent(t, m, store, Limits{})
	out := runAgent(t, a, `{}`)

	if len(out.Leads) != 0 || len(store.Added()) != 0 {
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
	a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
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
	a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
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
	store := lead.NewMemoryStore("127.0.0.1")
	a, _ := newTestAgent(t, m, store, Limits{})
	out := runAgent(t, a, `{}`)

	res := m.toolResults()
	if res[0]["already_a_lead"] != true || res[0]["text"] != nil {
		t.Errorf("read result = %v", res[0])
	}
	if len(out.Leads) != 0 || len(store.Added()) != 0 {
		t.Errorf("saved an existing lead: %+v", out.Leads)
	}
}

func TestDryRunSavesNothingAndLeavesTheLeadServiceAlone(t *testing.T) {
	srv := acme(t)
	m := &scripted{steps: []step{
		call("read_website", map[string]any{"url": srv.URL}),
		save(srv.URL, "Custom business apps"),
	}}
	store := lead.NewMemoryStore()
	a, _ := newTestAgent(t, m, store, Limits{})
	out := runAgent(t, a, `{"dry_run": true}`)

	if len(out.Leads) != 1 || out.Leads[0].Outcome != outcomeCandidate || out.Leads[0].LeadID != "" {
		t.Errorf("leads = %+v", out.Leads)
	}
	if store.Calls() != 0 {
		t.Errorf("dry run called the lead service %d times", store.Calls())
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
	store := lead.NewMemoryStore()
	a, _ := newTestAgent(t, m, store, Limits{})
	out := runAgent(t, a, `{"max_leads": 1}`)

	if len(out.Leads) != 1 || len(store.Added()) != 1 {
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
	for i := range 10 {
		steps = append(steps, call("search_web", map[string]any{"query": fmt.Sprintf("plumbers in town %d", i)}))
	}
	m := &scripted{steps: steps}
	a, search := newTestAgent(t, m, lead.NewMemoryStore(), Limits{ModelCalls: 4, Searches: 2, PagesRead: 1})
	out := runAgent(t, a, `{}`)

	if len(search.Queries()) != 2 {
		t.Errorf("searched %d times, want the 2 allowed", len(search.Queries()))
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

// picky is a Searcher that refuses a query without " in ", as OSM does.
type picky struct{ search.Static }

func (p *picky) Search(ctx context.Context, q string) (search.Result, error) {
	if !strings.Contains(q, " in ") {
		return search.Result{}, fmt.Errorf("%w: try \"dentists in Columbus\"", search.ErrQuery)
	}
	return p.Static.Search(ctx, q)
}

func TestARepeatedOrRefusedSearchIsntCounted(t *testing.T) {
	m := &scripted{steps: []step{
		call("search_web", map[string]any{"query": "dentist office Columbus"}),
		call("search_web", map[string]any{"query": "dentists in Columbus, Ohio"}),
		call("search_web", map[string]any{"query": "Dentists in  Columbus Ohio"}),
		call("search_web", map[string]any{"query": "dentists in Dublin, Ohio"}),
		say("Searched dentists in Columbus, Ohio; read 0 sites; saved 0 leads."),
	}}
	s := &picky{Static: search.Static{Result: search.Result{Answer: "Two dentists.", Sources: []search.Source{{Title: "a.test", URL: "https://a.test"}, {Title: "b.test", URL: "https://b.test"}}}}}
	a, err := New(Config{Model: m, Search: s, Fetch: testFetcher(), Leads: lead.NewMemoryStore(), Knowledge: testKnowledge, Limits: Limits{ModelCalls: 10, Searches: 2, PagesRead: 5}})
	if err != nil {
		t.Fatal(err)
	}
	out := runAgent(t, a, `{}`)

	res := m.toolResults()
	if err, _ := res[0]["error"].(string); !strings.Contains(err, `try "dentists in Columbus"`) {
		t.Errorf("refused search = %v", res[0])
	}
	if note, _ := res[1]["note"].(string); note != "found 2 companies" {
		t.Errorf("search note = %v", res[1])
	}
	if err, _ := res[2]["error"].(string); !strings.Contains(err, "already ran this search") {
		t.Errorf("repeated search = %v", res[2])
	}
	// The refused and repeated searches cost nothing, so the second real
	// one is within the limit of 2.
	if _, failed := res[3]["error"]; failed {
		t.Errorf("second search = %v", res[3])
	}
	if out.Usage.Searches != 2 || len(s.Queries()) != 2 {
		t.Errorf("usage = %+v, searched %q", out.Usage, s.Queries())
	}
}

func TestAPageReadHasANoteForStaff(t *testing.T) {
	srv := acme(t)
	m := &scripted{steps: []step{call("read_website", map[string]any{"url": srv.URL})}}
	a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
	runAgent(t, a, `{}`)
	if note, _ := m.toolResults()[0]["note"].(string); note != "read 127.0.0.1: online booking no" {
		t.Errorf("note = %q", note)
	}
}

// A model that ends with an empty reply partway through is asked once to
// carry on, naming the company it hasn't decided on.
func TestAnEmptyReplyIsAskedToCarryOn(t *testing.T) {
	srv := acme(t)
	m := &scripted{steps: []step{
		call("read_website", map[string]any{"url": srv.URL}),
		say(""),
		call("pass_company", map[string]any{"website": srv.URL, "reason": "No sign"}),
		say("Read 1 site; saved 0 leads."),
	}}
	a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
	out := runAgent(t, a, `{}`)

	if out.Summary != "Read 1 site; saved 0 leads." || out.Stopped != "" {
		t.Errorf("summary = %q, stopped = %q", out.Summary, out.Stopped)
	}
	if len(out.PassedOver) != 1 || out.PassedOver[0].Reason != "No sign" {
		t.Errorf("passed over = %+v", out.PassedOver)
	}
	// The nudge goes in the same session, after what the model already did.
	m.mu.Lock()
	last := m.reqs[2].Contents
	m.mu.Unlock()
	nudge := last[len(last)-1]
	if nudge.Role != genai.RoleUser || !strings.Contains(nudge.Parts[0].Text, "You read 127.0.0.1 but didn't decide") {
		t.Errorf("nudge = %+v", nudge.Parts[0])
	}
	if len(last) < 4 {
		t.Errorf("the nudge lost the run's history: %d contents", len(last))
	}
}

func TestEndingEmptyTwiceSaysWhyTheRunStopped(t *testing.T) {
	m := &scripted{steps: []step{say(""), say("")}}
	a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
	out := runAgent(t, a, `{}`)
	if len(m.reqs) != 2 || !strings.Contains(out.Stopped, "stopped without finishing") {
		t.Errorf("requests = %d, stopped = %q", len(m.reqs), out.Stopped)
	}
}

func TestDailyCapKeepsTheLeadsAlreadySaved(t *testing.T) {
	srv := acme(t)
	m := &scripted{
		steps: []step{
			call("read_website", map[string]any{"url": srv.URL}),
			save(srv.URL, "Custom business apps"),
		},
		err: llm.ErrDailyCap, errAt: 2,
	}
	a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
	out := runAgent(t, a, `{}`)

	if len(out.Leads) != 1 {
		t.Errorf("leads = %+v", out.Leads)
	}
	if out.Stopped != llm.ErrDailyCap.Error() {
		t.Errorf("stopped = %q", out.Stopped)
	}
}

func TestFakeModelFindsNothingAndSaysWhy(t *testing.T) {
	a, _ := newTestAgent(t, llm.Fake{}, lead.NewMemoryStore(), Limits{})
	out := runAgent(t, a, `{}`)
	if len(out.Leads) != 0 || out.Summary != llm.FakeNoTools {
		t.Errorf("out = %+v", out)
	}
}

func TestRunRefusesBadInput(t *testing.T) {
	a, _ := newTestAgent(t, llm.Fake{}, lead.NewMemoryStore(), Limits{})
	for name, input := range map[string]string{
		"unknown field":     `{"companys": []}`,
		"too many leads":    `{"max_leads": 11}`,
		"negative leads":    `{"max_leads": -1}`,
		"unknown thinking":  `{"thinking": "lots"}`,
		"unknown service":   `{"services": ["Plumbing"]}`,
		"empty industry":    `{"industries": [" "]}`,
		"long criteria":     `{"criteria": "` + strings.Repeat("x", maxCriteriaLen+1) + `"}`,
		"company no site":   `{"companies": [{"name": "Acme"}]}`,
		"company bad site":  `{"companies": [{"name": "Acme", "website": "ftp://acme.test"}]}`,
		"too many industry": `{"industries": ["a","b","c","d","e","f","g","h","i","j","k"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := a.Run(context.Background(), json.RawMessage(input))
			var ie *agentkit.InputError
			if !errors.As(err, &ie) {
				t.Errorf("err = %v, want an InputError", err)
			}
		})
	}
}

func TestThinkingReachesTheModel(t *testing.T) {
	for input, want := range map[string]*genai.ThinkingConfig{
		`{}`:                   {ThinkingBudget: genai.Ptr[int32](0)},
		`{"thinking": "off"}`:  {ThinkingBudget: genai.Ptr[int32](0)},
		`{"thinking": "high"}`: {ThinkingLevel: genai.ThinkingLevelHigh},
	} {
		m := &scripted{}
		a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
		runAgent(t, a, input)
		if got := m.reqs[0].Config.ThinkingConfig; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: thinking = %+v, want %+v", input, got, want)
		}
	}
}

func TestNewNeedsServices(t *testing.T) {
	_, err := New(Config{Model: llm.Fake{}, Search: &search.Static{}, Fetch: testFetcher(), Leads: lead.NewMemoryStore()})
	if err == nil {
		t.Error("built a leads agent with no services")
	}
}

func TestBrief(t *testing.T) {
	const last = "\n\nSave only the companies that pass the three questions in step 3. Fewer\nleads, or none, is better than a wrong one."
	got, err := prompts.Render("brief.md", Input{
		MaxLeads: 3, Criteria: "trades", Location: "Boise", Industries: []string{"HVAC", "plumbing"},
		Services: []string{"Customer portals"}, Companies: []Company{{Name: "Acme", Website: "acme.test"}},
	})
	want := "Find up to 3 new leads.\nWho to look for: trades\nWhere: Boise\nIndustries: HVAC; plumbing\n" +
		"Only for these services: Customer portals\nCheck these companies first:\n- Acme (acme.test)" + last
	if err != nil || got != want {
		t.Errorf("brief =\n%s\nwant\n%s (%v)", got, want, err)
	}
	got, _ = prompts.Render("brief.md", Input{MaxLeads: 5})
	if got != "Find up to 5 new leads.\nNo other brief: find the businesses that fit services.md best."+last {
		t.Errorf("empty brief = %q", got)
	}
}

func TestSaveNeedsAQuoteAndNothingAgainstTheBrief(t *testing.T) {
	srv := acme(t)
	try := func(quote, against string) step {
		s := save(srv.URL, "Custom business apps")
		s.args["quote"], s.args["against_brief"] = quote, against
		return s
	}
	m := &scripted{steps: []step{
		call("read_website", map[string]any{"url": srv.URL}),
		try("Our crews use spreadsheets", "none"),
		try("", "none"),
		try("!?", "none"),
		try("We schedule our 12 crews on a whiteboard", "It has online booking"),
		try("we schedule  our 12 crews, on a WHITEBOARD", "None."),
		say("done"),
	}}
	a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
	out := runAgent(t, a, `{}`)
	if len(out.Leads) != 1 || out.Leads[0].Quote != "we schedule  our 12 crews, on a WHITEBOARD" {
		t.Fatalf("leads = %+v", out.Leads)
	}
	var errs []string
	for _, r := range m.toolResults() {
		if e, ok := r["error"]; ok {
			errs = append(errs, fmt.Sprint(e))
		}
	}
	want := []string{"isn't on the pages you read", "isn't on the pages you read", "isn't on the pages you read", "goes against the brief (It has online booking)"}
	if len(errs) != len(want) {
		t.Fatalf("errors = %q", errs)
	}
	for i, w := range want {
		if !strings.Contains(errs[i], w) {
			t.Errorf("error %d = %q, want %q", i, errs[i], w)
		}
	}
}

func TestAPageIsReadOnce(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			http.NotFound(w, r)
		case "/blocked":
			hits.Add(1)
			http.Error(w, "no", http.StatusForbidden)
		default:
			hits.Add(1)
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<p>Plumbers.</p><button>Book An Appointment</button>`))
		}
	}))
	t.Cleanup(srv.Close)
	read := func(path string) step { return call("read_website", map[string]any{"url": srv.URL + path}) }
	m := &scripted{steps: []step{read("/"), read("/"), read("/blocked"), read("/blocked"), say("done")}}
	a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
	out := runAgent(t, a, `{"dry_run": true}`)
	res := m.toolResults()
	if len(res) < 4 || hits.Load() != 2 || out.Usage.PagesRead != 2 {
		t.Fatalf("results = %v, hits = %d, usage = %+v", res, hits.Load(), out.Usage)
	}
	if got := fmt.Sprint(res[0]["online_booking"]); got != `YES, customers can book online: button "Book An Appointment"` {
		t.Errorf("online_booking = %q", got)
	}
	for i, want := range map[int]string{1: "already read", 2: "403", 3: "already failed"} {
		if got := fmt.Sprint(res[i]["error"]); !strings.Contains(got, want) {
			t.Errorf("result %d = %q, want %q", i, got, want)
		}
	}
}

// loopbackSite serves page with status on its own loopback address, so each
// site is its own company. It skips the test where there is one address.
func loopbackSite(t *testing.T, ip string, status int, page string) string {
	t.Helper()
	l, err := net.Listen("tcp", ip+":0")
	if err != nil {
		t.Skipf("needs more than one loopback address: %v", err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(page))
	}))
	_ = srv.Listener.Close()
	srv.Listener = l
	srv.Start()
	t.Cleanup(srv.Close)
	return srv.URL
}

// TestPassAndReadInOneCall: a model often decides in its thinking, then only
// calls read_website for the next company. pass_reason passes the company
// waiting for a decision and reads the next page, in one call (#570).
func TestPassAndReadInOneCall(t *testing.T) {
	read := func(url, passReason string) step {
		args := map[string]any{"url": url}
		if passReason != "" {
			args["pass_reason"] = passReason
		}
		return call("read_website", args)
	}
	rentals := loopbackSite(t, "127.0.0.3", http.StatusOK, "<p>We rent heaters.</p>")
	blocked := loopbackSite(t, "127.0.0.2", http.StatusForbidden, "")
	plumbers := loopbackSite(t, "127.0.0.4", http.StatusOK, "<p>We schedule our 12 crews on a whiteboard.</p>")
	last := loopbackSite(t, "127.0.0.5", http.StatusOK, "<p>Plumbers.</p>")
	m := &scripted{steps: []step{
		read(rentals, "nothing to pass"),        // 0: nothing waits, so it's ignored
		read(plumbers, ""),                      // 1: refused, and says how to pass
		read(blocked, "Rents equipment"),        // 2: passes rentals, though the read fails
		read(plumbers, ""),                      // 3: nothing waits now
		read(plumbers+"/about", "its own page"), // 4: the waiting company's own page: no pass
		read(last, "No sign of a need"),         // 5: passes the plumbers and reads the next
		say("Searched nothing."),
	}}
	a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
	out := runAgent(t, a, `{}`)

	res := m.toolResults()
	if len(res) != 6 {
		t.Fatalf("tool results = %v", res)
	}
	if res[0]["passed"] != nil || res[0]["error"] != nil {
		t.Errorf("result 0 = %v, want a read that passed nothing", res[0])
	}
	if got := fmt.Sprint(res[1]["error"]); !strings.Contains(got, "decide on 127.0.0.3 first") || !strings.Contains(got, "pass_reason") {
		t.Errorf("result 1 = %v, want the decide-first error naming pass_reason", res[1])
	}
	if got := fmt.Sprint(res[2]["error"]); !strings.Contains(got, "passed 127.0.0.3, but") || !strings.Contains(got, "403") {
		t.Errorf("result 2 = %v, want the pass and the failed read", res[2])
	}
	if res[3]["error"] != nil || res[3]["passed"] != nil {
		t.Errorf("result 3 = %v, want a plain read", res[3])
	}
	if res[4]["error"] != nil || res[4]["passed"] != nil {
		t.Errorf("result 4 = %v, want the about page read without a pass", res[4])
	}
	if res[5]["passed"] != "127.0.0.4" || !strings.Contains(fmt.Sprint(res[5]["note"]), "passed 127.0.0.4; read 127.0.0.5") {
		t.Errorf("result 5 = %v, want the pass and the read", res[5])
	}

	var got []string
	for _, p := range out.PassedOver {
		got = append(got, p.domain+": "+p.Reason)
	}
	want := []string{
		"127.0.0.3: Rents equipment",
		"127.0.0.2: Couldn't read it: the page answered 403",
		"127.0.0.4: No sign of a need",
		"127.0.0.5: " + undecided,
	}
	if !slices.Equal(got, want) {
		t.Errorf("passed over:\n got %q\nwant %q", got, want)
	}
	if out.Usage.PagesRead != 5 {
		t.Errorf("pages read = %d, want 5", out.Usage.PagesRead)
	}
}

func TestEachCompanyNeedsADecision(t *testing.T) {
	site := func(ip string, status int, page string) string { return loopbackSite(t, ip, status, page) }
	read := func(url string) step { return call("read_website", map[string]any{"url": url}) }
	pass := func(url, reason string) step {
		return call("pass_company", map[string]any{"website": url, "reason": reason})
	}
	blocked := site("127.0.0.2", http.StatusForbidden, "")
	rentals := site("127.0.0.3", http.StatusOK, "<p>We rent heaters.</p>")
	booking := site("127.0.0.4", http.StatusOK, "<p>We schedule our 12 crews on a whiteboard.</p>")
	last := site("127.0.0.5", http.StatusOK, "<p>Plumbers.</p>")
	acmeSite := acme(t).URL

	against := save(booking, "Custom business apps")
	against.args["against_brief"] = "It has online booking"
	m := &scripted{steps: []step{
		pass(rentals, "too early"), // not read yet
		read(blocked),              // fails: nothing to decide
		read(rentals),
		read(booking), // refused: rentals has no decision
		pass(rentals, " "),
		pass(rentals, "Rents equipment"),
		read(booking),
		against, // refused, which is the decision
		read(acmeSite),
		pass(acmeSite, "Unclear"),
		read(acmeSite + "/about"),
		save(acmeSite, "Custom business apps"), // changed its mind
		read(last),
		say("Searched nothing."),
	}}
	a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
	out := runAgent(t, a, `{}`)

	res := m.toolResults()
	for i, want := range map[int]string{0: "haven't read", 1: "403", 3: "decide on 127.0.0.3 first", 4: "give the reason", 7: "goes against the brief"} {
		if got := fmt.Sprint(res[i]["error"]); !strings.Contains(got, want) {
			t.Errorf("result %d = %v, want %q", i, res[i], want)
		}
	}
	if len(out.Leads) != 1 || out.Leads[0].Name != "Acme Plumbing" {
		t.Errorf("leads = %+v", out.Leads)
	}
	var got []string
	for _, p := range out.PassedOver {
		got = append(got, p.domain+": "+p.Reason)
	}
	want := []string{
		"127.0.0.2: Couldn't read it: the page answered 403",
		"127.0.0.3: Rents equipment",
		"127.0.0.4: It has online booking",
		"127.0.0.5: " + undecided,
	}
	if !slices.Equal(got, want) {
		t.Errorf("passed over = %q\nwant %q", got, want)
	}
}

func TestSaveAsksOnceAboutOnlineBooking(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<p>We schedule our 12 crews on a whiteboard.</p><a href="/b">Book Online</a><a href="/s">Schedule Service</a>`))
	}))
	t.Cleanup(srv.Close)
	again := save(srv.URL, "Custom business apps")
	m := &scripted{steps: []step{call("read_website", map[string]any{"url": srv.URL}), again, again, say("done")}}
	a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
	out := runAgent(t, a, `{}`)
	if got := fmt.Sprint(m.toolResults()[1]["error"]); !strings.Contains(got, `its site has online booking (button "Book Online", button "Schedule Service")`) {
		t.Errorf("first save = %q", got)
	}
	if len(out.Leads) != 1 || len(out.PassedOver) != 0 {
		t.Errorf("out = %+v", out)
	}
}

// A company's address can redirect to another domain. A decision that names
// either one settles it.
func TestDecisionAfterARedirect(t *testing.T) {
	target := acme(t).URL // on 127.0.0.1
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, target, http.StatusMovedPermanently)
	}))
	t.Cleanup(srv.Close)
	old := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	for name, decide := range map[string]step{
		"saved":       save(old, "Custom business apps"),
		"saved, new":  save(target, "Custom business apps"),
		"passed":      call("pass_company", map[string]any{"website": old, "reason": "No"}),
		"passed, new": call("pass_company", map[string]any{"website": target, "reason": "No"}),
	} {
		m := &scripted{steps: []step{call("read_website", map[string]any{"url": old}), decide, say("done")}}
		a, _ := newTestAgent(t, m, lead.NewMemoryStore(), Limits{})
		out := runAgent(t, a, `{}`)
		leads, passed := 1, 0
		if strings.HasPrefix(name, "passed") {
			leads, passed = 0, 1
		}
		if len(out.Leads) != leads || len(out.PassedOver) != passed || (passed == 1 && out.PassedOver[0].Reason != "No") {
			t.Errorf("%s: leads = %+v, passed over = %+v", name, out.Leads, out.PassedOver)
		}
	}
}

func TestInfoDescribesTheInput(t *testing.T) {
	a, _ := newTestAgent(t, &scripted{}, lead.NewMemoryStore(), Limits{})
	in := a.Info().Input
	if in == nil || len(in.Required) != 0 {
		t.Fatalf("input = %+v, want a schema with every field optional", in)
	}
	p := in.Properties
	if got := p["services"].Items.Enum; len(got) != 2 || got[0] != "Custom business apps" {
		t.Errorf("services enum = %v, want the services from the docs", got)
	}
	if got := p["thinking"].Enum; len(got) != 4 {
		t.Errorf("thinking enum = %v, want off, low, medium and high", got)
	}
	if p["max_leads"].Minimum == nil || *p["max_leads"].Maximum != maxLeads {
		t.Errorf("max_leads = %+v, want 1 to %d", p["max_leads"], maxLeads)
	}
	for name, want := range map[string]bool{"criteria": false, "location": false, "max_leads": false, "industries": true, "services": true, "companies": true, "dry_run": true, "thinking": true} {
		if got := p[name].Extra["x-advanced"] == true; got != want {
			t.Errorf("%s: advanced = %v, want %v", name, got, want)
		}
	}
	if c := p["companies"].Items; len(c.Required) != 2 || c.Properties["website"].Description == "" {
		t.Errorf("companies items = %+v, want name and website, described", c)
	}
}
