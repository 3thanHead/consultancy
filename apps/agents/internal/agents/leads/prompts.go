package leads

import (
	"embed"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
)

// The agent's prompts are Markdown templates in prompts/, not code:
// instruction.md (the system instruction, with the consultancy's docs),
// brief.md (a run's first message), judge_now.md (read_website's reminder to
// decide), carry_on.md (sent when the model stops early) and tools/ (what
// each tool tells the model it does).
//
//go:embed prompts
var promptFiles embed.FS

var prompts = agentkit.MustLoadPrompts(promptFiles)
