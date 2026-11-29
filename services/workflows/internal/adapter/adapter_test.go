package adapter

import (
	"context"
	"strings"
	"testing"
)

func noop(context.Context, map[string]string) (map[string]string, error) { return nil, nil }

func TestRegistry(t *testing.T) {
	reg, err := NewRegistry(Adapter{Name: "a", Actions: map[string]Action{"x": {Run: noop}, "y": {Run: noop}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Lookup("a/x"); !ok {
		t.Error("a/x not found")
	}
	if _, ok := reg.Lookup("a/z"); ok {
		t.Error("a/z found")
	}
	if got := strings.Join(reg.Names(), ","); got != "a/x,a/y" {
		t.Errorf("Names() = %s", got)
	}
}

func TestRegistryRejects(t *testing.T) {
	for name, adapters := range map[string][]Adapter{
		"duplicate adapter": {{Name: "a"}, {Name: "a"}},
		"bad adapter name":  {{Name: "A/b"}},
		"bad action name":   {{Name: "a", Actions: map[string]Action{"x/y": {Run: noop}}}},
		"no run":            {{Name: "a", Actions: map[string]Action{"x": {}}}},
	} {
		if _, err := NewRegistry(adapters...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
