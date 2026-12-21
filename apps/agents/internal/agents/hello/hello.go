// Package hello is the hello-world agent: an old guild wizard who greets whoever
// writes to it and gives advice in character, in 13th-century English. It
// shows the shape of an agent that just talks to the model.
package hello

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/runner"
	"google.golang.org/genai"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
)

const (
	maxMessage  = 10_000
	description = "An old wizard of the Guild of the Silver Lantern who greets you and gives advice in 13th-century English. The hello-world agent."
)

// Agent is the hello agent.
type Agent struct{ runner *runner.Runner }

// Input is a run's input.
type Input struct {
	Message string `json:"message" jsonschema:"What you say to the agent."`
}

// input describes Input.
var input = func() *jsonschema.Schema {
	s := agentkit.InputSchema[Input]("message")
	s.Properties["message"].MinLength = jsonschema.Ptr(1)
	s.Properties["message"].MaxLength = jsonschema.Ptr(maxMessage)
	return s
}()

// Output is a run's output.
type Output struct {
	Reply string `json:"reply"`
}

// New builds the hello agent on m.
func New(m model.LLM) (*Agent, error) {
	instruction, err := prompts.Text("instruction.md")
	if err != nil {
		return nil, err
	}
	thinking, err := agentkit.Thinking("low")
	if err != nil {
		return nil, err
	}
	a, err := llmagent.New(llmagent.Config{
		Name:        "hello",
		Description: description,
		Model:       m,
		Instruction: instruction,
		// Low thinking: a greeting needs little planning, and on a local model
		// thinking is most of the wait before the first word. "off" is slower
		// still on gpt-oss, which can't turn it off.
		GenerateContentConfig: &genai.GenerateContentConfig{ThinkingConfig: thinking},
	})
	if err != nil {
		return nil, err
	}
	r, err := agentkit.NewRunner(a)
	if err != nil {
		return nil, err
	}
	return &Agent{runner: r}, nil
}

// Info implements agentkit.Agent.
func (a *Agent) Info() agentkit.Info {
	return agentkit.Info{Name: "hello", Description: description, Input: input}
}

// Run implements agentkit.Agent.
func (a *Agent) Run(ctx context.Context, input json.RawMessage) (any, error) {
	var in Input
	if err := agentkit.DecodeInput(input, &in, `{"message": "..."}`); err != nil {
		return nil, err
	}
	in.Message = strings.TrimSpace(in.Message)
	if in.Message == "" || len(in.Message) > maxMessage {
		return nil, agentkit.Invalid("message must be 1 to %d characters", maxMessage)
	}
	reply, err := agentkit.RunText(ctx, a.runner, in.Message)
	if err != nil {
		return nil, err
	}
	return Output{Reply: reply}, nil
}
