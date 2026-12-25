package llm

import (
	"context"
	"fmt"
	"iter"

	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

// Fake is a model that answers without calling anything. It's the local
// default. It repeats the last thing the user said, and never calls a tool:
// offered tools (as the leads agent does), it says so, and the run ends
// with nothing found. It reports its tokens as a real model does, at about
// four characters a token, so token counts show up locally too.
type Fake struct{}

// FakeNoTools is the fake model's answer when it's offered tools.
const FakeNoTools = "The fake model doesn't use tools, so it found nothing. Set AGENTS_MODEL=ollama/gpt-oss-agents (see the agents README) to run this agent for real."

// Name implements model.LLM.
func (Fake) Name() string { return "fake" }

// GenerateContent implements model.LLM.
func (Fake) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	reply := fmt.Sprintf("Hello from the fake model. You said: %q", lastUserText(req))
	if req.Config != nil && len(req.Config.Tools) > 0 {
		reply = FakeNoTools
	}
	return func(yield func(*model.LLMResponse, error) bool) {
		in, out := fakeTokens(promptChars(req)), fakeTokens(len(reply))
		yield(&model.LLMResponse{
			Content:      genai.NewContentFromText(reply, genai.RoleModel),
			TurnComplete: true,
			FinishReason: genai.FinishReasonStop,
			UsageMetadata: &genai.GenerateContentResponseUsageMetadata{
				PromptTokenCount: in, CandidatesTokenCount: out, TotalTokenCount: in + out,
			},
		}, nil)
	}
}

// fakeTokens is about how many tokens n characters are.
func fakeTokens(n int) int32 { return int32((n + 3) / 4) }

// promptChars counts the characters of a request's text: its instruction
// and every message.
func promptChars(req *model.LLMRequest) int {
	n := 0
	count := func(c *genai.Content) {
		if c == nil {
			return
		}
		for _, p := range c.Parts {
			if p != nil {
				n += len(p.Text)
			}
		}
	}
	if req.Config != nil {
		count(req.Config.SystemInstruction)
	}
	for _, c := range req.Contents {
		count(c)
	}
	return n
}

func lastUserText(req *model.LLMRequest) string {
	for i := len(req.Contents) - 1; i >= 0; i-- {
		c := req.Contents[i]
		if c == nil || c.Role != genai.RoleUser {
			continue
		}
		for _, p := range c.Parts {
			if p != nil && p.Text != "" {
				return p.Text
			}
		}
	}
	return ""
}
