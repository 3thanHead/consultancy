package text

import (
	"context"
	"testing"
)

func TestEmail(t *testing.T) {
	ok := map[string]string{
		"ada@example.com":            "ada@example.com",
		"  Ada@Example.COM  ":        "ada@example.com",
		"first.last@sub.example.org": "first.last@sub.example.org",
	}
	for in, want := range ok {
		out, err := email(context.Background(), map[string]string{"value": in})
		if err != nil || out["value"] != want {
			t.Errorf("email(%q) = %v, %v; want %q", in, out, err, want)
		}
	}
	for _, in := range []string{"", "ada", "ada@", "ada@localhost", "Ada <ada@example.com>", "a@example.com, b@example.com"} {
		if _, err := email(context.Background(), map[string]string{"value": in}); err == nil {
			t.Errorf("email(%q) accepted", in)
		}
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"Acme Corp":          "acme-corp",
		"  --Acme,  Inc.-- ": "acme-inc",
		"Café 42":            "caf-42",
	} {
		out, err := slug(context.Background(), map[string]string{"value": in})
		if err != nil || out["value"] != want {
			t.Errorf("slug(%q) = %v, %v; want %q", in, out, err, want)
		}
	}
	if _, err := slug(context.Background(), map[string]string{"value": " !! "}); err == nil {
		t.Error("slug of punctuation only was accepted")
	}
}
