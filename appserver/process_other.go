//go:build !unix

package appserver

import (
	"context"
	"os/exec"
	"strconv"
	"time"
)

// configureProcess does nothing here: unlike on Unix, a Ctrl-C in the console
// also reaches the server.
func configureProcess(_ *exec.Cmd) {}

// killProcess kills the server and, on Windows, its descendants.
func killProcess(cmd *exec.Cmd) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
	_ = cmd.Process.Kill()
}
