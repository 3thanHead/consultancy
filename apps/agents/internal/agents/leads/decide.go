package leads

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"google.golang.org/adk/agent"

	"github.com/3thanHead/consultancy/apps/agents/internal/webpage"
)

// Every company whose site is read needs a decision, save_lead or
// pass_company, before the next company's site is read. Without this, a
// small model that isn't thinking reads every site and then finishes,
// leaving out companies that fit. It also means the run's output says why
// each company was passed over, from the decision made at the time.

const maxReasonLen = 300

// Passed is a company the agent didn't save: it read the site and passed, or
// couldn't read it.
type Passed struct {
	Website string `json:"website"`
	Reason  string `json:"reason"`

	domain string
}

// undecided is the reason for a company the run ended on.
const undecided = "The agent read it, but the run ended before it decided."

type passArgs struct {
	Website string `json:"website" jsonschema:"The company's website, as you read it"`
	Reason  string `json:"reason" jsonschema:"Why it isn't a fit, or what its page doesn't say, in a few words and only from its page"`
}

type passResult struct {
	Passed bool `json:"passed"`
}

func (r *run) passCompany(_ agent.ToolContext, args passArgs) (passResult, error) {
	reason := strings.TrimSpace(args.Reason)
	if reason == "" {
		return passResult{}, errors.New("give the reason")
	}
	u, err := webpage.ParseURL(args.Website)
	if err != nil {
		return passResult{}, err
	}
	domain := webpage.Domain(u)
	r.mu.Lock()
	defer r.mu.Unlock()
	page, wasRead := r.read[domain]
	switch {
	case !wasRead:
		return passResult{}, errors.New("you haven't read this company's website, so there's nothing to decide: go on")
	case r.saved[domain]:
		return passResult{}, errors.New("already saved in this run")
	}
	r.pass(domain, page, reason)
	return passResult{Passed: true}, nil
}

// pass records why a company wasn't saved. The caller holds the lock.
func (r *run) pass(domain, page, reason string) {
	domain = r.landed(domain)
	r.decided(domain)
	p := Passed{Website: page, Reason: truncate(reason, maxReasonLen), domain: domain}
	if i := slices.IndexFunc(r.passed, func(q Passed) bool { return q.domain == domain }); i >= 0 {
		r.passed[i] = p
		return
	}
	r.passed = append(r.passed, p)
}

// decided lets the next company be read. The caller holds the lock.
func (r *run) decided(domain string) {
	if r.pending == r.landed(domain) {
		r.pending = ""
	}
}

// decideFirst is the error for reading domain while another company waits
// for its decision, or nil. The caller holds the lock.
func (r *run) decideFirst(domain string) error {
	if r.pending == "" || r.pending == r.landed(domain) {
		return nil
	}
	return fmt.Errorf("decide on %s first: if it fits, call save_lead; if not, call read_website again with pass_reason saying why, which passes it and reads this page", r.pending)
}

// landed is the domain a site's page was read on: a company's address can
// redirect to another one, and the model may name either.
func (r *run) landed(domain string) string {
	if u, err := webpage.ParseURL(r.read[domain]); err == nil {
		return webpage.Domain(u)
	}
	return domain
}

// passWaiting passes the company that waits for a decision, with reason,
// when the model reads another company's site with a pass_reason: the
// model often decides in its thinking and then only calls read_website for
// the next company. It returns the domain it passed, or "" when nothing
// waits, the page is the waiting company's own, or there is no reason. The
// caller holds the lock.
func (r *run) passWaiting(domain, reason string) string {
	reason = strings.TrimSpace(reason)
	waiting := r.pending
	if reason == "" || waiting == "" || waiting == r.landed(domain) {
		return ""
	}
	r.pass(waiting, r.read[waiting], reason)
	return waiting
}

// passNote starts a read's note for staff with the company it passed.
func passNote(passed string) string {
	if passed == "" {
		return ""
	}
	return "passed " + passed + "; "
}
