package hello

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/3thanHead/consultancy/apps/agents/internal/agents"
	"github.com/3thanHead/consultancy/apps/agents/internal/models"
)

func TestHello(t *testing.T) {
	a, err := New(models.Fake{})
	if err != nil {
		t.Fatal(err)
	}
	out, err := a.Run(context.Background(), json.RawMessage(`{"message":"I'm Ada"}`))
	if err != nil {
		t.Fatal(err)
	}
	if reply := out.(Output).Reply; !strings.Contains(reply, `"I'm Ada"`) {
		t.Errorf("reply %q doesn't answer the message", reply)
	}
}

func TestHelloRefusesBadMessages(t *testing.T) {
	a, err := New(models.Fake{})
	if err != nil {
		t.Fatal(err)
	}
	var inputErr *agents.InputError
	for _, in := range []string{`{"message":"  "}`, `{"message":"` + strings.Repeat("a", maxMessage+1) + `"}`, `{"text":"hi"}`} {
		if _, err := a.Run(context.Background(), json.RawMessage(in)); !errors.As(err, &inputErr) {
			t.Errorf("%.40s: got %v, want an InputError", in, err)
		}
	}
}
