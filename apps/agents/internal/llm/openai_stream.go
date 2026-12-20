package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

// maxStreamBytes caps how much of a streamed answer is read. Each token
// comes in its own few hundred bytes of JSON, so it's well above
// maxAnswerBytes, which caps one line.
const maxStreamBytes = 64 << 20

// chatChunk is one piece of a streamed answer.
type chatChunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
			// A model's thinking isn't in OpenAI's format: Ollama, Groq and
			// OpenRouter call it reasoning, others reasoning_content.
			Reasoning        string `json:"reasoning"`
			ReasoningContent string `json:"reasoning_content"`
			ToolCalls        []struct {
				Index int `json:"index"`
				toolCall
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *chatUsage `json:"usage"`
	Model string     `json:"model"`
	Error *apiError  `json:"error"`
}

// readStream reads a streamed answer (server-sent events), gives each piece
// of text and thinking to piece, and returns the whole answer. It stops
// with errStopped when piece returns false.
func readStream(body io.Reader, piece func(text string, thought bool) bool) (chatResponse, error) {
	var answer chatResponse
	var content strings.Builder
	var calls []toolCall
	at := map[int]int{} // a call's index in the stream → its place in calls
	finish, done := "", false

	lines := bufio.NewScanner(io.LimitReader(body, maxStreamBytes))
	lines.Buffer(nil, maxAnswerBytes)
	for !done && lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data:")
		if !ok {
			continue // a blank line, a comment or an event name
		}
		if data = strings.TrimSpace(data); data == "[DONE]" {
			done = true
			continue
		}
		var chunk chatChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return answer, fmt.Errorf("a piece of the answer isn't JSON: %w", err)
		}
		if chunk.Error != nil {
			return answer, errors.New(chunk.Error.Message)
		}
		if chunk.Model != "" {
			answer.Model = chunk.Model
		}
		if chunk.Usage != nil {
			answer.Usage = chunk.Usage
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		choice := chunk.Choices[0]
		if choice.FinishReason != "" {
			finish = choice.FinishReason
		}
		thought := choice.Delta.Reasoning
		if thought == "" {
			thought = choice.Delta.ReasoningContent
		}
		if thought != "" && !piece(thought, true) {
			return answer, errStopped
		}
		if text := choice.Delta.Content; text != "" {
			content.WriteString(text)
			if !piece(text, false) {
				return answer, errStopped
			}
		}
		for _, d := range choice.Delta.ToolCalls {
			// A call's arguments can come in pieces, under one index. A new
			// ID is a new call, even from an API that repeats the index.
			i, seen := at[d.Index]
			if !seen || (d.ID != "" && calls[i].ID != "" && d.ID != calls[i].ID) {
				i = len(calls)
				at[d.Index] = i
				calls = append(calls, toolCall{Type: "function"})
			}
			if d.ID != "" {
				calls[i].ID = d.ID
			}
			if d.Function.Name != "" {
				calls[i].Function.Name = d.Function.Name
			}
			calls[i].Function.Arguments += d.Function.Arguments
		}
	}
	if err := lines.Err(); err != nil {
		return answer, fmt.Errorf("reading the answer: %w", err)
	}
	// Half a tool call or half an answer must not pass for a whole one.
	if !done && finish == "" {
		return answer, errors.New("the answer was cut off before its end")
	}
	text := content.String()
	answer.Choices = []chatChoice{{
		Message:      chatMessage{Role: "assistant", Content: &text, ToolCalls: calls},
		FinishReason: finish,
	}}
	return answer, nil
}

// errStopped means the caller stopped reading the answer.
var errStopped = errors.New("stopped reading the answer")

// stream asks for the answer a piece at a time. It yields each piece as a
// partial response, then the whole answer, as generate returns it.
func (m *OpenAI) stream(ctx context.Context, req *model.LLMRequest, yield func(*model.LLMResponse, error) bool) {
	body, err := m.chatRequest(req)
	if err != nil {
		yield(nil, fmt.Errorf("%s: %w", m.cfg.Provider, err))
		return
	}
	body.Stream, body.StreamOptions = true, &streamOptions{IncludeUsage: true}
	resp, err := m.post(ctx, body)
	if err != nil {
		yield(nil, err)
		return
	}
	defer resp.Body.Close()
	answer, err := readStream(resp.Body, func(text string, thought bool) bool {
		return yield(&model.LLMResponse{
			Content: &genai.Content{Role: genai.RoleModel, Parts: []*genai.Part{{Text: text, Thought: thought}}},
			Partial: true,
		}, nil)
	})
	if errors.Is(err, errStopped) {
		return
	}
	if err != nil {
		yield(nil, fmt.Errorf("%s: %w", m.cfg.Provider, err))
		return
	}
	yield(m.finish(ctx, answer))
}
