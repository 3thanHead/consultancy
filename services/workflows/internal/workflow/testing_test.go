package workflow

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/3thanHead/consultancy/pkg/config"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter/database"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter/kv"
	"github.com/3thanHead/consultancy/services/workflows/internal/adapter/text"
	"github.com/3thanHead/consultancy/services/workflows/scripts"
)

// testRegistry has the real adapters plus a "test" adapter whose actions
// fail, misbehave or record what they got.
func testRegistry(t *testing.T) *adapter.Registry {
	t.Helper()
	reg, err := adapter.NewRegistry(text.Adapter(), kv.Adapter(kv.NewMemory()), database.Adapter(config.Secret{}), scripts.Adapter(), adapter.Adapter{
		Name: "test",
		Actions: map[string]adapter.Action{
			"fail": {
				Outputs: []string{"never"},
				Run: func(context.Context, map[string]string) (map[string]string, error) {
					return nil, errors.New("it broke")
				},
			},
			"echo": {
				Inputs:  map[string]adapter.Input{"value": {Required: true}, "extra": {}},
				Outputs: []string{"value"},
				Run: func(_ context.Context, in map[string]string) (map[string]string, error) {
					return map[string]string{"value": in["value"] + in["extra"]}, nil
				},
			},
			"undeclared": {
				Outputs: []string{"value"},
				Run: func(context.Context, map[string]string) (map[string]string, error) {
					return map[string]string{"value": "x", "secret": "y"}, nil
				},
			},
			"block": {
				Outputs: []string{"value"},
				Run: func(ctx context.Context, _ map[string]string) (map[string]string, error) {
					<-ctx.Done()
					return nil, ctx.Err()
				},
			},
			"missing": {
				Outputs: []string{"value"},
				Run: func(context.Context, map[string]string) (map[string]string, error) {
					return map[string]string{}, nil
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func discard() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func mustParse(t *testing.T, reg *adapter.Registry, src string) *Definition {
	t.Helper()
	d, err := Parse([]byte(src), reg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return d
}
