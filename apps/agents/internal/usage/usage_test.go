package usage_test

import (
	"context"
	"errors"
	"iter"
	"math"
	"testing"

	"google.golang.org/adk/model"
	"google.golang.org/genai"

	"github.com/3thanHead/consultancy/apps/agents/internal/usage"
	"github.com/3thanHead/consultancy/apps/agents/internal/usage/usagetest"
)

func TestMemoryStore(t *testing.T) {
	usagetest.TestStore(t, func(*testing.T) usage.Store { return usage.NewMemoryStore() })
}

func TestEstimates(t *testing.T) {
	got := usage.Estimates(usage.Tokens{Input: 2_000_000, Output: 100_000}, []usage.Price{{Model: "openai/gpt-6-luna", Input: 0.10, Output: 0.50}})
	if len(got) != 1 || got[0].Model != "openai/gpt-6-luna" || math.Abs(got[0].USD-0.25) > 1e-9 {
		t.Errorf("Estimates = %+v, want $0.25 on gpt-6-luna (2M in at $0.10, 0.1M out at $0.50)", got)
	}
}

func TestHostedPricesIncludeLuna(t *testing.T) {
	for _, p := range usage.HostedPrices {
		if p.Model == "openai/gpt-6-luna" && p.Input > 0 && p.Output > 0 {
			return
		}
	}
	t.Error("HostedPrices has no price for openai/gpt-6-luna")
}

// scripted answers each call with its responses, in order.
type scripted []*model.LLMResponse

func (scripted) Name() string { return "scripted" }

func (s scripted) GenerateContent(context.Context, *model.LLMRequest, bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		for _, r := range s {
			if !yield(r, nil) {
				return
			}
		}
	}
}

// streamed is one call streamed in two pieces, then the whole answer with
// its usage.
func streamed(in, out, thoughts int32) scripted {
	piece := func(text string) *model.LLMResponse {
		return &model.LLMResponse{Content: genai.NewContentFromText(text, genai.RoleModel), Partial: true}
	}
	return scripted{piece("Hel"), piece("lo"), {
		Content:       genai.NewContentFromText("Hello", genai.RoleModel),
		TurnComplete:  true,
		UsageMetadata: &genai.GenerateContentResponseUsageMetadata{PromptTokenCount: in, CandidatesTokenCount: out, ThoughtsTokenCount: thoughts},
	}}
}

func call(t *testing.T, m model.LLM, ctx context.Context) {
	t.Helper()
	for _, err := range m.GenerateContent(ctx, &model.LLMRequest{}, true) {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestCountRecordsEachCallOnce(t *testing.T) {
	store := usage.NewMemoryStore()
	var reports []usage.Report
	rec := usage.NewRecorder(usage.RecorderConfig{
		Store: store, Session: "session-aaaa", Agent: "hello", Staff: "ada@example.com",
		Prices: []usage.Price{{Model: "openai/gpt-6-luna", Input: 0.10, Output: 0.50}},
		Emit:   func(r usage.Report) { reports = append(reports, r) },
	})
	ctx := usage.WithRecorder(context.Background(), rec)

	m := usage.Count(streamed(1000, 200, 50), "ollama/gpt-oss-agents")
	call(t, m, ctx)
	call(t, m, ctx)

	if len(reports) != 2 {
		t.Fatalf("got %d reports, want one a call (pieces of an answer aren't counted)", len(reports))
	}
	last := reports[1]
	if last.Session != "session-aaaa" || last.Model != "ollama/gpt-oss-agents" ||
		last.Input != 2000 || last.Output != 500 || last.TotalTokens != 2500 || last.ModelCalls != 2 {
		t.Errorf("last report = %+v, want 2000 in, 500 out (thinking counts as output), 2 calls", last)
	}
	if len(last.Estimates) != 1 || math.Abs(last.Estimates[0].USD-0.00045) > 1e-12 {
		t.Errorf("estimates = %+v, want $0.00045 on gpt-6-luna", last.Estimates)
	}
	if got, ok := rec.Report(); !ok || got.TotalTokens != 2500 {
		t.Errorf("Report = %+v, %v; want the last total", got, ok)
	}

	// The second run of the session carries on from its total.
	rec2 := usage.NewRecorder(usage.RecorderConfig{Store: store, Session: "session-aaaa", Agent: "hello", Staff: "ada@example.com"})
	call(t, m, usage.WithRecorder(context.Background(), rec2))
	if got, _ := rec2.Report(); got.TotalTokens != 3750 || got.ModelCalls != 3 {
		t.Errorf("next run's report = %+v, want 3750 tokens over 3 calls", got)
	}
}

func TestCountWithoutRecorder(t *testing.T) {
	// A call outside a run (no recorder) still answers.
	call(t, usage.Count(streamed(1, 1, 0), "fake"), context.Background())
}

func TestRecorderWithoutCalls(t *testing.T) {
	rec := usage.NewRecorder(usage.RecorderConfig{Store: usage.NewMemoryStore(), Session: "session-aaaa", Agent: "hello"})
	if _, ok := rec.Report(); ok {
		t.Error("Report says the run made calls, want false")
	}
}

type failing struct{}

func (failing) Add(context.Context, usage.Step) (usage.Session, error) {
	return usage.Session{}, errors.New("the database is down")
}

func TestStoreFailureKeepsCounting(t *testing.T) {
	rec := usage.NewRecorder(usage.RecorderConfig{Store: failing{}, Session: "session-aaaa", Agent: "hello"})
	ctx := usage.WithRecorder(context.Background(), rec)
	m := usage.Count(streamed(10, 5, 0), "fake")
	call(t, m, ctx)
	call(t, m, ctx)
	if got, _ := rec.Report(); got.TotalTokens != 30 || got.ModelCalls != 2 || got.Session != "session-aaaa" {
		t.Errorf("Report = %+v, want the run's own 30 tokens over 2 calls", got)
	}
}
