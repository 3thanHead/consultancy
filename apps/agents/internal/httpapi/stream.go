package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
)

// streamWriter writes a run as plain text while it goes on, for reading in
// a terminal: a label on its own line for each change of kind, such as
// [thinking] or [answer], the text as it comes, and a line for each tool
// call. The run's output comes last, as JSON under [output].
//
// The response starts with the first event, so a run that fails before it
// (bad input, no such agent) still gets its status code.
type streamWriter struct {
	w       http.ResponseWriter
	started bool
	kind    agentkit.StreamKind // of the open text, or empty
	midLine bool
}

func (s *streamWriter) event(e agentkit.StreamEvent) {
	switch e.Kind {
	case agentkit.StreamThinking, agentkit.StreamText:
		if s.kind != e.Kind {
			label := "[answer]"
			if e.Kind == agentkit.StreamThinking {
				label = "[thinking]"
			}
			s.line(label)
			s.kind = e.Kind
		}
		s.write(e.Text)
	case agentkit.StreamToolCall:
		s.line("[" + e.Tool + "] " + e.Text)
	case agentkit.StreamToolResult:
		result := "done"
		if e.Text != "" {
			result = "failed: " + e.Text
		}
		s.line("[" + e.Tool + "] " + result)
	}
	_ = http.NewResponseController(s.w).Flush()
}

func (s *streamWriter) output(out any) {
	s.line("[output]")
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false) // it's read in a terminal: "&", not "\u0026"
	if err := enc.Encode(out); err != nil {
		s.fail("the output isn't JSON")
		return
	}
	s.line(strings.TrimSuffix(b.String(), "\n"))
}

// fail ends a stream that has started: its status is already sent.
func (s *streamWriter) fail(msg string) { s.line("[error] " + msg) }

// line writes text on a line of its own, and ends any open text.
func (s *streamWriter) line(text string) {
	if s.midLine {
		s.write("\n")
	}
	s.write(text + "\n")
	s.kind = ""
}

func (s *streamWriter) write(text string) {
	if text = printable(text); text == "" {
		return
	}
	if !s.started {
		s.started = true
		h := s.w.Header()
		h.Set("Content-Type", "text/plain; charset=utf-8")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		s.w.WriteHeader(http.StatusOK)
	}
	_, _ = io.WriteString(s.w, text)
	s.midLine = !strings.HasSuffix(text, "\n")
}

// printable drops control characters: the model repeats what web pages say,
// and an escape sequence could change the reader's terminal.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && (r < 0x20 || (r >= 0x7f && r < 0xa0)) {
			return -1
		}
		return r
	}, s)
}
