package agentkit

import (
	"fmt"
	"slices"

	"github.com/google/jsonschema-go/jsonschema"
)

// InputSchema is the JSON Schema of an agent's input type T, for its Info:
// it tells a caller, such as the agents web app, which fields a run takes.
// Each field's description comes from its jsonschema tag. Only the named
// fields are required, whatever their JSON tags say, because the agent
// checks the rest itself. Add what a tag can't say, such as an enum or a
// limit, to the returned schema's Properties.
//
// The agents web app shows a chat box for an agent whose input has a
// "message" string, and a form for any other.
//
// It panics if T isn't a struct the schema can describe, or a required
// field isn't one of T's: both are mistakes in the agent's code.
func InputSchema[T any](required ...string) *jsonschema.Schema {
	s, err := jsonschema.For[T](nil)
	if err != nil {
		panic(fmt.Sprintf("agentkit: input schema: %v", err))
	}
	if s.Type != "object" {
		panic(fmt.Sprintf("agentkit: input schema: %T isn't a struct", *new(T)))
	}
	for _, name := range required {
		if s.Properties[name] == nil {
			panic(fmt.Sprintf("agentkit: input schema: %T has no field %q", *new(T), name))
		}
	}
	s.Required = required
	notNull(s)
	return s
}

// notNull makes slices and maps plain arrays and objects. The schema allows
// null for them, as Go's JSON encoding does, which only makes forms harder:
// leaving a field out is how a caller says "none".
func notNull(s *jsonschema.Schema) {
	if s == nil {
		return
	}
	if len(s.Types) == 2 && slices.Contains(s.Types, "null") {
		s.Type = s.Types[0]
		if s.Type == "null" {
			s.Type = s.Types[1]
		}
		s.Types = nil
	}
	notNull(s.Items)
	for _, p := range s.Properties {
		notNull(p)
	}
}

// Advanced marks the named fields of an input schema as advanced options
// ("x-advanced": true). The agents web app folds them under "More options",
// so its form shows only what most runs need. It panics on a name the
// schema doesn't have: a mistake in the agent's code.
func Advanced(s *jsonschema.Schema, names ...string) {
	for _, name := range names {
		p := s.Properties[name]
		if p == nil {
			panic(fmt.Sprintf("agentkit: advanced: no field %q", name))
		}
		if p.Extra == nil {
			p.Extra = map[string]any{}
		}
		p.Extra["x-advanced"] = true
	}
}
