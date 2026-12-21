package agentkit_test

import (
	"context"
	"errors"
	"iter"
	"slices"
	"testing"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/functiontool"
	"google.golang.org/genai"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
)

// scripted plays one turn per request: its partial responses when asked to
// stream, then the whole answer.
type scripted struct {
	turns   [][]*model.LLMResponse
	next    int
	streams []bool
}

func (*scripted) Name() string { return "scripted" }

func (s *scripted) GenerateContent(_ context.Context, _ *model.LLMRequest, stream bool) iter.Seq2[*model.LLMResponse, error] {
	turn := s.turns[s.next]
	s.next++
	s.streams = append(s.streams, stream)
	return func(yield func(*model.LLMResponse, error) bool) {
		for _, r := range turn {
			if (stream || !r.Partial) && !yield(r, nil) {
				return
			}
		}
	}
}

func piece(text string, thought bool) *model.LLMResponse {
	return &model.LLMResponse{Partial: true, Content: &genai.Content{Role: genai.RoleModel, Parts: []*genai.Part{{Text: text, Thought: thought}}}}
}

func whole(parts ...*genai.Part) *model.LLMResponse {
	return &model.LLMResponse{TurnComplete: true, Content: &genai.Content{Role: genai.RoleModel, Parts: parts}}
}

func callLookup(id, city string) *genai.Part {
	return &genai.Part{FunctionCall: &genai.FunctionCall{ID: id, Name: "lookup", Args: map[string]any{"city": city}}}
}

func TestRunTextStreams(t *testing.T) {
	turns := func() [][]*model.LLMResponse {
		return [][]*model.LLMResponse{
			{piece("Look it up.", true), whole(callLookup("1", "Boise & Nampa"))},
			{whole(callLookup("2", "Nowhere"))},
			{piece("It's ", false), piece("sunny.", false), whole(genai.NewPartFromText("It's sunny."))},
		}
	}
	type args struct {
		City string `json:"city"`
	}
	lookup, err := functiontool.New(functiontool.Config{Name: "lookup", Description: "Weather"}, func(_ agent.ToolContext, a args) (map[string]any, error) {
		if a.City == "Nowhere" {
			return nil, errors.New("no such city")
		}
		return map[string]any{"weather": "sunny", "note": "sunny in " + a.City}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	run := func(ctx context.Context, m *scripted) string {
		a, err := llmagent.New(llmagent.Config{Name: "weather", Model: m, Tools: []tool.Tool{lookup}})
		if err != nil {
			t.Fatal(err)
		}
		r, err := agentkit.NewRunner(a)
		if err != nil {
			t.Fatal(err)
		}
		reply, err := agentkit.RunText(ctx, r, "How's the weather?")
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}

	var got []agentkit.StreamEvent
	m := &scripted{turns: turns()}
	if reply := run(agentkit.WithStream(context.Background(), func(e agentkit.StreamEvent) { got = append(got, e) }), m); reply != "It's sunny." {
		t.Errorf("reply = %q", reply)
	}
	want := []agentkit.StreamEvent{
		{Kind: agentkit.StreamThinking, Text: "Look it up."},
		{Kind: agentkit.StreamToolCall, Tool: "lookup", Text: `{"city":"Boise & Nampa"}`},
		{Kind: agentkit.StreamToolResult, Tool: "lookup", Note: "sunny in Boise & Nampa"},
		{Kind: agentkit.StreamToolCall, Tool: "lookup", Text: `{"city":"Nowhere"}`},
		{Kind: agentkit.StreamToolResult, Tool: "lookup", Text: "no such city"},
		{Kind: agentkit.StreamText, Text: "It's "},
		{Kind: agentkit.StreamText, Text: "sunny."},
	}
	if !slices.Equal(got, want) {
		t.Errorf("events = %+v\nwant %+v", got, want)
	}

	// Without WithStream, the same run doesn't ask the model to stream.
	m = &scripted{turns: turns()}
	if reply := run(context.Background(), m); reply != "It's sunny." || slices.Contains(m.streams, true) {
		t.Errorf("reply = %q, streams = %v", reply, m.streams)
	}
}
