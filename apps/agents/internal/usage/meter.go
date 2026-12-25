package usage

import (
	"context"
	"iter"
	"log/slog"
	"sync"

	"google.golang.org/adk/model"
)

// Counted is a model that counts the tokens of each call it answers, for
// the Recorder in the call's context.
type Counted struct {
	next    model.LLM
	setting string
}

// Count wraps m, which AGENTS_MODEL names setting (such as
// "ollama/gpt-oss-agents"), so every call's tokens are recorded.
func Count(m model.LLM, setting string) *Counted { return &Counted{next: m, setting: setting} }

var _ model.LLM = (*Counted)(nil)

// Name implements model.LLM.
func (c *Counted) Name() string { return c.next.Name() }

// GenerateContent implements model.LLM. A call is counted once, from its
// whole answer: a streamed answer's pieces carry no usage.
func (c *Counted) GenerateContent(ctx context.Context, req *model.LLMRequest, stream bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		for resp, err := range c.next.GenerateContent(ctx, req, stream) {
			if err == nil && resp != nil && !resp.Partial && resp.UsageMetadata != nil {
				if r := recorderFrom(ctx); r != nil {
					u := resp.UsageMetadata
					r.step(ctx, c.setting, Tokens{
						Input:  int64(u.PromptTokenCount),
						Output: int64(u.CandidatesTokenCount) + int64(u.ThoughtsTokenCount),
					})
				}
			}
			if !yield(resp, err) {
				return
			}
		}
	}
}

// Recorder adds one run's model calls to its session: it saves the
// session's total after each call, and sends it to staff.
type Recorder struct {
	store   Store
	session string
	agent   string
	staff   string
	prices  []Price
	emit    func(Report)
	log     *slog.Logger

	mu   sync.Mutex
	last Session
	seen bool
}

// RecorderConfig is what a Recorder needs.
type RecorderConfig struct {
	Store   Store
	Session string
	Agent   string
	Staff   string
	Prices  []Price
	// Emit, if set, is called with the session's report after each call.
	Emit func(Report)
	Log  *slog.Logger
}

// NewRecorder returns a Recorder for one run.
func NewRecorder(cfg RecorderConfig) *Recorder {
	log := cfg.Log
	if log == nil {
		log = slog.Default()
	}
	return &Recorder{
		store: cfg.Store, session: cfg.Session, agent: cfg.Agent, staff: cfg.Staff,
		prices: cfg.Prices, emit: cfg.Emit, log: log,
		last: Session{ID: cfg.Session, Agent: cfg.Agent, Staff: cfg.Staff},
	}
}

// step records one call. A store that fails doesn't stop the run: the
// failure is logged, and staff still see the total of the calls so far.
func (r *Recorder) step(ctx context.Context, setting string, t Tokens) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = true
	s, err := r.store.Add(ctx, Step{Session: r.session, Agent: r.agent, Staff: r.staff, Model: setting, Tokens: t})
	if err != nil {
		r.log.ErrorContext(ctx, "saving token usage failed", "agent", r.agent, "session", r.session, "err", err)
		s = r.last
		s.Model = setting
		s.Tokens.Input += t.Input
		s.Tokens.Output += t.Output
		s.ModelCalls++
	}
	r.last = s
	if r.emit != nil {
		r.emit(s.Report(r.prices))
	}
}

// Report is the session's usage after the run's last call, and false if
// the run made none.
func (r *Recorder) Report() (Report, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.last.Report(r.prices), r.seen
}

type recorderKey struct{}

// WithRecorder returns a context whose model calls r records.
func WithRecorder(ctx context.Context, r *Recorder) context.Context {
	return context.WithValue(ctx, recorderKey{}, r)
}

func recorderFrom(ctx context.Context) *Recorder {
	r, _ := ctx.Value(recorderKey{}).(*Recorder)
	return r
}
