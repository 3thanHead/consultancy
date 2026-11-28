// Package text is a pure-logic adapter: it checks and reshapes strings, with
// no integration behind it.
package text

import (
	"context"
	"errors"
	"net/mail"
	"strings"

	"github.com/3thanHead/consultancy/services/workflows/internal/adapter"
)

// Adapter returns the text adapter.
func Adapter() adapter.Adapter {
	value := map[string]adapter.Input{"value": {Description: "The text.", Required: true}}
	return adapter.Adapter{
		Name: "text",
		Actions: map[string]adapter.Action{
			"email": {
				Description: "Checks that value is one email address, and returns it trimmed and lowercased.",
				Inputs:      value,
				Outputs:     []string{"value"},
				Run:         email,
			},
			"slug": {
				Description: "Turns value into a lowercase ID of letters, digits and dashes.",
				Inputs:      value,
				Outputs:     []string{"value"},
				Run:         slug,
			},
		},
	}
}

func email(_ context.Context, in map[string]string) (map[string]string, error) {
	v := strings.TrimSpace(in["value"])
	addr, err := mail.ParseAddress(v)
	// Only a bare address: no display name, no list.
	if err != nil || addr.Name != "" || addr.Address != v || !strings.Contains(v[strings.LastIndex(v, "@")+1:], ".") {
		return nil, errors.New("value is not a valid email address")
	}
	return map[string]string{"value": strings.ToLower(v)}, nil
}

func slug(_ context.Context, in map[string]string) (map[string]string, error) {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(in["value"]) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}
	if b.Len() == 0 {
		return nil, errors.New("value has no letters or digits")
	}
	return map[string]string{"value": b.String()}, nil
}
