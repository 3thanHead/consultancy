package scripts

import (
	"context"
	"testing"

	"github.com/3thanHead/consultancy/services/workflows/internal/adapter"
)

func TestScriptsRegister(t *testing.T) {
	if _, err := adapter.NewRegistry(Adapter()); err != nil {
		t.Fatalf("the scripts don't register: %v", err)
	}
}

func TestTimeLimit(t *testing.T) {
	run := Adapter().Actions["time-limit"].Run
	cases := []struct {
		seconds, limit string
		want           string // the seconds output, or "" for an error
	}{
		{"0.0123", "2", "0.012"},
		{"2", "2", "2.000"},
		{"2.5", "2", ""},
		{"fast", "2", ""},
		{"1", "", ""},
		{"-1", "2", ""},
	}
	for _, c := range cases {
		out, err := run(context.Background(), map[string]string{"seconds": c.seconds, "limit": c.limit})
		if got := out["seconds"]; got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("time-limit(%q, %q) = %v, %v; want %q", c.seconds, c.limit, out, err, c.want)
		}
	}
}
