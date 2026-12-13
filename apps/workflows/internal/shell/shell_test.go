package shell

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestOutputs(t *testing.T) {
	out, err := Run(context.Background(), `
echo "greeting=hello $NAME" >> "$WORKFLOW_OUTPUT"
echo "count=1" >> "$WORKFLOW_OUTPUT"
echo "count=2=two" >> "$WORKFLOW_OUTPUT"
echo "this goes nowhere"
`, map[string]string{"NAME": "Ada"}, []string{"greeting", "count"})
	if err != nil {
		t.Fatal(err)
	}
	if out["greeting"] != "hello Ada" || out["count"] != "2=two" || len(out) != 2 {
		t.Errorf("outputs = %v", out)
	}
}

func TestValuesAreNotScript(t *testing.T) {
	// A value that looks like shell stays a plain string.
	out, err := Run(context.Background(), `echo "v=$V" >> "$WORKFLOW_OUTPUT"`,
		map[string]string{"V": "$(echo pwned); exit 3"}, []string{"v"})
	if err != nil || out["v"] != "$(echo pwned); exit 3" {
		t.Errorf("out = %v, err = %v", out, err)
	}
}

func TestEnvironmentIsMinimal(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://secret")
	out, err := Run(context.Background(), `
echo "db=${DATABASE_URL:-unset}" >> "$WORKFLOW_OUTPUT"
echo "dir=$PWD" >> "$WORKFLOW_OUTPUT"
echo "home=$HOME" >> "$WORKFLOW_OUTPUT"
`, nil, []string{"db", "dir", "home"})
	if err != nil {
		t.Fatal(err)
	}
	if out["db"] != "unset" {
		t.Errorf("the script sees the service's DATABASE_URL: %q", out["db"])
	}
	if out["dir"] == "" || out["dir"] != out["home"] {
		t.Errorf("dir = %q, home = %q; want the same temporary directory", out["dir"], out["home"])
	}
	if _, err := os.Stat(out["dir"]); !os.IsNotExist(err) {
		t.Errorf("the step's directory %s is still there", out["dir"])
	}
}

func TestFailure(t *testing.T) {
	cases := map[string]struct{ script, want string }{
		"exit":      {`echo "first" >&2; echo "the last line" >&2; exit 3`, "status 3: the last line"},
		"silent":    {`exit 4`, "status 4"},
		"errexit":   {`false; echo "not reached" >> "$WORKFLOW_OUTPUT"`, "status 1"},
		"pipefail":  {`false | true`, "status 1"},
		"long line": {`printf '%0300d\n' 0 >&2; exit 1`, strings.Repeat("0", maxErrLine) + "…"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Run(context.Background(), c.script, nil, nil)
			if err == nil || !strings.HasSuffix(err.Error(), c.want) {
				t.Errorf("err = %v, want it to end with %q", err, c.want)
			}
		})
	}
}

func TestBadOutputs(t *testing.T) {
	cases := map[string]struct{ script, want string }{
		"undeclared": {`echo "other=x" >> "$WORKFLOW_OUTPUT"`, `"other" isn't one of the step's outputs`},
		"no equals":  {`echo "value" >> "$WORKFLOW_OUTPUT"`, "line 1: write name=value"},
		"too big":    {`head -c 1100000 /dev/zero | tr '\0' a >> "$WORKFLOW_OUTPUT"`, "over"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Run(context.Background(), c.script, nil, []string{"value"})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestTimeoutKillsChildren(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	// The background sleep holds stderr open; Run returns only once the
	// whole process group is killed.
	_, err := Run(ctx, `sleep 30 & sleep 30`, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Errorf("err = %v, want the script stopped", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Run took %s after the timeout", d)
	}
}
