package agentkit_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/3thanHead/consultancy/apps/agents/internal/agentkit"
)

func TestDecodeInput(t *testing.T) {
	var v struct {
		Message string `json:"message"`
	}
	var inputErr *agentkit.InputError
	for _, bad := range []string{`{"msg":"hi"}`, `[1]`, `"hi"`} {
		if err := agentkit.DecodeInput(json.RawMessage(bad), &v, "{}"); !errors.As(err, &inputErr) {
			t.Errorf("%s: got %v, want an InputError", bad, err)
		}
	}
	if err := agentkit.DecodeInput(json.RawMessage(`{"message":"hi"}`), &v, "{}"); err != nil || v.Message != "hi" {
		t.Errorf("good input: got %v, %q", err, v.Message)
	}
}
