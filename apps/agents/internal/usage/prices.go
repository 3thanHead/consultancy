package usage

// Price is what a hosted model costs, in US dollars per million tokens.
type Price struct {
	// Model is named as AGENTS_MODEL names it.
	Model  string
	Input  float64
	Output float64
}

// HostedPrices are the hosted models a session's cost is estimated on.
// Check a price on the provider's pricing page before changing it, and
// say when you did.
var HostedPrices = []Price{
	// gpt-6-luna, for customer chatbots and automations (agents README, "The
	// model"), at OpenAI's prices on 2026-12-20.
	{Model: "openai/gpt-6-luna", Input: 0.10, Output: 0.50},
}

// Estimate is what a session's tokens would cost on one hosted model.
type Estimate struct {
	Model string `json:"model"`
	// InputPerMillion and OutputPerMillion are the prices it's worked out
	// from, in US dollars per million tokens.
	InputPerMillion  float64 `json:"input_per_million"`
	OutputPerMillion float64 `json:"output_per_million"`
	USD              float64 `json:"usd"`
}

// Estimates is what t would cost on each of prices.
func Estimates(t Tokens, prices []Price) []Estimate {
	out := make([]Estimate, 0, len(prices))
	for _, p := range prices {
		out = append(out, Estimate{
			Model:            p.Model,
			InputPerMillion:  p.Input,
			OutputPerMillion: p.Output,
			USD:              (float64(t.Input)*p.Input + float64(t.Output)*p.Output) / 1e6,
		})
	}
	return out
}

// Report is a session's usage so far, as the agents service sends it to
// staff after each model call.
type Report struct {
	Session string `json:"session"`
	// Model is the model the session ran on (AGENTS_MODEL), last.
	Model string `json:"model"`
	Tokens
	TotalTokens int64      `json:"total_tokens"`
	ModelCalls  int64      `json:"model_calls"`
	Estimates   []Estimate `json:"estimates"`
}

// Report is s as a Report, with its cost on each of prices.
func (s Session) Report(prices []Price) Report {
	return Report{
		Session:     s.ID,
		Model:       s.Model,
		Tokens:      s.Tokens,
		TotalTokens: s.Tokens.Total(),
		ModelCalls:  s.ModelCalls,
		Estimates:   Estimates(s.Tokens, prices),
	}
}
