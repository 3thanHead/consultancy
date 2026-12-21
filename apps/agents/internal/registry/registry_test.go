package registry_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
	"github.com/3thanHead/consultancy/apps/agents/internal/registry"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type stub struct {
	name  string
	input *jsonschema.Schema
}

var anyInput = agentkit.InputSchema[struct{}]()

func (s stub) Info() agentkit.Info {
	return agentkit.Info{Name: s.name, Description: "a stub", Input: s.input}
}
func (s stub) Run(_ context.Context, in json.RawMessage) (any, error) {
	return map[string]string{"got": string(in)}, nil
}

func TestRegistry(t *testing.T) {
	r, err := registry.New(quiet, stub{"b", anyInput}, stub{"a", anyInput})
	if err != nil {
		t.Fatal(err)
	}
	if got := r.List(); len(got) != 2 || got[0].Name != "a" || got[1].Name != "b" {
		t.Errorf("List() = %+v, want a then b", got)
	}
	out, err := r.Run(context.Background(), "a", json.RawMessage(`{"x":1}`))
	if err != nil || out.(map[string]string)["got"] != `{"x":1}` {
		t.Errorf("Run = %v, %v", out, err)
	}
	if _, err := r.Run(context.Background(), "nope", nil); !errors.Is(err, registry.ErrNotFound) {
		t.Errorf("unknown agent: got %v, want ErrNotFound", err)
	}
}

func TestRegistryRefusesDuplicateUnnamedAndUndescribedAgents(t *testing.T) {
	if _, err := registry.New(quiet, stub{"a", anyInput}, stub{"a", anyInput}); err == nil {
		t.Error("duplicate names: got no error")
	}
	if _, err := registry.New(quiet, stub{"", anyInput}); err == nil {
		t.Error("no name: got no error")
	}
	if _, err := registry.New(quiet, stub{"a", nil}); err == nil {
		t.Error("no input schema: got no error")
	}
}
