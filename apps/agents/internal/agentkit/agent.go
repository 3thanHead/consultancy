// Package agentkit is what every agent is built from: the Agent contract the
// registry runs, input decoding and errors, prompts kept in files, the ADK
// runner, and the harness pieces (a model-call budget, tool error logging)
// that any agent with tools uses. It knows nothing about any one agent.
package agentkit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
)

// Agent is one agent the service runs. Run takes the agent's own JSON input
// and returns its output, which is sent back as JSON.
type Agent interface {
	Info() Info
	Run(ctx context.Context, input json.RawMessage) (any, error)
}

// Info describes an agent.
type Info struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Input is the JSON Schema of a run's input (see InputSchema).
	Input *jsonschema.Schema `json:"input"`
}

// InputError is a problem with a run's input; the caller gets a 400 with its
// message.
type InputError struct{ msg string }

func (e *InputError) Error() string { return e.msg }

// Invalid returns an InputError.
func Invalid(format string, args ...any) error {
	return &InputError{msg: fmt.Sprintf(format, args...)}
}

// DecodeInput decodes a run's input into v, refusing unknown fields, and
// returns an InputError naming the expected shape when it doesn't fit.
func DecodeInput(input json.RawMessage, v any, shape string) error {
	if err := json.Unmarshal(input, v); err != nil {
		return Invalid("input must be a JSON object: %s", shape)
	}
	// A second pass with unknown fields disallowed catches typos.
	dec := json.NewDecoder(bytes.NewReader(input))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return Invalid("input must be a JSON object: %s (%v)", shape, err)
	}
	return nil
}
