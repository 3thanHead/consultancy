//go:build unix

package shell

import (
	"os/exec"
	"syscall"
)

// killGroup runs the script in its own process group, and kills the whole
// group when its context is done, so commands it started don't outlive it.
func killGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
