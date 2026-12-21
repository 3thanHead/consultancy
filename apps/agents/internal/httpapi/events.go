package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
	"github.com/3thanHead/consultancy/apps/agents/internal/usage"
)

// runStream writes a run while it goes on: as text for a terminal
// (streamWriter, ?stream=true) or as JSON lines for a program
// (eventWriter, ?stream=events).
type runStream interface {
	event(agentkit.StreamEvent)
	// usage is the session's tokens so far, after a model call.
	usage(usage.Report)
	output(out any)
	// fail ends a stream that has started: its status is already sent.
	fail(msg string)
	// begun is true once the status is sent.
	begun() bool
}

// eventWriter writes a run as JSON lines (application/x-ndjson), one event
// a line, for a program such as the agents web app. Each line has a type:
//
//   - "thinking" and "answer": a piece of the model's reasoning or answer, in text;
//   - "tool_call": the model called tool, with its args;
//   - "tool_result": tool finished, with its error if it failed, or its note;
//   - "usage": a model call finished, with the session's usage so far;
//   - "output": the run's output, last;
//   - "error": the run failed after the stream had started, last.
//
// Like streamWriter, the response starts with the first event, so a run
// that fails before it still gets its status code.
type eventWriter struct {
	w       http.ResponseWriter
	started bool
}

type eventLine struct {
	Type   string          `json:"type"`
	Tool   string          `json:"tool,omitempty"`
	Text   string          `json:"text,omitempty"`
	Args   json.RawMessage `json:"args,omitempty"`
	Error  string          `json:"error,omitempty"`
	Note   string          `json:"note,omitempty"`
	Usage  *usage.Report   `json:"usage,omitempty"`
	Output any             `json:"output,omitempty"`
}

func (s *eventWriter) begun() bool { return s.started }

func (s *eventWriter) event(e agentkit.StreamEvent) {
	switch e.Kind {
	case agentkit.StreamThinking:
		s.write(eventLine{Type: "thinking", Text: e.Text})
	case agentkit.StreamText:
		s.write(eventLine{Type: "answer", Text: e.Text})
	case agentkit.StreamToolCall:
		args := json.RawMessage(e.Text)
		if !json.Valid(args) {
			args = json.RawMessage(`{}`)
		}
		s.write(eventLine{Type: "tool_call", Tool: e.Tool, Args: args})
	case agentkit.StreamToolResult:
		s.write(eventLine{Type: "tool_result", Tool: e.Tool, Error: e.Text, Note: e.Note})
	}
}

func (s *eventWriter) usage(u usage.Report) { s.write(eventLine{Type: "usage", Usage: &u}) }

func (s *eventWriter) output(out any) {
	if _, err := json.Marshal(out); err != nil {
		s.fail("the output isn't JSON")
		return
	}
	s.write(eventLine{Type: "output", Output: out})
}

func (s *eventWriter) fail(msg string) { s.write(eventLine{Type: "error", Error: msg}) }

func (s *eventWriter) write(line eventLine) {
	b, err := json.Marshal(line)
	if err != nil {
		return
	}
	if !s.started {
		s.started = true
		startStream(s.w, "application/x-ndjson")
	}
	_, _ = s.w.Write(append(b, '\n'))
	_ = http.NewResponseController(s.w).Flush()
}

// startStream sends a streamed run's headers and its 200.
func startStream(w http.ResponseWriter, contentType string) {
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	// Tells a proxy such as nginx to pass each piece on as it comes.
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
}
