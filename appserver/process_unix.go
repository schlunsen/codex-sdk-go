//go:build unix

package appserver

import (
	"os/exec"
	"syscall"
)

// configureProcess gives the server its own process group, so that a Ctrl-C in
// the terminal reaches only the caller, which can then shut it down cleanly.
func configureProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcess kills the server's whole process group.
func killProcess(cmd *exec.Cmd) {
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
