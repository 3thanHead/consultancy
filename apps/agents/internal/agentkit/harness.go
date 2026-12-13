package agentkit

import (
	"fmt"
	"log/slog"
	"sync"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/tool"
	"google.golang.org/genai"
)

// A harness is what a model may do in the system during one run: the tools
// an agent gives it, and the limits on them. ADK's runner does the loop
// (model, then the tools it calls, then the model again, until it answers
// in text). Rules belong in the tools and in these callbacks, in code, never
// only in the prompt: a model can ignore its instruction, and a web page can
// try to give it new ones.

// ModelBudget caps one run's model requests. Its BeforeModel callback lets
// requests through until the budget is spent, then ends the run with a
// final answer instead of asking the model. Make one per run.
type ModelBudget struct {
	mu    sync.Mutex
	max   int
	used  int
	spent bool
}

// NewModelBudget returns a budget of max requests.
func NewModelBudget(max int) *ModelBudget { return &ModelBudget{max: max} }

// BeforeModel is an llmagent.BeforeModelCallback.
func (b *ModelBudget) BeforeModel(agent.CallbackContext, *model.LLMRequest) (*model.LLMResponse, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.used >= b.max {
		b.spent = true
		return &model.LLMResponse{
			Content:      genai.NewContentFromText("Stopped: the run used its model request budget.", genai.RoleModel),
			TurnComplete: true,
			FinishReason: genai.FinishReasonStop,
		}, nil
	}
	b.used++
	return nil, nil
}

// Used is how many requests the run made.
func (b *ModelBudget) Used() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.used
}

// Spent says why the run stopped, if the budget ended it.
func (b *ModelBudget) Spent() (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return fmt.Sprintf("the run used its %d model requests", b.max), b.spent
}

// LogToolErrors is an llmagent.AfterToolCallback that logs every tool call
// that failed. The model sees the error too, and usually works around it,
// so it's a warning.
func LogToolErrors(ctx agent.ToolContext, t tool.Tool, _, _ map[string]any, err error) (map[string]any, error) {
	if err != nil {
		slog.WarnContext(ctx, "agent tool failed", "agent", ctx.AgentName(), "tool", t.Name(), "error", err)
	}
	return nil, nil
}

var (
	_ llmagent.BeforeModelCallback = (*ModelBudget)(nil).BeforeModel
	_ llmagent.AfterToolCallback   = LogToolErrors
)
