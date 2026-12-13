package hello

import (
	"embed"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
)

// The agent's prompts are in prompts/, not code.
//
//go:embed prompts
var promptFiles embed.FS

var prompts = agentkit.MustLoadPrompts(promptFiles)
