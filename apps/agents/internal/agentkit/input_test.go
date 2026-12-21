package agentkit

import (
	"encoding/json"
	"testing"
)

type sampleInput struct {
	Message string   `json:"message" jsonschema:"What you say."`
	Tags    []string `json:"tags"`
	Count   int      `json:"count"`
	Nested  []struct {
		Name string `json:"name"`
	} `json:"nested"`
}

func TestInputSchema(t *testing.T) {
	s := InputSchema[sampleInput]("message")
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Type       string
		Required   []string
		Properties map[string]struct {
			Type        any
			Description string
			Items       struct{ Type any }
		}
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Type != "object" || len(got.Required) != 1 || got.Required[0] != "message" {
		t.Errorf("type %q, required %v: want an object that requires only message", got.Type, got.Required)
	}
	for name, want := range map[string]string{"message": "string", "tags": "array", "count": "integer", "nested": "array"} {
		if p := got.Properties[name]; p.Type != want {
			t.Errorf("%s: type %v, want %q (never null)", name, p.Type, want)
		}
	}
	if got.Properties["message"].Description != "What you say." {
		t.Errorf("message: no description from its tag: %s", b)
	}
	if got.Properties["tags"].Items.Type != "string" {
		t.Errorf("tags: items %v, want strings", got.Properties["tags"].Items.Type)
	}
}

func TestInputSchemaPanicsOnMistakes(t *testing.T) {
	for name, f := range map[string]func(){
		"not a struct":         func() { InputSchema[string]() },
		"unknown required one": func() { InputSchema[sampleInput]("nope") },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("no panic")
				}
			}()
			f()
		})
	}
}

func TestAdvanced(t *testing.T) {
	s := InputSchema[sampleInput]("message")
	Advanced(s, "tags", "count")
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Properties map[string]map[string]any
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]any{"tags": true, "count": true, "message": nil} {
		if v := got.Properties[name]["x-advanced"]; v != want {
			t.Errorf("%s: x-advanced = %v, want %v", name, v, want)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("an unknown field: no panic")
		}
	}()
	Advanced(s, "nope")
}
