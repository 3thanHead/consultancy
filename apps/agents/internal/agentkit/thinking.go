package agentkit

import (
	"google.golang.org/genai"
)

// Thinking turns a run's "thinking" input into ADK's setting, for an agent's
// GenerateContentConfig: "off", "low", "medium" or "high", or empty for the
// model's own default (nil). Thinking first can make a model's choices
// better, and takes most of a run's time on a local one.
func Thinking(level string) (*genai.ThinkingConfig, error) {
	switch level {
	case "":
		return nil, nil
	case "off":
		return &genai.ThinkingConfig{ThinkingBudget: genai.Ptr[int32](0)}, nil
	case "low":
		return &genai.ThinkingConfig{ThinkingLevel: genai.ThinkingLevelLow}, nil
	case "medium":
		return &genai.ThinkingConfig{ThinkingLevel: genai.ThinkingLevelMedium}, nil
	case "high":
		return &genai.ThinkingConfig{ThinkingLevel: genai.ThinkingLevelHigh}, nil
	}
	return nil, Invalid("thinking must be off, low, medium or high")
}
