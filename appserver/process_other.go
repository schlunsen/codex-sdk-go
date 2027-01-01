//go:build !unix

package appserver

import (
	"os/exec"
	"strconv"
)

// configureProcess does nothing here: unlike on Unix, a Ctrl-C in the console
// also reaches the server.
func configureProcess(_ *exec.Cmd) {}

// killProcess kills the server and, on Windows, its descendants.
func killProcess(cmd *exec.Cmd) {
	_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
	_ = cmd.Process.Kill()
}
