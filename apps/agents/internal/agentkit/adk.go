package agentkit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"
	"google.golang.org/genai"
)

const appName = "agents"

// NewRunner returns an ADK runner for a, keeping sessions in memory.
func NewRunner(a agent.Agent) (*runner.Runner, error) {
	r, err := runner.New(runner.Config{
		AppName:           appName,
		Agent:             a,
		SessionService:    session.InMemoryService(),
		AutoCreateSession: true,
	})
	if err != nil {
		return nil, fmt.Errorf("agent %s: %w", a.Name(), err)
	}
	return r, nil
}

// RunText sends message to r's agent in a new session, so each run starts
// with no history, and returns the text of its final reply. With a context
// from WithStream, it also sends what happens on the way.
func RunText(ctx context.Context, r *runner.Runner, message string) (string, error) {
	return NewConversation(r).Send(ctx, message)
}

// Conversation is one session with a runner's agent: each Send carries on
// from the last, so a harness can ask a model that stopped early to go on.
type Conversation struct {
	r  *runner.Runner
	id string
}

// NewConversation starts a session with no history.
func NewConversation(r *runner.Runner) *Conversation {
	return &Conversation{r: r, id: "run-" + newID()}
}

// Send sends message and returns the text of the agent's final reply, as
// RunText does.
func (c *Conversation) Send(ctx context.Context, message string) (string, error) {
	var reply strings.Builder
	msg := genai.NewContentFromText(message, genai.RoleUser)
	stream := streamer{emit: streamFrom(ctx)}
	var cfg agent.RunConfig
	if stream.emit != nil {
		cfg.StreamingMode = agent.StreamingModeSSE
	}
	for event, err := range c.r.Run(ctx, "api", c.id, msg, cfg) {
		if err != nil {
			return "", err
		}
		if event.ErrorCode != "" {
			return "", fmt.Errorf("model error %s: %s", event.ErrorCode, event.ErrorMessage)
		}
		stream.event(event)
		if event.Partial || !event.IsFinalResponse() || event.Content == nil {
			continue
		}
		for _, p := range event.Content.Parts {
			if p != nil && p.Text != "" && !p.Thought {
				reply.WriteString(p.Text)
			}
		}
	}
	return reply.String(), nil
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b) // never returns an error
	return hex.EncodeToString(b)
}
