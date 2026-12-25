package agentkit

import (
	"context"
	"encoding/json"
	"strings"

	"google.golang.org/adk/session"
)

// StreamKind says what a StreamEvent holds.
type StreamKind string

// The kinds of StreamEvent.
const (
	StreamThinking   StreamKind = "thinking"    // the model's reasoning, a piece at a time
	StreamText       StreamKind = "text"        // the model's answer, a piece at a time
	StreamToolCall   StreamKind = "tool_call"   // the model called a tool: Text is its arguments, as JSON
	StreamToolResult StreamKind = "tool_result" // a tool finished: Text is its error, or empty, and Note its note
)

// StreamEvent is one step of a run, sent while the run goes on.
type StreamEvent struct {
	Kind StreamKind
	Tool string
	Text string
	// Note is a tool result's "note" field, if it has one: a few words for
	// staff on what the tool did, such as "read acme.com: online booking no".
	Note string
}

type streamKey struct{}

// WithStream returns a context that makes RunText stream: it asks the model
// for its answer a piece at a time, and calls emit, one call at a time, with
// each piece and each tool call. What the run returns stays the same.
func WithStream(ctx context.Context, emit func(StreamEvent)) context.Context {
	return context.WithValue(ctx, streamKey{}, emit)
}

func streamFrom(ctx context.Context) func(StreamEvent) {
	emit, _ := ctx.Value(streamKey{}).(func(StreamEvent))
	return emit
}

// streamer turns ADK's events into StreamEvents.
type streamer struct {
	emit func(StreamEvent)
	// sent is true when pieces of the answer being written were sent. The
	// whole answer comes last, and is sent only if no piece was: a model
	// that doesn't stream, such as the fake one, sends nothing else.
	sent bool
}

func (s *streamer) event(e *session.Event) {
	if s.emit == nil || e.Content == nil {
		return
	}
	for _, p := range e.Content.Parts {
		switch {
		case p == nil:
		case p.FunctionCall != nil && !e.Partial:
			s.emit(StreamEvent{Kind: StreamToolCall, Tool: p.FunctionCall.Name, Text: argsJSON(p.FunctionCall.Args)})
		case p.FunctionResponse != nil && !e.Partial:
			// Only an error or a note is sent: a result can be a whole web page.
			ev := StreamEvent{Kind: StreamToolResult, Tool: p.FunctionResponse.Name}
			ev.Note, _ = p.FunctionResponse.Response["note"].(string)
			switch err := p.FunctionResponse.Response["error"].(type) {
			case string:
				ev.Text = err
			case error:
				ev.Text = err.Error()
			}
			s.emit(ev)
		case p.Text != "" && (e.Partial || !s.sent):
			kind := StreamText
			if p.Thought {
				kind = StreamThinking
			}
			s.emit(StreamEvent{Kind: kind, Text: p.Text})
		}
	}
	s.sent = e.Partial
}

// argsJSON is a tool call's arguments as JSON, for a person to read.
func argsJSON(args map[string]any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if args == nil || enc.Encode(args) != nil {
		return "{}"
	}
	return strings.TrimSpace(b.String())
}
