//go:build !unix

package shell

import "os/exec"

// killGroup leaves the default: only the script itself is killed.
func killGroup(*exec.Cmd) {}
