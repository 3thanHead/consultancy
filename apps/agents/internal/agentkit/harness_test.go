package agentkit_test

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/adk/agent/llmagent"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
	"github.com/3thanHead/consultancy/apps/agents/internal/llm"
)

func TestModelBudget(t *testing.T) {
	b := agentkit.NewModelBudget(2)
	for i := range 2 {
		if resp, err := b.BeforeModel(nil, nil); resp != nil || err != nil {
			t.Fatalf("request %d: got %v, %v; want it let through", i+1, resp, err)
		}
	}
	if _, spent := b.Spent(); spent {
		t.Error("spent after 2 of 2")
	}
	resp, err := b.BeforeModel(nil, nil)
	if err != nil || resp == nil || !strings.Contains(resp.Content.Parts[0].Text, "budget") {
		t.Errorf("third request: got %v, %v; want a final answer", resp, err)
	}
	if why, spent := b.Spent(); !spent || b.Used() != 2 || !strings.Contains(why, "2 model requests") {
		t.Errorf("Spent() = %q, %v; Used() = %d", why, spent, b.Used())
	}
}

func TestRunTextRunsAnADKAgent(t *testing.T) {
	a, err := llmagent.New(llmagent.Config{Name: "echo", Model: llm.Fake{}, Instruction: "Repeat."})
	if err != nil {
		t.Fatal(err)
	}
	r, err := agentkit.NewRunner(a)
	if err != nil {
		t.Fatal(err)
	}
	got, err := agentkit.RunText(context.Background(), r, "ping")
	if err != nil || !strings.Contains(got, `"ping"`) {
		t.Errorf("RunText = %q, %v", got, err)
	}
}
