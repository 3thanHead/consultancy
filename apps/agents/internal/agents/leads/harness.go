package leads

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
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
	"github.com/3thanHead/consultancy/apps/agents/internal/webpage"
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
	maxQuoteLen    = 500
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
	fetch  *webpage.Fetcher
	store  lead.Store
	budget *agentkit.ModelBudget

	mu       sync.Mutex
	read     map[string]string // domain → first page read on it
	text     map[string]string // domain → the text of its pages, as the model got it
	booking  map[string]string // domain → its signs of online booking, until save_lead has asked about them
	tried    map[string]bool   // page address → whether reading it failed
	searched map[string]bool   // queries searched, in lower case
	existing map[string]bool   // domains already in the lead service
	saved    map[string]bool
	pending  string // the domain that waits for a decision (decide.go)
	passed   []Passed
	leads    []Lead
	usage    Usage
	stopped  string
}

func newRun(in Input, a *Agent) *run {
	return &run{
		in: in, know: a.know, limits: a.limits, search: a.search, fetch: a.fetch, store: a.leads,
		read: map[string]string{}, text: map[string]string{}, tried: map[string]bool{}, searched: map[string]bool{}, booking: map[string]string{}, existing: map[string]bool{}, saved: map[string]bool{},
		budget: agentkit.NewModelBudget(a.limits.ModelCalls),
	}
}

// agent builds this run's ADK agent: the model, its instruction and the
// harness's tools.
func (r *run) agent(m model.LLM, instruction string) (agent.Agent, error) {
	desc := map[string]string{}
	for _, name := range []string{"search_web", "read_website", "save_lead", "pass_company"} {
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
	pass, err := functiontool.New(functiontool.Config{
		Name:        "pass_company",
		Description: desc["pass_company"],
	}, r.passCompany)
	if err != nil {
		return nil, err
	}
	thinking, err := agentkit.Thinking(r.in.Thinking)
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
		Tools:                 []tool.Tool{search, read, save, pass},
		BeforeModelCallbacks:  []llmagent.BeforeModelCallback{r.budget.BeforeModel},
		AfterToolCallbacks:    []llmagent.AfterToolCallback{agentkit.LogToolErrors},
		GenerateContentConfig: &genai.GenerateContentConfig{Temperature: genai.Ptr[float32](0.3), ThinkingConfig: thinking},
	})
}

func (r *run) stopf(format string, args ...any) {
	if r.stopped == "" {
		r.stopped = fmt.Sprintf(format, args...)
	}
}

type searchArgs struct {
	Query string `json:"query" jsonschema:"What to search for, one kind of business in one place, such as: HVAC companies in Boise, Idaho"`
}

// searchResult is what search_web gives the model: the search's result,
// and a note for staff.
type searchResult struct {
	Answer  string          `json:"answer"`
	Sources []search.Source `json:"sources,omitempty"`
	Note    string          `json:"note,omitempty"`
}

func (r *run) searchWeb(ctx agent.ToolContext, args searchArgs) (searchResult, error) {
	q := strings.TrimSpace(args.Query)
	if q == "" || len(q) > maxQueryLen {
		return searchResult{}, fmt.Errorf("query must be 1 to %d characters", maxQueryLen)
	}
	key := strings.Join(strings.Fields(strings.ToLower(strings.ReplaceAll(q, ",", " "))), " ")
	r.mu.Lock()
	// A search already run gives the same companies: it costs nothing, and
	// the model is sent back to them.
	if r.searched[key] {
		r.mu.Unlock()
		return searchResult{}, errors.New("you already ran this search: read the companies it found, search for another kind of business or place, or finish")
	}
	if r.usage.Searches >= r.limits.Searches {
		r.mu.Unlock()
		return searchResult{}, fmt.Errorf("no searches left in this run (%d used): read the websites you already found, or finish", r.limits.Searches)
	}
	r.usage.Searches++
	r.mu.Unlock()
	res, err := r.search.Search(ctx, q)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		// A query the search couldn't use searched nothing, so it isn't counted.
		if errors.Is(err, search.ErrQuery) {
			r.usage.Searches--
		}
		return searchResult{}, err
	}
	r.searched[key] = true
	return searchResult{Answer: res.Answer, Sources: res.Sources, Note: fmt.Sprintf("found %d companies", len(res.Sources))}, nil
}

type readArgs struct {
	URL string `json:"url" jsonschema:"The page's address, such as acme.com or https://acme.com/about"`
	// PassReason passes the company read last, when it waits for a
	// decision, before reading this page (decide.go).
	PassReason string `json:"pass_reason,omitempty" jsonschema:"Only when you're moving on from the last company you read because it isn't a fit: why, in a few words and only from its page. This passes it. A company that fits needs save_lead instead"`
}

type readResult struct {
	URL         string `json:"url"`
	Domain      string `json:"domain"`
	AlreadyLead bool   `json:"already_a_lead"`
	// OnlineBooking says in words if customers can book online: a small model
	// reads a sentence more reliably than a list that may be empty.
	OnlineBooking string `json:"online_booking,omitempty"`
	Text          string `json:"text,omitempty"`
	PagesLeft     int    `json:"pages_left"`
	AlreadySaved  bool   `json:"saved_in_this_run,omitempty"`
	// Next reminds the model to decide on this company now. Without it, a
	// model that isn't thinking reads every site, then finishes without
	// saving the ones that fit.
	Next string `json:"next,omitempty"`
	// Passed is the company pass_reason passed before this read.
	Passed string `json:"passed,omitempty"`
	// Note says in a few words what was read, for staff.
	Note string `json:"note,omitempty"`
}

func (r *run) readWebsite(ctx agent.ToolContext, args readArgs) (readResult, error) {
	u, err := webpage.ParseURL(args.URL)
	if err != nil {
		return readResult{}, err
	}
	domain := webpage.Domain(u)
	// A directory or review site lists companies; it isn't one. It isn't
	// read, and costs no page.
	if search.IsDirectory(domain) {
		return readResult{}, fmt.Errorf("%s is a directory or review site, not a company's own website: read the website of a company a search found", domain)
	}
	r.mu.Lock()
	// A pass for the company read last counts even if this read fails.
	passed := r.passWaiting(domain, args.PassReason)
	// fail says so when the read fails, so the model doesn't decide again.
	fail := func(err error) (readResult, error) {
		if passed != "" {
			err = fmt.Errorf("passed %s, but %w", passed, err)
		}
		return readResult{}, err
	}
	// A model can ask for the same page over and over, above all one that
	// fails. It doesn't cost a page read, but it isn't read again.
	if failed, tried := r.tried[u.String()]; tried {
		r.mu.Unlock()
		if failed {
			return fail(errors.New("this page already failed and won't work: go on to the next company or finish"))
		}
		return fail(errors.New("you already read this page: judge the company from it, then go on to the next company or finish"))
	}
	if err := r.decideFirst(domain); err != nil {
		r.mu.Unlock()
		return fail(err)
	}
	if r.usage.PagesRead >= r.limits.PagesRead {
		r.mu.Unlock()
		return fail(fmt.Errorf("no page reads left in this run (%d used): save the fits you found, then finish", r.limits.PagesRead))
	}
	r.usage.PagesRead++
	r.tried[u.String()] = false

	wasPending := r.pending
	r.pending = domain // now, so parallel reads wait for this one
	left := r.limits.PagesRead - r.usage.PagesRead
	known, existing := r.existing[domain]
	r.mu.Unlock()
	release := func() { // nothing to decide after all
		r.mu.Lock()
		r.pending = wasPending
		r.mu.Unlock()
	}

	// A company already in the lead service isn't read at all: nothing to
	// gain, and one less request to its site.
	if !known && !r.in.DryRun {
		existing, err = r.store.Exists(ctx, domain)
		if err != nil {
			release()
			return fail(fmt.Errorf("couldn't check the lead service: %w", err))
		}
		r.mu.Lock()
		r.existing[domain] = existing
		r.mu.Unlock()
	}
	if existing {
		release()
		return readResult{URL: u.String(), Domain: domain, AlreadyLead: true, PagesLeft: left, Passed: passed, Note: passNote(passed) + domain + " is already a lead"}, nil
	}

	page, err := r.fetch.Read(ctx, u.String())
	if err != nil {
		r.mu.Lock()
		r.tried[u.String()] = true
		r.pending = wasPending
		if _, read := r.read[domain]; !read {
			r.pass(domain, u.String(), "Couldn't read it: "+err.Error())
		}
		r.mu.Unlock()
		return fail(err)
	}
	text := truncate(webpage.Redact(page.Text), maxPageForTool)
	if strings.TrimSpace(text) == "" {
		release()
		return fail(errors.New("the page has no text"))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	// Redirects can land on another domain (acme.com → acmeinc.com):
	// count both as read.
	for _, d := range slices.Compact([]string{domain, page.Domain}) {
		if _, ok := r.read[d]; !ok {
			r.read[d] = page.URL
		}
		r.text[d] += "\n" + text
		if len(page.OnlineBooking) > 0 {
			r.booking[d] = strings.Join(page.OnlineBooking, ", ")
		}
	}
	r.pending = wasPending
	if !r.saved[page.Domain] {
		r.pending = page.Domain
	}
	return readResult{URL: page.URL, Domain: page.Domain, Text: text, OnlineBooking: onlineBooking(page.OnlineBooking), PagesLeft: left, AlreadySaved: r.saved[page.Domain], Next: judgeNow, Passed: passed, Note: passNote(passed) + readNote(page)}, nil
}

type saveArgs struct {
	Name     string   `json:"name" jsonschema:"The company's name"`
	Website  string   `json:"website" jsonschema:"The company's website, as you read it"`
	Quote    string   `json:"quote" jsonschema:"The words on its page that show it needs the service, copied exactly: one passage, 3 to 40 words"`
	Against  string   `json:"against_brief" jsonschema:"What on its page goes against the brief, such as online booking when the brief wants businesses that book by phone, or work in another place or trade. Write none only if nothing does"`
	Service  string   `json:"service" jsonschema:"The one service of ours it would most likely buy, exactly as named in services.md"`
	Why      string   `json:"why_it_fits" jsonschema:"Two short sentences for a salesperson: what the quote shows, and what to open with. Only facts from the page, no guesses about how it works inside"`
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
	quote := strings.TrimSpace(args.Quote)
	if len(quote) > maxQuoteLen {
		return saveResult{}, fmt.Errorf("quote must be at most %d characters", maxQuoteLen)
	}
	service, ok := r.know.Service(args.Service)
	if !ok {
		return saveResult{}, fmt.Errorf("service must be one of: %s", strings.Join(r.allowedServices(), "; "))
	}
	if !r.serviceWanted(service) {
		return saveResult{}, fmt.Errorf("this run only looks for: %s", strings.Join(r.in.Services, "; "))
	}
	u, err := webpage.ParseURL(args.Website)
	if err != nil {
		return saveResult{}, err
	}
	domain := webpage.Domain(u)

	against := truncate(strings.TrimSpace(args.Against), maxReasonLen)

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
	if !saysNone(against) {
		r.pass(domain, page, against)
		r.mu.Unlock()
		return saveResult{}, fmt.Errorf("not saved, because it goes against the brief (%s): go on to the next company", against)
	}
	// Asked once, because online booking only matters for some briefs: the
	// model can miss it on a long page, or take a booking button for a sign.
	if signs := r.booking[domain]; signs != "" {
		delete(r.booking, domain)
		r.mu.Unlock()
		return saveResult{}, fmt.Errorf("not saved yet: its site has online booking (%s). If the brief wants businesses that book by phone, or the need you found is that customers can't book online, call pass_company. Otherwise call save_lead again", signs)
	}
	if !quoted(r.text[domain], quote) {
		r.mu.Unlock()
		return saveResult{}, errors.New("the quote isn't on the pages you read: copy one passage exactly as the page has it, or don't save this company")
	}
	// Hold the domain while the lead service is called, so a parallel save
	// of the same company can't add it twice.
	r.saved[domain] = true
	r.mu.Unlock()

	found := Lead{Name: name, Website: page, Domain: domain, Service: service, Quote: quote, Why: why, Evidence: r.evidence(args.Evidence, page)}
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
	r.decided(domain)
	r.passed = slices.DeleteFunc(r.passed, func(p Passed) bool { return p.domain == r.landed(domain) })
	return saveResult{Saved: true, LeadID: found.LeadID, DryRun: r.in.DryRun, LeadsLeft: r.in.MaxLeads - len(r.leads)}, nil
}

// judgeNow is read_website's reminder to decide on the company now.
var judgeNow = func() string {
	s, err := prompts.Text("judge_now.md")
	if err != nil {
		panic(err)
	}
	return strings.TrimSpace(s)
}()

// onlineBooking puts a page's signs of online booking in a sentence.
func onlineBooking(signs []string) string {
	if len(signs) == 0 {
		return "none seen on this page"
	}
	return "YES, customers can book online: " + strings.Join(signs, ", ")
}

// readNote is a page read in a few words: where, and whether customers can
// book online, the sign the leads agent checks most.
func readNote(page webpage.Page) string {
	booking := "no"
	if len(page.OnlineBooking) > 0 {
		booking = "yes"
	}
	return fmt.Sprintf("read %s: online booking %s", page.Domain, booking)
}

// saysNone says if the model found nothing against a company.
func saysNone(s string) bool {
	switch strings.ToLower(strings.Trim(s, " .\n\"'")) {
	case "", "none", "nothing", "no", "n/a":
		return true
	}
	return false
}

var notWords = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// quoted says if quote is in text. Only the words count, not the case,
// spacing or punctuation, which models don't copy faithfully.
func quoted(text, quote string) bool {
	words := func(s string) string {
		return " " + strings.TrimSpace(notWords.ReplaceAllString(strings.ToLower(s), " ")) + " "
	}
	q := words(quote)
	return strings.TrimSpace(q) != "" && strings.Contains(words(text), q)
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
		u, err := webpage.ParseURL(c)
		if err != nil || u.String() == first {
			continue
		}
		r.mu.Lock()
		_, read := r.read[webpage.Domain(u)]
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
	if r.pending != "" {
		r.pass(r.pending, r.read[r.pending], undecided)
	}
	usage := r.usage
	usage.ModelCalls = r.budget.Used()
	return Output{Leads: append([]Lead{}, r.leads...), PassedOver: append([]Passed{}, r.passed...), Summary: summary, Stopped: r.stopped, Usage: usage}
}
