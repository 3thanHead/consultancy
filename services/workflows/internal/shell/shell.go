// Package shell runs the Bash scripts of workflow `run:` steps.
//
// A script gets its values only as environment variables, never pasted into
// its text, so a workflow input can't change what the script does. It runs
// in a new temporary directory with a minimal environment: none of the
// service's own variables, so no secrets. It returns outputs by writing
// `name=value` lines to the file named by $WORKFLOW_OUTPUT.
package shell

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// OutputVar names the file a script writes its outputs to.
const OutputVar = "WORKFLOW_OUTPUT"

// Reserved are the variables Run sets itself; a step's env can't set them.
var Reserved = []string{"PATH", "HOME", "TMPDIR", OutputVar}

const (
	maxOutputFile = 1 << 20 // bytes of $WORKFLOW_OUTPUT read
	maxErrLine    = 200     // characters of stderr kept in the error
	stderrTail    = 4 << 10 // bytes of stderr kept to find its last line
	// waitDelay is how long Run waits for the script's output pipes to
	// close after killing it.
	waitDelay = 2 * time.Second
)

// Run runs script with bash, with env as its environment, and returns the
// outputs it wrote. It's killed, with any processes it started, when ctx is
// done. A non-zero exit is an error ending with the last line the script
// wrote to stderr.
func Run(ctx context.Context, script string, env map[string]string, outputs []string) (map[string]string, error) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		return nil, errors.New("bash isn't installed")
	}
	dir, err := os.MkdirTemp("", "workflow-step-")
	if err != nil {
		return nil, fmt.Errorf("make the step's directory: %w", err)
	}
	defer os.RemoveAll(dir)
	outFile := dir + "/.outputs"
	if err := os.WriteFile(outFile, nil, 0o600); err != nil {
		return nil, fmt.Errorf("make the output file: %w", err)
	}

	// -e and pipefail, as GitHub Actions does: the first failing command
	// fails the step.
	cmd := exec.CommandContext(ctx, bash, "--noprofile", "--norc", "-eo", "pipefail", "-c", script)
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + dir,
		"TMPDIR=" + dir,
		OutputVar + "=" + outFile,
	}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	stderr := &tail{max: stderrTail}
	cmd.Stdout, cmd.Stderr = io.Discard, stderr
	killGroup(cmd)
	cmd.WaitDelay = waitDelay

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("the script was stopped: %w", ctx.Err())
		}
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return nil, fmt.Errorf("run the script: %w", err)
		}
		if line := stderr.lastLine(); line != "" {
			return nil, fmt.Errorf("the script exited with status %d: %s", exit.ExitCode(), line)
		}
		return nil, fmt.Errorf("the script exited with status %d", exit.ExitCode())
	}
	return readOutputs(outFile, outputs)
}

// readOutputs reads the name=value lines a script wrote. A later line for a
// name replaces an earlier one. Names it doesn't declare are an error, so a
// typo isn't silently dropped; missing ones are left for the engine to
// report.
func readOutputs(path string, declared []string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read the outputs: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxOutputFile+1))
	if err != nil {
		return nil, fmt.Errorf("read the outputs: %w", err)
	}
	if len(data) > maxOutputFile {
		return nil, fmt.Errorf("$%s is over %d bytes", OutputVar, maxOutputFile)
	}
	out := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64<<10), maxOutputFile)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("$%s line %d: write name=value", OutputVar, n)
		}
		if !slices.Contains(declared, name) {
			return nil, fmt.Errorf("$%s line %d: %q isn't one of the step's outputs %v", OutputVar, n, name, declared)
		}
		out[name] = value
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read the outputs: %w", err)
	}
	return out, nil
}

// tail keeps the last max bytes written to it.
type tail struct {
	max int
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - t.max; over > 0 {
		t.buf = t.buf[over:]
	}
	return len(p), nil
}

// lastLine returns the last non-empty line, shortened to maxErrLine.
func (t *tail) lastLine() string {
	lines := strings.Split(strings.TrimSpace(string(t.buf)), "\n")
	line := strings.TrimSpace(lines[len(lines)-1])
	if r := []rune(line); len(r) > maxErrLine {
		line = string(r[:maxErrLine]) + "…"
	}
	return line
}
