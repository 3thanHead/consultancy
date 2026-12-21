// Package leads is the leads agent: from a brief (who to look for, where,
// how many), it searches the web for companies that would buy the
// consultancy's services, reads their websites, and saves the good fits to
// the lead service as unreviewed leads for staff to work (#87).
//
// It works from the consultancy's own docs (package knowledge). The model
// decides where to look and who fits; the harness (harness.go) decides what
// it's allowed to do (#15). Everything it shares with other agents lives in
// the packages at the root of internal/: agentkit, knowledge, lead, llm,
// search and web.
package leads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"google.golang.org/adk/model"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
	"github.com/3thanHead/consultancy/apps/agents/internal/knowledge"
	"github.com/3thanHead/consultancy/apps/agents/internal/lead"
	"github.com/3thanHead/consultancy/apps/agents/internal/llm"
	"github.com/3thanHead/consultancy/apps/agents/internal/search"
	"github.com/3thanHead/consultancy/apps/agents/internal/webpage"
)

const (
	maxCompanies   = 10
	maxNameLen     = 200
	maxWebsiteLen  = 500
	maxCriteriaLen = 2000
	maxLocationLen = 200
	maxListItems   = 10
	maxItemLen     = 100
	defaultLeads   = 5
	maxLeads       = 10
)

// Agent is the leads agent.
type Agent struct {
	model  model.LLM
	search search.Searcher
	fetch  *webpage.Fetcher
	leads  lead.Store
	know   knowledge.Base
	limits Limits
	input  *jsonschema.Schema // of Input, for Info
	// instruction is the system instruction, prompts/instruction.md with
	// the docs in it. The docs are read at startup, so it's rendered once.
	instruction string
}

// Config builds the leads agent.
type Config struct {
	Model     model.LLM
	Search    search.Searcher
	Fetch     *webpage.Fetcher
	Leads     lead.Store
	Knowledge knowledge.Base
	// Limits defaults to DefaultLimits.
	Limits Limits
}

// New builds the leads agent.
func New(cfg Config) (*Agent, error) {
	if cfg.Model == nil || cfg.Search == nil || cfg.Fetch == nil || cfg.Leads == nil {
		return nil, errors.New("leads agent: model, search, fetch and leads are required")
	}
	if len(cfg.Knowledge.Services) == 0 {
		return nil, errors.New("leads agent: no services: load docs/services.md with knowledge.Load")
	}
	if cfg.Limits == (Limits{}) {
		cfg.Limits = DefaultLimits
	}
	instruction, err := prompts.Render("instruction.md", cfg.Knowledge)
	if err != nil {
		return nil, err
	}
	return &Agent{
		model: cfg.Model, search: cfg.Search, fetch: cfg.Fetch, leads: cfg.Leads,
		know: cfg.Knowledge, limits: cfg.Limits, instruction: instruction,
		input: inputSchema(cfg.Knowledge.Services),
	}, nil
}

// inputSchema describes Input, with the limits parseInput checks and the
// services a run can be limited to.
func inputSchema(services []string) *jsonschema.Schema {
	s := agentkit.InputSchema[Input]()
	p := s.Properties
	p["criteria"].MaxLength = jsonschema.Ptr(maxCriteriaLen)
	p["location"].MaxLength = jsonschema.Ptr(maxLocationLen)
	for _, list := range []string{"industries", "services"} {
		p[list].MaxItems = jsonschema.Ptr(maxListItems)
		p[list].Items.MaxLength = jsonschema.Ptr(maxItemLen)
	}
	for _, name := range services {
		p["services"].Items.Enum = append(p["services"].Items.Enum, name)
	}
	p["max_leads"].Minimum = jsonschema.Ptr(1.0)
	p["max_leads"].Maximum = jsonschema.Ptr(float64(maxLeads))
	p["companies"].MaxItems = jsonschema.Ptr(maxCompanies)
	p["companies"].Items.Properties["name"].MaxLength = jsonschema.Ptr(maxNameLen)
	p["companies"].Items.Properties["website"].MaxLength = jsonschema.Ptr(maxWebsiteLen)
	p["thinking"].Enum = []any{"off", "low", "medium", "high"}
	// Most runs need only criteria, location and max_leads.
	agentkit.Advanced(s, "industries", "services", "companies", "dry_run", "thinking")
	return s
}

// Input is a run's input: the brief. Every field is optional.
type Input struct {
	// Criteria describe who to look for, in plain words.
	Criteria   string   `json:"criteria" jsonschema:"Who to look for, in plain words."`
	Location   string   `json:"location" jsonschema:"Where the companies are, such as a city and state."`
	Industries []string `json:"industries" jsonschema:"Industries to look in."`
	// Services limits the run to these services from services.md.
	Services []string `json:"services" jsonschema:"Only find companies that need these services. Leave empty for any."`
	// MaxLeads is how many leads to find: 1 to 10, 5 if not given.
	MaxLeads int `json:"max_leads" jsonschema:"How many leads to find: 1 to 10, 5 if left empty."`
	// Companies are checked first, before searching.
	Companies []Company `json:"companies" jsonschema:"Companies to check first, before searching."`
	// DryRun finds and reports leads but saves none, and doesn't use the
	// lead service at all.
	DryRun bool `json:"dry_run" jsonschema:"Find and report leads, but save none."`
	// Thinking is how much the model thinks before each step: off (the
	// default), low, medium or high.
	Thinking string `json:"thinking" jsonschema:"How much the model thinks before each step: off (the default), low, medium or high."`
}

// Company is a company to check.
type Company struct {
	Name    string `json:"name" jsonschema:"The company's name."`
	Website string `json:"website" jsonschema:"Its website."`
}

// Output is a run's output.
type Output struct {
	Leads []Lead `json:"leads"`
	// PassedOver is every company the agent looked at and didn't save.
	PassedOver []Passed `json:"passed_over"`
	// Summary is the agent's own short summary for staff.
	Summary string `json:"summary"`
	// Stopped says why the run stopped before the agent finished, if it did.
	Stopped string `json:"stopped,omitempty"`
	Usage   Usage  `json:"usage"`
}

// Lead is a company the agent found.
type Lead struct {
	Name    string `json:"name"`
	Website string `json:"website"`
	Domain  string `json:"domain"`
	Service string `json:"service"`
	// Quote is the words on its site that show it needs the service. They
	// were checked against the pages the agent read.
	Quote    string   `json:"quote"`
	Why      string   `json:"why_it_fits"`
	Evidence []string `json:"evidence"`
	// Outcome is added (saved to the lead service) or candidate (dry run).
	Outcome string `json:"outcome"`
	LeadID  string `json:"lead_id,omitempty"`
}

// Usage is what the run used.
type Usage struct {
	ModelCalls int `json:"model_calls"`
	Searches   int `json:"searches"`
	PagesRead  int `json:"pages_read"`
}

const (
	outcomeAdded     = "added"
	outcomeCandidate = "candidate"
)

// Info implements agentkit.Agent.
func (a *Agent) Info() agentkit.Info {
	return agentkit.Info{
		Name:        "leads",
		Description: "Searches the web for companies that fit the consultancy's services, reads their websites, and saves good fits as unreviewed leads.",
		Input:       a.input,
	}
}

// Run implements agentkit.Agent. A run that stops early (its budget, the
// daily model cap, a model error) still returns the leads it saved, with
// the reason in Stopped.
func (a *Agent) Run(ctx context.Context, raw json.RawMessage) (any, error) {
	in, err := a.parseInput(raw)
	if err != nil {
		return nil, err
	}
	msg, err := prompts.Render("brief.md", in)
	if err != nil {
		return nil, err
	}
	r := newRun(in, a)
	ag, err := r.agent(a.model, a.instruction)
	if err != nil {
		return nil, err
	}
	runner, err := agentkit.NewRunner(ag)
	if err != nil {
		return nil, err
	}
	conv := agentkit.NewConversation(runner)
	summary, err := conv.Send(ctx, msg)
	// A small model sometimes ends its turn with an empty reply, partway
	// through. It's asked once to carry on; if it ends empty again, Stopped
	// says so, rather than the run looking finished.
	if _, spent := r.budget.Spent(); err == nil && !spent && strings.TrimSpace(summary) == "" {
		r.mu.Lock()
		pending := r.pending
		r.mu.Unlock()
		nudge, nerr := prompts.Render("carry_on.md", struct{ Pending string }{pending})
		if nerr != nil {
			return nil, nerr
		}
		summary, err = conv.Send(ctx, nudge)
		if err == nil && strings.TrimSpace(summary) == "" {
			r.mu.Lock()
			r.stopf("the model stopped without finishing, twice")
			r.mu.Unlock()
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		r.mu.Lock()
		r.stopf("%s", stopReason(err))
		r.mu.Unlock()
	}
	return r.result(strings.TrimSpace(summary)), nil
}

func stopReason(err error) string {
	if errors.Is(err, llm.ErrDailyCap) {
		return llm.ErrDailyCap.Error()
	}
	return "the model failed: " + err.Error()
}

func notes(in Input, l Lead) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Found by the leads agent (AI-drafted, not reviewed).\nService: %s\nIts site says: \"%s\"\nWhy it fits: %s\nEvidence: %s",
		l.Service, l.Quote, l.Why, strings.Join(l.Evidence, " "))
	if in.Criteria != "" {
		fmt.Fprintf(&b, "\nBrief: %s", in.Criteria)
	}
	if in.Location != "" {
		fmt.Fprintf(&b, "\nWhere: %s", in.Location)
	}
	return b.String()
}

func (a *Agent) parseInput(raw json.RawMessage) (Input, error) {
	var in Input
	shape := `{"criteria": "...", "location": "...", "industries": ["..."], "services": ["..."], "max_leads": 5, "companies": [{"name": "...", "website": "..."}], "dry_run": false, "thinking": "off"}`
	if len(raw) == 0 || string(raw) == "null" {
		raw = json.RawMessage(`{}`)
	}
	if err := agentkit.DecodeInput(raw, &in, shape); err != nil {
		return in, err
	}
	in.Criteria, in.Location = strings.TrimSpace(in.Criteria), strings.TrimSpace(in.Location)
	if len(in.Criteria) > maxCriteriaLen {
		return in, agentkit.Invalid("criteria must be at most %d characters", maxCriteriaLen)
	}
	if len(in.Location) > maxLocationLen {
		return in, agentkit.Invalid("location must be at most %d characters", maxLocationLen)
	}
	var err error
	if in.Thinking == "" {
		in.Thinking = "off"
	}
	if _, err = agentkit.Thinking(in.Thinking); err != nil {
		return in, err
	}
	if in.Industries, err = cleanList("industries", in.Industries); err != nil {
		return in, err
	}
	if in.Services, err = cleanList("services", in.Services); err != nil {
		return in, err
	}
	for i, s := range in.Services {
		name, ok := a.know.Service(s)
		if !ok {
			return in, agentkit.Invalid("services[%d] must be one of: %s", i, strings.Join(a.know.Services, "; "))
		}
		in.Services[i] = name
	}
	switch {
	case in.MaxLeads == 0:
		in.MaxLeads = defaultLeads
	case in.MaxLeads < 1 || in.MaxLeads > maxLeads:
		return in, agentkit.Invalid("max_leads must be 1 to %d", maxLeads)
	}
	if len(in.Companies) > maxCompanies {
		return in, agentkit.Invalid("companies must list at most %d companies", maxCompanies)
	}
	for i, c := range in.Companies {
		c.Name, c.Website = strings.TrimSpace(c.Name), strings.TrimSpace(c.Website)
		if c.Name == "" || len(c.Name) > maxNameLen {
			return in, agentkit.Invalid("companies[%d].name must be 1 to %d characters", i, maxNameLen)
		}
		if c.Website == "" || len(c.Website) > maxWebsiteLen {
			return in, agentkit.Invalid("companies[%d].website must be 1 to %d characters", i, maxWebsiteLen)
		}
		if _, err := webpage.ParseURL(c.Website); err != nil {
			return in, agentkit.Invalid("companies[%d].website: %v", i, err)
		}
		in.Companies[i] = c
	}
	return in, nil
}

func cleanList(field string, items []string) ([]string, error) {
	if len(items) > maxListItems {
		return nil, agentkit.Invalid("%s must list at most %d items", field, maxListItems)
	}
	var out []string
	for i, s := range items {
		s = strings.TrimSpace(s)
		if s == "" || len(s) > maxItemLen {
			return nil, agentkit.Invalid("%s[%d] must be 1 to %d characters", field, i, maxItemLen)
		}
		out = append(out, s)
	}
	return out, nil
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
