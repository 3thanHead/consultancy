package kv

import (
	"context"
	"testing"
)

func TestPutGet(t *testing.T) {
	a := Adapter(NewMemory())
	ctx := context.Background()

	out, err := a.Actions["get"].Run(ctx, map[string]string{"key": "k"})
	if err != nil || out["found"] != "false" || out["value"] != "" {
		t.Errorf("get before put = %v, %v", out, err)
	}
	out, err = a.Actions["put"].Run(ctx, map[string]string{"key": "k", "value": "v"})
	if err != nil || out["key"] != "k" {
		t.Errorf("put = %v, %v", out, err)
	}
	out, err = a.Actions["get"].Run(ctx, map[string]string{"key": "k"})
	if err != nil || out["found"] != "true" || out["value"] != "v" {
		t.Errorf("get after put = %v, %v", out, err)
	}
}
