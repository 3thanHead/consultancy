package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"google.golang.org/adk/model"
	"google.golang.org/genai"

	"github.com/3thanHead/consultancy/packages/go/config"
)

// OpenAIConfig points an OpenAI model at an OpenAI-compatible chat
// completions API: Ollama's (#536), or a hosted provider of the same
// open-weight model, by URL and key.
type OpenAIConfig struct {
	// Provider names the API in errors, such as "ollama".
	Provider string
	// BaseURL is the API's root, ending in /v1, such as
	// http://localhost:11434/v1.
	BaseURL string
	Model   string
	// APIKey is sent as a bearer token when set. Ollama needs none; the
	// home lab's proxy in front of it does (#311).
	APIKey config.Secret
	// Timeout caps one model call, from connecting to the last byte of the
	// answer. A local model reading a long prompt can take a while.
	Timeout time.Duration
	// DialTimeout caps connecting, so a run fails fast when the API isn't
	// running. 5 seconds if not set.
	DialTimeout time.Duration
	// OllamaRoot, when set, says the API is Ollama's, at this address
	// (without /v1). Ollama cuts off a prompt longer than the model's
	// context without saying so, so a call whose prompt fills the context
	// fails instead (see ollama.go).
	OllamaRoot string
}

// OpenAI is a model.LLM that talks to an OpenAI-compatible
// /chat/completions API, with tool calling. Asked to stream, it gives the
// answer a piece at a time, then whole (see openai_stream.go).
type OpenAI struct {
	cfg    OpenAIConfig
	client *http.Client
}

// maxAnswerBytes caps how much of an answer is read.
const maxAnswerBytes = 8 << 20

// NewOpenAI returns a model for cfg. It makes no request.
func NewOpenAI(cfg OpenAIConfig) (*OpenAI, error) {
	if cfg.BaseURL == "" || cfg.Model == "" {
		return nil, errors.New("an OpenAI-compatible model needs a URL and a model name")
	}
	if cfg.Provider == "" {
		cfg.Provider = "openai-compatible"
	}
	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = 5 * time.Second
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: cfg.DialTimeout}).DialContext
	return &OpenAI{cfg: cfg, client: &http.Client{Transport: transport, Timeout: cfg.Timeout}}, nil
}

// Name implements model.LLM.
func (m *OpenAI) Name() string { return m.cfg.Model }

// GenerateContent implements model.LLM.
func (m *OpenAI) GenerateContent(ctx context.Context, req *model.LLMRequest, stream bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		if stream {
			m.stream(ctx, req, yield)
			return
		}
		resp, err := m.generate(ctx, req)
		yield(resp, err)
	}
}

func (m *OpenAI) generate(ctx context.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
	body, err := m.chatRequest(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", m.cfg.Provider, err)
	}
	resp, err := m.post(ctx, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
	if err != nil {
		return nil, fmt.Errorf("%s: reading the answer: %w", m.cfg.Provider, err)
	}
	var answer chatResponse
	if err := json.Unmarshal(data, &answer); err != nil {
		return nil, fmt.Errorf("%s: the answer isn't JSON: %w", m.cfg.Provider, err)
	}
	if answer.Error != nil {
		return nil, fmt.Errorf("%s: %s", m.cfg.Provider, answer.Error.Message)
	}
	return m.finish(ctx, answer)
}

// post sends a request, and returns the API's response if it's a 200. The
// caller closes its body.
func (m *OpenAI) post(ctx context.Context, body *chatRequest) (*http.Response, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", m.cfg.Provider, err)
	}
	for retry := 0; ; retry++ {
		resp, err := m.postOnce(ctx, payload)
		if err == nil || retry == toolCallRetries || !errors.Is(err, errToolCallParse) {
			return resp, err
		}
		slog.Warn("model wrote a tool call the API couldn't read; asking again", "provider", m.cfg.Provider, "model", m.cfg.Model, "retry", retry+1)
	}
}

// errToolCallParse marks the API's answer that it couldn't read the tool
// call the model wrote. gpt-oss on Ollama sometimes writes its reasoning
// into a tool call, and Ollama answers HTTP 500 "error parsing tool call"
// (#573). The same request again usually gets a clean call.
var errToolCallParse = errors.New("the model's tool call couldn't be read")

// toolCallRetries is how many more times post sends a request whose
// answer was errToolCallParse.
const toolCallRetries = 2

// postOnce sends payload once.
func (m *OpenAI) postOnce(ctx context.Context, payload []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.cfg.BaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", m.cfg.Provider, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if m.cfg.APIKey.IsSet() {
		req.Header.Set("Authorization", "Bearer "+m.cfg.APIKey.Reveal())
	}
	resp, err := m.client.Do(req)
	if err != nil {
		var opErr *net.OpError
		if errors.As(err, &opErr) && opErr.Op == "dial" {
			return nil, fmt.Errorf("%s isn't reachable at %s: is it running? (%w)", m.cfg.Provider, m.cfg.BaseURL, err)
		}
		return nil, fmt.Errorf("%s: %w", m.cfg.Provider, err)
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
		if err != nil {
			return nil, fmt.Errorf("%s: reading the answer: %w", m.cfg.Provider, err)
		}
		msg := errorMessage(data)
		if strings.Contains(msg, "error parsing tool call") {
			return nil, fmt.Errorf("%s: HTTP %d: %s (%w)", m.cfg.Provider, resp.StatusCode, msg, errToolCallParse)
		}
		return nil, fmt.Errorf("%s: HTTP %d: %s", m.cfg.Provider, resp.StatusCode, msg)
	}
	return resp, nil
}

// finish checks a whole answer and turns it into ADK's response.
func (m *OpenAI) finish(ctx context.Context, answer chatResponse) (*model.LLMResponse, error) {
	if len(answer.Choices) == 0 {
		return nil, fmt.Errorf("%s: the answer has no choices", m.cfg.Provider)
	}
	if m.cfg.OllamaRoot != "" && answer.Usage != nil {
		if err := m.checkOllamaContext(ctx, answer.Usage.PromptTokens); err != nil {
			return nil, fmt.Errorf("%s: %w", m.cfg.Provider, err)
		}
	}
	return toLLMResponse(answer), nil
}

// The OpenAI chat completions wire format, as much of it as we use.

type chatRequest struct {
	Model          string          `json:"model"`
	Messages       []chatMessage   `json:"messages"`
	Tools          []chatTool      `json:"tools,omitempty"`
	Temperature    *float32        `json:"temperature,omitempty"`
	TopP           *float32        `json:"top_p,omitempty"`
	MaxTokens      int32           `json:"max_tokens,omitempty"`
	Stop           []string        `json:"stop,omitempty"`
	Seed           *int32          `json:"seed,omitempty"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
	// ReasoningEffort is how much the model thinks first: none, low, medium or
	// high. Empty leaves it to the model.
	ReasoningEffort string         `json:"reasoning_effort,omitempty"`
	Stream          bool           `json:"stream"`
	StreamOptions   *streamOptions `json:"stream_options,omitempty"`
}

type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type chatMessage struct {
	Role       string     `json:"role"`
	Content    *string    `json:"content"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type toolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function callFunction `json:"function"`
}

type callFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type chatTool struct {
	Type     string       `json:"type"`
	Function toolFunction `json:"function"`
}

type toolFunction struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Parameters  any    `json:"parameters"`
}

type responseFormat struct {
	Type       string      `json:"type"`
	JSONSchema *jsonSchema `json:"json_schema,omitempty"`
}

type jsonSchema struct {
	Name   string `json:"name"`
	Schema any    `json:"schema"`
}

type chatResponse struct {
	Choices []chatChoice `json:"choices"`
	Usage   *chatUsage   `json:"usage"`
	Model   string       `json:"model"`
	Error   *apiError    `json:"error"`
}

type chatChoice struct {
	Message      chatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

type chatUsage struct {
	PromptTokens     int32 `json:"prompt_tokens"`
	CompletionTokens int32 `json:"completion_tokens"`
	TotalTokens      int32 `json:"total_tokens"`
}

type apiError struct {
	Message string `json:"message"`
}

// chatRequest turns ADK's request into a chat completions request.
func (m *OpenAI) chatRequest(req *model.LLMRequest) (*chatRequest, error) {
	out := &chatRequest{Model: m.cfg.Model}
	cfg := req.Config
	if cfg == nil {
		cfg = &genai.GenerateContentConfig{}
	}
	if sys := textOf(cfg.SystemInstruction); sys != "" {
		out.Messages = append(out.Messages, chatMessage{Role: "system", Content: &sys})
	}
	msgs, err := toMessages(req.Contents)
	if err != nil {
		return nil, err
	}
	out.Messages = append(out.Messages, msgs...)

	for _, t := range cfg.Tools {
		if t == nil {
			continue
		}
		if len(t.FunctionDeclarations) == 0 {
			return nil, errors.New("only function tools work with this model, not built-in tools such as Google Search")
		}
		for _, fd := range t.FunctionDeclarations {
			params := fd.ParametersJsonSchema
			if params == nil && fd.Parameters != nil {
				params = jsonSchemaOf(fd.Parameters)
			}
			if params == nil {
				params = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			out.Tools = append(out.Tools, chatTool{Type: "function", Function: toolFunction{
				Name: fd.Name, Description: fd.Description, Parameters: params,
			}})
		}
	}

	out.ReasoningEffort = reasoningEffort(cfg.ThinkingConfig)
	out.Temperature, out.TopP, out.MaxTokens, out.Stop, out.Seed = cfg.Temperature, cfg.TopP, cfg.MaxOutputTokens, cfg.StopSequences, cfg.Seed
	switch {
	case cfg.ResponseJsonSchema != nil:
		out.ResponseFormat = &responseFormat{Type: "json_schema", JSONSchema: &jsonSchema{Name: "output", Schema: cfg.ResponseJsonSchema}}
	case cfg.ResponseSchema != nil:
		out.ResponseFormat = &responseFormat{Type: "json_schema", JSONSchema: &jsonSchema{Name: "output", Schema: jsonSchemaOf(cfg.ResponseSchema)}}
	case cfg.ResponseMIMEType == "application/json":
		out.ResponseFormat = &responseFormat{Type: "json_object"}
	}
	return out, nil
}

// reasoningEffort is ADK's thinking setting in OpenAI's terms. A budget of 0
// turns thinking off; any other budget, in tokens, has no equivalent.
func reasoningEffort(c *genai.ThinkingConfig) string {
	if c == nil {
		return ""
	}
	if c.ThinkingBudget != nil && *c.ThinkingBudget == 0 {
		return "none"
	}
	switch c.ThinkingLevel {
	case genai.ThinkingLevelMinimal, genai.ThinkingLevelLow:
		return "low"
	case genai.ThinkingLevelMedium:
		return "medium"
	case genai.ThinkingLevelHigh, genai.ThinkingLevelXhigh:
		return "high"
	}
	return ""
}

// toMessages turns ADK's contents into chat messages: text, the model's
// tool calls, and one "tool" message for each tool result. ADK removes the
// IDs it made up itself before it sends the history back, so a call
// without an ID gets one here, and its result is matched to it by name, in
// order.
func toMessages(contents []*genai.Content) ([]chatMessage, error) {
	var out []chatMessage
	var pending []toolCall // calls with no result yet
	generated := 0
	for _, c := range contents {
		if c == nil {
			continue
		}
		var text strings.Builder
		var calls []toolCall
		var results []chatMessage
		for _, p := range c.Parts {
			switch {
			case p == nil || p.Thought:
			case p.Text != "":
				text.WriteString(p.Text)
			case p.FunctionCall != nil:
				args, err := json.Marshal(p.FunctionCall.Args)
				if err != nil {
					return nil, fmt.Errorf("tool call %s: %w", p.FunctionCall.Name, err)
				}
				if p.FunctionCall.Args == nil {
					args = []byte("{}")
				}
				id := p.FunctionCall.ID
				if id == "" {
					generated++
					id = fmt.Sprintf("call_%d", generated)
				}
				call := toolCall{ID: id, Type: "function", Function: callFunction{Name: p.FunctionCall.Name, Arguments: string(args)}}
				calls = append(calls, call)
				pending = append(pending, call)
			case p.FunctionResponse != nil:
				fr := p.FunctionResponse
				id := fr.ID
				for i, call := range pending {
					if (id != "" && call.ID == id) || (id == "" && call.Function.Name == fr.Name) {
						id = call.ID
						pending = append(pending[:i], pending[i+1:]...)
						break
					}
				}
				if id == "" {
					return nil, fmt.Errorf("the result of tool %s has no matching call", fr.Name)
				}
				result, err := json.Marshal(fr.Response)
				if err != nil {
					return nil, fmt.Errorf("tool result %s: %w", fr.Name, err)
				}
				s := string(result)
				results = append(results, chatMessage{Role: "tool", Content: &s, ToolCallID: id})
			default:
				return nil, errors.New("this model takes only text, tool calls and tool results")
			}
		}
		if len(results) > 0 {
			out = append(out, results...)
		}
		if text.Len() == 0 && len(calls) == 0 {
			continue
		}
		msg := chatMessage{Role: "user"}
		if c.Role == genai.RoleModel {
			msg.Role = "assistant"
			msg.ToolCalls = calls
		}
		if text.Len() > 0 {
			s := text.String()
			msg.Content = &s
		}
		if msg.Role == "user" && msg.Content == nil {
			continue
		}
		out = append(out, msg)
	}
	return out, nil
}

// toLLMResponse turns the first choice into ADK's response. Arguments that
// aren't valid JSON become no arguments, so the tool refuses the call and
// tells the model why, rather than ending the run.
func toLLMResponse(answer chatResponse) *model.LLMResponse {
	choice := answer.Choices[0]
	content := &genai.Content{Role: genai.RoleModel}
	if choice.Message.Content != nil && *choice.Message.Content != "" {
		content.Parts = append(content.Parts, genai.NewPartFromText(*choice.Message.Content))
	}
	for i, call := range choice.Message.ToolCalls {
		args := map[string]any{}
		if strings.TrimSpace(call.Function.Arguments) != "" {
			if err := json.Unmarshal([]byte(call.Function.Arguments), &args); err != nil {
				args = map[string]any{}
			}
		}
		id := call.ID
		if id == "" {
			id = fmt.Sprintf("call_%d_%d", time.Now().UnixNano(), i)
		}
		content.Parts = append(content.Parts, &genai.Part{FunctionCall: &genai.FunctionCall{ID: id, Name: call.Function.Name, Args: args}})
	}
	if len(content.Parts) == 0 {
		content.Parts = append(content.Parts, genai.NewPartFromText(""))
	}
	resp := &model.LLMResponse{
		Content:      content,
		TurnComplete: true,
		FinishReason: finishReason(choice.FinishReason),
		ModelVersion: answer.Model,
	}
	if u := answer.Usage; u != nil {
		resp.UsageMetadata = &genai.GenerateContentResponseUsageMetadata{
			PromptTokenCount: u.PromptTokens, CandidatesTokenCount: u.CompletionTokens, TotalTokenCount: u.TotalTokens,
		}
	}
	return resp
}

func finishReason(r string) genai.FinishReason {
	switch r {
	case "stop", "tool_calls", "function_call":
		return genai.FinishReasonStop
	case "length":
		return genai.FinishReasonMaxTokens
	case "content_filter":
		return genai.FinishReasonSafety
	case "":
		return genai.FinishReasonUnspecified
	}
	return genai.FinishReasonOther
}

// errorMessage picks the message out of an error answer, or shows the
// start of the body.
func errorMessage(body []byte) string {
	var e struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && len(e.Error) > 0 {
		var withMessage apiError
		if json.Unmarshal(e.Error, &withMessage) == nil && withMessage.Message != "" {
			return withMessage.Message
		}
		var plain string
		if json.Unmarshal(e.Error, &plain) == nil && plain != "" {
			return plain
		}
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

func textOf(c *genai.Content) string {
	if c == nil {
		return ""
	}
	var b strings.Builder
	for _, p := range c.Parts {
		if p != nil && p.Text != "" && !p.Thought {
			if b.Len() > 0 {
				b.WriteString("\n\n")
			}
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

// jsonSchemaOf turns a genai schema (ADK's format) into a JSON Schema.
func jsonSchemaOf(s *genai.Schema) map[string]any {
	if s == nil {
		return nil
	}
	out := map[string]any{}
	if s.Type != "" && s.Type != genai.TypeUnspecified {
		t := strings.ToLower(string(s.Type))
		if s.Nullable != nil && *s.Nullable {
			out["type"] = []string{t, "null"}
		} else {
			out["type"] = t
		}
	}
	set := func(key string, v any, ok bool) {
		if ok {
			out[key] = v
		}
	}
	set("title", s.Title, s.Title != "")
	set("description", s.Description, s.Description != "")
	set("format", s.Format, s.Format != "")
	set("pattern", s.Pattern, s.Pattern != "")
	set("enum", s.Enum, len(s.Enum) > 0)
	set("default", s.Default, s.Default != nil)
	set("required", s.Required, len(s.Required) > 0)
	set("minimum", s.Minimum, s.Minimum != nil)
	set("maximum", s.Maximum, s.Maximum != nil)
	set("minItems", s.MinItems, s.MinItems != nil)
	set("maxItems", s.MaxItems, s.MaxItems != nil)
	set("minLength", s.MinLength, s.MinLength != nil)
	set("maxLength", s.MaxLength, s.MaxLength != nil)
	set("minProperties", s.MinProperties, s.MinProperties != nil)
	set("maxProperties", s.MaxProperties, s.MaxProperties != nil)
	if s.Items != nil {
		out["items"] = jsonSchemaOf(s.Items)
	}
	if len(s.Properties) > 0 {
		props := map[string]any{}
		for name, p := range s.Properties {
			props[name] = jsonSchemaOf(p)
		}
		out["properties"] = props
	}
	if len(s.AnyOf) > 0 {
		var alts []map[string]any
		for _, a := range s.AnyOf {
			alts = append(alts, jsonSchemaOf(a))
		}
		out["anyOf"] = alts
	}
	return out
}
