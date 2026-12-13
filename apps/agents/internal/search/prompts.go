package search

import (
	"embed"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
)

// The search request is a prompt, in prompts/search.md, not code.
//
//go:embed prompts
var promptFiles embed.FS

var prompts = agentkit.MustLoadPrompts(promptFiles)
