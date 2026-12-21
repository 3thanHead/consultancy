package hello

import (
	"context"
	"encoding/json"
	"errors"
	"iter"
	"strings"
	"testing"

	"google.golang.org/adk/model"
	"google.golang.org/genai"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
	"github.com/3thanHead/consultancy/apps/agents/internal/llm"
)

func TestHello(t *testing.T) {
	a, err := New(llm.Fake{})
	if err != nil {
		t.Fatal(err)
	}
	out, err := a.Run(context.Background(), json.RawMessage(`{"message":"I'm Ada"}`))
	if err != nil {
		t.Fatal(err)
	}
	if reply := out.(Output).Reply; !strings.Contains(reply, `"I'm Ada"`) {
		t.Errorf("reply %q doesn't answer the message", reply)
	}
}

func TestHelloRefusesBadMessages(t *testing.T) {
	a, err := New(llm.Fake{})
	if err != nil {
		t.Fatal(err)
	}
	var inputErr *agentkit.InputError
	for _, in := range []string{`{"message":"  "}`, `{"message":"` + strings.Repeat("a", maxMessage+1) + `"}`, `{"text":"hi"}`} {
		if _, err := a.Run(context.Background(), json.RawMessage(in)); !errors.As(err, &inputErr) {
			t.Errorf("%.40s: got %v, want an InputError", in, err)
		}
	}
}

// recorder is the fake model, keeping each request it gets.
type recorder struct {
	llm.Fake
	reqs []*model.LLMRequest
}

func (r *recorder) GenerateContent(ctx context.Context, req *model.LLMRequest, stream bool) iter.Seq2[*model.LLMResponse, error] {
	r.reqs = append(r.reqs, req)
	return r.Fake.GenerateContent(ctx, req, stream)
}

func TestHelloThinksLow(t *testing.T) {
	m := &recorder{}
	a, err := New(m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Run(context.Background(), json.RawMessage(`{"message":"hi"}`)); err != nil {
		t.Fatal(err)
	}
	if len(m.reqs) != 1 || m.reqs[0].Config == nil || m.reqs[0].Config.ThinkingConfig == nil ||
		m.reqs[0].Config.ThinkingConfig.ThinkingLevel != genai.ThinkingLevelLow {
		t.Errorf("requests = %+v, want one that asks for low thinking", m.reqs)
	}
}
