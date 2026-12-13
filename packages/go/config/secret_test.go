package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

const secretValue = "postgres://app:hunter2@db/consultancy"

func TestSecretString(t *testing.T) {
	t.Setenv("TEST_SECRET", secretValue)
	if got := SecretString("TEST_SECRET", "").Reveal(); got != secretValue {
		t.Errorf("Reveal() = %q, want %q", got, secretValue)
	}

	t.Setenv("TEST_SECRET", "")
	s := SecretString("TEST_SECRET", "local-default")
	if got := s.Reveal(); got != "local-default" {
		t.Errorf("Reveal() with empty env = %q, want the default", got)
	}

	if s := SecretString("TEST_SECRET_UNSET", ""); s.IsSet() {
		t.Error("IsSet() = true for an unset env var with no default")
	}
}

// Every way a Secret, or a Config holding one, can be printed, logged or
// encoded must leave the value out.
func TestSecretNeverShowsItsValue(t *testing.T) {
	s := NewSecret(secretValue)
	cfg := Config{ServiceName: "test", DatabaseURL: s}

	outputs := map[string]string{
		"%s":          fmt.Sprintf("%s", s),
		"%v":          fmt.Sprintf("%v", s),
		"%+v":         fmt.Sprintf("%+v", s),
		"%#v":         fmt.Sprintf("%#v", s),
		"%q":          fmt.Sprintf("%q", s),
		"config %v":   fmt.Sprintf("%v", cfg),
		"config %+v":  fmt.Sprintf("%+v", cfg),
		"config %#v":  fmt.Sprintf("%#v", cfg),
		"config *%+v": fmt.Sprintf("%+v", &cfg),
	}

	for name, h := range map[string]func(*bytes.Buffer) slog.Handler{
		"text": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
		"json": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
	} {
		var buf bytes.Buffer
		log := slog.New(h(&buf))
		log.Info("secret", "value", s)
		log.Info("config", "cfg", cfg)
		log.Info("group", slog.Group("db", "url", s))
		outputs["slog "+name] = buf.String()
	}

	js, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	outputs["json"] = string(js)

	for name, out := range outputs {
		if strings.Contains(out, "hunter2") {
			t.Errorf("%s shows the secret: %s", name, out)
		}
		if !strings.Contains(out, redacted) {
			t.Errorf("%s doesn't say %q: %s", name, redacted, out)
		}
	}
}

func TestEmptySecretPrintsEmpty(t *testing.T) {
	if got := fmt.Sprint(Secret{}); got != "" {
		t.Errorf("empty Secret prints %q, want \"\"", got)
	}
}
