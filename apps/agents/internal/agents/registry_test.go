package agents_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/3thanHead/consultancy/apps/agents/internal/agents"
)

type stub struct{ name string }

func (s stub) Info() agents.Info { return agents.Info{Name: s.name, Description: "a stub"} }
func (s stub) Run(_ context.Context, in json.RawMessage) (any, error) {
	return map[string]string{"got": string(in)}, nil
}

func TestRegistry(t *testing.T) {
	r, err := agents.NewRegistry(stub{"b"}, stub{"a"})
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
	if _, err := r.Run(context.Background(), "nope", nil); !errors.Is(err, agents.ErrNotFound) {
		t.Errorf("unknown agent: got %v, want ErrNotFound", err)
	}
}

func TestRegistryRefusesDuplicateAndUnnamedAgents(t *testing.T) {
	if _, err := agents.NewRegistry(stub{"a"}, stub{"a"}); err == nil {
		t.Error("duplicate names: got no error")
	}
	if _, err := agents.NewRegistry(stub{""}); err == nil {
		t.Error("no name: got no error")
	}
}

func TestDecodeInput(t *testing.T) {
	var v struct {
		Message string `json:"message"`
	}
	var inputErr *agents.InputError
	for _, bad := range []string{`{"msg":"hi"}`, `[1]`, `"hi"`} {
		if err := agents.DecodeInput(json.RawMessage(bad), &v, "{}"); !errors.As(err, &inputErr) {
			t.Errorf("%s: got %v, want an InputError", bad, err)
		}
	}
	if err := agents.DecodeInput(json.RawMessage(`{"message":"hi"}`), &v, "{}"); err != nil || v.Message != "hi" {
		t.Errorf("good input: got %v, %q", err, v.Message)
	}
}
