package leads

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/functiontool"
	"google.golang.org/genai"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
	"github.com/3thanHead/consultancy/apps/agents/internal/knowledge"
	"github.com/3thanHead/consultancy/apps/agents/internal/lead"
	"github.com/3thanHead/consultancy/apps/agents/internal/search"
	"github.com/3thanHead/consultancy/apps/agents/internal/web"
)

// The leads harness: the three tools the model may call in one run, and the
// rules on them, checked in code (see agentkit's harness.go for why).

// Limits bound one run.
type Limits struct {
	// ModelCalls caps the agent's own model requests (an
	// agentkit.ModelBudget). Each search is one more request, capped by
	// Searches.
	ModelCalls int
	Searches   int
	PagesRead  int
}

// DefaultLimits keep a run to about 35 model requests: under 4 minutes at
// the default 10 requests a minute, and 11 runs a day under the default
// daily cap of 400.
var DefaultLimits = Limits{ModelCalls: 30, Searches: 5, PagesRead: 25}

const (
	maxWhyLen      = 1000
	maxQueryLen    = 300
	maxEvidence    = 5
	maxPageForTool = 6000 // runes of page text the model gets per page
)

// run is one run's state. Tools may be called in parallel, so it's locked.
type run struct {
	in     Input
	know   knowledge.Base
	limits Limits
	search search.Searcher
	fetch  *web.Fetcher
	store  lead.Store
	budget *agentkit.ModelBudget

	mu       sync.Mutex
	read     map[string]string // domain → first page read on it
	existing map[string]bool   // domains already in the lead service
	saved    map[string]bool
	leads    []Lead
	usage    Usage
	stopped  string
}

func newRun(in Input, a *Agent) *run {
	return &run{
		in: in, know: a.know, limits: a.limits, search: a.search, fetch: a.fetch, store: a.leads,
		read: map[string]string{}, existing: map[string]bool{}, saved: map[string]bool{},
		budget: agentkit.NewModelBudget(a.limits.ModelCalls),
	}
}

// agent builds this run's ADK agent: the model, its instruction and the
// harness's tools.
func (r *run) agent(m model.LLM, instruction string) (agent.Agent, error) {
	desc := map[string]string{}
	for _, name := range []string{"search_web", "read_website", "save_lead"} {
		d, err := prompts.Text("tools/" + name + ".md")
		if err != nil {
			return nil, err
		}
		desc[name] = d
	}
	search, err := functiontool.New(functiontool.Config{
		Name:        "search_web",
		Description: desc["search_web"],
	}, r.searchWeb)
	if err != nil {
		return nil, err
	}
	read, err := functiontool.New(functiontool.Config{
		Name:        "read_website",
		Description: desc["read_website"],
	}, r.readWebsite)
	if err != nil {
		return nil, err
	}
	save, err := functiontool.New(functiontool.Config{
		Name:        "save_lead",
		Description: desc["save_lead"],
	}, r.saveLead)
	if err != nil {
		return nil, err
	}
	return llmagent.New(llmagent.Config{
		Name:        "leads",
		Description: "Finds companies that would buy the consultancy's services.",
		Model:       m,
		// A provider, not Instruction: ADK fills {placeholders} in an
		// Instruction from session state, and the docs have braces in them.
		InstructionProvider:   func(agent.ReadonlyContext) (string, error) { return instruction, nil },
		Tools:                 []tool.Tool{search, read, save},
		BeforeModelCallbacks:  []llmagent.BeforeModelCallback{r.budget.BeforeModel},
		AfterToolCallbacks:    []llmagent.AfterToolCallback{agentkit.LogToolErrors},
		GenerateContentConfig: &genai.GenerateContentConfig{Temperature: genai.Ptr[float32](0.3)},
	})
}

func (r *run) stopf(format string, args ...any) {
	if r.stopped == "" {
		r.stopped = fmt.Sprintf(format, args...)
	}
}

type searchArgs struct {
	Query string `json:"query" jsonschema:"What to search for, such as: family-owned HVAC companies in Boise, Idaho"`
}

func (r *run) searchWeb(ctx agent.ToolContext, args searchArgs) (search.Result, error) {
	q := strings.TrimSpace(args.Query)
	if q == "" || len(q) > maxQueryLen {
		return search.Result{}, fmt.Errorf("query must be 1 to %d characters", maxQueryLen)
	}
	r.mu.Lock()
	if r.usage.Searches >= r.limits.Searches {
		r.mu.Unlock()
		return search.Result{}, fmt.Errorf("no searches left in this run (%d used): read the websites you already found, or finish", r.limits.Searches)
	}
	r.usage.Searches++
	r.mu.Unlock()
	return r.search.Search(ctx, q)
}

type readArgs struct {
	URL string `json:"url" jsonschema:"The page's address, such as acme.com or https://acme.com/about"`
}

type readResult struct {
	URL          string `json:"url"`
	Domain       string `json:"domain"`
	AlreadyLead  bool   `json:"already_a_lead"`
	Text         string `json:"text,omitempty"`
	PagesLeft    int    `json:"pages_left"`
	AlreadySaved bool   `json:"saved_in_this_run,omitempty"`
}

func (r *run) readWebsite(ctx agent.ToolContext, args readArgs) (readResult, error) {
	u, err := web.ParseURL(args.URL)
	if err != nil {
		return readResult{}, err
	}
	domain := web.Domain(u)
	r.mu.Lock()
	if r.usage.PagesRead >= r.limits.PagesRead {
		r.mu.Unlock()
		return readResult{}, fmt.Errorf("no page reads left in this run (%d used): save the fits you found, then finish", r.limits.PagesRead)
	}
	r.usage.PagesRead++
	left := r.limits.PagesRead - r.usage.PagesRead
	known, existing := r.existing[domain]
	r.mu.Unlock()

	// A company already in the lead service isn't read at all: nothing to
	// gain, and one less request to its site.
	if !known && !r.in.DryRun {
		existing, err = r.store.Exists(ctx, domain)
		if err != nil {
			return readResult{}, fmt.Errorf("couldn't check the lead service: %w", err)
		}
		r.mu.Lock()
		r.existing[domain] = existing
		r.mu.Unlock()
	}
	if existing {
		return readResult{URL: u.String(), Domain: domain, AlreadyLead: true, PagesLeft: left}, nil
	}

	page, err := r.fetch.Read(ctx, u.String())
	if err != nil {
		return readResult{}, err
	}
	text := truncate(web.Redact(page.Text), maxPageForTool)
	if strings.TrimSpace(text) == "" {
		return readResult{}, errors.New("the page has no text")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	// Redirects can land on another domain (acme.com → acmeinc.com):
	// count both as read.
	for _, d := range []string{domain, page.Domain} {
		if _, ok := r.read[d]; !ok {
			r.read[d] = page.URL
		}
	}
	return readResult{URL: page.URL, Domain: page.Domain, Text: text, PagesLeft: left, AlreadySaved: r.saved[page.Domain]}, nil
}

type saveArgs struct {
	Name     string   `json:"name" jsonschema:"The company's name"`
	Website  string   `json:"website" jsonschema:"The company's website, as you read it"`
	Service  string   `json:"service" jsonschema:"The one service of ours it would most likely buy, exactly as named in services.md"`
	Why      string   `json:"why_it_fits" jsonschema:"Two or three sentences for a salesperson: what the company does, the signs it needs the service, and what to open with"`
	Evidence []string `json:"evidence,omitempty" jsonschema:"Addresses of the pages that show it, up to 5"`
}

type saveResult struct {
	Saved     bool   `json:"saved"`
	LeadID    string `json:"lead_id,omitempty"`
	DryRun    bool   `json:"dry_run,omitempty"`
	LeadsLeft int    `json:"leads_left"`
}

func (r *run) saveLead(ctx agent.ToolContext, args saveArgs) (saveResult, error) {
	name, why := strings.TrimSpace(args.Name), strings.TrimSpace(args.Why)
	if name == "" || len(name) > maxNameLen {
		return saveResult{}, fmt.Errorf("name must be 1 to %d characters", maxNameLen)
	}
	if why == "" || len(why) > maxWhyLen {
		return saveResult{}, fmt.Errorf("why_it_fits must be 1 to %d characters", maxWhyLen)
	}
	service, ok := r.know.Service(args.Service)
	if !ok {
		return saveResult{}, fmt.Errorf("service must be one of: %s", strings.Join(r.allowedServices(), "; "))
	}
	if !r.serviceWanted(service) {
		return saveResult{}, fmt.Errorf("this run only looks for: %s", strings.Join(r.in.Services, "; "))
	}
	u, err := web.ParseURL(args.Website)
	if err != nil {
		return saveResult{}, err
	}
	domain := web.Domain(u)

	r.mu.Lock()
	switch {
	case r.saved[domain]:
		r.mu.Unlock()
		return saveResult{}, errors.New("already saved in this run")
	case r.existing[domain]:
		r.mu.Unlock()
		return saveResult{}, errors.New("already a lead")
	case len(r.saved) >= r.in.MaxLeads:
		r.mu.Unlock()
		return saveResult{}, fmt.Errorf("this run already has its %d leads: finish now", r.in.MaxLeads)
	}
	page, wasRead := r.read[domain]
	if !wasRead {
		r.mu.Unlock()
		return saveResult{}, errors.New("read the company's website with read_website first: a lead needs evidence from its own site")
	}
	// Hold the domain while the lead service is called, so a parallel save
	// of the same company can't add it twice.
	r.saved[domain] = true
	r.mu.Unlock()

	found := Lead{Name: name, Website: page, Domain: domain, Service: service, Why: why, Evidence: r.evidence(args.Evidence, page)}
	if r.in.DryRun {
		found.Outcome = outcomeCandidate
	} else {
		id, err := r.store.Add(ctx, lead.New{CompanyName: name, Domain: domain, Notes: notes(r.in, found)})
		if err != nil {
			r.mu.Lock()
			delete(r.saved, domain)
			r.mu.Unlock()
			return saveResult{}, fmt.Errorf("the lead service didn't save it: %w", err)
		}
		found.Outcome, found.LeadID = outcomeAdded, id
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.leads = append(r.leads, found)
	return saveResult{Saved: true, LeadID: found.LeadID, DryRun: r.in.DryRun, LeadsLeft: r.in.MaxLeads - len(r.leads)}, nil
}

func (r *run) allowedServices() []string {
	if len(r.in.Services) > 0 {
		return r.in.Services
	}
	return r.know.Services
}

func (r *run) serviceWanted(service string) bool {
	if len(r.in.Services) == 0 {
		return true
	}
	for _, s := range r.in.Services {
		if s == service {
			return true
		}
	}
	return false
}

// evidence keeps the pages the model cites that are on the company's own
// site or that it read, always starting with the page that was read.
func (r *run) evidence(cited []string, first string) []string {
	out := []string{first}
	for _, c := range cited {
		if len(out) >= maxEvidence {
			break
		}
		u, err := web.ParseURL(c)
		if err != nil || u.String() == first {
			continue
		}
		r.mu.Lock()
		_, read := r.read[web.Domain(u)]
		r.mu.Unlock()
		if read {
			out = append(out, u.String())
		}
	}
	return out
}

// result is the run's output so far.
func (r *run) result(summary string) Output {
	if why, spent := r.budget.Spent(); spent {
		r.mu.Lock()
		r.stopf("%s", why)
		r.mu.Unlock()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	usage := r.usage
	usage.ModelCalls = r.budget.Used()
	return Output{Leads: append([]Lead{}, r.leads...), Summary: summary, Stopped: r.stopped, Usage: usage}
}
